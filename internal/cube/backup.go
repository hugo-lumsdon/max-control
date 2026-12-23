// Healthy configuration snapshots are private, bounded and independent of live readings.
package cube

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"

	"maxcontrol/internal/storage"
)

const backupLimit = 1024 * 1024

// BackupDevice retains identity and native configuration, excluding readings.
type BackupDevice struct {
	Address  string     `json:"address"`
	Serial   string     `json:"serial"`
	Name     string     `json:"name"`
	Type     int        `json:"type"`
	RoomID   int        `json:"roomId"`
	Config   []byte     `json:"config"`
	Schedule [][]Period `json:"schedule,omitempty"`
}

// CubeBackup is a complete configuration for one physical Cube.
type CubeBackup struct {
	Version int            `json:"version"`
	Serial  string         `json:"serial"`
	At      string         `json:"at"`
	Rooms   []Room         `json:"rooms"`
	Devices []BackupDevice `json:"devices"`
}

func (c *Client) recoveryPath(name string) string { return filepath.Join(c.dataDir, "recovery", name) }

func readBoundedJSON(path string, value any) error {
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil {
		return e
	}
	if info.Size() > backupLimit {
		return fmt.Errorf("recovery file exceeds 1 MiB")
	}
	return json.NewDecoder(f).Decode(value)
}

func validateCubeBackup(b *CubeBackup, serial string) error {
	if b.Version != 1 || b.Serial == "" || b.Serial != serial || len(b.Devices) == 0 {
		return fmt.Errorf("backup identity or version does not match this Cube")
	}
	if _, e := time.Parse(time.RFC3339Nano, b.At); e != nil {
		return fmt.Errorf("invalid backup time")
	}
	devices := []Device{}
	for _, v := range b.Devices {
		if len(v.Config) < 18 || addr(v.Config[1:4]) != v.Address || int(v.Config[4]) != v.Type || string(v.Config[8:18]) != v.Serial {
			return fmt.Errorf("backup configuration identity mismatch")
		}
		d := Device{Address: v.Address, Serial: v.Serial, Name: v.Name, Type: v.Type, RoomID: v.RoomID}
		if e := Configuration(&d, v.Config); e != nil {
			return e
		}
		if v.Type <= 3 {
			if len(v.Schedule) != 7 || !reflect.DeepEqual(d.Schedule, v.Schedule) {
				return fmt.Errorf("incomplete backup programme")
			}
			for _, day := range v.Schedule {
				if e := ValidateDay(day); e != nil {
					return e
				}
			}
		}
		devices = append(devices, d)
	}
	_, e := metadataCommands(b.Rooms, devices)
	return e
}

func (c *Client) loadCubeBackup() {
	serial := c.state.ExpectedSerial
	if serial == "" {
		return
	}
	var failure string
	for _, name := range []string{"healthy.json", "previous.json"} {
		var b CubeBackup
		if e := readBoundedJSON(c.recoveryPath(name), &b); e == nil {
			if e = validateCubeBackup(&b, serial); e == nil {
				c.backup = &b
				break
			} else {
				failure = e.Error()
			}
		} else if !os.IsNotExist(e) {
			failure = e.Error()
		}
	}
	// Existing installations already have bounded pre-write greeting snapshots.
	// Import only a complete, independently decoded snapshot for this identity.
	if c.backup == nil {
		entries, _ := os.ReadDir(filepath.Join(c.dataDir, "backups"))
		type candidate struct {
			path string
			at   time.Time
		}
		list := []candidate{}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".txt") {
				continue
			}
			info, e := entry.Info()
			if e == nil && info.Size() <= backupLimit {
				list = append(list, candidate{filepath.Join(c.dataDir, "backups", entry.Name()), info.ModTime()})
			}
		}
		sort.Slice(list, func(i, j int) bool { return list[i].at.After(list[j].at) })
		for _, item := range list[:min(8, len(list))] {
			raw, e := os.ReadFile(item.path)
			if e != nil {
				continue
			}
			b, e := backupFromGreeting(string(raw), serial, item.at)
			if e == nil {
				c.backup = b
				if e = storage.WriteJSON(c.recoveryPath("healthy.json"), b); e != nil {
					failure = e.Error()
				}
				break
			}
		}
	}
	var attempt struct {
		Attempted bool `json:"attempted"`
	}
	if e := readBoundedJSON(c.recoveryPath("attempt.json"), &attempt); e == nil {
		c.recoveryAttempted = attempt.Attempted
	} else if !os.IsNotExist(e) {
		c.recoveryAttempted = true
		failure = e.Error()
	}
	c.updateRecoveryLocked("ready", "Healthy configuration is backed up locally.")
	if c.backup == nil {
		c.updateRecoveryLocked("unavailable", "No complete healthy Cube backup is available yet.")
	}
	if failure != "" {
		c.updateRecoveryLocked("backup-error", "Recovery storage needs attention: "+failure)
	}
}

func backupFromGreeting(raw, serial string, at time.Time) (*CubeBackup, error) {
	b := &CubeBackup{Version: 1, Serial: serial, At: at.UTC().Format(time.RFC3339Nano)}
	var parts []byte
	configs := map[string][]byte{}
	var devices []Device
	identity := false
	index, total := 0, 0
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r", ""), "\n") {
		switch {
		case strings.HasPrefix(line, "H:"):
			identity = strings.Split(line[2:], ",")[0] == serial
		case strings.HasPrefix(line, "M:"):
			p := strings.SplitN(line[2:], ",", 3)
			if len(p) != 3 {
				return nil, fmt.Errorf("incomplete metadata")
			}
			i, e := strconv.ParseInt(p[0], 16, 32)
			if e != nil || int(i) != index {
				return nil, fmt.Errorf("out-of-order backup metadata")
			}
			n, e := strconv.ParseInt(p[1], 16, 32)
			if e != nil || n < 1 || n > 64 || index > 0 && int(n) != total {
				return nil, fmt.Errorf("invalid backup metadata count")
			}
			total = int(n)
			index++
			v, e := Decode(p[2])
			if e != nil {
				return nil, e
			}
			parts = append(parts, v...)
		case strings.HasPrefix(line, "C:"):
			p := strings.SplitN(line[2:], ",", 2)
			if len(p) != 2 {
				return nil, fmt.Errorf("invalid configuration")
			}
			v, e := Decode(p[1])
			if e != nil {
				return nil, e
			}
			configs[p[0]] = v
		}
	}
	if !identity || index != total || total == 0 {
		return nil, fmt.Errorf("wrong Cube")
	}
	var e error
	b.Rooms, devices, e = Metadata(parts)
	if e != nil {
		return nil, e
	}
	for _, d := range devices {
		if e = Configuration(&d, configs[d.Address]); e != nil {
			return nil, e
		}
		b.Devices = append(b.Devices, BackupDevice{d.Address, d.Serial, d.Name, d.Type, d.RoomID, configs[d.Address], cloneWeek(d.Schedule)})
	}
	return b, validateCubeBackup(b, serial)
}
