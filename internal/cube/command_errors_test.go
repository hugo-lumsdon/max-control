package cube

import (
	"bufio"
	"encoding/base64"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLiveCommandErrorIdentifiesTimeInformationAndClears(t *testing.T) {
	// FHEM's L decoder associates byte 4 with the recorded failed command.
	// 03 is TimeInformation; it is unrelated to the physical display's F3.
	b := []byte{11, 0x12, 0x34, 0x56, 3, 0x1a, 0x18, 0, 36, 0, 220, 0}
	d := &Device{Type: 1}
	devices := map[string]*Device{"123456": d}
	if err := Live(b, devices, "now"); err != nil {
		t.Fatal(err)
	}
	if !d.DeviceError || d.ErrorCommand == nil || *d.ErrorCommand != 3 || d.ErrorDetail != "Time information (0x03)" || d.BatteryLow || d.LinkError {
		t.Fatalf("wrong error interpretation: %+v", d)
	}
	if !strings.Contains(d.ReportStatus, "Cube command error: Time information") || !d.Valid || *d.Actual != 22 {
		t.Fatal("command error hid valid observations", d)
	}
	b[4] = 0xab
	Live(b, devices, "later")
	if d.ErrorDetail != "Unknown command (0xAB)" {
		t.Fatal("invented a diagnosis for unknown command", d.ErrorDetail)
	}
	b[5] = 0x12
	Live(b, devices, "cleared")
	if d.DeviceError || d.ErrorCommand != nil || d.ErrorDetail != "" || strings.Contains(d.ReportStatus, "error") {
		t.Fatal("cleared record retained old failure", d)
	}
}

func TestCommandRecoveryIsScopedToExplicitWrites(t *testing.T) {
	c := New("unused", t.TempDir(), true)
	first := c.state.Devices[0]
	first.DeviceError = true
	second := *first
	second.Address = "abcdef"
	c.devices[second.Address] = &second
	c.state.Devices = append(c.state.Devices, &second)
	c.state.Devices[1].DeviceError = true // An unrelated room must be untouched.
	op := &Operation{Device: first.Address, Kind: "resume", Mode: "auto"}
	wires, err := c.writeCommandsLocked(op)
	if err != nil || len(wires) != 3 {
		t.Fatal(wires, err)
	}
	if wires[0] != "r:01,AAAB\r\n" || wires[1] != "r:01,q83v\r\n" || !strings.HasPrefix(wires[2], "s:") {
		t.Fatal("missing per-member error clears before room write", wires)
	}
	for i, address := range []string{first.Address, second.Address} {
		if commandDestination(wires[i], "wrong") != address {
			t.Fatal("recovery diagnostic attributed to wrong member")
		}
	}
	if !first.DeviceError || !second.DeviceError {
		t.Fatal("planning a recovery silently erased error evidence")
	}
	op.Kind = "schedule"
	op.Schedule = cloneWeek(first.Schedule)
	wires, err = c.writeCommandsLocked(op)
	if err != nil || len(wires) != 0 {
		t.Fatal("no-op programme generated error-clear traffic", wires, err)
	}
	op.Kind = "resume"
	second.Address = "invalid"
	if _, err := c.writeCommandsLocked(op); err == nil {
		t.Fatal("malformed error-clear destination accepted")
	}
}

func TestRecordedCommandErrorRecoveryAcknowledgementAndRestart(t *testing.T) {
	for _, tc := range []struct {
		name, response, status string
		errored                bool
		wantWrites             int
		secondErrored          bool
	}{
		{"healthy", "S:00,0,32", "confirmed", false, 1, false},
		{"cleared", "S:00,0,32", "confirmed", true, 2, false},
		{"discarded", "S:00,1,32", "partial", true, 1, false},
		{"lost-ack", "", "uncertain", true, 1, false},
		{"second-clear-rejected", "S:00,1,32", "partial", true, 2, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			writes := make(chan string, 8)
			done := make(chan struct{})
			go func() {
				defer close(done)
				errored := tc.errored
				for {
					conn, err := listener.Accept()
					if err != nil {
						return
					}
					func() {
						defer conn.Close()
						conn.SetDeadline(time.Now().Add(8 * time.Second))
						flags := byte(0x12)
						if errored {
							flags |= 8
						}
						packet := []byte{11, 0, 0, 1, 3, flags, 0x19, 0, 44, 0, 200, 0}
						if tc.secondErrored {
							packet = append(packet, 11, 0xab, 0xcd, 0xef, 3, 0x1a, 0x19, 0, 44, 0, 200, 0)
						}
						live := base64.StdEncoding.EncodeToString(packet)
						fmt.Fprintf(conn, "H:SIMULATOR,123456,0113,0,0,00,32\r\nL:%s\r\n", live)
						scan := bufio.NewScanner(conn)
						for scan.Scan() {
							wire := scan.Text()
							if wire == "q:" {
								return
							}
							writes <- wire
							if strings.HasPrefix(wire, "r:") {
								if tc.response == "" {
									return
								}
								response := tc.response
								if tc.secondErrored && wire == "r:01,AAAB" {
									response = "S:00,0,32"
								}
								fmt.Fprintln(conn, response)
								errored = response == "S:00,1,32"
							} else {
								fmt.Fprint(conn, "S:00,0,31\r\n")
							}
						}
					}()
				}
			}()
			t.Cleanup(func() { listener.Close(); <-done })
			dir := t.TempDir()
			c := New(listener.Addr().String(), dir, true)
			c.demo = false
			if tc.secondErrored {
				second := *c.state.Devices[0]
				second.Address = "abcdef"
				c.devices[second.Address] = &second
				c.state.Devices = append(c.state.Devices, &second)
			}
			if _, err := c.Submit("000001", "setpoint", 22, "manual", nil); err != nil {
				t.Fatal(err)
			}
			op := <-c.queue
			c.execute(op)
			if op.Status != tc.status || !op.Attempted || len(writes) != tc.wantWrites {
				t.Fatalf("unsafe recovery: %+v; wire count %d", op, len(writes))
			}
			first := <-writes
			if tc.errored && first != "r:01,AAAB" || !tc.errored && !strings.HasPrefix(first, "s:") {
				t.Fatal("wrong recovery order", first)
			}
			if tc.secondErrored {
				if second := <-writes; second != "r:01,q83v" || !strings.Contains(op.Detail, "device abcdef") {
					t.Fatal("failed member was hidden or heating command was sent", second, op.Detail)
				}
			}
			if tc.errored {
				backup, err := os.ReadFile(filepath.Join(dir, "backups", op.ID+".txt"))
				originalError := base64.StdEncoding.EncodeToString([]byte{11, 0, 0, 1, 3, 0x1a, 0x19, 0, 44, 0, 200, 0})
				if err != nil || !strings.Contains(string(backup), "L:") || !tc.secondErrored && !strings.Contains(string(backup), originalError) {
					t.Fatal("error clear without saved original status", err)
				}
			}
			restarted := New(listener.Addr().String(), dir, false)
			if restarted.Snapshot().QueueLength != 0 {
				t.Fatal("attempted recovery/write replayed after restart")
			}
		})
	}
}
