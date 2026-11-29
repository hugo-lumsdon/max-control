package planner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"maxcontrol/internal/cube"
)

func pendingException(t *testing.T) (*Planner, *cube.Client, time.Time, time.Time, string) {
	t.Helper()
	dir := t.TempDir()
	c := cube.New("unused", dir, true)
	p, e := New(dir, c)
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now().UTC().Truncate(time.Minute)
	end := now.Add(2 * time.Hour).Truncate(30 * time.Minute)
	_, e = p.AddException(Exception{Name: "Away", Rooms: []int{1}, Start: now, End: end, Timezone: "UTC", Temperature: 16})
	if e != nil {
		t.Fatal(e)
	}
	return p, c, now, end, dir
}
func TestExceptionRecoveryOutcomeMatrix(t *testing.T) {
	for _, tc := range []struct{ operation, want, endWant string }{{"confirmed", "active", "completed"}, {"simulated", "active", "completed"}, {"queued", "submitted", "missed"}, {"accepted", "needs attention", "missed"}, {"failed", "needs attention", "missed"}, {"uncertain", "needs attention", "missed"}, {"interrupted", "needs attention", "missed"}, {"unverified", "needs attention", "missed"}} {
		t.Run(tc.operation, func(t *testing.T) {
			p, _, now, end, dir := pendingException(t)
			op := cube.Operation{ID: "operation", Serial: "SIMULATOR", Status: tc.operation, Attempted: tc.operation != "queued", Device: "000001", Kind: "setpoint", Mode: "holiday", Temperature: 16}
			b, _ := json.Marshal([]cube.Operation{op})
			os.WriteFile(filepath.Join(dir, "operations.json"), b, 0600)
			c := cube.New("unused", dir, true)
			p.client = c
			p.data.Exceptions[0].Status = "submitted"
			p.data.Exceptions[0].Results = []Result{{Room: 1, Operation: "operation"}}
			p.Tick(now.Add(time.Second))
			if got := p.Snapshot().Exceptions[0].Status; got != tc.want {
				t.Fatalf("got %s want %s", got, tc.want)
			}
			p.Tick(end.Add(time.Second))
			if got := p.Snapshot().Exceptions[0].Status; got != tc.endWant {
				t.Fatalf("end got %s want %s", got, tc.endWant)
			}
			if len(c.Snapshot().Operations) != 1 {
				t.Fatal("reconciliation replayed operation")
			}
		})
	}
}
func TestPlannerPersistenceFailureRollsBackAndPreventsDispatch(t *testing.T) {
	p, c, now, _, dir := pendingException(t)
	os.Remove(filepath.Join(dir, "planner.json"))
	os.Mkdir(filepath.Join(dir, "planner.json"), 0700)
	if _, e := p.SaveGroup(Group{Name: "No save", Rooms: []int{1}}); e == nil || len(p.Snapshot().Groups) != 0 {
		t.Fatal("group not rolled back")
	}
	if e := p.Cancel(p.data.Exceptions[0].ID); e == nil || p.data.Exceptions[0].Status != "scheduled" {
		t.Fatal("cancel not rolled back")
	}
	p.Tick(now.Add(time.Second))
	if len(c.Snapshot().Operations) != 0 || p.Snapshot().Exceptions[0].Status != "scheduled" {
		t.Fatal("exception dispatched before durable attempt")
	}
}
func TestCorruptPlannerAndInvalidExceptions(t *testing.T) {
	p, _, now, end, dir := pendingException(t)
	for _, change := range []func(*Exception){
		func(e *Exception) { e.Name = "" }, func(e *Exception) { e.Rooms = []int{999} }, func(e *Exception) { e.Timezone = "bad/zone" },
		func(e *Exception) { e.End = e.Start }, func(e *Exception) { e.End = e.End.Add(time.Minute) }, func(e *Exception) { e.Temperature = 31 },
	} {
		ex := Exception{Name: "Invalid", Rooms: []int{2}, Start: now, End: end, Timezone: "UTC", Temperature: 16}
		change(&ex)
		if _, e := p.AddException(ex); e == nil {
			t.Fatal("invalid exception accepted", ex)
		}
	}
	os.WriteFile(filepath.Join(dir, "planner.json"), []byte("{"), 0600)
	if _, e := New(dir, p.client); e == nil {
		t.Fatal("corrupt planner ignored")
	}
}
