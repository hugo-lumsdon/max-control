package cube

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"strings"
	"time"
)

// Period ends at Until minutes after midnight; the first starts at midnight.
type Period struct {
	Until       int     `json:"until"`
	Temperature float64 `json:"temperature"`
}
type Room struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Address string `json:"address"`
}

// Device separates current Cube validity from explicitly retained last-known values.
// Updated is a Cube receipt time, not evidence of a fresh RF transmission.
type Device struct {
	ScheduledTarget     *float64   `json:"scheduledTarget"`
	TargetDiffers       bool       `json:"targetDiffers"`
	BoostMinutes        *int       `json:"boostMinutes,omitempty"`
	ValveConfig         []byte     `json:"-"`
	LastKnownActual     *float64   `json:"lastKnownActual"`
	LastKnownTarget     *float64   `json:"lastKnownTarget"`
	LastKnownValve      *int       `json:"lastKnownValve"`
	LastKnownMode       string     `json:"lastKnownMode"`
	Address             string     `json:"address"`
	Name                string     `json:"name"`
	Serial              string     `json:"serial"`
	Type                int        `json:"type"`
	RoomID              int        `json:"roomId"`
	Target              *float64   `json:"target"`
	Actual              *float64   `json:"actual"`
	Valve               *int       `json:"valve"`
	Mode                string     `json:"mode"`
	Valid               bool       `json:"valid"`
	BatteryLow          bool       `json:"batteryLow"`
	LinkError           bool       `json:"linkError"`
	Updated             string     `json:"updated"`
	Schedule            [][]Period `json:"schedule"`
	Comfort             float64    `json:"comfort"`
	Eco                 float64    `json:"eco"`
	ReportStatus        string     `json:"reportStatus"`
	RawFlags            string     `json:"rawFlags"`
	ActualUpdated       string     `json:"actualUpdated"`
	LastValid           string     `json:"lastValid"`
	TemperatureReported bool       `json:"temperatureReported"`
	// DeviceError retains the API name for compatibility; this is the Cube's
	// recorded command-error bit, not a diagnosis of a physical actuator fault.
	DeviceError  bool   `json:"deviceError"`
	ErrorCommand *byte  `json:"errorCommand,omitempty"`
	ErrorDetail  string `json:"errorDetail,omitempty"`
}

func addr(b []byte) string { return hex.EncodeToString(b) }

// Metadata decodes length-prefixed room/device lists, rejecting truncated fields.
func Metadata(b []byte) ([]Room, []Device, error) {
	i := 2
	take := func(n int) ([]byte, error) {
		if n < 0 || i+n > len(b) {
			return nil, fmt.Errorf("truncated metadata at %d", i)
		}
		v := b[i : i+n]
		i += n
		return v, nil
	}
	one := func() (int, error) {
		v, e := take(1)
		if e != nil {
			return 0, e
		}
		return int(v[0]), nil
	}
	count, e := one()
	if e != nil {
		return nil, nil, e
	}
	rooms := []Room{}
	for range count {
		id, e := one()
		if e != nil {
			return nil, nil, e
		}
		n, e := one()
		if e != nil {
			return nil, nil, e
		}
		name, e := take(n)
		if e != nil {
			return nil, nil, e
		}
		a, e := take(3)
		if e != nil {
			return nil, nil, e
		}
		rooms = append(rooms, Room{id, string(name), addr(a)})
	}
	count, e = one()
	if e != nil {
		return nil, nil, e
	}
	devices := []Device{}
	for range count {
		t, e := one()
		if e != nil {
			return nil, nil, e
		}
		a, e := take(3)
		if e != nil {
			return nil, nil, e
		}
		serial, e := take(10)
		if e != nil {
			return nil, nil, e
		}
		n, e := one()
		if e != nil {
			return nil, nil, e
		}
		name, e := take(n)
		if e != nil {
			return nil, nil, e
		}
		room, e := one()
		if e != nil {
			return nil, nil, e
		}
		devices = append(devices, Device{Address: addr(a), Name: string(name), Serial: string(serial), Type: t, RoomID: room})
	}
	return rooms, devices, nil
}

