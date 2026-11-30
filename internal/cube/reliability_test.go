package cube

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestScheduleDiffUsesExecutionStateAndOwnsDraft(t *testing.T) {
	c := New("unused", t.TempDir(), true)
	d := c.state.Devices[0]
	base := cloneWeek(d.Schedule)
	b := cloneWeek(base)
	b[2][0].Temperature = 22
	first, e := c.Submit(d.Address, "schedule", 0, "", b)
	if e != nil {
		t.Fatal(e)
	}
	b[2][0].Temperature = 25
	if first.Schedule[2][0].Temperature != 22 {
		t.Fatal("request did not own its draft")
	}
	desired := cloneWeek(base)
	desired[3][0].Temperature = 23
	if _, e = c.Submit(d.Address, "schedule", 0, "", desired); e != nil {
		t.Fatal(e)
	}
	if _, e = c.Submit(d.Address, "schedule", 0, "", base); e != nil {
		t.Fatal("revert rejected", e)
	}
	a := <-c.queue
	c.execute(a)
	next := <-c.queue
	c.mu.Lock()
	commands, e := c.commandsLocked(next)
	c.mu.Unlock()
	if e != nil {
		t.Fatal(e)
	}
	dayCounts := map[int]int{}
	for _, wire := range commands {
		p, _ := Decode(strings.TrimSpace(strings.TrimPrefix(wire, "s:")))
		dayCounts[int(p[10]&7)]++
	}
	if dayCounts[2] != 1 || dayCounts[3] != 1 || len(commands) != 2 {
		t.Fatalf("must restore Monday AND change Tuesday: %v", dayCounts)
	}
	c.execute(next)
	revert := <-c.queue
	c.mu.Lock()
	commands, e = c.commandsLocked(revert)
	c.mu.Unlock()
	if e != nil || len(commands) != 1 {
		t.Fatalf("revert Tuesday: %v %d", e, len(commands))
	}
}
func TestDurableQueueRecoveryDoesNotReplayAttemptedWrites(t *testing.T) {
	dir := t.TempDir()
	c := New("unused", dir, true)
	address := c.state.Devices[0].Address
	for i := 0; i < 3; i++ {
		if _, e := c.Submit(address, "setpoint", 20+float64(i), "manual", nil); e != nil {
			t.Fatal(e)
		}
	}
	first := <-c.queue
	first.Attempted = true
	c.status(first, "sending", "possible write")
	second := <-c.queue
	c.status(second, "accepted", "acknowledged")
	restarted := New("unused", dir, true)
	if len(restarted.queue) != 1 {
		t.Fatalf("only definitely unsent work may replay: %d", len(restarted.queue))
	}
	s := restarted.Snapshot()
	if s.Operations[0].Status != "queued" || s.Operations[1].Status != "interrupted" || s.Operations[2].Status != "interrupted" {
		t.Fatalf("%+v", s.Operations)
	}
}
func TestJournalFailureBlocksWrite(t *testing.T) {
	dir := t.TempDir()
	if e := os.Mkdir(filepath.Join(dir, "operations.json"), 0700); e != nil {
		t.Fatal(e)
	}
	c := New("unused", dir, true)
	if _, e := c.Submit(c.state.Devices[0].Address, "resume", 0, "", nil); e == nil || len(c.queue) != 0 {
		t.Fatal("queued despite broken durable storage")
	}
}
func TestReadbackReconcilesLaterAndBoundsWaiting(t *testing.T) {
	c := New("unused", t.TempDir(), true)
	d := c.state.Devices[0]
	_, e := c.Submit(d.Address, "setpoint", 23, "manual", nil)
	if e != nil {
		t.Fatal(e)
	}
	op := <-c.queue
	op.Attempted = true
	c.status(op, "accepted", "waiting")
	c.mu.Lock()
	c.reconcileLocked(time.Now())
	c.mu.Unlock()
	if op.Status != "accepted" {
		t.Fatal(op.Status)
	}
	target := 23.0
	d.Target = &target
	d.Mode = "manual"
	c.mu.Lock()
	c.reconcileLocked(time.Now())
	c.mu.Unlock()
	if op.Status != "confirmed" {
		t.Fatal("delayed readback not reconciled")
	}
	_, _ = c.Submit(d.Address, "setpoint", 24, "manual", nil)
	op = <-c.queue
	op.Attempted = true
	c.status(op, "accepted", "waiting")
	c.mu.Lock()
	c.reconcileLocked(time.Now().Add(3 * time.Minute))
	c.mu.Unlock()
	if op.Status != "unverified" {
		t.Fatal("unbounded verification", op.Status)
	}
}
func TestNewerWriteSupersedesOldUnconfirmed(t *testing.T) {
	c := New("unused", t.TempDir(), true)
	d := c.state.Devices[0]
	_, _ = c.Submit(d.Address, "setpoint", 23, "manual", nil)
	old := <-c.queue
	old.Attempted = true
	c.status(old, "accepted", "waiting")
	_, _ = c.Submit(d.Address, "resume", 0, "", nil)
	newer := <-c.queue
	newer.Attempted = true
	c.status(newer, "accepted", "waiting")
	c.mu.Lock()
	c.reconcileLocked(time.Now())
	c.mu.Unlock()
	if old.Status != "superseded" || newer.Status != "confirmed" {
		t.Fatalf("%s %s", old.Status, newer.Status)
	}
}
func TestResumeHasZeroTemperatureAndScheduledTargetReadback(t *testing.T) {
	wire, e := Resume("123456", 1)
	if e != nil {
		t.Fatal(e)
	}
	b, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(strings.TrimPrefix(wire, "s:")))
	if b[len(b)-1] != 0 {
		t.Fatal("not native Auto resume")
	}
	c := New("unused", t.TempDir(), true)
	d := c.state.Devices[0]
	op := &Operation{Device: d.Address, Kind: "resume", Mode: "auto"}
	if !c.matchesLocked(op) {
		t.Fatal("resume must compare target with current programme, not zero")
	}
	d.Valid = false
	if c.matchesLocked(op) {
		t.Fatal("invalid data confirmed resume")
	}
}
func TestCacheTimestampsAndLastKnownValues(t *testing.T) {
	d := &Device{Type: 1}
	devices := map[string]*Device{"123456": d}
	packet := []byte{11, 0x12, 0x34, 0x56, 9, 0x12, 0x18, 42, 40, 0, 203, 0}
	if e := Live(packet, devices, "first"); e != nil {
		t.Fatal(e)
	}
	_ = Live(packet, devices, "second")
	if d.ActualUpdated != "first" || d.Updated != "second" {
		t.Fatal("repeated cached value restamped measurement", d.ActualUpdated, d.Updated)
	}
	packet[5] = 0x0c
	packet[6] = 0
	_ = Live(packet, devices, "third")
	if d.Actual != nil || d.Target != nil || d.Mode != "" || d.LinkError || d.LastKnownActual == nil || *d.LastKnownActual != 20.3 {
		t.Fatalf("invalid current vs last-known data: %+v", d)
	}
}
func TestCubeClockGoldenAndPersistentOverride(t *testing.T) {
	epoch := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	wire, e := CubeClock("Europe/Berlin", epoch)
	if e != nil || wire != "v:Q0VUAAAKAAMAAA4QQ0VTVAADAAIAABwg,00000000\r\n" {
		t.Fatal(wire, e)
	}
	for _, zone := range []string{"Europe/London", "Europe/Berlin", "UTC"} {
		wire, e := CubeClock(zone, time.Now())
		if e != nil {
			t.Fatal(e)
		}
		payload := strings.Split(strings.TrimPrefix(wire, "v:"), ",")[0]
		b, _ := Decode(payload)
		cfg := make([]byte, 238)
		copy(cfg[214:], b)
		if DetectTimezone(cfg) != zone {
			t.Fatalf("timezone roundtrip %s", zone)
		}
	}
	dir := t.TempDir()
	c := New("unused", dir, true)
	if e = c.SaveTimezoneOverride("Europe/London"); e != nil {
		t.Fatal(e)
	}
	c = New("unused", dir, true)
	if c.Snapshot().TimezoneOverride != "Europe/London" {
		t.Fatal("override lost")
	}
	if _, e = c.SubmitTimezone("UTC"); e == nil {
		t.Fatal("hardware write allowed under override")
	}
	if e = c.SaveTimezoneOverride(""); e != nil {
		t.Fatal(e)
	}
	if _, e = c.SubmitTimezone("UTC"); e != nil {
		t.Fatal(e)
	}
}

