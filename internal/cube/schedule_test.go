package cube

import (
	"strings"
	"testing"
	"time"
)

func reviewWeek() [][]Period {
	w := make([][]Period, 7)
	for i := range w {
		w[i] = []Period{{360, 18}, {1320, 21.5}, {1440, 18}}
	}
	return w
}
func TestResumeRejectsAutoWithWrongTargetForAnyRoomMember(t *testing.T) {
	c := New("unused", t.TempDir(), true)
	now := time.Now()
	c.state.CubeTime = "2026-11-30T19:41"
	c.state.CubeTimeReadAt = now.Format(time.RFC3339)
	d := c.state.Devices[0]
	d.Schedule = reviewWeek()
	v := 18.0
	d.Target = &v
	op := &Operation{Device: d.Address, Kind: "resume", Mode: "auto", Status: "accepted", VerifyBy: now.Add(time.Minute).Format(time.RFC3339)}
	c.state.Operations = []*Operation{op}
	c.reconcileLocked(now)
	if op.Status != "accepted" {
		t.Fatal("wrong target confirmed", op.Status)
	}
	correct := 21.5
	d.Target = &correct
	other := *d
	other.Address = "abcdef"
	other.Target = &v
	c.devices[other.Address] = &other
	if c.matchesLocked(op) {
		t.Fatal("second valve was ignored")
	}
	other.Target = &correct
	if !c.matchesLocked(op) {
		t.Fatal("matching room should confirm")
	}
	c.state.CubeTimeReadAt = now.Add(-2 * time.Minute).Format(time.RFC3339)
	if c.matchesLocked(op) {
		t.Fatal("stale clock confirmed resume")
	}
	c.state.CubeTimeReadAt = now.Format(time.RFC3339)
	other.Schedule = nil
	if c.matchesLocked(op) {
		t.Fatal("missing programme confirmed resume")
	}
}
func TestScheduleNativeDayBoundariesAndSnapshotMismatch(t *testing.T) {
	c := New("unused", t.TempDir(), true)
	d := c.state.Devices[0]
	d.Schedule = reviewWeek()
	d.Schedule[0] = []Period{{1440, 22}}
	for _, tc := range []struct {
		clock string
		want  float64
	}{
		{"2026-11-30T05:59", 18}, {"2026-11-30T06:00", 21.5}, {"2026-11-30T22:00", 18}, {"2026-12-05T12:00", 22},
	} {
		wall, _ := time.Parse("2006-01-02T15:04", tc.clock)
		p, ok := schedulePeriod(d, wall)
		if !ok || p.Temperature != tc.want {
			t.Fatal(tc, p, ok)
		}
	}
	c.state.CubeTime = "2026-11-30T19:41"
	c.state.CubeTimeReadAt = time.Now().Format(time.RFC3339)
	v := 18.0
	d.Target = &v
	s := c.Snapshot()
	if !s.Devices[0].TargetDiffers || *s.Devices[0].ScheduledTarget != 21.5 || *s.Devices[0].Target != 18 {
		t.Fatal("reported target hidden", s.Devices[0])
	}
	c.state.Connected = false
	if c.Snapshot().Devices[0].ScheduledTarget != nil {
		t.Fatal("offline schedule certainty")
	}
}
func TestDemoAutoTransitionsAndBoostExpiry(t *testing.T) {
	c := New("unused", t.TempDir(), true)
	d := c.state.Devices[0]
	d.Schedule = reviewWeek()
	at := time.Date(2026, 11, 30, 5, 59, 0, 0, time.UTC)
	c.expireDemo(at)
	if *d.Target != 18 {
		t.Fatal(*d.Target)
	}
	c.expireDemo(at.Add(time.Minute))
	if *d.Target != 21.5 {
		t.Fatal("missed transition", *d.Target)
	}
	d.Mode = "manual"
	v := 23.0
	d.Target = &v
	c.expireDemo(at.Add(2 * time.Minute))
	if *d.Target != 23 {
		t.Fatal("manual overwritten")
	}
	d.Mode = "boost"
	c.demoBoosts[d.Address] = demoBoost{Until: at, Mode: "auto", Target: 18}
	c.expireDemo(at.Add(3 * time.Minute))
	if d.Mode != "auto" || *d.Target != 21.5 {
		t.Fatal("expired Boost restored obsolete target")
	}
	d.Target = &v
	c.demoAutoUntil[d.Address] = at.Add(10 * time.Minute)
	c.expireDemo(at.Add(4 * time.Minute))
	if *d.Target != 23 {
		t.Fatal("Auto temporary setpoint overwritten early")
	}
	c.expireDemo(at.Add(10 * time.Minute))
	if *d.Target != 21.5 {
		t.Fatal("Auto override did not expire")
	}
}

