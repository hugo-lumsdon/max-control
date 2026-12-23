package cube

import (
	"bufio"
	"fmt"
	"net"
	"time"
)

// configurePaired builds a complete plan from fresh Cube state before writing.
// Existing member programmes and targets are never changed: only the new device
// receives the room programme, while radio links are added in both directions.
func (c *Client) configurePaired(conn net.Conn, reader *bufio.Reader, device Device) error {
	c.mu.Lock()
	pairing := *c.state.Pairing
	rooms := append([]Room{}, c.state.Rooms...)
	devices := make([]Device, 0, len(c.state.Devices)+1)
	peers := []Device{}
	var source *Device
	if pairing.RecoveryAddress != "" {
		if saved := c.recoveryDeviceLocked(pairing.RecoveryAddress); saved != nil {
			source = &Device{Schedule: cloneWeek(saved.Schedule)}
		}
	}
	for _, existing := range c.state.Devices {
		if existing.Address == device.Address {
			continue
		}
		devices = append(devices, *existing)
		if pairing.RoomID != 0 && existing.RoomID == pairing.RoomID && existing.Type >= 1 && existing.Type <= 4 {
			peers = append(peers, *existing)
			if pairing.RecoveryAddress == "" && existing.Type <= 3 && (source == nil || existing.Type == 3) {
				copy := *existing
				source = &copy
			}
		}
	}
	c.mu.Unlock()
	if pairing.RoomID == 0 {
		used := map[int]bool{}
		for _, room := range rooms {
			used[room.ID] = true
		}
		for id := 1; id <= 255; id++ {
			if !used[id] {
				pairing.RoomID = id
				break
			}
		}
		if pairing.RoomID == 0 {
			return fmt.Errorf("no free room ID")
		}
		rooms = append(rooms, Room{ID: pairing.RoomID, Name: pairing.RoomName, Address: device.Address})
	}
	roomExists := false
	for _, room := range rooms {
		if room.ID == pairing.RoomID {
			roomExists = true
		}
	}
	if !roomExists {
		if pairing.RoomName == "" {
			return fmt.Errorf("destination room was removed")
		}
		rooms = append(rooms, Room{ID: pairing.RoomID, Name: pairing.RoomName, Address: device.Address})
	}
	if device.Type == 3 {
		for _, peer := range peers {
			if peer.Type == 3 {
				return fmt.Errorf("this room already has a wall thermostat; choose another room")
			}
		}
	}
	device.RoomID = pairing.RoomID
	device.Name = pairing.Name
	devices = append(devices, device)
	metadata, err := metadataCommands(rooms, devices)
	if err != nil {
		return err
	}
	commands := []string{}
	group, err := deviceRoom(device.Address, device.RoomID)
	if err != nil {
		return err
	}
	commands = append(commands, group)
	for _, peer := range peers {
		toPeer, e := deviceLink(device.Address, peer)
		if e != nil {
			return e
		}
		fromPeer, e := deviceLink(peer.Address, device)
		if e != nil {
			return e
		}
		commands = append(commands, toPeer, fromPeer)
	}
	if device.Type <= 3 && source != nil {
		if len(source.Schedule) != 7 {
			return fmt.Errorf("source room programme is unavailable; read the Cube before adding a valve")
		}
		device.Schedule = cloneWeek(source.Schedule)
		for day, periods := range source.Schedule {
			packets, e := Program(device.Address, 0, day, periods)
			if e != nil {
				return e
			}
			commands = append(commands, packets...)
		}
		var setpoint string
		if source.Valid && source.Target != nil && (source.Mode == "auto" || source.Mode == "manual" || source.Mode == "boost") {
			value := *source.Target
			device.Target = &value
			device.Mode = source.Mode
			setpoint, err = Setpoint(device.Address, 0, *source.Target, source.Mode)
		} else {
			device.Mode = "auto"
			setpoint, err = Resume(device.Address, 0)
		}
		if err != nil {
			return err
		}
		commands = append(commands, setpoint)
	}
	// Persist the discovered identity/room before any group or metadata mutation.
	c.mu.Lock()
	c.state.Pairing.Device = &device
	c.state.Pairing.SetupStarted = true
	c.state.Pairing.RoomID = device.RoomID
	c.mu.Unlock()
	if err = c.pairingStatus("configuring", "Configuring the new device and room links."); err != nil {
		return err
	}
	for i, wire := range commands {
		c.mu.Lock()
		duty := c.state.Duty
		c.mu.Unlock()
		if duty >= 90 {
			return fmt.Errorf("radio allowance reached 90%%; setup paused")
		}
		if i > 0 {
			time.Sleep(c.pairingPause)
		}
		if err = c.pairingStatus("configuring", fmt.Sprintf("Setup command %d of %d", i+1, len(commands))); err != nil {
			return err
		}
		if err = c.pairingCommand(conn, reader, wire, "S:"); err != nil {
			return err
		}
	}
	for i, wire := range metadata {
		if err = c.pairingStatus("configuring", fmt.Sprintf("Saving Cube room metadata (%d/%d)", i+1, len(metadata))); err != nil {
			return err
		}
		if err = c.pairingCommand(conn, reader, wire, "A:"); err != nil {
			return err
		}
	}
	return nil
}