func TestModeOnlyUsesLatestTargetAtExecution(t *testing.T) {
	c := New("unused", t.TempDir(), true)
	d := c.state.Devices[0]
	_, e := c.Submit(d.Address, "mode", 0, "manual", nil)
	if e != nil {
		t.Fatal(e)
	}
	op := <-c.queue
	target := 23.0
	d.Target = &target
	c.mu.Lock()
	commands, e := c.commandsLocked(op)
	c.mu.Unlock()
	if e != nil {
		t.Fatal(e)
	}
	b, _ := Decode(strings.TrimSpace(strings.TrimPrefix(commands[0], "s:")))
	if b[len(b)-1] != byte(46|64) {
		t.Fatalf("stale target sent: %x", b)
	}
	c.execute(op)
	if *d.Target != 23 || d.Mode != "manual" {
		t.Fatal("simulator mode changed target")
	}
}

func TestRoomModeNeverPreservesAnArbitraryValveTarget(t *testing.T) {
	c := New("unused", t.TempDir(), true)
	first := c.state.Devices[0]
	second := *first
	second.Address = "abcdef"
	different := 23.0
	second.Target = &different
	c.devices[second.Address] = &second
	c.state.Devices = append(c.state.Devices, &second)
	if _, e := c.Submit(first.Address, "mode", 0, "manual", nil); e == nil {
		t.Fatal("mode-only write silently selected a disagreeing valve target")
	}
	second.Target = first.Target
	if _, e := c.Submit(first.Address, "mode", 0, "manual", nil); e != nil {
		t.Fatal(e)
	}
	_, e := c.Submit(first.Address, "schedule", 0, "", cloneWeek(first.Schedule))
	if e != nil {
		t.Fatal(e)
	}
}
func TestMalformedJournalRecoversNoCommands(t *testing.T) {
	dir := t.TempDir()
	data := `[{"id":"known","status":"queued","cubeSerial":"SIMULATOR","kind":"resume"},null]`
	if e := os.WriteFile(filepath.Join(dir, "operations.json"), []byte(data), 0600); e != nil {
		t.Fatal(e)
	}
	c := New("unused", dir, true)
	if c.Snapshot().JournalError == "" || len(c.queue) != 0 {
		t.Fatal("partially recovered corrupt journal")
	}
}

func TestDemoClockUsesItsConfiguredTimezone(t *testing.T) {
	c := New("unused", t.TempDir(), true)
	c.state.CubeTimezone = "Europe/Berlin"
	c.expireDemo(time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC))
	if c.Snapshot().CubeTime != "2026-11-29T11:00" {
		t.Fatal("simulator displayed computer timezone instead of Cube timezone")
	}
}

func TestRecoveredIDsCannotEscapeBackupDirectory(t *testing.T) {
	dir := t.TempDir()
	data := `[{"id":"../outside","status":"queued","cubeSerial":"SIMULATOR","kind":"resume"}]`
	if e := os.WriteFile(filepath.Join(dir, "operations.json"), []byte(data), 0600); e != nil {
		t.Fatal(e)
	}
	c := New("unused", dir, true)
	if c.Snapshot().JournalError == "" || len(c.queue) != 0 {
		t.Fatal("unsafe backup filename recovered")
	}
}
