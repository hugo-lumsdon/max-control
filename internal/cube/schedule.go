package cube

import "time"

// schedulePeriod uses native Saturday-first days and exclusive end boundaries.
// An incomplete programme is unknown, never an invented default temperature.
func schedulePeriod(d *Device, wall time.Time) (Period, bool) {
	if len(d.Schedule) != 7 {
		return Period{}, false
	}
	day := d.Schedule[(int(wall.Weekday())+1)%7]
	if ValidateDay(day) != nil {
		return Period{}, false
	}
	minute := wall.Hour()*60 + wall.Minute()
	for _, p := range day {
		if minute < p.Until {
			return p, true
		}
	}
	return Period{}, false
}

// scheduleClock trusts only a recent Cube wall clock, not the host timezone.
// Minute precision is intentional: no RF timestamp or valve clock is available.
func scheduleClock(s State, now time.Time) (time.Time, bool) {
	read, err := time.Parse(time.RFC3339, s.CubeTimeReadAt)
	if !s.Connected || err != nil || now.Sub(read) < 0 || now.Sub(read) > 90*time.Second {
		return time.Time{}, false
	}
	wall, err := time.Parse("2006-01-02T15:04", s.CubeTime)
	return wall, err == nil
}
