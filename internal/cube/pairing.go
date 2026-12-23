package cube

import (
	"bufio"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"maxcontrol/internal/storage"
)

// Pairing records a bounded inclusion session and any incomplete setup. It is
// persisted for diagnosis/recovery, but never automatically replayed on restart.
type Pairing struct {
	RecoveryAddress string  `json:"recoveryAddress,omitempty"`
	SetupStarted    bool    `json:"setupStarted,omitempty"`
	VerifyBy        string  `json:"verifyBy,omitempty"`
	CubeSerial      string  `json:"cubeSerial"`
	ID              string  `json:"id"`
	Status          string  `json:"status"`
	Detail          string  `json:"detail"`
	Until           string  `json:"until"`
	RoomID          int     `json:"roomId"`
	RoomName        string  `json:"roomName,omitempty"`
	Name            string  `json:"name"`
	Device          *Device `json:"device,omitempty"`
}

func (c *Client) pairingActiveLocked() bool {
	return c.state.Pairing != nil && (c.state.Pairing.Status == "listening" || c.state.Pairing.Status == "configuring" || c.state.Pairing.Status == "verifying")
}
func (c *Client) loadPairing() {
	b, err := os.ReadFile(filepath.Join(c.dataDir, "pairing.json"))
	if os.IsNotExist(err) {
		return
	}
	var value Pairing
	if err == nil {
		err = json.Unmarshal(b, &value)
	}
	if err != nil {
		c.state.Pairing = &Pairing{Status: "failed", Detail: "Cannot load pairing record: " + err.Error()}
		c.log("ERROR", "pairing", "Cannot load pairing record: "+err.Error(), "", "")
		return
	}
	if value.ID == "" || len(value.ID) > 128 {
		return
	}
	for _, ch := range value.ID {
		if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '-' || ch == '_') {
			return
		}
	}
	if value.Status == "listening" || value.Status == "configuring" || value.Status == "verifying" {
		value.Status = "interrupted"
		value.Detail = "Pairing was interrupted. Inspect the Cube and logs before retrying setup."
	}
	c.state.Pairing = &value
}
func (c *Client) pairingStatus(status, detail string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.state.Pairing.Status = status
	c.state.Pairing.Detail = detail
	err := storage.WriteJSON(filepath.Join(c.dataDir, "pairing.json"), c.state.Pairing)
	if err != nil {
		c.state.Pairing.Status = "failed"
		if c.state.Pairing.Device != nil {
			c.state.Pairing.Status = "incomplete"
		}
		c.state.Pairing.Detail = "Cannot save pairing progress: " + err.Error()
	}
	level := "INFO"
	if status == "failed" || status == "incomplete" || err != nil {
		level = "ERROR"
	}
	address := ""
	if c.state.Pairing.Device != nil {
		address = c.state.Pairing.Device.Address
	}
	c.log(level, "pairing", c.state.Pairing.Detail, address, c.state.Pairing.ID)
	return err
}

// StartPairing reserves the transport before accepting the request. Pairing and
// normal commands cannot overlap; the native 60-second timer also bounds it if
// the app or TCP connection disappears. Starting again is always explicit.
func (c *Client) StartPairing(room int, roomName, name string) (*Pairing, error) {
	return c.startPairing(room, roomName, name, "")
}

