package cube

import (
	"path/filepath"
	"reflect"
	"time"

	"maxcontrol/internal/storage"
)

func (c *Client) beginPairingVerification() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.state.Pairing.Status = "verifying"
	c.state.Pairing.VerifyBy = time.Now().Add(2 * time.Minute).Format(time.RFC3339)
	c.state.Pairing.Detail = "Setup accepted; waiting for device/room readback."
	c.reconcilePairingLocked(time.Now())
	if err := storage.WriteJSON(filepath.Join(c.dataDir, "pairing.json"), c.state.Pairing); err != nil {
		c.state.Pairing.Status = "incomplete"
		c.state.Pairing.Detail = "Cannot save pairing verification: " + err.Error()
		c.log("ERROR", "pairing", c.state.Pairing.Detail, "", c.state.Pairing.ID)
	}
}

// reconcilePairingLocked runs during normal polling after the exclusive setup
// session. Metadata alone cannot confirm the new valve's programme or target.
func (c *Client) reconcilePairingLocked(now time.Time) {
	p := c.state.Pairing
	if p == nil || p.Status != "verifying" || p.Device == nil {
		return
	}
	expected := p.Device
	matches := c.pairingMatchesLocked()
	if matches {
		p.Status = "paired"
		p.Detail = "Device and room settings match Cube readback. Check its status in Rooms."
	} else {
		until, err := time.Parse(time.RFC3339, p.VerifyBy)
		if err == nil && now.Before(until) {
			return
		}
		p.Status = "unverified"
		p.Detail = "Cube has not confirmed the complete device setup. Inspect Logs before retrying."
	}
	if err := storage.WriteJSON(filepath.Join(c.dataDir, "pairing.json"), p); err != nil {
		p.Status = "incomplete"
		p.Detail = "Cannot save pairing verification: " + err.Error()
	}
	level := "INFO"
	if p.Status != "paired" {
		level = "ERROR"
	}
	c.log(level, "pairing", p.Detail, expected.Address, p.ID)
}

// pairingMatchesLocked checks identity and every setting this setup requested.
func (c *Client) pairingMatchesLocked() bool {
	p := c.state.Pairing
	if p == nil || p.Device == nil {
		return false
	}
	expected := p.Device
	actual := c.devices[expected.Address]
	if actual == nil || actual.RoomID != expected.RoomID || actual.Type != expected.Type || actual.Serial != expected.Serial || actual.Name != expected.Name {
		return false
	}
	if actual.DeviceError || actual.LinkError {
		return false
	}
	if len(expected.Schedule) > 0 && !reflect.DeepEqual(actual.Schedule, expected.Schedule) {
		return false
	}
	if expected.Mode != "" && (!actual.Valid || actual.Mode != expected.Mode) {
		return false
	}
	if expected.Target != nil && (!actual.Valid || actual.Target == nil || *actual.Target != *expected.Target || actual.Mode != expected.Mode) {
		return false
	}
	return true
}
