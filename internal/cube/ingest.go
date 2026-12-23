// Ingestion merges Cube frames into cached state without inventing radio freshness.
package cube

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ingest holds the state lock while enforcing Cube identity and merging a single frame.
func (c *Client) ingest(line string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(line) < 2 {
		return nil
	}
	body := line[2:]
	switch line[:2] {
	case "H:":
		p := strings.Split(body, ",")
		if len(p) < 7 || p[0] == "" {
			return fmt.Errorf("invalid Cube greeting")
		}
		if len(p) > 6 {
			if c.state.ExpectedSerial != "" && p[0] != c.state.ExpectedSerial {
				return fmt.Errorf("address belongs to Cube %s, expected %s", p[0], c.state.ExpectedSerial)
			}
			if c.state.ExpectedSerial == "" {
				settings := c.settings
				settings.CubeSerial = p[0]
				if e := c.saveSettingsLocked(settings); e != nil {
					return fmt.Errorf("cannot pin Cube identity: %w", e)
				}
				c.state.ExpectedSerial = p[0]
			}
			c.state.Serial = p[0]
			v, _ := strconv.ParseInt(p[5], 16, 32)
			c.state.Duty = int(v)
		}
		c.state.CubeTime = ""
		c.state.CubeTimeReadAt = ""
		if len(p) > 8 {
			clock, e := DecodeCubeTime(p[7], p[8])
			if e == nil {
				c.state.CubeTime = clock
				c.state.CubeTimeReadAt = time.Now().Format(time.RFC3339)
			} else {
				c.log("WARN", "clock", "Invalid Cube clock: "+e.Error(), "", "")
			}
		}
	case "M:":
		// Unconfigured Cubes can send a bare M: followed by C: and L:.
		// Keep the connection usable for explicit pairing, but never retain
		// old devices as though they were still reported by this Cube.
		if body == "" {
			c.meta = nil
			c.metaExpected = 0
			c.metaComplete = false
			c.state.Rooms = []Room{}
			c.state.Devices = []*Device{}
			c.devices = map[string]*Device{}
			warning := "Cube returned no room or device list (empty M: frame). If rooms are missing unexpectedly, check or restart the Cube before pairing devices again."
			if c.state.ConfigurationWarning != warning {
				c.log("WARN", "configuration", warning, "", "")
			}
			c.state.ConfigurationWarning = warning
			return nil
		}
		p := strings.SplitN(body, ",", 3)
		if len(p) != 3 {
			return fmt.Errorf("invalid metadata")
		}
		b, e := Decode(p[2])
		if e != nil {
			return e
		}
		idx, e := strconv.ParseInt(p[0], 16, 32)
		if e != nil {
			return e
		}
		count, e := strconv.ParseInt(p[1], 16, 32)
		if e != nil {
			return e
		}
		if count < 1 || count > 64 || idx < 0 || idx >= count {
			return fmt.Errorf("invalid metadata fragment count")
		}
		if idx == 0 {
			c.meta = nil
			c.metaExpected = int(count)
			c.metaComplete = false
		}
		if int(count) != c.metaExpected {
			return fmt.Errorf("metadata fragment count changed")
		}
		if int(idx) != len(c.meta) {
			return fmt.Errorf("out-of-order metadata")
		}
		c.meta = append(c.meta, b)
		if int(idx)+1 == int(count) {
			var all []byte
			for _, v := range c.meta {
				all = append(all, v...)
			}
			rooms, devices, e := Metadata(all)
			if e != nil {
				return e
			}
			c.state.Rooms = rooms
			c.state.Devices = []*Device{}
			next := map[string]*Device{}
			for _, v := range devices {
				d := v
				if old := c.devices[d.Address]; old != nil {
					d = *old
					d.Name = v.Name
					d.Serial = v.Serial
					d.Type = v.Type
					d.RoomID = v.RoomID
				}
				next[d.Address] = &d
				c.state.Devices = append(c.state.Devices, &d)
			}
			c.devices = next
			c.metaComplete = true
			c.state.ConfigurationWarning = ""
		}
	case "C:":
		p := strings.SplitN(body, ",", 2)
		if len(p) != 2 {
			return fmt.Errorf("invalid configuration")
		}
		b, e := Decode(p[1])
		if e != nil {
			return e
		}
		if c.observedConfig != nil {
			c.observedConfig[strings.ToLower(p[0])] = append([]byte(nil), b...)
		}
		if len(b) >= 238 && b[4] == 0 {
			c.cubeTimezoneData = append([]byte(nil), b[214:238]...)
			c.state.DetectedTimezone = DetectTimezone(b)
			if c.timezoneOverride == "" {
				c.state.CubeTimezone = c.state.DetectedTimezone
			}
		}
		if d := c.devices[strings.ToLower(p[0])]; d != nil {
			return Configuration(d, b)
		}
	case "L:":
		b, e := Decode(body)
		if e != nil {
			return e
		}
		if c.observedLive != nil {
			c.observedLive = map[string]bool{}
			for i := 0; i < len(b); {
				n := int(b[i])
				if n < 3 || i+1+n > len(b) {
					break
				}
				c.observedLive[addr(b[i+1:i+4])] = true
				i += n + 1
			}
		}
		before := map[string]string{}
		for a, d := range c.devices {
			before[a] = d.ReportStatus + fmt.Sprint(d.BatteryLow, d.LinkError)
		}
		if e := Live(b, c.devices, time.Now().Format(time.RFC3339)); e != nil {
			return e
		}
		if len(c.meta) > 0 && c.observedLive != nil {
			for address, d := range c.devices {
				if !c.observedLive[address] {
					d.Valid = false
					d.TemperatureReported = false
					d.ReportStatus = "Device absent from Cube live list"
				}
			}
		}
		for a, d := range c.devices {
			level := "DEBUG"
			if before[a] != d.ReportStatus+fmt.Sprint(d.BatteryLow, d.LinkError) {
				level = "INFO"
				if !d.Valid || d.BatteryLow || d.LinkError || d.DeviceError {
					level = "WARN"
				}
			}
			message := d.ReportStatus + "; flags=" + d.RawFlags
			if d.TemperatureReported {
				message += fmt.Sprintf("; measured=%.1f°C", *d.Actual)
			} else {
				message += "; no measured temperature in this packet"
			}
			if d.BatteryLow {
				message += "; low battery"
			}
			c.log(level, "device", message, a, "")
		}
		return nil
	case "S:":
		c.log("DEBUG", "protocol", "Cube acknowledgement: "+line, "", "")
		p := strings.Split(body, ",")
		if len(p) > 0 {
			v, e := strconv.ParseInt(p[0], 16, 32)
			if e == nil {
				c.state.Duty = int(v)
			}
		}
	}
	return nil
}