func (c *Client) startPairing(room int, roomName, name, recoveryAddress string) (*Pairing, error) {
	if len(strings.TrimSpace(name)) < 1 || len(name) > 80 {
		return nil, fmt.Errorf("enter a device name of 1–80 characters")
	}
	roomName = strings.TrimSpace(roomName)
	if room == 0 && (roomName == "" || len(roomName) > 80) {
		return nil, fmt.Errorf("enter a new room name of 1–80 characters")
	}
	if !c.ioMu.TryLock() {
		return nil, fmt.Errorf("Cube is busy; wait for its current read or write")
	}
	c.mu.Lock()
	fail := func(err error) (*Pairing, error) { c.mu.Unlock(); c.ioMu.Unlock(); return nil, err }
	if !c.state.Connected {
		return fail(fmt.Errorf("Cube is offline"))
	}
	if recoveryAddress != "" {
		if c.backup == nil || c.backup.Serial != c.state.Serial {
			return fail(fmt.Errorf("no matching recovery backup"))
		}
		matched := false
		for _, d := range c.backup.Devices {
			if d.Address == recoveryAddress && d.Name == name && d.RoomID == room {
				matched = true
			}
		}
		if !matched || c.devices[recoveryAddress] != nil {
			return fail(fmt.Errorf("recovery device is unavailable or already paired"))
		}
		for _, r := range c.state.Rooms {
			if r.ID == room && r.Name != roomName {
				return fail(fmt.Errorf("saved room ID is now used by another room"))
			}
		}
	}
	if c.state.Duty >= 80 {
		return fail(fmt.Errorf("pairing needs spare radio allowance; wait until usage is below 80%%"))
	}
	if c.pendingWritesLocked() {
		return fail(fmt.Errorf("wait for pending command verification before pairing"))
	}

	if c.pairingActiveLocked() {
		return fail(fmt.Errorf("pairing is already active"))
	}
	if previous := c.state.Pairing; previous != nil && previous.Device != nil && (previous.Status == "incomplete" || previous.Status == "interrupted" || previous.Status == "unverified") {
		return fail(fmt.Errorf("finish the incomplete device setup before starting another pairing"))
	}
	found := false
	for _, existing := range c.state.Rooms {
		if existing.ID == room {
			found = true
		}
		if room == 0 && strings.EqualFold(existing.Name, roomName) {
			return fail(fmt.Errorf("a room with this name already exists"))
		}
	}
	if room != 0 && !found && recoveryAddress == "" {
		return fail(fmt.Errorf("choose an existing room or create a new one"))
	}
	if len(c.state.Devices) >= 50 {
		return fail(fmt.Errorf("Cube already has 50 devices"))
	}
	if !c.demo && c.state.ConfigurationWarning == "" && (len(c.meta) == 0 || len(c.meta[0]) < 2 || c.meta[0][0] != 0x56 || c.meta[0][1] != 0x02) {
		return fail(fmt.Errorf("pairing requires recognised Cube metadata"))
	}
	cancel := make(chan struct{})
	c.pairingCancel = cancel
	c.state.Pairing = &Pairing{ID: rand.Text(), CubeSerial: c.state.Serial, Status: "listening", Detail: "Put one new device into pairing mode. Listening for 60 seconds.", Until: time.Now().Add(c.pairingWindow).Format(time.RFC3339), RoomID: room, RoomName: roomName, Name: strings.TrimSpace(name)}
	c.state.Pairing.RecoveryAddress = recoveryAddress
	copy := *c.state.Pairing
	c.mu.Unlock()
	if err := c.pairingStatus("listening", copy.Detail); err != nil {
		c.ioMu.Unlock()
		return nil, err
	}
	go c.runPairing(cancel)
	return &copy, nil
}

// CancelPairing stops only the listening phase. Once setup starts, each bounded
// command completes or reports an incomplete result rather than hiding a partial write.
func (c *Client) CancelPairing() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.state.Pairing == nil || c.state.Pairing.Status != "listening" {
		return fmt.Errorf("pairing is not listening")
	}
	if c.pairingCancel != nil {
		close(c.pairingCancel)
		c.pairingCancel = nil
	}
	return nil
}

