package cube

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
)

// pairingDevice decodes the documented N response: type, RF address, serial,
// and one reserved byte. It is discovery evidence, not a temperature reading.
func pairingDevice(line string) (Device, error) {
	data, err := Decode(strings.TrimPrefix(line, "N:"))
	if err != nil || len(data) != 15 {
		return Device{}, fmt.Errorf("invalid pairing response")
	}
	if data[0] < 1 || data[0] > 4 {
		return Device{}, fmt.Errorf("unsupported paired device type %d", data[0])
	}
	for _, ch := range data[4:14] {
		if ch < 33 || ch > 126 {
			return Device{}, fmt.Errorf("invalid paired device serial")
		}
	}
	if addr(data[1:4]) == "000000" || addr(data[1:4]) == "ffffff" {
		return Device{}, fmt.Errorf("invalid paired RF address")
	}
	return Device{Type: int(data[0]), Address: addr(data[1:4]), Serial: string(data[4:14])}, nil
}

// metadataCommands preserves all existing rooms/devices and writes native V2
// metadata in 1900-character base64 blocks, each acknowledged separately.
func metadataCommands(rooms []Room, devices []Device) ([]string, error) {
	if len(rooms) > 50 || len(devices) > 50 {
		return nil, fmt.Errorf("Cube capacity exceeded (50 rooms/devices maximum)")
	}
	data := []byte{0x56, 0x02, byte(len(rooms))}
	address := func(value string) ([]byte, error) {
		b, e := hex.DecodeString(value)
		if e != nil || len(b) != 3 {
			return nil, fmt.Errorf("invalid metadata address")
		}
		return b, nil
	}
	roomIDs := map[int]bool{}
	for _, room := range rooms {
		if room.ID < 1 || room.ID > 255 || roomIDs[room.ID] || len(room.Name) > 255 {
			return nil, fmt.Errorf("invalid room metadata")
		}
		roomIDs[room.ID] = true
		rf, e := address(room.Address)
		if e != nil {
			return nil, e
		}
		data = append(data, byte(room.ID), byte(len(room.Name)))
		data = append(data, []byte(room.Name)...)
		data = append(data, rf...)
	}
	data = append(data, byte(len(devices)))
	seen := map[string]bool{}
	for _, device := range devices {
		if device.Type < 1 || device.Type > 5 || len(device.Serial) != 10 || len(device.Name) > 255 || seen[device.Address] || device.RoomID < 0 || device.RoomID > 255 || device.RoomID != 0 && !roomIDs[device.RoomID] {
			return nil, fmt.Errorf("invalid device metadata")
		}
		seen[device.Address] = true
		rf, e := address(device.Address)
		if e != nil {
			return nil, e
		}
		data = append(data, byte(device.Type))
		data = append(data, rf...)
		data = append(data, []byte(device.Serial)...)
		data = append(data, byte(len(device.Name)))
		data = append(data, []byte(device.Name)...)
		data = append(data, byte(device.RoomID))
	}
	encoded := base64.StdEncoding.EncodeToString(data)
	commands := []string{}
	for index := 0; len(encoded) > 0; index++ {
		size := min(len(encoded), 1900)
		commands = append(commands, fmt.Sprintf("m:%02x,%s\r\n", index, encoded[:size]))
		encoded = encoded[size:]
	}
	return commands, nil
}

// deviceRoom and deviceLink address one device (room flag clear), so joining a
// valve never broadcasts a group-ID change to the room's existing members.
func deviceRoom(address string, room int) (string, error) {
	if room < 1 || room > 255 {
		return "", fmt.Errorf("invalid destination room")
	}
	header, err := Header(address, 0, 0x22)
	if err != nil {
		return "", err
	}
	return Wire(append(header, byte(room))), nil
}
func deviceLink(address string, peer Device) (string, error) {
	rf, err := hex.DecodeString(peer.Address)
	if err != nil || len(rf) != 3 || peer.Type < 1 || peer.Type > 4 {
		return "", fmt.Errorf("invalid link partner")
	}
	header, err := Header(address, 0, 0x20)
	if err != nil {
		return "", err
	}
	return Wire(append(append(header, rf...), byte(peer.Type))), nil
}
