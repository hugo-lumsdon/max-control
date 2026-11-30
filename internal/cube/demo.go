// Demo state simulates room controls without opening a hardware connection.
package cube

import (
	"fmt"
	"time"
)

func (c *Client) seed() {
	names := []string{"Living room", "Kitchen", "Bedroom", "Office"}
	for i, n := range names {
		a := fmt.Sprintf("%06x", i+1)
		c.state.Rooms = append(c.state.Rooms, Room{i + 1, n, a})
		target := 20.0
		actual := 19.4 + float64(i)*0.3
		valve := 30 + i*8
		days := make([][]Period, 7)
		for j := range days {
			days[j] = []Period{{360, 16}, {540, 21}, {1020, 17}, {1320, 21}, {1440, 16}}
		}
		d := &Device{Address: a, Name: "Radiator thermostat", Serial: "SIMULATOR", Type: 1, RoomID: i + 1, Target: &target, Actual: &actual, Valve: &valve, Valid: true, Mode: "auto", Schedule: days, Comfort: 21, Eco: 16, Updated: time.Now().Format(time.RFC3339)}
		minutes := 5
		d.BoostMinutes = &minutes
		d.ValveConfig = []byte{0x30, 0x0c, 0xff, 0}
		d.ReportStatus = "Simulated reading"
		d.TemperatureReported = true
		d.ActualUpdated = d.Updated
		d.LastValid = d.Updated
		target = programmedTemperature(d, time.Now(), "Europe/London")
		d.LastKnownActual = d.Actual
		d.LastKnownTarget = d.Target
		d.LastKnownValve = d.Valve
		d.LastKnownMode = d.Mode
		c.devices[a] = d
		c.state.Devices = append(c.state.Devices, d)
	}
	c.state.Connected = true
	c.state.Serial = "SIMULATOR"
	c.state.CubeTimezone = "Europe/London"
	c.state.DetectedTimezone = "Europe/London"
	c.state.CubeTime = time.Now().Format("2006-01-02T15:04")
	c.state.CubeTimeReadAt = time.Now().Format(time.RFC3339)
	c.state.LastSync = time.Now().Format(time.RFC3339)
	valid := 0
	for _, d := range c.devices {
		if d.Valid {
			valid++
		}
	}
	c.log("INFO", "poll", fmt.Sprintf("Read %d rooms, %d devices (%d valid). Radio allowance used: %d%%", len(c.state.Rooms), len(c.devices), valid, c.state.Duty), "", "")
}

type demoBoost struct {
	Until  time.Time
	Mode   string
	Target float64
}

func (c *Client) expireDemo(now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	// Demo polling supplies a synthetic Cube clock, without touching hardware.
	zone, e := time.LoadLocation(c.state.CubeTimezone)
	if e != nil {
		zone = time.UTC
	}
	c.state.CubeTime = now.In(zone).Format("2006-01-02T15:04")
	c.state.CubeTimeReadAt = now.Format(time.RFC3339)
	c.state.LastSync = now.Format(time.RFC3339)
	for address, boost := range c.demoBoosts {
		if now.Before(boost.Until) {
			continue
		}
		if d := c.devices[address]; d != nil && d.Mode == "boost" {
			d.Mode = boost.Mode
			value := boost.Target
			if boost.Mode == "auto" {
				value = programmedTemperature(d, now, c.state.CubeTimezone)
			}
			d.Target = &value
		}
		delete(c.demoBoosts, address)
	}
	for room, end := range c.demoEnds {
		if now.Before(end) {
			continue
		}
		for _, d := range c.devices {
			if d.RoomID != room {
				continue
			}
			d.Mode = "auto"
			local := now.In(end.Location())
			day := (int(local.Weekday()) + 1) % 7
			minute := local.Hour()*60 + local.Minute()
			if len(d.Schedule) == 7 {
				for _, p := range d.Schedule[day] {
					if minute < p.Until {
						v := p.Temperature
						d.Target = &v
						break
					}
				}
			}
		}
		delete(c.demoEnds, room)
	}
	// Auto follows transitions unless a user setpoint is holding until the next
	// period boundary. Manual, Holiday and active Boost never get overwritten.
	for _, d := range c.devices {
		if d.Mode != "auto" {
			continue
		}
		if until, ok := c.demoAutoUntil[d.Address]; ok && now.Before(until) {
			continue
		}
		delete(c.demoAutoUntil, d.Address)
		if p, ok := schedulePeriod(d, now.In(zone)); ok {
			v := p.Temperature
			d.Target = &v
		}
	}

}
