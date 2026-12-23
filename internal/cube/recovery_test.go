package cube

import (
	"bufio"
	"encoding/base64"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"maxcontrol/internal/storage"
)

func recoveryFixture(t *testing.T) *CubeBackup {
	t.Helper()
	cfg := make([]byte, 211)
	copy(cfg[1:4], []byte{0x12, 0x34, 0x56})
	cfg[4] = 1
	cfg[5] = 4
	copy(cfg[8:18], "TEST000001")
	for day := 0; day < 7; day++ {
		v := uint16(42<<9 | 288)
		cfg[29+day*26] = byte(v >> 8)
		cfg[30+day*26] = byte(v)
	}
	d := Device{Type: 1}
	if e := Configuration(&d, cfg); e != nil {
		t.Fatal(e)
	}
	b := &CubeBackup{Version: 1, Serial: "TESTCUBE01", At: time.Now().UTC().Format(time.RFC3339Nano), Rooms: []Room{{4, "Bedroom", "123456"}}, Devices: []BackupDevice{{"123456", "TEST000001", "Radiator", 1, 4, cfg, d.Schedule}}}
	if e := validateCubeBackup(b, b.Serial); e != nil {
		t.Fatal(e)
	}
	return b
}
func recoveryGreeting(t *testing.T, b *CubeBackup, metadata, links bool) string {
	t.Helper()
	m := "M:"
	if metadata {
		ds := []Device{}
		for _, d := range b.Devices {
			ds = append(ds, Device{Address: d.Address, Serial: d.Serial, Name: d.Name, RoomID: d.RoomID, Type: d.Type})
		}
		commands, e := metadataCommands(b.Rooms, ds)
		if e != nil {
			t.Fatal(e)
		}
		m = "M:00,01," + strings.TrimSpace(strings.SplitN(commands[0], ",", 2)[1])
	}
	cfg := ""
	live := ""
	if links {
		cfg = fmt.Sprintf("C:123456,%s\r\n", base64.StdEncoding.EncodeToString(b.Devices[0].Config))
		live = base64.StdEncoding.EncodeToString([]byte{11, 0x12, 0x34, 0x56, 9, 0x12, 0x18, 20, 42, 0, 200, 0})
	}
	return fmt.Sprintf("H:%s,0504f5,0113,0,0,00,32\r\n%s\r\n%sL:%s\r\n", b.Serial, m, cfg, live)
}
func recoveryClient(t *testing.T, b *CubeBackup) *Client {
	t.Helper()
	dir := t.TempDir()
	if e := storage.WriteJSON(filepath.Join(dir, "settings.json"), Settings{CubeSerial: b.Serial, ConnectionMode: "manual", Address: "127.0.0.1:1"}); e != nil {
		t.Fatal(e)
	}
	if e := storage.WriteJSON(filepath.Join(dir, "recovery", "healthy.json"), b); e != nil {
		t.Fatal(e)
	}
	c := New("127.0.0.1:1", dir, false)
	t.Cleanup(func() { c.closeSession() })
	return c
}

func TestPersistentPollingReusesConnectionAndReconnectsAfterLoss(t *testing.T) {
	b := recoveryFixture(t)
	greeting := recoveryGreeting(t, b, true, true)
	listener, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer listener.Close()
	var connections, polls atomic.Int32
	bad := make(chan string, 8)
	go func() {
		for {
			conn, e := listener.Accept()
			if e != nil {
				return
			}
			number := connections.Add(1)
			go func() {
				defer conn.Close()
				conn.SetDeadline(time.Now().Add(10 * time.Second))
				fmt.Fprint(conn, greeting)
				scan := bufio.NewScanner(conn)
				for scan.Scan() {
					if scan.Text() != "l:" {
						bad <- scan.Text()
						return
					}
					n := polls.Add(1)
					if number == 1 && n == 3 {
						return
					}
					fmt.Fprint(conn, "L:"+strings.Split(greeting, "L:")[1])
				}
			}()
		}
	}()
	c := recoveryClient(t, b)
	c.state.Address = listener.Addr().String()
	for i := 0; i < 3; i++ {
		if e = c.refresh(); e != nil {
			t.Fatal(e)
		}
	}
	if connections.Load() != 1 || polls.Load() != 2 {
		t.Fatal("normal polling reconnected", connections.Load(), polls.Load())
	}
	if e = c.refresh(); e == nil {
		t.Fatal("lost connection was accepted")
	}
	if c.session != nil {
		t.Fatal("broken session retained")
	}
	if e = c.refresh(); e != nil {
		t.Fatal(e)
	}
	if connections.Load() != 2 {
		t.Fatal("did not reconnect once")
	}
	select {
	case wire := <-bad:
		t.Fatal("unexpected wire command", wire)
	default:
	}
}