func TestRoomProfileWritesAddressEveryChangedMemberIndividually(t *testing.T) {
	c := New("unused", t.TempDir(), true)
	first := c.state.Devices[0]
	second := *first
	second.Address = "abcdef"
	second.Schedule = cloneWeek(first.Schedule)
	c.devices[second.Address] = &second
	c.state.Devices = append(c.state.Devices, &second)
	desired := cloneWeek(first.Schedule)
	desired[2][0].Temperature = 22
	op := &Operation{Device: first.Address, Kind: "schedule", Schedule: desired}
	wires, err := c.commandsLocked(op)
	if err != nil {
		t.Fatal(err)
	}
	if len(wires) != 2 {
		t.Fatalf("one Monday packet required for each valve, got %d", len(wires))
	}
	addresses := map[string]bool{}
	for _, wire := range wires {
		b, err := Decode(strings.TrimSpace(strings.TrimPrefix(wire, "s:")))
		if err != nil {
			t.Fatal(err)
		}
		if b[1] != 0 || b[2] != 0x10 || b[9] != 0 || b[10] != 2 {
			t.Fatalf("profile must be individually addressed, flags/group/day: %x", b)
		}
		addresses[addr(b[6:9])] = true
	}
	if !addresses[first.Address] || !addresses[second.Address] {
		t.Fatal("missed a room member", addresses)
	}
	first.Schedule = cloneWeek(desired)
	wires, err = c.commandsLocked(op)
	if err != nil || len(wires) != 1 {
		t.Fatal("must repair only the stale valve", len(wires), err)
	}
	b, _ := Decode(strings.TrimSpace(strings.TrimPrefix(wires[0], "s:")))
	if addr(b[6:9]) != second.Address {
		t.Fatal("sent repair to the already matching member")
	}
	second.Schedule = cloneWeek(desired)
	wires, err = c.commandsLocked(op)
	if err != nil || len(wires) != 0 {
		t.Fatal("unchanged programmes should not consume radio allowance")
	}
}

func TestResumeDoesNotConfirmErroredMemberWithMatchingTarget(t *testing.T) {
	c := New("unused", t.TempDir(), true)
	d := c.state.Devices[0]
	op := &Operation{Device: d.Address, Kind: "resume", Mode: "auto"}
	if !c.matchesLocked(op) {
		t.Fatal("fixture must initially match the programme")
	}
	d.DeviceError = true
	if c.matchesLocked(op) {
		t.Fatal("errored device's temporary matching readback confirmed Resume")
	}
	d.DeviceError = false
	d.LinkError = true
	if c.matchesLocked(op) {
		t.Fatal("link-error device confirmed Resume")
	}
	d.LinkError = false
	d.BatteryLow = true
	if !c.matchesLocked(op) {
		t.Fatal("battery warning alone must not be treated as a delivery failure")
	}
}

func TestPersistentCubeClockAdvancesAcrossDSTOnlyWithRecentLiveReads(t *testing.T) {
	now := time.Date(2026, 10, 25, 1, 30, 0, 0, time.UTC)
	s := State{Connected: true, PersistentConnection: true, CubeTimezone: "Europe/London", CubeTime: "2026-10-25T00:30", CubeTimeReadAt: now.Add(-2 * time.Hour).Format(time.RFC3339), LastSync: now.Format(time.RFC3339)}
	wall, ok := scheduleClock(s, now)
	if !ok || wall.Hour() != 1 || wall.Minute() != 30 {
		t.Fatal("Cube clock failed DST transition", wall, ok)
	}
	s.LastSync = now.Add(-2 * time.Minute).Format(time.RFC3339)
	if _, ok = scheduleClock(s, now); ok {
		t.Fatal("stale live read trusted")
	}
	s.LastSync = now.Format(time.RFC3339)
	s.PersistentConnection = false
	if _, ok = scheduleClock(s, now); ok {
		t.Fatal("disconnected clock extrapolated")
	}
}
