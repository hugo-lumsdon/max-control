package planner

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
	_ "time/tzdata"

	"maxcontrol/internal/cube"
	"maxcontrol/internal/diagnostics"
	"maxcontrol/internal/storage"
)

// Group is a reusable selection of native Cube room IDs.
type Group struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Rooms []int  `json:"rooms"`
}

// Exception records a timed Holiday override and its per-room delivery results.
type Exception struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Rooms       []int     `json:"rooms"`
	Start       time.Time `json:"start"`
	End         time.Time `json:"end"`
	Timezone    string    `json:"timezone"`
	Temperature float64   `json:"temperature"`
	Status      string    `json:"status"`
	Detail      string    `json:"detail"`
	Results     []Result  `json:"results"`
}

// Data is persisted planner state; it excludes the Cube command journal.
type Data struct {
	PresetVersion int         `json:"presetVersion,omitempty"`
	Presets       []Preset    `json:"presets"`
	Groups        []Group     `json:"groups"`
	Exceptions    []Exception `json:"exceptions"`
}

// Result identifies the queued operation or validation failure for one room.
type Result struct {
	Room      int    `json:"room"`
	Operation string `json:"operation,omitempty"`
	Error     string `json:"error,omitempty"`
}

// Apply describes one action requested for several native Cube rooms.
type Apply struct {
	Rooms       []int           `json:"rooms"`
	Kind        string          `json:"kind"`
	Temperature float64         `json:"temperature"`
	Mode        string          `json:"mode"`
	Until       string          `json:"until"`
	Schedule    [][]cube.Period `json:"schedule"`
}

// Planner protects saved selections and timed exceptions with one mutex.
type Planner struct {
	mu     sync.Mutex
	data   Data
	path   string
	client *cube.Client
	logger *diagnostics.Logger
}

// New loads planner data without starting timers or issuing hardware commands.
func New(dir string, c *cube.Client) (*Planner, error) {
	p := &Planner{
		path: filepath.Join(dir, "planner.json"), client: c,
		data: Data{Groups: []Group{}, Exceptions: []Exception{}, Presets: defaultPresets(), PresetVersion: 2},
	}
	b, e := os.ReadFile(p.path)
	if os.IsNotExist(e) {
		return p, nil
	}
	if e != nil {
		return nil, e
	}
	if e = json.Unmarshal(b, &p.data); e != nil {
		return nil, fmt.Errorf("read planner settings: %w", e)
	}
	// Upgrade existing weekly libraries once. Explicit empty libraries remain
	// empty; user-created weeks and their names are never converted or replaced.
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(b, &fields); err != nil {
		return nil, err
	}
	if _, present := fields["presetVersion"]; !present {
		hasDays := false
		for _, preset := range p.data.Presets {
			if preset.Kind == "day" {
				hasDays = true
			}
		}
		if len(p.data.Presets) > 0 && !hasDays && len(p.data.Presets) <= 97 {
			p.data.Presets = append(p.data.Presets, defaultDayPresets()...)
		}
		p.data.PresetVersion = 2
		if err := p.persist(); err != nil {
			return nil, fmt.Errorf("upgrade preset library: %w", err)
		}
	}
	return p, nil
}

// Snapshot returns an independent copy of planner state for HTTP readers.
func (p *Planner) Snapshot() Data {
	p.mu.Lock()
	defer p.mu.Unlock()
	b, _ := json.Marshal(p.data)
	var d Data
	_ = json.Unmarshal(b, &d)
	return d
}
func (p *Planner) persist() (err error) {
	defer func() {
		if err != nil && p.logger != nil {
			p.logger.Add("ERROR", "planner", "Cannot save settings: "+err.Error(), "", "")
		}
	}()
	return storage.WriteJSON(p.path, p.data)
}
func validateRooms(ids []int, s cube.State) error {
	if len(ids) < 1 || len(ids) > 50 {
		return fmt.Errorf("choose at least one room")
	}
	seen := map[int]bool{}
	for _, id := range ids {
		if seen[id] {
			return fmt.Errorf("duplicate room")
		}
		seen[id] = true
		found := false
		for _, r := range s.Rooms {
			if r.ID == id {
				found = true
			}
		}
		if !found {
			return fmt.Errorf("room %d is unavailable", id)
		}
	}
	return nil
}