func TestAutomaticMetadataRepairRequiresSurvivingLinksAndNeverRetriesUncertainWrite(t *testing.T) {
	for _, tc := range []struct {
		name       string
		links, ack bool
		wantWrites int
	}{{"surviving", true, true, 1}, {"lost-links", false, true, 0}, {"lost-ack", true, false, 1}} {
		t.Run(tc.name, func(t *testing.T) {
			b := recoveryFixture(t)
			empty := recoveryGreeting(t, b, false, tc.links)
			full := recoveryGreeting(t, b, true, true)
			listener, e := net.Listen("tcp", "127.0.0.1:0")
			if e != nil {
				t.Fatal(e)
			}
			defer listener.Close()
			var restored atomic.Bool
			var writes atomic.Int32
			bad := make(chan string, 8)
			go func() {
				for {
					conn, e := listener.Accept()
					if e != nil {
						return
					}
					go func() {
						defer conn.Close()
						conn.SetDeadline(time.Now().Add(8 * time.Second))
						g := empty
						if restored.Load() {
							g = full
						}
						fmt.Fprint(conn, g)
						scan := bufio.NewScanner(conn)
						for scan.Scan() {
							wire := scan.Text()
							switch {
							case wire == "l:":
								fmt.Fprint(conn, "L:"+strings.Split(g, "L:")[1])
							case strings.HasPrefix(wire, "m:"):
								writes.Add(1)
								if !tc.ack {
									return
								}
								restored.Store(true)
								fmt.Fprint(conn, "A:\r\n")
							default:
								bad <- wire
								return
							}
						}
					}()
				}
			}()
			c := recoveryClient(t, b)
			c.state.Address = listener.Addr().String()
			if e = c.refresh(); e != nil {
				t.Fatal(e)
			}
			if writes.Load() != 0 {
				t.Fatal("repair before second observation")
			}
			e = c.refresh()
			if tc.links && !tc.ack && e == nil {
				t.Fatal("lost ack accepted")
			}
			if int(writes.Load()) != tc.wantWrites {
				t.Fatal("wrong recovery writes", writes.Load())
			}
			s := c.Snapshot()
			if tc.links && tc.ack && (s.ConfigurationWarning != "" || len(s.Rooms) != 1 || s.Recovery.Status != "ready") {
				t.Fatalf("repair not verified: %+v", s.Recovery)
			}
			if !tc.links && s.Recovery.Status != "needs-pairing" {
				t.Fatal(s.Recovery)
			}
			if !tc.ack {
				restarted := New(c.state.Address, c.dataDir, false)
				defer restarted.closeSession()
				if !restarted.recoveryAttempted {
					t.Fatal("uncertain restore replay enabled after restart")
				}
				_ = restarted.refresh()
				_ = restarted.refresh()
				if writes.Load() != 1 {
					t.Fatal("uncertain restore repeated")
				}
			}
			select {
			case wire := <-bad:
				t.Fatal("unexpected heating command", wire)
			default:
			}
		})
	}
}

