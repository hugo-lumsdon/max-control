package cube

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"maxcontrol/internal/storage"
)

func cloneWeek(week [][]Period) [][]Period {
	out := make([][]Period, len(week))
	for i, p := range week {
		out[i] = append([]Period(nil), p...)
	}
	return out
}
func (c *Client) persistJournalLocked() error {
	e := storage.WriteJSON(filepath.Join(c.dataDir, "operations.json"), c.state.Operations)
	if e != nil {
		c.state.JournalError = e.Error()
	} else {
		c.state.JournalError = ""
	}
	return e
}
func (c *Client) loadJournal() {
	b, e := os.ReadFile(filepath.Join(c.dataDir, "operations.json"))
	if os.IsNotExist(e) {
		return
	}
	if e == nil {
		e = json.Unmarshal(b, &c.state.Operations)
	}
	if e != nil {
		c.state.JournalError = "Cannot recover command journal: " + e.Error()
		c.state.Operations = []*Operation{}
		return
	}
	ids := map[string]bool{}
	for _, op := range c.state.Operations {
		valid := op != nil && op.ID != "" && len(op.ID) <= 128
		if valid {
			for _, ch := range op.ID {
				if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '-' || ch == '_') {
					valid = false
					break
				}
			}
		}
		if valid {
			key := strings.ToLower(op.ID)
			valid = !ids[key]
			ids[key] = true
		}
		if !valid {
			c.state.JournalError = "Command journal contains an invalid or duplicate operation ID"
			c.state.Operations = []*Operation{}
			return
		}
	}
	// Never replay a write that might have reached the Cube. Only queued, or
	// definitely unattempted, work can be recovered automatically.
	for i := len(c.state.Operations) - 1; i >= 0; i-- {
		op := c.state.Operations[i]

		switch op.Status {
		case "queued", "sending":
			if op.Serial != "" && !op.Attempted && len(c.queue) < cap(c.queue) {
				op.Status = "queued"
				op.Detail = "Recovered unsent command after restart"
				c.queue <- op
			} else {
				op.Status = "interrupted"
				op.Detail = "Restart interrupted a possible write. Inspect Cube settings before retrying."
			}
		case "accepted":
			op.Status = "interrupted"
			op.Detail = "Restart interrupted verification. Delivery is unknown; inspect Cube before retrying."
		}
	}
	_ = c.persistJournalLocked()
}
func (c *Client) enqueueLocked(op *Operation) (*Operation, error) {
	if c.state.JournalError != "" {
		return nil, fmt.Errorf("command journal unavailable: %s", c.state.JournalError)
	}
	if len(c.queue) >= cap(c.queue) {
		return nil, fmt.Errorf("command queue is full")
	}
	previous := c.state.Operations
	c.state.Operations = append([]*Operation{op}, previous...)
	if e := c.persistJournalLocked(); e != nil {
		c.state.Operations = previous
		return nil, fmt.Errorf("cannot save command: %w", e)
	}
	c.queue <- op
	c.log("INFO", "command", "Queued "+op.Kind, op.Device, op.ID)
	copy := *op
	copy.Schedule = cloneWeek(op.Schedule)
	copy.Commands = append([]string(nil), op.Commands...)
	return &copy, nil
}
func (c *Client) commandsLocked(op *Operation) ([]string, error) {
	if op.Serial != "" && op.Serial != c.state.Serial {
		return nil, fmt.Errorf("operation belongs to another Cube")
	}
	if op.Kind == "cube-timezone" {
		wire, e := CubeClock(op.Timezone, time.Now())
		return []string{wire}, e
	}
	d := c.devices[op.Device]
	if d == nil {
		return nil, fmt.Errorf("thermostat removed before execution")
	}
	if op.Kind == "boost-config" {
		return c.boostCommandsLocked(d.RoomID, op.BoostMinutes)
	}
	if op.Kind == "resume" {
		wire, e := Resume(d.Address, d.RoomID)
		return []string{wire}, e
	}
	if op.Kind == "mode" {
		if op.Mode == "boost" {
			op.BoostDurations = map[string]int{}
			for _, member := range c.devices {
				if member.RoomID == d.RoomID && member.Type <= 2 && member.BoostMinutes != nil {
					op.BoostDurations[member.Address] = *member.BoostMinutes
				}
			}
		}
		target, e := c.roomTargetLocked(d.RoomID)
		if e != nil {
			return nil, e
		}
		op.Temperature = target
		wire, e := Setpoint(d.Address, d.RoomID, op.Temperature, op.Mode)
		return []string{wire}, e
	}

	if op.Kind == "setpoint" {
		var wire string
		var e error
		if op.Mode == "holiday" {
			end, err := time.Parse(time.RFC3339, op.Until)
			if err != nil {
				return nil, err
			}
			zone, err := time.LoadLocation(c.state.CubeTimezone)
			if err != nil {
				return nil, fmt.Errorf("Cube timezone unavailable")
			}
			wire, e = Holiday(d.Address, d.RoomID, op.Temperature, end.In(zone))
		} else {
			wire, e = Setpoint(d.Address, d.RoomID, op.Temperature, op.Mode)
		}
		return []string{wire}, e
	}
	if op.Kind != "schedule" || len(op.Schedule) != 7 {
		return nil, fmt.Errorf("invalid saved programme")
	}
	commands := []string{}
	// Room-level intent does not imply room-broadcast configuration. Profiles
	// must reach every thermostat explicitly; one grouped write can update only
	// its addressed member while leaving the other valve's resident week stale.
	// FHEM's ConfigWeekProfile sends with flags=00 and groupId=00 as well.
	for _, member := range c.state.Devices {
		if member.RoomID != d.RoomID || member.Type < 1 || member.Type > 3 {
			continue
		}
		for day, periods := range op.Schedule {
			if len(member.Schedule) > day && reflect.DeepEqual(member.Schedule[day], periods) {
				continue
			}
			wires, err := Program(member.Address, 0, day, periods)
			if err != nil {
				return nil, err
			}
			commands = append(commands, wires...)
		}
	}

	return commands, nil
}
func sameOperationScope(a, b *Operation, devices map[string]*Device) bool {
	if a.Kind == "cube-timezone" || b.Kind == "cube-timezone" {
		return a.Kind == b.Kind
	}
	da, db := devices[a.Device], devices[b.Device]
	if da == nil || db == nil {
		return a.Device == b.Device
	}
	return da.RoomID == db.RoomID && (a.Kind == "schedule") == (b.Kind == "schedule") && (a.Kind == "boost-config") == (b.Kind == "boost-config")
}
func (c *Client) matchesLocked(op *Operation) bool {
	if op.Kind == "cube-timezone" {
		wire, e := CubeClock(op.Timezone, time.Now())
		if e != nil {
			return false
		}
		data, e := Decode(strings.Split(strings.TrimPrefix(wire, "v:"), ",")[0])
		return e == nil && reflect.DeepEqual(data, c.cubeTimezoneData)
	}
	d := c.devices[op.Device]
	if d == nil {
		return false
	}
	if op.Kind == "boost-config" {
		count := 0
		for _, member := range c.devices {
			if member.RoomID != d.RoomID || member.Type < 1 || member.Type > 2 {
				continue
			}
			count++
			if member.BoostMinutes == nil || *member.BoostMinutes != op.BoostMinutes {
				return false
			}
		}
		return count > 0
	}
	count := 0
	for _, member := range c.devices {
		if member.RoomID != d.RoomID || member.Type < 1 || member.Type > 3 {
			continue
		}
		count++
		if op.Kind == "schedule" {
			if !reflect.DeepEqual(member.Schedule, op.Schedule) {
				return false
			}
		} else {
			if !member.Valid || member.Mode != op.Mode {
				return false
			}
			if op.Kind == "resume" {
				// An errored valve can briefly echo the requested target before
				// reverting. Matching values do not establish successful Resume.
				if member.DeviceError || member.LinkError {
					return false
				}
				wall, known := scheduleClock(c.state, time.Now())
				p, ok := schedulePeriod(member, wall)
				if !known || !ok || member.Target == nil || *member.Target != p.Temperature {
					return false
				}
			} else if member.Target == nil || *member.Target != op.Temperature {
				return false
			}
		}
	}
	return count > 0
}
func (c *Client) reconcileLocked(now time.Time) {
	changed := false
	for i, op := range c.state.Operations {
		if op.Status != "accepted" {
			continue
		}
		superseded := false
		for _, newer := range c.state.Operations[:i] {
			if newer.Attempted && sameOperationScope(newer, op, c.devices) {
				superseded = true
				break
			}
		}
		switch {
		case superseded:
			op.Status = "superseded"
			op.Detail = "A newer write replaced this request before verification."
		case c.state.Connected && c.matchesLocked(op):
			op.Status = "confirmed"
			op.Detail = "Settings match Cube readback; radio delivery time is not available."
			if op.Kind == "resume" {
				op.Detail = "Auto mode and current scheduled targets match Cube readback; radio delivery time is not available."
			}
			if op.Mode == "holiday" {
				op.Detail = "Temperature and Holiday mode match Cube readback; expiry is not independently verified."
			}
		case op.VerifyBy != "":
			deadline, e := time.Parse(time.RFC3339, op.VerifyBy)
			if e != nil || !now.Before(deadline) {
				op.Status = "unverified"
				op.Detail = "Cube accepted the write, but readback did not match within two minutes. Inspect device logs before retrying."
			}
		}
		if op.Status != "accepted" {
			changed = true
			level := "INFO"
			if op.Status == "unverified" {
				level = "WARN"
			}
			c.log(level, "command", op.Status+": "+op.Detail, op.Device, op.ID)
		}
	}
	if changed {
		_ = c.persistJournalLocked()
	}
}
func programmedTemperature(d *Device, now time.Time, zone string) float64 {
	loc, e := time.LoadLocation(zone)
	if e == nil {
		now = now.In(loc)
	}
	day := (int(now.Weekday()) + 1) % 7
	minute := now.Hour()*60 + now.Minute()
	if len(d.Schedule) == 7 {
		for _, p := range d.Schedule[day] {
			if minute < p.Until {
				return p.Temperature
			}
		}
	}
	return 20
}

// A mode-only room command preserves a common target, never an arbitrary valve's
// value. A disagreeing room requires an explicit target from the user.
func (c *Client) roomTargetLocked(room int) (float64, error) {
	var target *float64
	for _, member := range c.devices {
		if member.RoomID != room || member.Type < 1 || member.Type > 3 || !member.Valid || member.Target == nil {
			continue
		}
		if target != nil && *target != *member.Target {
			return 0, fmt.Errorf("room targets differ; choose an explicit room temperature")
		}
		target = member.Target
	}
	if target == nil {
		return 0, fmt.Errorf("room target unavailable; choose an explicit temperature")
	}
	return *target, nil
}

// pendingWritesLocked excludes commands whose delivery is still being verified.
func (c *Client) pendingWritesLocked() bool {
	for _, op := range c.state.Operations {
		if op.Status == "queued" || op.Status == "sending" || op.Status == "accepted" {
			return true
		}
	}
	return false
}
