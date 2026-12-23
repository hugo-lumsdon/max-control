// TCP transport owns deadlines, initial-frame collection and serialized polling.
package cube

import (
	"bufio"
	"fmt"
	"net"
	"strings"
	"time"
)

// read collects complete frames with an overall deadline and a short post-response quiet window.
func (c *Client) read(conn net.Conn, reader *bufio.Reader, initial bool) (string, error) {
	return c.readFrames(conn, reader, initial, false)
}

func (c *Client) readFrames(conn net.Conn, reader *bufio.Reader, initial, requireHeader bool) (string, error) {
	deadline := time.Now().Add(4 * time.Second)
	_ = conn.SetReadDeadline(deadline)
	lines := []string{}
	result := ""
	saw := false
	sawHeader := false
	for {
		lineBytes, e := reader.ReadSlice('\n')
		line := string(lineBytes)
		if e != nil {
			if e == bufio.ErrBufferFull {
				return "", fmt.Errorf("Cube response exceeds the frame size limit")
			}
			if ne, ok := e.(net.Error); ok && ne.Timeout() && saw {
				break
			}
			return "", e
		}
		line = strings.TrimSpace(line)
		lines = append(lines, line)
		if len(line) >= 2 {
			c.log("DEBUG", "protocol", fmt.Sprintf("Received %s (%d bytes)", line[:2], len(line)), "", "")
		}
		if e := c.ingest(line); e != nil {
			return "", e
		}
		if strings.HasPrefix(line, "H:") {
			sawHeader = true
		}
		if strings.HasPrefix(line, "S:") || line == "A:" {
			result = line
		}
		if (initial && strings.HasPrefix(line, "L:")) || (!initial && result != "") {
			saw = true
			quietDeadline := time.Now().Add(300 * time.Millisecond)
			if quietDeadline.After(deadline) {
				quietDeadline = deadline
			}
			_ = conn.SetReadDeadline(quietDeadline)
		}
	}
	if initial {
		if requireHeader && !sawHeader {
			return "", fmt.Errorf("Cube greeting omitted its identity")
		}
		if c.metaExpected > 0 && !c.metaComplete {
			return "", fmt.Errorf("incomplete Cube metadata")
		}
		c.mu.Lock()
		// Live-only polls must not replace the complete pre-write snapshot.
		if len(lines) > 0 && strings.HasPrefix(lines[0], "H:") {
			c.raw = lines
		}
		c.state.Connected = true
		c.state.Error = ""
		c.state.LastSync = time.Now().Format(time.RFC3339)
		valid := 0
		for _, d := range c.devices {
			if d.Valid {
				valid++
			}
		}
		c.log("INFO", "poll", fmt.Sprintf("Read %d rooms, %d devices (%d valid). Radio allowance used: %d%%", len(c.state.Rooms), len(c.devices), valid, c.state.Duty), "", "")
		c.reconcileLocked(time.Now())
		c.mu.Unlock()
		c.observeConfiguration()
	}
	return result, nil
}

// dial opens a session and consumes the Cube greeting before returning a usable transport.
func (c *Client) dial() (net.Conn, *bufio.Reader, error) {
	// Explicit write/pairing sessions need a full greeting. Ordinary polls
	// bypass dial while their existing session remains usable.
	c.closeSession()
	c.observedConfig = map[string][]byte{}
	c.observedLive = map[string]bool{}
	c.metaExpected = 0
	c.metaComplete = false
	c.mu.Lock()
	c.state.LastAttempt = time.Now().Format(time.RFC3339)
	c.mu.Unlock()
	c.mu.Lock()
	address, automatic := c.state.Address, c.state.ConnectionMode == "auto"
	settingsError := c.state.SettingsError
	c.mu.Unlock()
	if settingsError != "" {
		return nil, nil, fmt.Errorf("settings unavailable: %s", settingsError)
	}
	if automatic && address == "" {
		var e error
		address, e = c.discoveredAddress()
		if e != nil {
			return nil, nil, e
		}
	}
	c.log("DEBUG", "connection", "Connecting to "+address, "", "")
	conn, e := net.DialTimeout("tcp", address, 4*time.Second)
	if e != nil && automatic {
		address, e = c.discoveredAddress()
		if e == nil {
			conn, e = net.DialTimeout("tcp", address, 4*time.Second)
		}
	}
	if e != nil {
		return nil, nil, e
	}
	r := bufio.NewReaderSize(conn, 128*1024)
	if _, e = c.readFrames(conn, r, true, true); e != nil {
		c.log("ERROR", "protocol", "Failed reading Cube response: "+e.Error(), "", "")
		conn.Close()
		return nil, nil, e
	}
	return conn, r, nil
}

func (c *Client) refresh() error {
	c.ioMu.Lock()
	defer c.ioMu.Unlock()
	return c.refreshUnlocked()
}

// refreshUnlocked requires ioMu; callers may already own a command session.
func (c *Client) refreshUnlocked() error {
	if c.session == nil {
		conn, reader, e := c.dial()
		if e != nil {
			return e
		}
		c.keepSession(conn, reader)
	} else {
		_ = c.session.SetWriteDeadline(time.Now().Add(4 * time.Second))
		if _, e := c.session.Write([]byte("l:\r\n")); e != nil {
			c.closeSession()
			return e
		}
		if _, e := c.read(c.session, c.sessionReader, true); e != nil {
			c.closeSession()
			return e
		}
		// l: does not include metadata. A changed live inventory warrants one
		// fresh greeting, so firmware-side loss cannot hide behind old rooms.
		c.mu.Lock()
		matches := len(c.observedLive) == len(c.devices)
		for address := range c.devices {
			if !c.observedLive[address] {
				matches = false
			}
		}
		c.mu.Unlock()
		if matches {
			c.inventoryProbed = false
		} else if !c.inventoryProbed {
			c.inventoryProbed = true
			conn, reader, e := c.dial()
			if e != nil {
				return e
			}
			c.keepSession(conn, reader)
		}
	}
	return c.recoverMetadataUnlocked()
}

// closeSession requires ioMu. Lost reads are retried on the next worker tick;
// commands with a lost acknowledgement are never replayed here.
func (c *Client) closeSession() {
	if c.session != nil {
		_ = c.session.Close()
	}
	c.session, c.sessionReader = nil, nil
	c.mu.Lock()
	c.state.PersistentConnection = false
	c.mu.Unlock()
}

func (c *Client) keepSession(conn net.Conn, reader *bufio.Reader) {
	c.session, c.sessionReader = conn, reader
	c.mu.Lock()
	c.state.PersistentConnection = true
	c.mu.Unlock()
}