func TestHealthyBackupSurvivesEmptyReadsAndStorageFailure(t *testing.T) {
	b := recoveryFixture(t)
	c := recoveryClient(t, b)
	before, _ := os.ReadFile(c.recoveryPath("healthy.json"))
	if e := c.ingest("M:"); e != nil {
		t.Fatal(e)
	}
	c.observeConfiguration()
	after, _ := os.ReadFile(c.recoveryPath("healthy.json"))
	if string(before) != string(after) {
		t.Fatal("empty poll overwrote backup")
	}
	// A corrupt primary can fall back to the previous complete snapshot.
	storage.WriteJSON(c.recoveryPath("previous.json"), b)
	os.WriteFile(c.recoveryPath("healthy.json"), []byte("broken"), 0600)
	restarted := New("unused", c.dataDir, false)
	if restarted.backup == nil || restarted.backup.Serial != b.Serial {
		t.Fatal("previous backup not recovered")
	}
	// No durable intent means no permission to attempt metadata writes.
	c.recoveryAttempted = false
	c.emptyReads = 2
	c.state.Serial = b.Serial
	c.observedConfig = map[string][]byte{"123456": b.Devices[0].Config}
	c.observedLive = map[string]bool{"123456": true}
	os.Mkdir(c.recoveryPath("attempt.json"), 0700)
	if e := c.recoverMetadataUnlocked(); e != nil {
		t.Fatal(e)
	}
	if c.recoveryAttempted || c.state.Recovery.Status != "backup-error" {
		t.Fatal("repair proceeded without durable marker")
	}
}

func TestBackupValidationAndLegacyImport(t *testing.T) {
	t.Run("incomplete-greeting", func(t *testing.T) {
		b := recoveryFixture(t)
		c := recoveryClient(t, b)
		for _, wire := range []string{"M:\r\nL:\r\n", "H:TESTCUBE01,0504f5,0113,0,0,00,32\r\nM:00,02,VgI=\r\nL:\r\n"} {
			a, z := net.Pipe()
			go func() { fmt.Fprint(z, wire) }()
			_, e := c.readFrames(a, bufio.NewReader(a), true, true)
			a.Close()
			z.Close()
			if e == nil {
				t.Fatal("incomplete greeting accepted as healthy")
			}
		}
	})
	b := recoveryFixture(t)
	raw := recoveryGreeting(t, b, true, true)
	parsed, e := backupFromGreeting(raw, b.Serial, time.Now())
	if e != nil || !reflect.DeepEqual(parsed.Devices, b.Devices) {
		t.Fatal("legacy greeting not independently decoded", e)
	}
	for _, raw := range []string{strings.Replace(raw, b.Serial, "WRONG", 1), strings.Replace(raw, "M:00,01,", "M:", 1), strings.Replace(raw, "C:123456,", "C:ffffff,", 1), strings.Replace(raw, "M:00,01,", "M:00,02,", 1), strings.Replace(raw, "M:00,01,", "M:01,02,", 1)} {
		if _, e := backupFromGreeting(raw, b.Serial, time.Now()); e == nil {
			t.Fatal("invalid legacy backup accepted")
		}
	}
	dir := t.TempDir()
	storage.WriteJSON(filepath.Join(dir, "settings.json"), Settings{CubeSerial: b.Serial, ConnectionMode: "manual", Address: "127.0.0.1:1"})
	os.Mkdir(filepath.Join(dir, "backups"), 0700)
	os.WriteFile(filepath.Join(dir, "backups", "old.txt"), []byte(raw), 0600)
	c := New("unused", dir, false)
	if c.backup == nil {
		t.Fatal("legacy backup not imported")
	}
	if _, e := os.Stat(c.recoveryPath("healthy.json")); e != nil {
		t.Fatal(e)
	}
}