// Configuration reads native thermostat settings and Saturday-first programmes.
func Configuration(d *Device, b []byte) error {
	if len(b) < 18 {
		return fmt.Errorf("short configuration")
	}
	if d.Type < 1 || d.Type > 3 {
		return nil
	}
	if len(b) < 211 {
		return fmt.Errorf("short thermostat configuration")
	}
	if d.Type == 1 || d.Type == 2 {
		d.ValveConfig = append([]byte(nil), b[25:29]...)
		minutes := int(b[25]>>5) * 5
		if minutes == 35 {
			minutes = 60
		}
		d.BoostMinutes = &minutes
	}
	d.Comfort = float64(b[18]) / 2
	d.Eco = float64(b[19]) / 2
	days := make([][]Period, 7)
	for day := 0; day < 7; day++ {
		last := 0
		for j := 0; j < 13; j++ {
			i := 29 + day*26 + j*2
			v := int(b[i])<<8 | int(b[i+1])
			until := (v & 511) * 5
			t := float64(v>>9) / 2
			if until <= last || until > 1440 {
				continue
			}
			days[day] = append(days[day], Period{until, t})
			last = until
			if until == 1440 {
				break
			}
		}
	}
	d.Schedule = days
	return nil
}

// Live merges valid observations; omitted temperature fields retain their provenance.
func Live(b []byte, devices map[string]*Device, now string) error {
	for i := 0; i < len(b); {
		n := int(b[i]) + 1
		if n < 7 || i+n > len(b) {
			return fmt.Errorf("truncated live packet")
		}
		p := b[i : i+n]
		i += n
		d := devices[addr(p[1:4])]
		if d == nil {
			continue
		}
		d.Valid = p[5]&16 != 0 && p[5]&2 != 0
		d.BatteryLow = p[6]&128 != 0
		d.LinkError = p[6]&64 != 0
		d.Updated = now
		d.RawFlags = fmt.Sprintf("%02x %02x", p[5], p[6])
		d.DeviceError = p[5]&8 != 0
		d.ErrorCommand = nil
		d.ErrorDetail = ""
		if d.DeviceError {
			// This is the Cube's recorded command error, not a radiator LCD
			// F-code. FHEM decodes byte 4 as MAXLAN_errorInCommand.
			command := p[4]
			d.ErrorCommand = &command
			d.ErrorDetail = commandErrorDetail(command)
		}
		d.TemperatureReported = false
		d.ReportStatus = "Valid status"
		if p[5]&16 == 0 {
			d.ReportStatus = "Cube marked device data invalid"
		} else if p[5]&2 == 0 {
			d.ReportStatus = "Device has not initialised"
		}
		if d.DeviceError {
			d.ReportStatus += "; Cube command error: " + d.ErrorDetail
		}
		if d.LinkError {
			d.ReportStatus += "; radio link error"
		}
		if !d.Valid {
			d.Target = nil
			d.Actual = nil
			d.Valve = nil
			d.Mode = ""
			continue
		}
		d.LastValid = now
		d.Mode = []string{"auto", "manual", "holiday", "boost"}[p[6]&3]
		if d.Type >= 1 && d.Type <= 3 && len(p) >= 12 {
			t := float64(p[8]&127) / 2
			d.Target = &t
			d.LastKnownTarget = &t
			d.LastKnownMode = d.Mode
			if d.Type != 3 {
				v := int(p[7])
				d.Valve = &v
				d.LastKnownValve = &v
				if p[6]&3 != 2 {
					a := float64(int(p[9]&1)*256+int(p[10])) / 10
					if a > 0 {
						if d.LastKnownActual == nil || *d.LastKnownActual != a {
							d.ActualUpdated = now
						}
						d.Actual = &a
						d.LastKnownActual = &a
						d.TemperatureReported = true
					}
				}
			} else if len(p) >= 13 {
				a := float64(int(p[8]&128)*2+int(p[12])) / 10
				if d.LastKnownActual == nil || *d.LastKnownActual != a {
					d.ActualUpdated = now
				}
				d.Actual = &a
				d.LastKnownActual = &a
				d.TemperatureReported = true
			}
		}
	}
	return nil
}
func validTemp(t float64) bool {
	return !math.IsNaN(t) && !math.IsInf(t, 0) && t >= 5 && t <= 30 && t*2 == math.Trunc(t*2)
}

