package cube

import "fmt"

func validBoostMinutes(minutes int) bool {
	return minutes == 60 || minutes >= 5 && minutes <= 30 && minutes%5 == 0
}
func boostByte(minutes int, previous byte) byte {
	code := minutes / 5
	if minutes == 60 {
		code = 7
	}
	return byte(code<<5) | previous&31
}

// Boost duration shares a configuration packet with valve calibration. Preserve
// the exact other bytes for each valve and address individually, never broadcast
// one valve's calibration over another. Build again from fresh state at dispatch.
func (c *Client) boostCommandsLocked(room, minutes int) ([]string, error) {
	if !validBoostMinutes(minutes) {
		return nil, fmt.Errorf("unsupported Boost duration")
	}
	commands := []string{}
	for _, d := range c.state.Devices {
		if d.RoomID != room || d.Type < 1 || d.Type > 2 {
			continue
		}
		if len(d.ValveConfig) != 4 {
			return nil, fmt.Errorf("valve configuration unavailable; poll the Cube first")
		}
		header, err := Header(d.Address, 0, 0x12)
		if err != nil {
			return nil, err
		}
		payload := append([]byte(nil), d.ValveConfig...)
		payload[0] = boostByte(minutes, payload[0])
		commands = append(commands, Wire(append(header, payload...)))
	}
	if len(commands) == 0 {
		return nil, fmt.Errorf("room has no radiator valves")
	}
	return commands, nil
}