func TestGuidedRepairChecksIdentityBeforeSetupAndRestoresSavedWeek(t *testing.T) {
	for _, wrong := range []bool{false, true} {
		t.Run(fmt.Sprint("wrong-device=", wrong), func(t *testing.T) {
			b := recoveryFixture(t)
			empty := recoveryGreeting(t, b, false, false)
			full := recoveryGreeting(t, b, true, true)
			listener, e := net.Listen("tcp", "127.0.0.1:0")
			if e != nil {
				t.Fatal(e)
			}
			defer listener.Close()
			var restored atomic.Bool
			var radio, days, resumes atomic.Int32
			bad := make(chan string, 8)
			go func() {
				for {
					conn, e := listener.Accept()
					if e != nil {
						return
					}
					go func() {
						defer conn.Close()
						conn.SetDeadline(time.Now().Add(8 * time.Second))
						g := empty
						if restored.Load() {
							g = full
						}
						fmt.Fprint(conn, g)
						scan := bufio.NewScanner(conn)
						for scan.Scan() {
							wire := scan.Text()
							switch {
							case strings.HasPrefix(wire, "n:"):
								data := append([]byte{1, 0x12, 0x34, 0x56}, []byte("TEST000001")...)
								data = append(data, 0xff)
								if wrong {
									data[4] = 'X'
								}
								fmt.Fprintf(conn, "N:%s\r\n", base64.StdEncoding.EncodeToString(data))
							case wire == "x:":
								fmt.Fprint(conn, "A:\r\n")
							case wire == "q:":
								return
							case strings.HasPrefix(wire, "s:"):
								radio.Add(1)
								data, _ := Decode(wire[2:])
								if len(data) < 10 || addr(data[6:9]) != "123456" {
									bad <- wire
									return
								}
								switch data[2] {
								case 0x10:
									days.Add(1)
								case 0x40:
									resumes.Add(1)
								case 0x22:
									if data[len(data)-1] != 4 {
										bad <- "wrong room"
									}
								default:
									bad <- wire
								}
								fmt.Fprint(conn, "S:00,0,32\r\n")
							case strings.HasPrefix(wire, "m:"):
								part, _ := Decode(strings.TrimSpace(strings.SplitN(wire, ",", 2)[1]))
								rooms, devices, e := Metadata(part)
								if e != nil || len(rooms) != 1 || rooms[0].ID != 4 || devices[0].Serial != "TEST000001" {
									bad <- "incorrect metadata"
									return
								}
								restored.Store(true)
								fmt.Fprint(conn, "A:\r\n")
							default:
								bad <- wire
								return
							}
						}
					}()
				}
			}()
			c := recoveryClient(t, b)
			c.state.Address = listener.Addr().String()
			c.pairingPause = 0
			if e = c.refresh(); e != nil {
				t.Fatal(e)
			}
			if _, e = c.StartRecoveryPairing("123456"); e != nil {
				t.Fatal(e)
			}
			want := "paired"
			if wrong {
				want = "failed"
			}
			waitPair(t, c, want)
			if wrong {
				if radio.Load() != 0 || restored.Load() {
					t.Fatal("wrong device changed")
				}
			} else {
				if days.Load() != 7 || resumes.Load() != 1 || radio.Load() != 9 {
					t.Fatal("saved programme/resume not delivered", days.Load(), resumes.Load(), radio.Load())
				}
				s := c.Snapshot()
				if s.Rooms[0].ID != 4 || !reflect.DeepEqual(s.Devices[0].Schedule, b.Devices[0].Schedule) {
					t.Fatal("saved room/week not verified")
				}
				c.mu.Lock()
				c.devices["123456"].DeviceError = true
				if c.pairingMatchesLocked() {
					t.Error("recorded command error falsely confirmed recovered setup")
				}
				c.devices["123456"].DeviceError = false
				c.devices["123456"].LinkError = true
				if c.pairingMatchesLocked() {
					t.Error("radio error falsely confirmed recovered setup")
				}
				c.mu.Unlock()

			}
			select {
			case wire := <-bad:
				t.Fatal("unsafe setup", wire)
			default:
			}
		})
	}
}

