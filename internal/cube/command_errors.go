package cube

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
)

// commandErrorDetail describes the failed RF command recorded by the Cube.
// It cannot diagnose a physical valve fault or date the original failure.
func commandErrorDetail(command byte) string {
	name := map[byte]string{
		0x03: "Time information", 0x10: "Weekly programme",
		0x11: "Temperature configuration", 0x12: "Valve configuration",
		0x20: "Add link partner", 0x21: "Remove link partner",
		0x22: "Set room group", 0x23: "Remove room group",
		0x40: "Set temperature", 0xf1: "Wake up",
	}[command]
	if name == "" {
		name = "Unknown command"
	}
	return fmt.Sprintf("%s (0x%02X)", name, command)
}

// writeCommandsLocked prepares recovery only for an explicit room write.
// The original MAX! client and FHEM acknowledge a recorded error with r:01
// before s: writes; otherwise the Cube can discard further device commands.
// Normal polling never clears evidence. The executor backs up the greeting,
// journals each attempt, and requires an S: acknowledgement for every clear.
func (c *Client) writeCommandsLocked(op *Operation) ([]string, error) {
	commands, err := c.commandsLocked(op)
	if err != nil || len(commands) == 0 {
		return commands, err
	}
	selected := c.devices[op.Device]
	if selected == nil { // Cube clock writes have no room/device destination.
		return commands, nil
	}
	var recovery []string
	for _, member := range c.state.Devices {
		if member.RoomID != selected.RoomID || member.Type < 1 || member.Type > 3 || !member.DeviceError {
			continue
		}
		address, err := hex.DecodeString(member.Address)
		if err != nil || len(address) != 3 {
			return nil, fmt.Errorf("invalid error-clear destination %q", member.Address)
		}
		recovery = append(recovery, "r:01,"+base64.StdEncoding.EncodeToString(address)+"\r\n")
	}
	return append(recovery, commands...), nil
}

// commandDestination keeps both recovery and RF packet diagnostics per valve.
func commandDestination(wire, fallback string) string {
	if strings.HasPrefix(wire, "r:01,") {
		if payload, err := Decode(strings.TrimPrefix(wire, "r:01,")); err == nil && len(payload) == 3 {
			return addr(payload)
		}
	} else if strings.HasPrefix(wire, "s:") {
		if payload, err := Decode(strings.TrimPrefix(wire, "s:")); err == nil && len(payload) >= 10 {
			return addr(payload[6:9])
		}
	}
	return fallback
}
