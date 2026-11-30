package cube

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Minimal loopback Cube: emits a greeting/live boundary and either rejects a
// command or drops the socket after receiving it. It never contacts hardware.
func failingCube(t *testing.T, response string) (string, *atomic.Int32) {
	t.Helper()
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	var writes atomic.Int32
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, e := l.Accept()
			if e != nil {
				return
			}
			func() {
				defer conn.Close()
				conn.SetDeadline(time.Now().Add(5 * time.Second))
				fmt.Fprint(conn, "H:SIMULATOR,123456,0113,0,0,00,32\r\nL:\r\n")
				scan := bufio.NewScanner(conn)
				for scan.Scan() {
					if strings.HasPrefix(scan.Text(), "q:") {
						return
					}
					if strings.HasPrefix(scan.Text(), "s:") || strings.HasPrefix(scan.Text(), "r:") {
						writes.Add(1)
						if response == "" {
							return
						}
						fmt.Fprint(conn, response+"\r\n")
					}
				}
			}()
		}
	}()
	t.Cleanup(func() { l.Close(); <-done })
	return l.Addr().String(), &writes
}
func TestLostAcknowledgementAndRejectionAreNeverReplayed(t *testing.T) {
	for _, tc := range []struct{ name, response, status string }{{"disconnect", "", "uncertain"}, {"rejected", "S:00,1,31", "partial"}} {
		t.Run(tc.name, func(t *testing.T) {
			address, writes := failingCube(t, tc.response)
			dir := t.TempDir()
			c := New(address, dir, true)
			c.demo = false
			if _, e := c.Submit("000001", "setpoint", 22, "manual", nil); e != nil {
				t.Fatal(e)
			}
			c.execute(<-c.queue)
			s := c.Snapshot()
			if writes.Load() != 1 || s.Operations[0].Status != tc.status || !s.Operations[0].Attempted {
				t.Fatalf("unsafe result: %+v, writes %d", s.Operations[0], writes.Load())
			}
			restarted := New(address, dir, false)
			if restarted.Snapshot().QueueLength != 0 {
				t.Fatal("uncertain/rejected write replayed")
			}
		})
	}
}
func TestBackupFailurePreventsAnyWireCommand(t *testing.T) {
	address, writes := failingCube(t, "S:00,0,31")
	dir := t.TempDir()
	c := New(address, dir, true)
	c.demo = false
	// Even acknowledgement-only recovery must preserve the original evidence
	// before sending anything. The empty fake L frame retains this error.
	c.state.Devices[0].DeviceError = true
	if e := os.WriteFile(filepath.Join(dir, "backups"), []byte("blocks directory"), 0600); e != nil {
		t.Fatal(e)
	}
	c.Submit("000001", "setpoint", 22, "manual", nil)
	c.execute(<-c.queue)
	op := c.Snapshot().Operations[0]
	if op.Status != "failed" || op.Attempted || writes.Load() != 0 || !strings.Contains(op.Detail, "Backup failed") {
		t.Fatalf("write despite missing backup: %+v", op)
	}
}
func TestExecutionJournalFailurePreventsNetworkWrite(t *testing.T) {
	dir := t.TempDir()
	c := New("127.0.0.1:1", dir, true)
	c.demo = false
	c.Submit("000001", "resume", 0, "", nil)
	op := <-c.queue
	// Replace the journal with a directory: deterministic on Windows and Unix,
	// unlike chmod-based tests that can accidentally pass when running as root.
	os.Remove(filepath.Join(dir, "operations.json"))
	os.Mkdir(filepath.Join(dir, "operations.json"), 0700)
	c.execute(op)
	if op.Attempted || c.Snapshot().JournalError == "" {
		t.Fatal("dispatch despite journal failure")
	}
}
func TestRecoveredWorkRejectsDifferentPhysicalCube(t *testing.T) {
	c := New("unused", t.TempDir(), true)
	op := &Operation{Serial: "OTHER", Device: "000001", Kind: "setpoint", Temperature: 22, Mode: "manual"}
	if _, e := c.commandsLocked(op); e == nil {
		t.Fatal("cross-Cube operation allowed")
	}
	before := c.Snapshot()
	if e := c.ingest("H:OTHER,123456,0113,0,0,00,32"); e != nil {
		t.Fatal(e)
	} // first greeting pins identity
	if e := c.ingest("H:WRONG,123456,0113,0,0,00,32"); e == nil {
		t.Fatal("wrong greeting accepted")
	}
	if c.Snapshot().Serial == "WRONG" || len(c.Snapshot().Devices) != len(before.Devices) {
		t.Fatal("wrong greeting corrupted state")
	}
}
func TestQueueCapacityAndSnapshotsAreIsolated(t *testing.T) {
	dir := t.TempDir()
	c := New("unused", dir, true)
	for i := 0; i < 20; i++ {
		if _, e := c.Submit("000001", "resume", 0, "", nil); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := c.Submit("000001", "resume", 0, "", nil); e == nil {
		t.Fatal("overflow accepted")
	}
	s := c.Snapshot()
	s.Devices[0].Schedule[0][0].Temperature = 29
	s.Operations[0].Status = "confirmed"
	current := c.Snapshot()
	if current.Devices[0].Schedule[0][0].Temperature == 29 || current.Operations[0].Status != "queued" {
		t.Fatal("snapshot aliases mutable state")
	}
	restart := New("unused", dir, true)
	if restart.Snapshot().QueueLength != 20 {
		t.Fatal("queued work lost")
	}
}
func TestOfflineDutyAndExpiredHolidayRejectBeforeDispatch(t *testing.T) {
	for _, tc := range []struct {
		name    string
		offline bool
		duty    int
	}{{"offline", true, 0}, {"radio", false, 90}} {
		t.Run(tc.name, func(t *testing.T) {
			c := New("unused", t.TempDir(), true)
			c.state.Connected = !tc.offline
			c.state.Duty = tc.duty
			if _, e := c.Submit("000001", "resume", 0, "", nil); e == nil || len(c.queue) != 0 {
				t.Fatal("unsafe submission accepted")
			}
		})
	}
	c := New("unused", t.TempDir(), true)
	if _, e := c.SubmitUntil("000001", "setpoint", 16, "holiday", nil, time.Now().Add(-time.Hour).Format(time.RFC3339)); e == nil {
		t.Fatal("expired holiday queued")
	}
	op := &Operation{ID: "expired", Serial: "SIMULATOR", Device: "000001", Kind: "setpoint", Mode: "holiday", Until: time.Now().Add(-time.Hour).Format(time.RFC3339)}
	c.execute(op)
	if op.Status != "failed" || op.Attempted {
		t.Fatal("expired recovered holiday sent")
	}
}
func TestMalformedRecoveryAndQueueOverflowStayBounded(t *testing.T) {
	dir := t.TempDir()
	ops := []*Operation{}
	for i := 0; i < 25; i++ {
		ops = append(ops, &Operation{ID: fmt.Sprintf("op%d", i), Serial: "SIMULATOR", Status: "queued", Device: "000001", Kind: "resume"})
	}
	b, _ := json.Marshal(ops)
	os.WriteFile(filepath.Join(dir, "operations.json"), b, 0600)
	c := New("unused", dir, true)
	if len(c.queue) != 20 {
		t.Fatal("recovery queue unbounded")
	}
	interrupted := 0
	for _, op := range c.Snapshot().Operations {
		if op.Status == "interrupted" {
			interrupted++
		}
	}
	if interrupted != 5 {
		t.Fatal("overflow silently lost", interrupted)
	}
}
func TestReadRejectsOversizedFrameAndUnexpectedEOF(t *testing.T) {
	for _, payload := range []string{strings.Repeat("x", 129*1024) + "\n", "H:truncated"} {
		c := New("unused", t.TempDir(), false)
		a, b := net.Pipe()
		go func() { fmt.Fprint(b, payload); b.Close() }()
		_, e := c.read(a, bufio.NewReaderSize(a, 128*1024), true)
		a.Close()
		if e == nil || c.Snapshot().Connected {
			t.Fatal("malformed transport marked connected")
		}
	}
}

func TestRoomReadbackRequiresEveryValveAndIgnoresOtherRooms(t *testing.T) {
	c := New("unused", t.TempDir(), true)
	original := c.devices["000001"]
	second := *original
	second.Address = "abcdef"
	second.Schedule = cloneWeek(original.Schedule)
	c.devices[second.Address] = &second
	c.state.Devices = append(c.state.Devices, &second)
	week := cloneWeek(original.Schedule)
	week[0][0].Temperature = 22
	op := &Operation{Device: original.Address, Kind: "schedule", Schedule: week}
	original.Schedule = cloneWeek(week)
	if c.matchesLocked(op) {
		t.Fatal("first valve alone confirmed the room")
	}
	second.Schedule = cloneWeek(week)
	if !c.matchesLocked(op) {
		t.Fatal("other room schedules interfered")
	}
	target := 23.0
	op = &Operation{Device: original.Address, Kind: "setpoint", Mode: "manual", Temperature: target}
	original.Target = &target
	original.Mode = "manual"
	if c.matchesLocked(op) {
		t.Fatal("different target/mode on second valve hidden")
	}
	second.Target = &target
	second.Mode = "manual"
	second.Valid = false
	if c.matchesLocked(op) {
		t.Fatal("invalid valve record confirmed")
	}
	second.Valid = true
	if !c.matchesLocked(op) {
		t.Fatal("matching room not confirmed")
	}
}
func TestRecoveredSendingStatesDistinguishAttemptedWork(t *testing.T) {
	for _, tc := range []struct {
		status    string
		attempted bool
		want      string
		queued    int
	}{
		{"sending", false, "queued", 1}, {"sending", true, "interrupted", 0}, {"accepted", true, "interrupted", 0},
	} {
		t.Run(fmt.Sprintf("%s-%v", tc.status, tc.attempted), func(t *testing.T) {
			dir := t.TempDir()
			b, _ := json.Marshal([]Operation{{ID: "recover", Serial: "SIMULATOR", Status: tc.status, Attempted: tc.attempted}})
			os.WriteFile(filepath.Join(dir, "operations.json"), b, 0600)
			c := New("unused", dir, true)
			s := c.Snapshot()
			if s.QueueLength != tc.queued || s.Operations[0].Status != tc.want {
				t.Fatalf("unsafe recovery: %+v", s.Operations[0])
			}
		})
	}
}
