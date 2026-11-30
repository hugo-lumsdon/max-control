// Commands validate intent, persist the journal and execute through one worker.
package cube

import (
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Submit queues a room operation without a Holiday expiry.
func (c *Client) Submit(address, kind string, temp float64, mode string, days [][]Period) (*Operation, error) {
	return c.SubmitUntil(address, kind, temp, mode, days, "")
}

// SubmitUntil validates and owns the submitted intent; dispatch revalidates current state.
func (c *Client) SubmitUntil(address, kind string, temp float64, mode string, days [][]Period, until string) (*Operation, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pairingActiveLocked() {
		return nil, fmt.Errorf("wait for device pairing to finish")
	}
	d := c.devices[address]
	if d == nil || d.Type < 1 || d.Type > 3 {
		return nil, fmt.Errorf("unknown thermostat")
	}
	op := &Operation{ID: rand.Text(), Device: address, Kind: kind, Serial: c.state.Serial, Status: "queued", At: time.Now().Format(time.RFC3339), Temperature: temp, Mode: mode, Until: until}
	if kind == "boost-config" {
		minutes := int(temp)
		if float64(minutes) != temp || !validBoostMinutes(minutes) {
			return nil, fmt.Errorf("choose a native Boost duration: 5, 10, 15, 20, 25, 30 or 60 minutes")
		}
		op.BoostMinutes = minutes
		op.Temperature = 0
		if _, err := c.boostCommandsLocked(d.RoomID, minutes); err != nil {
			return nil, err
		}
	} else if kind == "setpoint" {
		var wire string
		var e error
		if mode == "holiday" {
			var end time.Time
			end, e = time.Parse(time.RFC3339, until)
			if e == nil && !end.After(time.Now()) {
				e = fmt.Errorf("holiday end must be in the future")
			}
			if e == nil {
				wire, e = Holiday(address, d.RoomID, temp, end)
			}
		} else {
			wire, e = Setpoint(address, d.RoomID, temp, mode)
		}
		if e != nil {
			return nil, e
		}
		op.Commands = []string{wire}
	} else if kind == "schedule" {
		if len(days) != 7 {
			return nil, fmt.Errorf("a schedule needs seven days")
		}
		for day, p := range days {
			if _, e := Program(address, d.RoomID, day, p); e != nil {
				return nil, e
			}
		}
		op.Schedule = cloneWeek(days)
	} else if kind == "mode" {
		if mode != "manual" && mode != "boost" {
			return nil, fmt.Errorf("use resume for Auto, or choose Manual or Boost")
		}
		if _, e := c.roomTargetLocked(d.RoomID); e != nil {
			return nil, e
		}
	} else if kind == "resume" {
		wire, e := Resume(address, d.RoomID)
		if e != nil {
			return nil, e
		}
		op.Commands = []string{wire}
		op.Mode = "auto"

	} else {
		return nil, fmt.Errorf("unsupported operation")
	}
	if !c.state.Connected {
		return nil, fmt.Errorf("Cube is offline")
	}
	if c.state.Duty >= 90 {
		return nil, fmt.Errorf("radio allowance nearly exhausted; try later")
	}
	if len(c.queue) >= 20 {
		return nil, fmt.Errorf("command queue is full")
	}
	return c.enqueueLocked(op)
}

// status persists each delivery transition before exposing it as successful.
func (c *Client) status(op *Operation, status, detail string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	op.Status = status
	if (status == "accepted" || status == "simulated") && op.AppliedAt == "" {
		op.AppliedAt = time.Now().Format(time.RFC3339)
	}
	op.Detail = detail
	if status == "accepted" && op.VerifyBy == "" {
		op.VerifyBy = time.Now().Add(2 * time.Minute).Format(time.RFC3339)
	}
	if e := c.persistJournalLocked(); e != nil {
		c.log("ERROR", "journal", e.Error(), op.Device, op.ID)
		return false
	}
	level := "INFO"
	if status == "failed" || status == "partial" || status == "uncertain" || status == "unverified" {
		level = "ERROR"
	}
	c.log(level, "command", status+": "+detail, op.Device, op.ID)
	return true
}

// execute owns the I/O lock for the read, backup, write and initial verification sequence.
func (c *Client) execute(op *Operation) {
	c.ioMu.Lock()
	defer c.ioMu.Unlock()
	if op.Mode == "holiday" {
		end, e := time.Parse(time.RFC3339, op.Until)
		if e != nil || !end.After(time.Now()) {
			c.status(op, "failed", "Exception end time passed before it could be sent")
			return
		}
	}
	if !c.status(op, "sending", "Reading current configuration before write") {
		return
	}
	if c.demo {
		c.mu.Lock()
		if op.Kind == "cube-timezone" {
			c.state.DetectedTimezone = op.Timezone
			if c.timezoneOverride == "" {
				c.state.CubeTimezone = op.Timezone
			}
			c.mu.Unlock()
			c.status(op, "simulated", "Cube timezone changed in simulator")
			return
		}
		selected := c.devices[op.Device]
		if selected == nil {
			c.mu.Unlock()
			c.status(op, "failed", "Thermostat removed before execution")
			return
		}
		if op.Kind == "mode" {
			if _, e := c.commandsLocked(op); e != nil {
				c.mu.Unlock()
				c.status(op, "failed", e.Error())
				return
			}
		}
		for _, d := range c.devices {
			if d.RoomID != selected.RoomID {
				continue
			}
			if op.Kind == "boost-config" {
				if d.Type == 1 || d.Type == 2 {
					minutes := op.BoostMinutes
					d.BoostMinutes = &minutes
					if len(d.ValveConfig) == 4 {
						d.ValveConfig[0] = boostByte(minutes, d.ValveConfig[0])
					}
				}
			} else if op.Kind == "schedule" {
				d.Schedule = cloneWeek(op.Schedule)
			} else {
				v := op.Temperature
				delete(c.demoAutoUntil, d.Address)
				if op.Kind == "resume" {
					v = programmedTemperature(d, time.Now(), c.state.CubeTimezone)
				}
				if op.Mode == "boost" && d.BoostMinutes != nil {
					previous := c.demoBoosts[d.Address]
					if d.Mode != "boost" {
						previous.Mode = d.Mode
						previous.Target = v
					}
					previous.Until = time.Now().Add(time.Duration(*d.BoostMinutes) * time.Minute)
					c.demoBoosts[d.Address] = previous
				} else {
					delete(c.demoBoosts, d.Address)
				}
				if op.Kind == "setpoint" && op.Mode == "auto" {
					zone, err := time.LoadLocation(c.state.CubeTimezone)
					if err == nil {
						local := time.Now().In(zone)
						if p, ok := schedulePeriod(d, local); ok {
							midnight := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, zone)
							// Construct wall-clock boundaries rather than adding 24h across DST.
							c.demoAutoUntil[d.Address] = time.Date(midnight.Year(), midnight.Month(), midnight.Day(), p.Until/60, p.Until%60, 0, 0, zone)
						}
					}
				}
				d.Target = &v
				d.Mode = op.Mode
				if op.Mode == "holiday" {
					end, _ := time.Parse(time.RFC3339, op.Until)
					c.demoEnds[d.RoomID] = end
				} else {
					delete(c.demoEnds, d.RoomID)
				}
			}
		}
		c.mu.Unlock()
		c.status(op, "simulated", "Applied to simulator only")
		return
	}
	conn, r, e := c.dial()
	if e != nil {
		c.setError(e)
		c.status(op, "failed", e.Error())
		return
	}
	defer conn.Close()
	c.mu.Lock()
	raw := strings.Join(c.raw, "\r\n") + "\r\n"
	c.mu.Unlock()
	if e = os.MkdirAll(filepath.Join(c.dataDir, "backups"), 0700); e == nil {
		e = os.WriteFile(filepath.Join(c.dataDir, "backups", op.ID+".txt"), []byte(raw), 0600)
	}
	if e != nil {
		c.status(op, "failed", "Backup failed: "+e.Error())
		return
	}
	// Build differences only after reading the configuration at execution time.
	c.mu.Lock()
	commands, buildErr := c.writeCommandsLocked(op)
	op.Commands = commands
	c.mu.Unlock()
	if buildErr != nil {
		c.status(op, "failed", buildErr.Error())
		return
	}
	if len(commands) == 0 {
		c.status(op, "confirmed", "Programme already matches current Cube readback")
		return
	}
	for i, wire := range commands {
		c.mu.Lock()
		duty := c.state.Duty
		c.mu.Unlock()
		if duty >= 90 {
			c.status(op, "partial", "Stopped at radio allowance limit; reload before retrying")
			return
		}
		if i > 0 {
			time.Sleep(2 * time.Second)
		}
		c.mu.Lock()
		op.Attempted = true
		c.mu.Unlock()
		if !c.status(op, "sending", fmt.Sprintf("Sending command %d of %d", i+1, len(commands))) {
			return
		}
		// An operation belongs to a room, but profile packets target individual
		// valves. Report the packet's destination so partial failures identify the
		// member that actually failed, rather than blaming the room controller.
		destination := commandDestination(wire, op.Device)
		if strings.HasPrefix(wire, "r:01,") {
			c.log("WARN", "command", "Clearing recorded Cube command error before requested write; original status saved in operation backup", destination, op.ID)
		}
		c.log("DEBUG", "command", "Sending "+strings.TrimSpace(wire), destination, op.ID)
		_ = conn.SetWriteDeadline(time.Now().Add(4 * time.Second))
		if _, e = conn.Write([]byte(wire)); e != nil {
			c.status(op, "uncertain", "Connection lost; inspect device before retrying")
			return
		}
		result, e := c.read(conn, r, false)
		if e != nil {
			c.status(op, "uncertain", "No Cube acknowledgement: "+e.Error()+"; inspect before retrying")
			return
		}
		p := strings.Split(strings.TrimPrefix(result, "S:"), ",")
		if op.Kind != "cube-timezone" && (len(p) < 2 || p[1] != "0") {
			c.status(op, "partial", fmt.Sprintf("Cube discarded command %d of %d for device %s (%s); reload before retrying", i+1, len(commands), destination, result))
			return
		}
	}
	_, _ = conn.Write([]byte("q:\r\n"))
	conn.Close()
	c.status(op, "accepted", "Cube accepted commands; waiting for readback")
	time.Sleep(2 * time.Second)
	if e = c.refreshUnlocked(); e != nil {
		c.setError(e)
		return
	}
}