// simulatePairing exercises the same room semantics without opening a socket.
func (c *Client) simulatePairing(cancel <-chan struct{}) {
	timer := time.NewTimer(2 * time.Second)
	defer timer.Stop()
	select {
	case <-cancel:
		_ = c.pairingStatus("cancelled", errPairingCancelled.Error())
		return
	case <-timer.C:
	}
	c.mu.Lock()
	pairing := c.state.Pairing
	room := pairing.RoomID
	if room == 0 {
		used := map[int]bool{}
		for _, r := range c.state.Rooms {
			used[r.ID] = true
		}
		for i := 1; i <= 255; i++ {
			if !used[i] {
				room = i
				break
			}
		}
		c.state.Rooms = append(c.state.Rooms, Room{ID: room, Name: pairing.RoomName, Address: "f00001"})
	}
	if pairing.RecoveryAddress != "" {
		found := false
		for _, r := range c.state.Rooms {
			if r.ID == room {
				found = true
			}
		}
		if !found {
			c.state.Rooms = append(c.state.Rooms, Room{ID: room, Name: pairing.RoomName, Address: pairing.RecoveryAddress})
		}
	}
	address := "f00001"
	for i := 1; c.devices[address] != nil; i++ {
		address = fmt.Sprintf("f0%04x", i+1)
	}
	target, actual, valve := 21.0, 20.0, 30
	schedule := [][]Period{{{Until: 1440, Temperature: 21}}}
	for len(schedule) < 7 {
		schedule = append(schedule, append([]Period{}, schedule[0]...))
	}
	for _, peer := range c.state.Devices {
		if peer.RoomID == room && peer.Type <= 3 {
			schedule = cloneWeek(peer.Schedule)
			if peer.Target != nil {
				target = *peer.Target
			}
			break
		}
	}
	if saved := c.recoveryDeviceLocked(pairing.RecoveryAddress); saved != nil {
		address = saved.Address
		schedule = cloneWeek(saved.Schedule)
	}
	device := &Device{Type: 1, Address: address, Serial: "SIM0000001", Name: pairing.Name, RoomID: room, Target: &target, Actual: &actual, Valve: &valve, Valid: true, Mode: "auto", Schedule: schedule, Updated: time.Now().Format(time.RFC3339)}
	if saved := c.recoveryDeviceLocked(pairing.RecoveryAddress); saved != nil {
		device.Serial = saved.Serial
		device.Type = saved.Type
		target = programmedTemperature(device, time.Now(), c.state.CubeTimezone)
	}
	c.devices[address] = device
	c.state.Devices = append(c.state.Devices, device)
	pairing.Device = device
	pairing.RoomID = room
	c.mu.Unlock()
	_ = c.pairingStatus("simulated", "Simulated device added to the selected room. No hardware was contacted.")
}

// RetryPairingSetup resumes only an explicitly requested, previously discovered
// device. It never opens inclusion again and does not run automatically.
func (c *Client) RetryPairingSetup(room int, roomName, name string) error {
	if !c.ioMu.TryLock() {
		return fmt.Errorf("Cube is busy")
	}
	c.mu.Lock()
	p := c.state.Pairing
	if p == nil || p.Device == nil || p.Status != "incomplete" && p.Status != "interrupted" && p.Status != "unverified" || p.CubeSerial != c.state.Serial {
		c.mu.Unlock()
		c.ioMu.Unlock()
		return fmt.Errorf("no incomplete setup for this Cube")
	}
	if !c.state.Connected || c.state.Duty >= 80 || c.pendingWritesLocked() {
		c.mu.Unlock()
		c.ioMu.Unlock()
		return fmt.Errorf("Cube must be connected with radio usage below 80%%")
	}
	// A destination can be corrected only before any setup byte might have been sent.
	if !p.SetupStarted && name != "" {
		if len(name) > 80 || room == 0 && (roomName == "" || len(roomName) > 80) {
			c.mu.Unlock()
			c.ioMu.Unlock()
			return fmt.Errorf("enter valid device and room names")
		}
		valid := room == 0
		for _, existing := range c.state.Rooms {
			if existing.ID == room {
				valid = true
			}
		}
		if !valid {
			c.mu.Unlock()
			c.ioMu.Unlock()
			return fmt.Errorf("destination room is unavailable")
		}
		p.RoomID = room
		p.RoomName = roomName
		p.Name = name
		p.Device.Name = name
	}
	if c.pairingMatchesLocked() {
		c.mu.Unlock()
		defer c.ioMu.Unlock()
		return c.pairingStatus("paired", "Device settings already match Cube readback; saved verification without repeating radio commands.")
	}
	device := *p.Device
	c.mu.Unlock()
	if err := c.pairingStatus("configuring", "Retrying setup for the previously detected device."); err != nil {
		c.ioMu.Unlock()
		return err
	}
	go func() {
		defer c.ioMu.Unlock()
		if c.demo {
			c.mu.Lock()
			device.RoomID = c.state.Pairing.RoomID
			if device.RoomID == 0 {
				for _, r := range c.state.Rooms {
					device.RoomID = max(device.RoomID, r.ID)
				}
				device.RoomID++
				c.state.Pairing.RoomID = device.RoomID
			}
			found := false
			for _, r := range c.state.Rooms {
				if r.ID == device.RoomID {
					found = true
				}
			}
			if !found {
				c.state.Rooms = append(c.state.Rooms, Room{ID: device.RoomID, Name: c.state.Pairing.RoomName, Address: device.Address})
			}
			known := false
			for i, d := range c.state.Devices {
				if d.Address == device.Address {
					c.state.Devices[i] = &device
					known = true
				}
			}
			if !known {
				c.state.Devices = append(c.state.Devices, &device)
			}
			c.devices[device.Address] = &device
			c.state.Pairing.Device = &device
			c.mu.Unlock()
			_ = c.pairingStatus("simulated", "Simulated setup recovered. No hardware was contacted.")
			return
		}
		conn, reader, err := c.dial()
		if err == nil {
			err = c.configurePaired(conn, reader, device)
			conn.Close()
		}
		if err == nil {
			err = c.refreshUnlocked()
		}
		if err != nil {
			_ = c.pairingStatus("incomplete", err.Error())
			return
		}
		c.beginPairingVerification()

	}()
	return nil
}
