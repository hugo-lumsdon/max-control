// Recovery never treats a backup as live state. Automatic repair writes only
// verified room metadata; lost device links require explicit guided pairing.
package cube

import (
	"fmt"
	"reflect"
	"time"

	"maxcontrol/internal/storage"
)

// Recovery is browser-safe progress. Device addresses identify the valve to
// pair; temperature measurements and transient overrides are never restored.
type Recovery struct {
	Status   string           `json:"status"`
	Detail   string           `json:"detail"`
	BackupAt string           `json:"backupAt,omitempty"`
	Devices  []RecoveryDevice `json:"devices,omitempty"`
}
type RecoveryDevice struct {
	Address string `json:"address"`
	Serial  string `json:"serial"`
	Name    string `json:"name"`
	Room    string `json:"room"`
	Present bool   `json:"present"`
	Paired  bool   `json:"paired"`
}

func (c *Client) updateRecoveryLocked(status, detail string) {
	if c.state.Recovery == nil || c.state.Recovery.Status != status || c.state.Recovery.Detail != detail {
		level := "INFO"
		if status == "needs-pairing" {
			level = "WARN"
		}
		if status == "backup-error" || status == "blocked" || status == "uncertain" {
			level = "ERROR"
		}
		c.log(level, "recovery", detail, "", "")
	}
	r := &Recovery{Status: status, Detail: detail}
	if c.backup != nil {
		r.BackupAt = c.backup.At
		for _, d := range c.backup.Devices {
			room := ""
			for _, v := range c.backup.Rooms {
				if v.ID == d.RoomID {
					room = v.Name
				}
			}
			current := c.devices[d.Address]
			present := current != nil && current.Serial == d.Serial && current.RoomID == d.RoomID && (d.Type > 3 || reflect.DeepEqual(current.Schedule, d.Schedule))
			paired := current != nil && current.Serial == d.Serial && current.RoomID == d.RoomID
			r.Devices = append(r.Devices, RecoveryDevice{d.Address, d.Serial, d.Name, room, present, paired})
		}
	}
	c.state.Recovery = r
}

// observeConfiguration runs only under ioMu after a complete successful read.
// Configuration shrinkage freezes the last healthy backup during staged repair.
func (c *Client) observeConfiguration() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.demo {
		return
	}
	if c.state.ConfigurationWarning != "" {
		c.emptyReads++
		if c.emptyReads > 1 {
			return
		}
		c.updateRecoveryLocked("needs-pairing", "Cube returned no device list. Checking surviving device records before considering metadata repair.")
		if c.backup == nil {
			c.updateRecoveryLocked("unavailable", "No healthy backup is available. Pair devices manually in Settings → Devices.")
		}
		if c.recoveryAttempted {
			c.updateRecoveryLocked("uncertain", "A metadata repair was already attempted without confirmed readback. Automatic retry is blocked; inspect Logs before guided recovery.")
		}
		return
	}
	c.emptyReads = 0
	if !c.metaComplete {
		return
	}
	if c.recoveryAttempted && c.backup != nil {
		matches := reflect.DeepEqual(c.state.Rooms, c.backup.Rooms)
		for _, d := range c.backup.Devices {
			v := c.devices[d.Address]
			if v == nil || v.Serial != d.Serial || v.RoomID != d.RoomID || v.Name != d.Name {
				matches = false
			}
		}
		if !matches {
			c.updateRecoveryLocked("uncertain", "Metadata repair did not match saved rooms and device identities; automatic retry is blocked.")
			return
		}
	}
	if c.backup != nil {
		for _, d := range c.backup.Devices {
			v := c.devices[d.Address]
			if v == nil || v.Serial != d.Serial {
				c.updateRecoveryLocked("needs-pairing", "Some backed-up devices are missing. Re-pair them one at a time; the healthy backup is preserved.")
				return
			}
		}
	}
	if len(c.devices) == 0 || c.pendingWritesLocked() || c.pairingActiveLocked() {
		return
	}
	b := &CubeBackup{Version: 1, Serial: c.state.Serial, At: time.Now().UTC().Format(time.RFC3339Nano), Rooms: append([]Room{}, c.state.Rooms...)}
	for _, d := range c.state.Devices {
		b.Devices = append(b.Devices, BackupDevice{d.Address, d.Serial, d.Name, d.Type, d.RoomID, append([]byte(nil), c.observedConfig[d.Address]...), cloneWeek(d.Schedule)})
	}
	if e := validateCubeBackup(b, c.state.ExpectedSerial); e != nil {
		return
	}
	if c.backup == nil || !reflect.DeepEqual(b.Rooms, c.backup.Rooms) || !reflect.DeepEqual(b.Devices, c.backup.Devices) {
		if c.backup != nil {
			if e := storage.WriteJSON(c.recoveryPath("previous.json"), c.backup); e != nil {
				c.updateRecoveryLocked("backup-error", e.Error())
				return
			}
		}
		if e := storage.WriteJSON(c.recoveryPath("healthy.json"), b); e != nil {
			c.updateRecoveryLocked("backup-error", e.Error())
			return
		}
		c.backup = b
	}
	if c.recoveryAttempted {
		if e := storage.WriteJSON(c.recoveryPath("attempt.json"), map[string]bool{"attempted": false}); e != nil {
			c.updateRecoveryLocked("backup-error", e.Error())
			return
		}
		c.recoveryAttempted = false
	}
	c.updateRecoveryLocked("ready", "Healthy configuration is backed up locally.")
}