// SaveGroup validates native room IDs and persists the new selection before returning it.
func (p *Planner) SaveGroup(g Group) (Group, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(g.Name) < 1 || len(g.Name) > 80 {
		return g, fmt.Errorf("use a group name of 1–80 characters")
	}
	if e := validateRooms(g.Rooms, p.client.Snapshot()); e != nil {
		return g, e
	}
	// Persist owned room IDs; callers may reuse both input and return values.
	g.Rooms = append([]int(nil), g.Rooms...)
	old := append([]Group{}, p.data.Groups...)
	if g.ID == "" {
		g.ID = rand.Text()
		p.data.Groups = append(p.data.Groups, g)
	} else {
		found := false
		for i := range p.data.Groups {
			if p.data.Groups[i].ID == g.ID {
				p.data.Groups[i] = g
				found = true
			}
		}
		if !found {
			return g, fmt.Errorf("unknown group")
		}
	}
	if e := p.persist(); e != nil {
		p.data.Groups = old
		return g, e
	}
	g.Rooms = append([]int(nil), g.Rooms...)
	return g, nil
}
func (p *Planner) Apply(a Apply) []Result {
	s := p.client.Snapshot()
	out := []Result{}
	seen := map[int]bool{}
	for _, room := range a.Rooms {
		if seen[room] {
			continue
		}
		seen[room] = true
		r := Result{Room: room}
		address := ""
		for _, d := range s.Devices {
			if d.RoomID == room && d.Type >= 1 && d.Type <= 3 {
				address = d.Address
				break
			}
		}
		if address == "" {
			r.Error = "No thermostat in this room"
		} else {
			op, e := p.client.SubmitUntil(address, a.Kind, a.Temperature, a.Mode, a.Schedule, a.Until)
			if e != nil {
				r.Error = e.Error()
			} else {
				r.Operation = op.ID
			}
		}
		out = append(out, r)
	}
	return out
}

// AddException validates local expiry, overlap and room membership before saving a future job.
func (p *Planner) AddException(e Exception) (Exception, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(e.Name) < 1 || len(e.Name) > 80 {
		return e, fmt.Errorf("name the exception (up to 80 characters)")
	}
	if err := validateRooms(e.Rooms, p.client.Snapshot()); err != nil {
		return e, err
	}
	zone, err := time.LoadLocation(e.Timezone)
	if err != nil {
		return e, fmt.Errorf("unknown timezone")
	}
	cubeZone := p.client.Snapshot().CubeTimezone
	if cubeZone == "" {
		return e, fmt.Errorf("Cube timezone is unknown; set --cube-timezone before programming exceptions")
	}
	cubeLocation, err := time.LoadLocation(cubeZone)
	if err != nil {
		return e, err
	}
	_ = zone
	end := e.End.In(cubeLocation)
	if !e.End.After(e.Start) || !e.End.After(time.Now()) || e.End.Sub(e.Start) > 366*24*time.Hour {
		return e, fmt.Errorf("choose an end after the start, within one year")
	}
	if end.Minute()%30 != 0 || end.Second() != 0 || e.Start.Second() != 0 {
		return e, fmt.Errorf("end time must fall on a half-hour boundary")
	}
	if _, err = cube.Holiday("123456", 1, e.Temperature, end); err != nil {
		return e, err
	}
	for _, existing := range p.data.Exceptions {
		if existing.Status == "cancelled" || existing.Status == "completed" || existing.Status == "missed" {
			continue
		}
		if e.Start.Before(existing.End) && e.End.After(existing.Start) {
			for _, a := range e.Rooms {
				for _, b := range existing.Rooms {
					if a == b {
						return e, fmt.Errorf("overlaps %q in a selected room", existing.Name)
					}
				}
			}
		}
	}
	e.Rooms = append([]int(nil), e.Rooms...)
	e.ID = rand.Text()
	e.Status = "scheduled"
	e.Results = []Result{}
	p.data.Exceptions = append(p.data.Exceptions, e)
	if err = p.persist(); err != nil {
		p.data.Exceptions = p.data.Exceptions[:len(p.data.Exceptions)-1]
		return e, err
	}
	e.Rooms = append([]int(nil), e.Rooms...)
	return e, nil
}