// Header sets the native room flag whenever a room ID is supplied. A command
// addressed through one valve therefore controls the complete Cube room.
func Header(address string, room int, cmd byte) ([]byte, error) {
	a, e := hex.DecodeString(address)
	if e != nil || len(a) != 3 || room < 0 || room > 255 {
		return nil, fmt.Errorf("invalid device address or room")
	}
	flags := byte(0)
	if room > 0 {
		flags = 4
	}
	return append([]byte{0, flags, cmd, 0, 0, 0}, append(a, byte(room))...), nil
}

// Wire wraps one native payload in the Cube TCP command envelope.
func Wire(b []byte) string { return "s:" + base64.StdEncoding.EncodeToString(b) + "\r\n" }

// Setpoint encodes half-degrees and the native Auto/Manual/Boost mode bits.
func Setpoint(address string, room int, temp float64, mode string) (string, error) {
	if !validTemp(temp) {
		return "", fmt.Errorf("temperature must be 5–30°C in 0.5°C steps")
	}
	m := map[string]byte{"auto": 0, "manual": 1, "boost": 3}
	v, ok := m[mode]
	if !ok {
		return "", fmt.Errorf("unsupported mode")
	}
	b, e := Header(address, room, 0x40)
	if e != nil {
		return "", e
	}
	return Wire(append(b, byte(temp*2)|v<<6)), nil
}

// ValidateDay enforces native limits before any programme reaches the radio queue.
func ValidateDay(p []Period) error {
	if len(p) < 1 || len(p) > 13 {
		return fmt.Errorf("use 1–13 periods per day")
	}
	last := 0
	for _, v := range p {
		if !validTemp(v.Temperature) || v.Until <= last || v.Until > 1440 || v.Until%5 != 0 {
			return fmt.Errorf("periods need increasing five-minute times and 5–30°C temperatures in 0.5°C steps")
		}
		last = v.Until
	}
	if last != 1440 {
		return fmt.Errorf("last period must end at 24:00")
	}
	return nil
}

// Program packs half-degrees and five-minute boundaries into native profile packets.
// The upper-part marker is bit 4 (0x10), not bit 3: day values 8/9 can
// select weekday/all-day groups and would overwrite unrelated programmes.
// Unused slots repeat the final period, preserving the device's 13-slot layout.
func Program(address string, room, day int, p []Period) ([]string, error) {
	if day < 0 || day > 6 {
		return nil, fmt.Errorf("invalid day")
	}
	if e := ValidateDay(p); e != nil {
		return nil, e
	}
	words := make([]byte, 26)
	for i := 0; i < 13; i++ {
		v := p[len(p)-1]
		if i < len(p) {
			v = p[i]
		}
		w := int(v.Temperature*2)<<9 | v.Until/5
		words[2*i] = byte(w >> 8)
		words[2*i+1] = byte(w)
	}
	out := []string{}
	parts := 1
	if len(p) > 7 {
		parts = 2
	}
	for part := 0; part < parts; part++ {
		b, e := Header(address, room, 0x10)
		if e != nil {
			return nil, e
		}
		b = append(b, byte(day|part<<4))
		if part == 0 {
			b = append(b, words[:14]...)
		} else {
			b = append(b, words[14:]...)
		}
		out = append(out, Wire(b))
	}
	return out, nil
}

// Decode unwraps a base64 Cube payload; frame-specific validation is separate.
func Decode(s string) ([]byte, error) { return base64.StdEncoding.DecodeString(strings.TrimSpace(s)) }