// recoverMetadataUnlocked writes only room metadata, only when every saved
// device still has matching C: identity and an L: record on this same session.
// The durable attempt marker prevents uncertain writes replaying after restart.
func (c *Client) recoverMetadataUnlocked() error {
	c.mu.Lock()
	if c.state.ConfigurationWarning == "" || c.emptyReads < 2 || c.backup == nil || c.recoveryAttempted || c.pendingWritesLocked() || c.pairingActiveLocked() {
		c.mu.Unlock()
		return nil
	}
	b := c.backup
	if e := validateCubeBackup(b, c.state.Serial); e != nil {
		c.updateRecoveryLocked("blocked", e.Error())
		c.mu.Unlock()
		return nil
	}
	if len(c.observedLive) != len(b.Devices) {
		c.updateRecoveryLocked("needs-pairing", "Device links are missing. Use guided re-pairing; metadata alone cannot restore control.")
		c.mu.Unlock()
		return nil
	}
	devices := []Device{}
	for _, d := range b.Devices {
		cfg := c.observedConfig[d.Address]
		if len(cfg) < 18 || string(cfg[8:18]) != d.Serial || int(cfg[4]) != d.Type || int(cfg[5]) != d.RoomID || addr(cfg[1:4]) != d.Address || !c.observedLive[d.Address] {
			c.updateRecoveryLocked("needs-pairing", "Device identities cannot be verified. Use guided re-pairing.")
			c.mu.Unlock()
			return nil
		}
		devices = append(devices, Device{Address: d.Address, Serial: d.Serial, Name: d.Name, Type: d.Type, RoomID: d.RoomID})
	}
	commands, e := metadataCommands(b.Rooms, devices)
	if e != nil {
		c.mu.Unlock()
		return e
	}
	if e = storage.WriteJSON(c.recoveryPath("attempt.json"), map[string]bool{"attempted": true}); e != nil {
		c.updateRecoveryLocked("backup-error", "Repair blocked: "+e.Error())
		c.mu.Unlock()
		return nil
	}
	c.recoveryAttempted = true
	c.updateRecoveryLocked("repairing", "Restoring room metadata; heating settings and device links are untouched.")
	c.mu.Unlock()
	for _, wire := range commands {
		if e = c.pairingCommand(c.session, c.sessionReader, wire, "A:"); e != nil {
			c.mu.Lock()
			c.updateRecoveryLocked("uncertain", "Metadata repair was not confirmed; automatic retry is blocked. Inspect Logs.")
			c.mu.Unlock()
			c.closeSession()
			return e
		}
	}
	// Fresh greeting proves the restored metadata is held by the Cube.
	c.closeSession()
	conn, r, e := c.dial()
	if e != nil {
		return e
	}
	c.keepSession(conn, r)
	c.mu.Lock()
	if c.state.ConfigurationWarning != "" {
		c.updateRecoveryLocked("uncertain", "Cube did not confirm restored metadata; automatic retry is blocked.")
	}
	c.mu.Unlock()
	return nil
}

func (c *Client) recoveryDeviceLocked(address string) *BackupDevice {
	if c.backup != nil {
		for i := range c.backup.Devices {
			if c.backup.Devices[i].Address == address {
				return &c.backup.Devices[i]
			}
		}
	}
	return nil
}

// StartRecoveryPairing is explicit: the user selects a saved valve and presses
// its pairing button. Identity is checked before any device setup is sent.
func (c *Client) StartRecoveryPairing(address string) (*Pairing, error) {
	c.mu.Lock()
	saved := c.recoveryDeviceLocked(address)
	if saved == nil {
		c.mu.Unlock()
		return nil, fmt.Errorf("no saved device with this address")
	}
	d := *saved
	roomName := ""
	for _, r := range c.backup.Rooms {
		if r.ID == d.RoomID {
			roomName = r.Name
		}
	}
	c.mu.Unlock()
	if roomName == "" {
		return nil, fmt.Errorf("saved room is unavailable")
	}
	return c.startPairing(d.RoomID, roomName, d.Name, address)
}

// RestoreRecoveryProgramme is a normal journalled write, never an automatic
// temperature override. It is offered for a valve already identified by the Cube.
func (c *Client) RestoreRecoveryProgramme(address string) (*Operation, error) {
	c.mu.Lock()
	d := c.recoveryDeviceLocked(address)
	v := c.devices[address]
	if d == nil || v == nil || v.Serial != d.Serial || v.RoomID != d.RoomID || d.Type > 3 {
		c.mu.Unlock()
		return nil, fmt.Errorf("saved thermostat identity or room does not match")
	}
	week := cloneWeek(d.Schedule)
	c.mu.Unlock()
	return c.Submit(address, "schedule", 0, "", week)
}
