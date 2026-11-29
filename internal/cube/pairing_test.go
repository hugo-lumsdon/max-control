package cube

import (
	"bufio"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func waitPair(t *testing.T, c *Client, status string) {
	t.Helper()
	// Native Windows race/coverage runs can spend seconds flushing each durable step.
	end := time.Now().Add(30 * time.Second)
	for time.Now().Before(end) {
		s := c.Snapshot()
		if s.Pairing != nil && s.Pairing.Status == status && c.ioMu.TryLock() {
			c.ioMu.Unlock()
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("pairing did not reach %s: %+v", status, c.Snapshot().Pairing)
}

func TestPairingGoldenFramesAndMetadata(t *testing.T) {
	device, err := pairingDevice("N:Aw4VzExFUTAwMTUzNDD/")
	if err != nil || device.Type != 3 || device.Address != "0e15cc" || device.Serial != "LEQ0015340" {
		t.Fatal(device, err)
	}
	wire, err := deviceRoom("0fc380", 1)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := Decode(strings.TrimSpace(wire[2:]))
	if hex.EncodeToString(data) != "0000220000000fc3800001" {
		t.Fatalf("group frame: %x", data)
	}
	link, _ := deviceLink("0fc380", Device{Address: "0fdaed", Type: 1})
	data, _ = Decode(strings.TrimSpace(link[2:]))
	if hex.EncodeToString(data) != "0000200000000fc380000fdaed01" {
		t.Fatalf("link frame: %x", data)
	}
	room := Room{ID: 1, Name: "Test", Address: "123456"}
	d := Device{Type: 1, Address: "123456", Serial: "TEST000001", Name: "Valve", RoomID: 1}
	commands, err := metadataCommands([]Room{room}, []Device{d})
	if err != nil || len(commands) != 1 {
		t.Fatal(err)
	}
	data, _ = Decode(strings.TrimSpace(strings.SplitN(commands[0], ",", 2)[1]))
	if hex.EncodeToString(data) != "5602010104546573741234560101123456544553543030303030310556616c766501" {
		t.Fatalf("metadata frame: %x", data)
	}
	for _, line := range []string{"N:", "N:bad", "N:AAAAAAAAAAAAAAAAAAAA"} {
		if _, err = pairingDevice(line); err == nil {
			t.Fatal("accepted invalid inclusion", line)
		}
	}
}

func TestPairingDemoCancelAndRestartDoNotReplay(t *testing.T) {
	dir := t.TempDir()
	c := New("", dir, true)
	if _, err := c.StartPairing(1, "", "Extra valve"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Submit(c.state.Devices[0].Address, "resume", 0, "", nil); err == nil {
		t.Fatal("accepted overlapping write")
	}
	if err := c.CancelPairing(); err != nil {
		t.Fatal(err)
	}
	waitPair(t, c, "cancelled")
	if len(c.Snapshot().Devices) != 4 {
		t.Fatal("cancel added a device")
	}
	if _, err := c.StartPairing(1, "", "Extra valve"); err != nil {
		t.Fatal(err)
	}
	waitPair(t, c, "simulated")
	s := c.Snapshot()
	if len(s.Devices) != 5 || s.Pairing.Device.RoomID != 1 || !reflect.DeepEqual(s.Pairing.Device.Schedule, s.Devices[0].Schedule) {
		t.Fatal("demo did not share room programme")
	}
	c.mu.Lock()
	c.state.Pairing.Status = "configuring"
	c.mu.Unlock()
	if err := c.pairingStatus("configuring", "test interruption"); err != nil {
		t.Fatal(err)
	}
	reopened := New("", dir, true)
	if reopened.Snapshot().Pairing.Status != "interrupted" || len(reopened.queue) != 0 {
		t.Fatal("replayed interrupted pairing")
	}
}

func TestPairingValidationAndStorageFailure(t *testing.T) {
	c := New("", t.TempDir(), true)
	for _, req := range []struct {
		room          int
		newRoom, name string
	}{{999, "", "Valve"}, {0, "", "Valve"}, {1, "", ""}} {
		if _, err := c.StartPairing(req.room, req.newRoom, req.name); err == nil {
			t.Fatal("accepted invalid pairing")
		}
	}
	c.mu.Lock()
	c.state.Duty = 80
	c.mu.Unlock()
	if _, err := c.StartPairing(1, "", "Valve"); err == nil {
		t.Fatal("ignored radio limit")
	}
	c.mu.Lock()
	c.state.Duty = 0
	c.mu.Unlock()
	if err := os.Mkdir(filepath.Join(c.dataDir, "pairing.json"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := c.StartPairing(1, "", "Valve"); err == nil {
		t.Fatal("started without persistent progress")
	}
	if !c.ioMu.TryLock() {
		t.Fatal("failed start leaked transport lock")
	}
	c.ioMu.Unlock()
}

// This fake implements the documented Cube commands independently. It supplies
// an old A response after x to ensure it cannot acknowledge a later radio write.
func TestPairingTransportAssignsLinksAndCopiesOnlyNewValve(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	var mu sync.Mutex
	base := Device{Type: 1, Address: "123456", Serial: "BASE000001", Name: "Existing", RoomID: 1}
	rooms := []Room{{ID: 1, Name: "Test", Address: base.Address}}
	devices := []Device{base}
	makeConfig := func() []byte {
		b := make([]byte, 211)
		for day := 0; day < 7; day++ {
			for i := 0; i < 13; i++ {
				binary.BigEndian.PutUint16(b[29+day*26+i*2:], 0x5520)
			}
		}
		return b
	}
	configs := map[string][]byte{base.Address: makeConfig(), "abcdef": makeConfig()}
	targets := map[string]byte{base.Address: 42, "abcdef": 40}
	configs["abcdef"] = makeConfig()
	for day := 0; day < 7; day++ {
		binary.BigEndian.PutUint16(configs["abcdef"][29+day*26:], 0x5120)
	}
	radio := [][]byte{}
	included := false
	go func() {
		for {
			conn, e := listener.Accept()
			if e != nil {
				return
			}
			go func() {
				defer conn.Close()
				mu.Lock()
				meta, _ := metadataCommands(rooms, devices)
				payload := strings.TrimSpace(strings.SplitN(meta[0], ",", 2)[1])
				fmt.Fprintf(conn, "H:TEST000001,123456,0113,0,0,00,31\r\nM:00,01,%s\r\n", payload)
				live := []byte{}
				for _, d := range devices {
					fmt.Fprintf(conn, "C:%s,%s\r\n", d.Address, base64.StdEncoding.EncodeToString(configs[d.Address]))
					rf, _ := hex.DecodeString(d.Address)
					live = append(live, 11)
					live = append(live, rf...)
					live = append(live, 9, 0x12, 0x18, 30, targets[d.Address], 0, 200, 0)
				}
				fmt.Fprintf(conn, "L:%s\r\n", base64.StdEncoding.EncodeToString(live))
				mu.Unlock()
				scan := bufio.NewScanner(conn)
				for scan.Scan() {
					line := scan.Text()
					switch {
					case strings.HasPrefix(line, "n:"):
						// Detection can arrive after the inclusion write deadline expires.
						time.Sleep(4100 * time.Millisecond)
						mu.Lock()
						included = true
						mu.Unlock()
						data := append([]byte{1, 0xab, 0xcd, 0xef}, []byte("NEW0000001")...)
						data = append(data, 0xff)
						fmt.Fprintf(conn, "N:%s\r\n", base64.StdEncoding.EncodeToString(data))
					case line == "x:":
						fmt.Fprint(conn, "A:\r\n")
					case strings.HasPrefix(line, "s:"):
						data, _ := Decode(line[2:])
						mu.Lock()
						radio = append(radio, append([]byte{}, data...))
						rf := hex.EncodeToString(data[6:9])
						switch data[2] {
						case 0x10:
							day := int(data[10] & 15)
							offset := 0
							if data[10]&0x10 != 0 {
								offset = 14
							}
							copy(configs[rf][29+day*26+offset:], data[11:])
						case 0x40:
							targets[rf] = data[10] & 63
						}
						mu.Unlock()
						fmt.Fprint(conn, "S:00,0,31\r\n")
					case strings.HasPrefix(line, "m:"):
						part, _ := Decode(strings.SplitN(line, ",", 2)[1])
						newRooms, newDevices, e := Metadata(part)
						if e != nil {
							return
						}
						mu.Lock()
						rooms = newRooms
						devices = newDevices
						mu.Unlock()
						fmt.Fprint(conn, "A:\r\n")
					case line == "q:":
						return
					}
				}
			}()
		}
	}()
	c := New(listener.Addr().String(), t.TempDir(), false)
	c.pairingPause = 0
	c.pairingWindow = 6 * time.Second
	if err = c.refresh(); err != nil {
		t.Fatal(err)
	}
	before := cloneWeek(c.Snapshot().Devices[0].Schedule)
	if _, err = c.StartPairing(1, "", "Second valve"); err != nil {
		t.Fatal(err)
	}
	waitPair(t, c, "paired")
	s := c.Snapshot()
	if len(s.Devices) != 2 || !reflect.DeepEqual(s.Devices[0].Schedule, before) || !reflect.DeepEqual(s.Devices[1].Schedule, before) || s.Devices[1].RoomID != 1 {
		t.Fatal("paired room state incorrect", s.Pairing)
	}
	mu.Lock()
	defer mu.Unlock()
	if !included {
		t.Fatal("no inclusion command")
	}
	links := 0
	for _, packet := range radio {
		if packet[1] != 0 {
			t.Fatal("setup command broadcast to existing room")
		}
		if packet[2] == 0x20 {
			links++
		}
		if packet[2] == 0x10 && hex.EncodeToString(packet[6:9]) != "abcdef" {
			t.Fatal("changed existing valve programme")
		}
	}
	if links != 2 {
		t.Fatalf("expected both link directions, got %d", links)
	}
}

func TestPairingTimeoutCancelAndMalformedResponse(t *testing.T) {
	for _, mode := range []string{"timeout", "cancel", "malformed"} {
		t.Run(mode, func(t *testing.T) {
			client, server := net.Pipe()
			defer client.Close()
			defer server.Close()
			c := New("", t.TempDir(), true)
			c.pairingWindow = 40 * time.Millisecond
			cancel := make(chan struct{})
			if mode == "cancel" {
				close(cancel)
			}
			if mode == "malformed" {
				go func() { fmt.Fprint(server, "N:bad\r\n") }()
			}
			_, err := c.awaitPairing(client, bufio.NewReader(client), cancel)
			if err == nil {
				t.Fatal("expected bounded pairing error")
			}
			if mode == "timeout" && err != errPairingTimeout {
				t.Fatal(err)
			}
			if mode == "cancel" && err != errPairingCancelled {
				t.Fatal(err)
			}
		})
	}
}

func TestMetadataChunkingPreservesEveryExistingDevice(t *testing.T) {
	rooms := []Room{{ID: 1, Name: "Test", Address: "123456"}}
	devices := []Device{}
	for i := 0; i < 45; i++ {
		devices = append(devices, Device{Type: 1, Address: fmt.Sprintf("12%04x", i), Serial: fmt.Sprintf("TEST%06d", i), Name: strings.Repeat("x", 80), RoomID: 1})
	}
	commands, err := metadataCommands(rooms, devices)
	if err != nil || len(commands) < 2 {
		t.Fatal("missing chunking", err)
	}
	raw := []byte{}
	for i, command := range commands {
		parts := strings.SplitN(strings.TrimSpace(command), ",", 2)
		if len(parts[1]) > 1900 || !strings.HasPrefix(command, fmt.Sprintf("m:%02x,", i)) {
			t.Fatal("bad metadata block")
		}
		b, e := Decode(parts[1])
		if e != nil {
			t.Fatal(e)
		}
		raw = append(raw, b...)
	}
	decodedRooms, decodedDevices, err := Metadata(raw)
	if err != nil || !reflect.DeepEqual(rooms, decodedRooms) || !reflect.DeepEqual(devices, decodedDevices) {
		t.Fatal("chunked metadata lost existing records", err)
	}
}

func TestPairingVerificationRequiresSettingsAndExpires(t *testing.T) {
	c := New("", t.TempDir(), true)
	c.mu.Lock()
	device := *c.state.Devices[0]
	target := 25.0
	device.Target = &target
	c.state.Pairing = &Pairing{ID: "verification-test", Status: "configuring", Device: &device}
	c.mu.Unlock()
	c.beginPairingVerification()
	if c.Snapshot().Pairing.Status != "verifying" {
		t.Fatal("metadata alone confirmed wrong target")
	}
	c.mu.Lock()
	c.reconcilePairingLocked(time.Now().Add(3 * time.Minute))
	c.mu.Unlock()
	if c.Snapshot().Pairing.Status != "unverified" {
		t.Fatal("verification did not expire")
	}
}

func TestIncompletePairingCannotBeOverwrittenAndDemoRetryStaysOffline(t *testing.T) {
	c := New("127.0.0.1:1", t.TempDir(), true)
	if _, err := c.StartPairing(1, "", "Extra valve"); err != nil {
		t.Fatal(err)
	}
	waitPair(t, c, "simulated")
	c.mu.Lock()
	copy := *c.state.Pairing.Device
	target := 25.0
	copy.Target = &target
	c.state.Pairing.Device = &copy
	c.state.Pairing.Status = "incomplete"
	c.mu.Unlock()
	if _, err := c.StartPairing(1, "", "Another valve"); err == nil {
		t.Fatal("overwrote incomplete device identity")
	}
	if err := c.RetryPairingSetup(1, "", "Extra valve"); err != nil {
		t.Fatal(err)
	}
	waitPair(t, c, "simulated")
	if len(c.Snapshot().Devices) != 5 {
		t.Fatal("retry added a duplicate device")
	}
}