// Holiday expiry is encoded in the Cube's local wall-clock time, at 30-minute resolution.
func Holiday(address string, room int, temp float64, until time.Time) (string, error) {
	if !validTemp(temp) || until.Year() < 2000 || until.Year() > 2127 || until.Minute()%30 != 0 || until.Second() != 0 {
		return "", fmt.Errorf("holiday end must be a half-hour boundary, with a valid temperature and year")
	}
	b, e := Header(address, room, 0x40)
	if e != nil {
		return "", e
	}
	month := int(until.Month())
	date := ((month >> 1) << 13) | (until.Day() << 8) | ((month & 1) << 7) | (until.Year() - 2000)
	return Wire(append(b, byte(temp*2)|0x80, byte(date>>8), byte(date), byte(until.Hour()*2+until.Minute()/30))), nil
}

// Recognise the standard European configurations; unknown clocks require an explicit override.
func DetectTimezone(b []byte) string {
	if len(b) < 238 {
		return ""
	}
	winter := int32(binary.BigEndian.Uint32(b[222:226]))
	summer := int32(binary.BigEndian.Uint32(b[234:238]))
	names := string(b[213:231])
	if winter == 3600 && summer == 7200 && strings.Contains(names, "CET") {
		return "Europe/Berlin"
	}
	if winter == 0 && summer == 3600 && (strings.Contains(names, "GMT") || strings.Contains(names, "BST")) {
		return "Europe/London"
	}
	if winter == 0 && summer == 0 {
		return "UTC"
	}
	return ""
}

// Resume Auto without applying a temporary setpoint (temperature byte zero).
func Resume(address string, room int) (string, error) {
	b, e := Header(address, room, 0x40)
	if e != nil {
		return "", e
	}
	return Wire(append(b, 0)), nil
}

// CubeClock implements the documented v: command. The Cube uses two fixed
// annual transition rules, not an IANA database. Expose only verified EU rules.
func CubeClock(zone string, now time.Time) (string, error) {
	var data []byte
	switch zone {
	case "Europe/Berlin":
		data = []byte{'C', 'E', 'T', 0, 0, 10, 0, 3, 0, 0, 14, 16, 'C', 'E', 'S', 'T', 0, 3, 0, 2, 0, 0, 28, 32}
	case "Europe/London":
		data = []byte{'G', 'M', 'T', 0, 0, 10, 0, 2, 0, 0, 0, 0, 'B', 'S', 'T', 0, 0, 3, 0, 1, 0, 0, 14, 16}
	case "UTC":
		data = []byte{'U', 'T', 'C', 0, 0, 0, 0, 0, 0, 0, 0, 0, 'U', 'T', 'C', 0, 0, 0, 0, 0, 0, 0, 0, 0}
	default:
		return "", fmt.Errorf("Cube clock supports Europe/London, Europe/Berlin or UTC")
	}
	seconds := now.UTC().Unix() - time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	if seconds < 0 || seconds > 0xffffffff {
		return "", fmt.Errorf("time outside Cube clock range")
	}
	return fmt.Sprintf("v:%s,%08x\r\n", base64.StdEncoding.EncodeToString(data), seconds), nil
}

// DecodeCubeTime returns local wall-clock fields, without inventing a UTC
// offset or seconds that are not present in the Cube's H message.
func DecodeCubeTime(date, clock string) (string, error) {
	if len(date) != 6 || len(clock) != 4 {
		return "", fmt.Errorf("expected YYMMDD and HHMM hex fields")
	}
	b, e := hex.DecodeString(date + clock)
	if e != nil {
		return "", e
	}
	year, month, day, hour, minute := 2000+int(b[0]), time.Month(b[1]), int(b[2]), int(b[3]), int(b[4])
	t := time.Date(year, month, day, hour, minute, 0, 0, time.UTC)
	if t.Year() != year || t.Month() != month || t.Day() != day || hour > 23 || minute > 59 {
		return "", fmt.Errorf("invalid date or time fields")
	}
	return t.Format("2006-01-02T15:04"), nil
}
