package planner

import (
	"testing"
	"time"

	"maxcontrol/internal/cube"
)

func TestGroupsPersistAndExceptionsRejectOverlap(t *testing.T) {
	dir := t.TempDir()
	c := cube.New("unused", dir, true)
	p, e := New(dir, c)
	if e != nil {
		t.Fatal(e)
	}
	g, e := p.SaveGroup(Group{Name: "Downstairs", Rooms: []int{1, 2}})
	if e != nil || g.ID == "" {
		t.Fatal(e)
	}
	p2, e := New(dir, c)
	if e != nil || len(p2.Snapshot().Groups) != 1 {
		t.Fatal("group not persisted")
	}
	now := time.Now().UTC().Truncate(time.Minute)
	end := now.Add(2 * time.Hour).Truncate(30 * time.Minute)
	ex, e := p.AddException(Exception{Name: "Away", Rooms: []int{1}, Start: now, End: end, Timezone: "Europe/London", Temperature: 16})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = p.AddException(Exception{Name: "Conflict", Rooms: []int{1}, Start: now, End: end, Timezone: "Europe/London", Temperature: 20}); e == nil {
		t.Fatal("overlap accepted")
	}
	p.Tick(now.Add(time.Second))
	s := p.Snapshot()
	if s.Exceptions[0].Status != "submitted" {
		t.Fatalf("%+v", s.Exceptions[0])
	}
	if len(c.Snapshot().Operations) != 1 {
		t.Fatal("missing operation")
	}
	p.Tick(now.Add(2 * time.Second))
	if len(c.Snapshot().Operations) != 1 {
		t.Fatal("exception replayed")
	}
	if e = p.Cancel(ex.ID); e == nil {
		t.Fatal("silently cancelled active override")
	}
	p.Tick(end.Add(time.Minute))
	if p.Snapshot().Exceptions[0].Status != "missed" {
		t.Fatal("unexecuted exception must be missed")
	}
}
func TestFutureAndCancelledExceptionsDoNotSend(t *testing.T) {
	dir := t.TempDir()
	c := cube.New("unused", dir, true)
	p, _ := New(dir, c)
	now := time.Now().UTC().Truncate(time.Minute)
	ex, e := p.AddException(Exception{Name: "Later", Rooms: []int{1}, Start: now.Add(time.Hour), End: now.Add(3 * time.Hour).Truncate(30 * time.Minute), Timezone: "UTC", Temperature: 16})
	if e != nil {
		t.Fatal(e)
	}
	p.Tick(now)
	if len(c.Snapshot().Operations) != 0 {
		t.Fatal("started early")
	}
	if e = p.Cancel(ex.ID); e != nil {
		t.Fatal(e)
	}
	p.Tick(now.Add(2 * time.Hour))
	if len(c.Snapshot().Operations) != 0 {
		t.Fatal("cancelled exception sent")
	}
}

func TestRestartKeepsDefinitelyUnsentExceptionRecoverable(t *testing.T) {
	dir := t.TempDir()
	c := cube.New("unused", dir, true)
	p, _ := New(dir, c)
	now := time.Now().UTC().Truncate(time.Minute)
	end := now.Add(2 * time.Hour).Truncate(30 * time.Minute)
	_, e := p.AddException(Exception{Name: "Restart", Rooms: []int{1}, Start: now, End: end, Timezone: "UTC", Temperature: 16})
	if e != nil {
		t.Fatal(e)
	}
	p.Tick(now.Add(time.Second))
	restarted := cube.New("unused", dir, true)
	p2, e := New(dir, restarted)
	if e != nil {
		t.Fatal(e)
	}
	p2.Tick(now.Add(time.Minute))
	if restarted.Snapshot().QueueLength != 1 || p2.Snapshot().Exceptions[0].Status != "submitted" {
		t.Fatal("unsent exception not recovered")
	}
	p2.Tick(end.Add(time.Second))
	if p2.Snapshot().Exceptions[0].Status != "missed" {
		t.Fatal("unsent exception falsely completed")
	}
}
func TestLegacyMissingOperationNeedsAttention(t *testing.T) {
	dir := t.TempDir()
	c := cube.New("unused", dir, true)
	p, _ := New(dir, c)
	now := time.Now().UTC().Truncate(time.Minute)
	_, e := p.AddException(Exception{Name: "Legacy", Rooms: []int{1}, Start: now, End: now.Add(2 * time.Hour).Truncate(30 * time.Minute), Timezone: "UTC", Temperature: 16})
	if e != nil {
		t.Fatal(e)
	}
	p.data.Exceptions[0].Status = "submitted"
	p.data.Exceptions[0].Results = []Result{{Room: 1, Operation: "missing"}}
	p.Tick(now)
	if p.Snapshot().Exceptions[0].Status != "needs attention" {
		t.Fatal("lost operation hidden")
	}
}

func TestSavedSelectionsOwnTheirRoomSlices(t *testing.T) {
	dir := t.TempDir()
	p, err := New(dir, cube.New("unused", dir, true))
	if err != nil {
		t.Fatal(err)
	}
	rooms := []int{1}
	group, err := p.SaveGroup(Group{Name: "Selection", Rooms: rooms})
	if err != nil {
		t.Fatal(err)
	}
	rooms[0] = 2
	group.Rooms[0] = 3
	if p.Snapshot().Groups[0].Rooms[0] != 1 {
		t.Fatal("group room alias")
	}
	rooms = []int{1}
	start := time.Now().UTC().Truncate(time.Minute)
	exception, err := p.AddException(Exception{Name: "Away", Rooms: rooms, Start: start, End: start.Add(2 * time.Hour).Truncate(30 * time.Minute), Timezone: "Europe/London", Temperature: 16})
	if err != nil {
		t.Fatal(err)
	}
	rooms[0] = 2
	exception.Rooms[0] = 3
	if p.Snapshot().Exceptions[0].Rooms[0] != 1 {
		t.Fatal("exception room alias")
	}
}
