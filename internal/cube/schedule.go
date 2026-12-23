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
	if !s.Connected || err != nil || now.Sub(read) < 0 {
		return time.Time{}, false
	}
	if now.Sub(read) <= 90*time.Second {
		wall, e := time.Parse("2006-01-02T15:04", s.CubeTime)
		return wall.Add(now.Sub(read)), e == nil
	}
	// Persistent sessions do not receive a new H: every poll. Advance the
	// sampled Cube clock only while live reads remain recent. Use its IANA
	// zone so elapsed time crosses DST correctly; never substitute host time.
	sync, e := time.Parse(time.RFC3339, s.LastSync)
	zone, e2 := time.LoadLocation(s.CubeTimezone)
	if !s.PersistentConnection || e != nil || e2 != nil || s.CubeTimezone == "" || now.Sub(sync) < 0 || now.Sub(sync) > 90*time.Second {
		return time.Time{}, false
	}
	wall, e := time.ParseInLocation("2006-01-02T15:04", s.CubeTime, zone)
	return wall.Add(now.Sub(read)), e == nil
}