func TestMetadataRepairRejectsChangedOrUnprovenIdentity(t *testing.T) {
	for _, kind := range []string{"serial", "address", "type", "room", "missing-live", "extra-live", "wrong-cube", "already-attempted", "pending-write"} {
		t.Run(kind, func(t *testing.T) {
			b := recoveryFixture(t)
			c := recoveryClient(t, b)
			c.state.Serial = b.Serial
			c.state.ConfigurationWarning = "empty"
			c.emptyReads = 2
			cfg := append([]byte(nil), b.Devices[0].Config...)
			c.observedConfig = map[string][]byte{"123456": cfg}
			c.observedLive = map[string]bool{"123456": true}
			switch kind {
			case "serial":
				cfg[8] = 'X'
			case "address":
				cfg[1] = 0
			case "type":
				cfg[4] = 3
			case "room":
				cfg[5] = 5
			case "missing-live":
				delete(c.observedLive, "123456")
			case "extra-live":
				c.observedLive["ffffff"] = true
			case "wrong-cube":
				c.state.Serial = "OTHER"
			case "already-attempted":
				c.recoveryAttempted = true
			case "pending-write":
				c.state.Operations = []*Operation{{Status: "queued"}}
			}
			if e := c.recoverMetadataUnlocked(); e != nil {
				t.Fatal(e)
			}
			if _, e := os.Stat(c.recoveryPath("attempt.json")); !os.IsNotExist(e) {
				t.Fatal("unsafe repair intent persisted")
			}
		})
	}
}

func TestPersistentPollDetectsInventoryLossWithOneGreetingProbe(t *testing.T) {
	b := recoveryFixture(t)
	full := recoveryGreeting(t, b, true, true)
	empty := recoveryGreeting(t, b, false, false)
	listener, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer listener.Close()
	var connections atomic.Int32
	go func() {
		for {
			conn, e := listener.Accept()
			if e != nil {
				return
			}
			n := connections.Add(1)
			go func() {
				defer conn.Close()
				conn.SetDeadline(time.Now().Add(8 * time.Second))
				g := empty
				if n == 1 {
					g = full
				}
				fmt.Fprint(conn, g)
				scan := bufio.NewScanner(conn)
				for scan.Scan() {
					if scan.Text() != "l:" {
						return
					}
					fmt.Fprint(conn, "L:\r\n")
				}
			}()
		}
	}()
	c := recoveryClient(t, b)
	c.state.Address = listener.Addr().String()
	for i := 0; i < 4; i++ {
		if e = c.refresh(); e != nil {
			t.Fatal(e)
		}
	}
	if connections.Load() != 2 {
		t.Fatal("inventory loss caused repeated reconnects", connections.Load())
	}
	s := c.Snapshot()
	if len(s.Rooms) != 0 || len(s.Devices) != 0 || s.ConfigurationWarning == "" || s.Recovery.Status != "needs-pairing" {
		t.Fatal("inventory loss hidden behind old metadata", s.Recovery)
	}
	if len(c.backup.Devices) != 1 {
		t.Fatal("inventory loss erased healthy backup")
	}
}

func TestBackupRotationIsBoundedAndIncompleteReadsCannotReplaceHealthyState(t *testing.T) {
	b := recoveryFixture(t)
	c := recoveryClient(t, b)
	c.observedConfig = map[string][]byte{}
	c.observedLive = map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(recoveryGreeting(t, b, true, true)), "\r\n") {
		if e := c.ingest(line); e != nil {
			t.Fatal(e)
		}
	}
	for step := 0; step < 4; step++ {
		cfg := append([]byte(nil), b.Devices[0].Config...)
		v := uint16((43+step)<<9 | 288)
		cfg[29] = byte(v >> 8)
		cfg[30] = byte(v)
		c.ingest("C:123456," + base64.StdEncoding.EncodeToString(cfg))
		c.observeConfiguration()
	}
	healthy, _ := os.ReadFile(c.recoveryPath("healthy.json"))
	previous, _ := os.ReadFile(c.recoveryPath("previous.json"))
	if string(healthy) == string(previous) {
		t.Fatal("previous version lost")
	}
	for i := 0; i < 3; i++ {
		c.observeConfiguration()
	}
	unchanged, _ := os.ReadFile(c.recoveryPath("healthy.json"))
	if string(healthy) != string(unchanged) {
		t.Fatal("unchanged polls rewrote backup")
	}
	entries, _ := os.ReadDir(filepath.Dir(c.recoveryPath("healthy.json")))
	if len(entries) != 2 {
		t.Fatal("automatic snapshots grew without bound", len(entries))
	}
	c.ingest("M:")
	c.observeConfiguration()
	retained, _ := os.ReadFile(c.recoveryPath("healthy.json"))
	if string(retained) != string(healthy) {
		t.Fatal("empty snapshot replaced last healthy version")
	}
}