// Tick persists the attempt before sending so a restart never silently replays an uncertain write.
func (p *Planner) Tick(now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	changed := false
	for i := range p.data.Exceptions {
		e := &p.data.Exceptions[i]
		previousStatus, previousDetail := e.Status, e.Detail
		if now.Before(e.Start) || e.Status == "cancelled" || e.Status == "completed" || e.Status == "missed" {
			continue
		}
		// Reconcile durable operations before deciding whether an exception ran.
		allConfirmed := len(e.Results) > 0
		waiting := false
		if e.Status == "submitted" || e.Status == "active" || e.Status == "starting" {
			operations := p.client.Snapshot().Operations
			for _, result := range e.Results {
				found := false
				for _, op := range operations {
					if op.ID != result.Operation {
						continue
					}
					found = true
					switch op.Status {
					case "confirmed", "simulated":
					case "queued", "sending", "accepted":
						allConfirmed = false
						waiting = true
					default:
						allConfirmed = false
					}
				}
				if !found || result.Error != "" {
					allConfirmed = false
				}
			}
			if allConfirmed {
				e.Status = "active"
				e.Detail = "Holiday mode confirmed by Cube readback. Expiry is handled by the thermostat."
			} else if !waiting {
				e.Status = "needs attention"
				e.Detail = "Command interrupted, failed or missing. Inspect Activity and device state; it will not be blindly replayed."
			}
			changed = changed || e.Status != previousStatus || e.Detail != previousDetail
		}
		if !now.Before(e.End) {
			if e.Status == "active" && allConfirmed {
				e.Status = "completed"
				e.Detail = "Confirmed override reached its end time; native Holiday expiry handles return to Auto."
			} else {
				e.Status = "missed"
				e.Detail = "End time passed without confirmed delivery to every room. Inspect Activity; this override is not reported as successfully completed."
			}
			changed = true
			continue
		}
		if e.Status != "scheduled" {
			continue
		}
		if !p.client.Snapshot().Connected {
			e.Detail = "Waiting for Cube connection"
			changed = changed || e.Detail != previousDetail
			continue
		}
		if p.logger != nil {
			p.logger.Add("INFO", "exception", "Starting "+e.Name, "", e.ID)
		}
		e.Status = "starting"
		e.Detail = "Submitting timed holiday commands"
		if p.persist() != nil {
			e.Status = "scheduled"
			continue
		}
		zone, zoneErr := time.LoadLocation(p.client.Snapshot().CubeTimezone)
		if zoneErr != nil {
			e.Status = "needs attention"
			e.Detail = "Cube timezone unavailable"
			changed = true
			continue
		}
		e.Results = p.Apply(Apply{Rooms: e.Rooms, Kind: "setpoint", Temperature: e.Temperature, Mode: "holiday", Until: e.End.In(zone).Format(time.RFC3339)})
		e.Status = "submitted"
		e.Detail = "See Activity for command confirmation. Native holiday mode ends on the thermostats."
		for _, r := range e.Results {
			if r.Error != "" {
				e.Status = "needs attention"
				if p.logger != nil {
					p.logger.Add("ERROR", "exception", fmt.Sprintf("%s, room %d: %s", e.Name, r.Room, r.Error), "", e.ID)
				}
				e.Detail = "Some rooms were not queued. Inspect Activity before retrying."
			}
		}
		changed = true
	}
	if changed {
		_ = p.persist()
	}
}

// Run checks due exceptions; the Cube handles expiry after successful delivery.
func (p *Planner) Run() {
	p.Tick(time.Now())
	t := time.NewTicker(10 * time.Second)
	defer t.Stop()
	for now := range t.C {
		p.Tick(now)
	}
}

// DeleteGroup removes a reusable selection while retaining native room assignments.
func (p *Planner) DeleteGroup(id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	old := p.data.Groups
	next := []Group{}
	for _, g := range old {
		if g.ID != id {
			next = append(next, g)
		}
	}
	p.data.Groups = next
	if e := p.persist(); e != nil {
		p.data.Groups = old
		return e
	}
	return nil
}

// Cancel stops future dispatch; a delivered native override needs an explicit resume action.
func (p *Planner) Cancel(id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range p.data.Exceptions {
		e := &p.data.Exceptions[i]
		if e.ID != id {
			continue
		}
		if e.Status != "scheduled" {
			return fmt.Errorf("already submitted: use room Auto controls to end this exception early")
		}
		old := *e
		e.Status = "cancelled"
		if err := p.persist(); err != nil {
			*e = old
			return err
		}
		return nil
	}
	return fmt.Errorf("unknown exception")
}

func (p *Planner) SetLogger(l *diagnostics.Logger) { p.logger = l }