func (c *Client) runPairing(cancel <-chan struct{}) {
	defer c.ioMu.Unlock()
	if c.demo {
		c.simulatePairing(cancel)
		return
	}
	conn, reader, err := c.dial()
	if err != nil {
		c.setError(err)
		_ = c.pairingStatus("failed", err.Error())
		return
	}
	defer conn.Close()
	c.mu.Lock()
	raw := strings.Join(c.raw, "\r\n") + "\r\n"
	id := c.state.Pairing.ID
	c.mu.Unlock()
	if err = os.MkdirAll(filepath.Join(c.dataDir, "backups"), 0700); err == nil {
		err = os.WriteFile(filepath.Join(c.dataDir, "backups", "pairing-"+id+".txt"), []byte(raw), 0600)
	}
	if err != nil {
		_ = c.pairingStatus("failed", "Cannot save pre-pairing backup: "+err.Error())
		return
	}
	_ = conn.SetWriteDeadline(time.Now().Add(4 * time.Second))
	if _, err = conn.Write([]byte("n:003c\r\n")); err != nil {
		_ = c.pairingStatus("failed", err.Error())
		return
	}
	// Always stop inclusion before releasing the connection, including on errors.
	defer func() {
		_ = conn.SetWriteDeadline(time.Now().Add(time.Second))
		_, _ = conn.Write([]byte("x:\r\nq:\r\n"))
	}()
	device, err := c.awaitPairing(conn, reader, cancel)
	if err != nil {
		status := "failed"
		if errors.Is(err, errPairingCancelled) {
			status = "cancelled"
		}
		if errors.Is(err, errPairingTimeout) {
			status = "not-found"
		}
		_ = c.pairingStatus(status, err.Error())
		return
	}
	c.mu.Lock()
	if c.state.Pairing.RecoveryAddress != "" {
		expected := c.recoveryDeviceLocked(c.state.Pairing.RecoveryAddress)
		if expected == nil || device.Address != expected.Address || device.Serial != expected.Serial || device.Type != expected.Type {
			c.mu.Unlock()
			_ = c.pairingStatus("failed", "A different device entered pairing mode. No device setup was sent; try the selected valve again.")
			return
		}
	}
	select {
	case <-cancel:
		c.mu.Unlock()
		_ = c.pairingStatus("cancelled", errPairingCancelled.Error())
		return
	default:
	}
	if _, known := c.devices[device.Address]; known {
		c.mu.Unlock()
		_ = c.pairingStatus("failed", "This device is already configured; no existing room was changed.")
		return
	}
	device.Name = c.state.Pairing.Name
	c.state.Pairing.Device = &device
	c.state.Pairing.Status = "configuring"
	c.mu.Unlock()
	if err = c.pairingStatus("configuring", "Device found. Assigning its room and linking room members."); err != nil {
		return
	}
	// x may reply with N or A. The following command reader waits for its own
	// response type, so an inclusion reply cannot be mistaken for an S acknowledgement.
	// Detection may take the full minute, beyond the initial inclusion deadline.
	_ = conn.SetWriteDeadline(time.Now().Add(4 * time.Second))
	_, err = conn.Write([]byte("x:\r\n"))
	if err == nil {
		err = c.configurePaired(conn, reader, device)
	}
	if err != nil {
		_ = c.pairingStatus("incomplete", "Device was detected but setup is incomplete: "+err.Error()+". Inspect Logs before retrying.")
		return
	}
	conn.Close()
	if err = c.refreshUnlocked(); err != nil {
		_ = c.pairingStatus("incomplete", "Setup sent; cannot verify Cube metadata: "+err.Error())
		return
	}
	c.beginPairingVerification()
}

var errPairingCancelled = errors.New("Pairing cancelled; no device setup was started.")
var errPairingTimeout = errors.New("No new device was found during the pairing window.")

func (c *Client) awaitPairing(conn net.Conn, reader *bufio.Reader, cancel <-chan struct{}) (Device, error) {
	deadline := time.Now().Add(c.pairingWindow)
	partial := ""
	for time.Now().Before(deadline) {
		select {
		case <-cancel:
			return Device{}, errPairingCancelled
		default:
		}
		_ = conn.SetReadDeadline(minTime(deadline, time.Now().Add(250*time.Millisecond)))
		fragment, err := pairingLine(reader)
		partial += fragment
		if len(partial) > 65536 {
			return Device{}, fmt.Errorf("pairing response exceeds frame limit")
		}
		if err != nil {
			if timeout, ok := err.(net.Error); ok && timeout.Timeout() {
				continue
			}
			return Device{}, err
		}
		line := strings.TrimSpace(partial)
		partial = ""
		if strings.HasPrefix(line, "N:") {
			if line == "N:" {
				continue
			}
			return pairingDevice(line)
		}
		if err = c.ingest(line); err != nil {
			return Device{}, err
		}
	}
	return Device{}, errPairingTimeout
}
func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// pairingCommand consumes only the response belonging to this command. The
// normal read helper intentionally also accepts A and is unsuitable after n/x.
func (c *Client) pairingCommand(conn net.Conn, reader *bufio.Reader, wire, expected string) error {
	_ = conn.SetWriteDeadline(time.Now().Add(4 * time.Second))
	if _, err := conn.Write([]byte(wire)); err != nil {
		return err
	}
	_ = conn.SetReadDeadline(time.Now().Add(4 * time.Second))
	for count := 0; count < 100; count++ {
		line, err := pairingLine(reader)
		if err != nil {
			return err
		}
		if len(line) > 65536 {
			return fmt.Errorf("response exceeds frame limit")
		}
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, expected) {
			if expected == "S:" {
				parts := strings.Split(line[2:], ",")
				if len(parts) < 2 || parts[1] != "0" {
					return fmt.Errorf("Cube rejected setup command: %s", line)
				}
			}
			return c.ingest(line)
		}
		if err = c.ingest(line); err != nil {
			return err
		}
	}
	return fmt.Errorf("too many unrelated responses during pairing")
}

// pairingLine keeps even malformed, unterminated frames within the reader's
// fixed buffer. ReadString would allocate unboundedly before seeing a newline.
func pairingLine(reader *bufio.Reader) (string, error) {
	data, err := reader.ReadSlice('\n')
	if err == bufio.ErrBufferFull {
		return "", fmt.Errorf("pairing response exceeds frame limit")
	}
	return string(data), err
}
