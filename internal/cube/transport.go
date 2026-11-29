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
	deadline := time.Now().Add(4 * time.Second)
	_ = conn.SetReadDeadline(deadline)
	lines := []string{}
	result := ""
	saw := false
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
		c.mu.Lock()
		c.raw = lines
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
	}
	return result, nil
}

// dial opens a session and consumes the Cube greeting before returning a usable transport.
func (c *Client) dial() (net.Conn, *bufio.Reader, error) {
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
	if _, e = c.read(conn, r, true); e != nil {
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
	conn, _, e := c.dial()
	if e != nil {
		return e
	}
	_, _ = conn.Write([]byte("q:\r\n"))
	return conn.Close()
}
