package cube

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"maxcontrol/internal/storage"
)

// Settings contains app configuration, never device credentials or room names.
type Settings struct {
	TimezoneOverride string `json:"timezoneOverride"`
	ConnectionMode   string `json:"connectionMode,omitempty"`
	Address          string `json:"address,omitempty"`
	CubeSerial       string `json:"cubeSerial,omitempty"`
}

func normalizeAddress(address string) (string, error) {
	address = strings.TrimSpace(address)
	if net.ParseIP(address) != nil {
		return net.JoinHostPort(address, "62910"), nil
	}
	host, port, e := net.SplitHostPort(address)
	if e != nil {
		if strings.ContainsAny(address, ":/\\ \t\r\n") {
			return "", fmt.Errorf("enter a hostname or IP, optionally with :62910")
		}
		host, port = address, "62910"
	}
	n, e := strconv.Atoi(port)
	if host == "" || e != nil || n < 1 || n > 65535 {
		return "", fmt.Errorf("enter a host and port between 1 and 65535")
	}
	for _, ch := range host {
		if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || strings.ContainsRune(".-:_", ch)) {
			return "", fmt.Errorf("invalid host")
		}
	}
	return net.JoinHostPort(host, port), nil
}

func (c *Client) loadSettings() {
	c.settings = Settings{ConnectionMode: c.state.ConnectionMode, Address: c.state.Address}
	b, e := os.ReadFile(filepath.Join(c.dataDir, "settings.json"))
	if os.IsNotExist(e) {
		return
	}
	if e == nil {
		e = json.Unmarshal(b, &c.settings)
	}
	if e == nil && c.settings.TimezoneOverride != "" {
		_, e = time.LoadLocation(c.settings.TimezoneOverride)
	}
	if e == nil && c.settings.ConnectionMode == "manual" {
		c.settings.Address, e = normalizeAddress(c.settings.Address)
	}
	if e == nil && c.settings.ConnectionMode != "auto" && c.settings.ConnectionMode != "manual" {
		e = fmt.Errorf("invalid connection mode")
	}
	if e != nil {
		c.state.SettingsError = "Cannot load settings: " + e.Error()
		return
	}
	c.state.ConnectionMode = c.settings.ConnectionMode
	c.state.Address = c.settings.Address
	c.state.ExpectedSerial = c.settings.CubeSerial
	c.timezoneOverride = c.settings.TimezoneOverride
	c.state.TimezoneOverride = c.settings.TimezoneOverride
	if c.timezoneOverride != "" {
		c.state.CubeTimezone = c.timezoneOverride
	}
}

func (c *Client) saveSettingsLocked(settings Settings) error {
	if e := storage.WriteJSON(filepath.Join(c.dataDir, "settings.json"), settings); e != nil {
		c.state.SettingsError = e.Error()
		return e
	}
	c.settings = settings
	c.state.SettingsError = ""
	return nil
}

// SaveTimezoneOverride changes local interpretation, not the hardware clock.
func (c *Client) SaveTimezoneOverride(zone string) error {
	if zone != "" {
		if _, e := time.LoadLocation(zone); e != nil {
			return fmt.Errorf("unknown IANA timezone")
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	settings := c.settings
	settings.TimezoneOverride = zone
	if e := c.saveSettingsLocked(settings); e != nil {
		return e
	}
	c.timezoneOverride = zone
	c.state.TimezoneOverride = zone
	c.state.CubeTimezone = c.state.DetectedTimezone
	if zone != "" {
		c.state.CubeTimezone = zone
	}
	c.log("INFO", "settings", "App timezone override saved: "+zone, "", "")
	return nil
}

// SaveConnection waits for no radio work: room addresses from one Cube must
// never be reused to dispatch queued commands to a different physical Cube.
func (c *Client) SaveConnection(mode, address, serial string) error {
	return c.saveConnection(mode, address, serial, nil)
}

// Configuration returns only user settings, excluding observations and commands.
func (c *Client) Configuration() Settings {
	c.mu.Lock()
	defer c.mu.Unlock()
	settings := c.settings
	if settings.CubeSerial == "" {
		settings.CubeSerial = c.state.Serial
	}
	return settings
}

// RestoreSettings validates a complete configuration before one atomic file write.
// It never submits radio commands or changes the Cube's own clock/network settings.
func (c *Client) RestoreSettings(settings Settings) error {
	if settings.TimezoneOverride != "" {
		if _, err := time.LoadLocation(settings.TimezoneOverride); err != nil {
			return fmt.Errorf("unknown IANA timezone")
		}
	}
	return c.saveConnection(settings.ConnectionMode, settings.Address, settings.CubeSerial, &settings.TimezoneOverride)
}

func (c *Client) saveConnection(mode, address, serial string, override *string) error {
	if mode != "auto" && mode != "manual" {
		return fmt.Errorf("choose automatic discovery or manual address")
	}
	if mode == "manual" {
		var e error
		address, e = normalizeAddress(address)
		if e != nil {
			return e
		}
	} else if address != "" {
		var e error
		address, e = normalizeAddress(address)
		if e != nil {
			return e
		}
	}
	if serial != "" && !(c.demo && serial == "SIMULATOR") {
		if _, e := discoveryRequest(serial, 'I'); e != nil {
			return e
		}
	}
	if !c.ioMu.TryLock() {
		return fmt.Errorf("Cube is busy; wait for the current read or write to finish")
	}
	defer c.ioMu.Unlock()
	c.closeSession()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pendingWritesLocked() {
		return fmt.Errorf("wait for pending command verification before changing the connection")
	}
	if c.pairingActiveLocked() {
		return fmt.Errorf("wait for device pairing to finish before changing the connection")
	}

	if serial == "" {
		serial = c.state.Serial
	}
	if c.settings.CubeSerial != "" && serial != c.settings.CubeSerial {
		return fmt.Errorf("this installation is bound to Cube %s; use a separate data directory for another Cube", c.settings.CubeSerial)
	}
	if mode == "auto" && address == "" {
		address = c.state.Address
	}
	settings := c.settings
	settings.ConnectionMode = mode
	settings.Address = address
	settings.CubeSerial = serial
	if override != nil {
		settings.TimezoneOverride = *override
	}
	if e := c.saveSettingsLocked(settings); e != nil {
		return e
	}
	c.state.ConnectionMode = mode
	c.state.Address = address
	c.state.ExpectedSerial = serial
	if override != nil {
		c.timezoneOverride = *override
		c.state.TimezoneOverride = *override
		c.state.CubeTimezone = c.state.DetectedTimezone
		if *override != "" {
			c.state.CubeTimezone = *override
		}
	}
	if !c.demo {
		c.state.Connected = false
		c.state.Error = "Connection settings changed; reconnecting"
	}
	select {
	case c.refreshRequests <- struct{}{}:
	default:
	}
	return nil
}

// SubmitTimezone queues a supported native clock/DST update for readback verification.
func (c *Client) SubmitTimezone(zone string) (*Operation, error) {
	if _, e := CubeClock(zone, time.Now()); e != nil {
		return nil, e
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pairingActiveLocked() {
		return nil, fmt.Errorf("wait for device pairing to finish")
	}
	if !c.state.Connected {
		return nil, fmt.Errorf("Cube is offline")
	}
	if c.timezoneOverride != "" {
		return nil, fmt.Errorf("clear the app timezone override before changing the Cube clock")
	}
	return c.enqueueLocked(&Operation{ID: rand.Text(), Serial: c.state.Serial, Kind: "cube-timezone", Status: "queued", At: time.Now().Format(time.RFC3339), Timezone: zone})
}
