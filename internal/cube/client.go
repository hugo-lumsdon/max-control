package cube

import (
	"bufio"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"maxcontrol/internal/diagnostics"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Operation struct {
	Serial      string     `json:"cubeSerial"`
	Attempted   bool       `json:"attempted,omitempty"`
	VerifyBy    string     `json:"verifyBy,omitempty"`
	Timezone    string     `json:"timezone,omitempty"`
	ID          string     `json:"id"`
	Device      string     `json:"device"`
	Kind        string     `json:"kind"`
	Status      string     `json:"status"`
	Detail      string     `json:"detail"`
	At          string     `json:"at"`
	Commands    []string   `json:"commands,omitempty"`
	Schedule    [][]Period `json:"schedule,omitempty"`
	Temperature float64    `json:"temperature,omitempty"`
	Mode        string     `json:"mode,omitempty"`
	Until       string     `json:"until,omitempty"`
}
type State struct {
	ConnectionMode   string       `json:"connectionMode"`
	ExpectedSerial   string       `json:"expectedSerial"`
	SettingsError    string       `json:"settingsError"`
	Address          string       `json:"address"`
	Connected        bool         `json:"connected"`
	Error            string       `json:"error"`
	Serial           string       `json:"serial"`
	LastSync         string       `json:"lastSync"`
	Duty             int          `json:"duty"`
	Rooms            []Room       `json:"rooms"`
	Devices          []*Device    `json:"devices"`
	Operations       []*Operation `json:"operations"`
	CubeTimezone     string       `json:"cubeTimezone"`
	CubeTime         string       `json:"cubeTime"`
	CubeTimeReadAt   string       `json:"cubeTimeReadAt"`
	DetectedTimezone string       `json:"detectedTimezone"`
	TimezoneOverride string       `json:"timezoneOverride"`
	JournalError     string       `json:"journalError"`
	LastAttempt      string       `json:"lastAttempt"`
	QueueLength      int          `json:"queueLength"`
	PollSeconds      int          `json:"pollSeconds"`
	Demo             bool         `json:"demo"`
}
type Client struct {
	// ioMu serializes TCP sessions and connection changes; mu guards snapshots.
	ioMu             sync.Mutex
	discoveryMu      sync.Mutex
	settings         Settings
	mu               sync.Mutex
	state            State
	devices          map[string]*Device
	queue            chan *Operation
	dataDir          string
	demo             bool
	raw              []string
	meta             [][]byte
	demoEnds         map[int]time.Time
	cubeTimezoneData []byte
	timezoneOverride string
	logger           *diagnostics.Logger
	refreshRequests  chan struct{}
}

func New(address, dir string, demo bool) *Client {
	c := &Client{state: State{Address: address, Rooms: []Room{}, Devices: []*Device{}, Operations: []*Operation{}, Demo: demo}, devices: map[string]*Device{}, queue: make(chan *Operation, 20), dataDir: dir, demo: demo, demoEnds: map[int]time.Time{}, refreshRequests: make(chan struct{}, 1)}
	if address == "" {
		c.state.ConnectionMode = "auto"
	} else {
		c.state.ConnectionMode = "manual"
	}
	if demo {
		c.seed()
	}
	c.loadSettings()
	c.loadJournal()
	return c
}
func (c *Client) Snapshot() State {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.state.QueueLength = len(c.queue)
	c.state.PollSeconds = 20
	b, _ := json.Marshal(c.state)
	var s State
	_ = json.Unmarshal(b, &s)
	return s
}
func (c *Client) setError(e error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.state.Connected = false
	c.state.Error = e.Error()
	c.reconcileLocked(time.Now())
	c.log("ERROR", "connection", e.Error(), "", "")
}
func (c *Client) Run() {
	if !c.demo {
		if e := c.refresh(); e != nil {
			c.setError(e)
		}
	}
	tick := time.NewTicker(20 * time.Second)
	defer tick.Stop()
	for {
		select {
		case op := <-c.queue:
			c.execute(op)
		case <-c.refreshRequests:
			if !c.demo {
				if e := c.refresh(); e != nil {
					c.setError(e)
				}
			}
		case <-tick.C:
			if c.demo {
				c.expireDemo(time.Now())
			}
			if !c.demo {
				if e := c.refresh(); e != nil {
					c.setError(e)
				}
			}
		}
	}
}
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

func (c *Client) refreshUnlocked() error {
	conn, _, e := c.dial()
	if e != nil {
		return e
	}
	_, _ = conn.Write([]byte("q:\r\n"))
	return conn.Close()
}
func (c *Client) ingest(line string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(line) < 2 {
		return nil
	}
	body := line[2:]
	switch line[:2] {
	case "H:":
		p := strings.Split(body, ",")
		if len(p) > 6 {
			if c.state.ExpectedSerial != "" && p[0] != c.state.ExpectedSerial {
				return fmt.Errorf("address belongs to Cube %s, expected %s", p[0], c.state.ExpectedSerial)
			}
			if c.state.ExpectedSerial == "" {
				settings := c.settings
				settings.CubeSerial = p[0]
				if e := c.saveSettingsLocked(settings); e != nil {
					return fmt.Errorf("cannot pin Cube identity: %w", e)
				}
				c.state.ExpectedSerial = p[0]
			}
			c.state.Serial = p[0]
			v, _ := strconv.ParseInt(p[5], 16, 32)
			c.state.Duty = int(v)
		}
		c.state.CubeTime = ""
		c.state.CubeTimeReadAt = ""
		if len(p) > 8 {
			clock, e := DecodeCubeTime(p[7], p[8])
			if e == nil {
				c.state.CubeTime = clock
				c.state.CubeTimeReadAt = time.Now().Format(time.RFC3339)
			} else {
				c.log("WARN", "clock", "Invalid Cube clock: "+e.Error(), "", "")
			}
		}
	case "M:":
		p := strings.SplitN(body, ",", 3)
		if len(p) != 3 {
			return fmt.Errorf("invalid metadata")
		}
		b, e := Decode(p[2])
		if e != nil {
			return e
		}
		idx, e := strconv.ParseInt(p[0], 16, 32)
		if e != nil {
			return e
		}
		count, e := strconv.ParseInt(p[1], 16, 32)
		if e != nil {
			return e
		}
		if idx == 0 {
			c.meta = nil
		}
		if int(idx) != len(c.meta) {
			return fmt.Errorf("out-of-order metadata")
		}
		c.meta = append(c.meta, b)
		if int(idx)+1 == int(count) {
			var all []byte
			for _, v := range c.meta {
				all = append(all, v...)
			}
			rooms, devices, e := Metadata(all)
			if e != nil {
				return e
			}
			c.state.Rooms = rooms
			c.state.Devices = []*Device{}
			next := map[string]*Device{}
			for _, v := range devices {
				d := v
				if old := c.devices[d.Address]; old != nil {
					d = *old
					d.Name = v.Name
					d.Serial = v.Serial
					d.Type = v.Type
					d.RoomID = v.RoomID
				}
				next[d.Address] = &d
				c.state.Devices = append(c.state.Devices, &d)
			}
			c.devices = next
		}
	case "C:":
		p := strings.SplitN(body, ",", 2)
		if len(p) != 2 {
			return fmt.Errorf("invalid configuration")
		}
		b, e := Decode(p[1])
		if e != nil {
			return e
		}
		if len(b) >= 238 && b[4] == 0 {
			c.cubeTimezoneData = append([]byte(nil), b[214:238]...)
			c.state.DetectedTimezone = DetectTimezone(b)
			if c.timezoneOverride == "" {
				c.state.CubeTimezone = c.state.DetectedTimezone
			}
		}
		if d := c.devices[strings.ToLower(p[0])]; d != nil {
			return Configuration(d, b)
		}
	case "L:":
		b, e := Decode(body)
		if e != nil {
			return e
		}
		before := map[string]string{}
		for a, d := range c.devices {
			before[a] = d.ReportStatus + fmt.Sprint(d.BatteryLow, d.LinkError)
		}
		if e := Live(b, c.devices, time.Now().Format(time.RFC3339)); e != nil {
			return e
		}
		for a, d := range c.devices {
			level := "DEBUG"
			if before[a] != d.ReportStatus+fmt.Sprint(d.BatteryLow, d.LinkError) {
				level = "INFO"
				if !d.Valid || d.BatteryLow || d.LinkError || d.DeviceError {
					level = "WARN"
				}
			}
			message := d.ReportStatus + "; flags=" + d.RawFlags
			if d.TemperatureReported {
				message += fmt.Sprintf("; measured=%.1f°C", *d.Actual)
			} else {
				message += "; no measured temperature in this packet"
			}
			if d.BatteryLow {
				message += "; low battery"
			}
			c.log(level, "device", message, a, "")
		}
		return nil
	case "S:":
		c.log("DEBUG", "protocol", "Cube acknowledgement: "+line, "", "")
		p := strings.Split(body, ",")
		if len(p) > 0 {
			v, e := strconv.ParseInt(p[0], 16, 32)
			if e == nil {
				c.state.Duty = int(v)
			}
		}
	}
	return nil
}
func (c *Client) Submit(address, kind string, temp float64, mode string, days [][]Period) (*Operation, error) {
	return c.SubmitUntil(address, kind, temp, mode, days, "")
}
func (c *Client) SubmitUntil(address, kind string, temp float64, mode string, days [][]Period, until string) (*Operation, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	d := c.devices[address]
	if d == nil || d.Type < 1 || d.Type > 3 {
		return nil, fmt.Errorf("unknown thermostat")
	}
	op := &Operation{ID: rand.Text(), Device: address, Kind: kind, Serial: c.state.Serial, Status: "queued", At: time.Now().Format(time.RFC3339), Temperature: temp, Mode: mode, Until: until}
	if kind == "setpoint" {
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
func (c *Client) status(op *Operation, status, detail string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	op.Status = status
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
			if op.Kind == "schedule" {
				d.Schedule = cloneWeek(op.Schedule)
			} else {
				v := op.Temperature
				if op.Kind == "resume" {
					v = programmedTemperature(d, time.Now(), c.state.CubeTimezone)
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
	commands, buildErr := c.commandsLocked(op)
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
		c.log("DEBUG", "command", "Sending "+strings.TrimSpace(wire), op.Device, op.ID)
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
			c.status(op, "partial", "Cube rejected a command ("+result+"); reload before retrying")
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

func (c *Client) seed() {
	names := []string{"Living room", "Kitchen", "Bedroom", "Office"}
	for i, n := range names {
		a := fmt.Sprintf("%06x", i+1)
		c.state.Rooms = append(c.state.Rooms, Room{i + 1, n, a})
		target := 20.0
		actual := 19.4 + float64(i)*0.3
		valve := 30 + i*8
		days := make([][]Period, 7)
		for j := range days {
			days[j] = []Period{{360, 16}, {540, 21}, {1020, 17}, {1320, 21}, {1440, 16}}
		}
		d := &Device{Address: a, Name: "Radiator thermostat", Serial: "SIMULATOR", Type: 1, RoomID: i + 1, Target: &target, Actual: &actual, Valve: &valve, Valid: true, Mode: "auto", Schedule: days, Comfort: 21, Eco: 16, Updated: time.Now().Format(time.RFC3339)}
		d.ReportStatus = "Simulated reading"
		d.TemperatureReported = true
		d.ActualUpdated = d.Updated
		d.LastValid = d.Updated
		d.LastKnownActual = d.Actual
		d.LastKnownTarget = d.Target
		d.LastKnownValve = d.Valve
		d.LastKnownMode = d.Mode
		c.devices[a] = d
		c.state.Devices = append(c.state.Devices, d)
	}
	c.state.Connected = true
	c.state.Serial = "SIMULATOR"
	c.state.CubeTimezone = "Europe/London"
	c.state.DetectedTimezone = "Europe/London"
	c.state.CubeTime = time.Now().Format("2006-01-02T15:04")
	c.state.CubeTimeReadAt = time.Now().Format(time.RFC3339)
	c.state.LastSync = time.Now().Format(time.RFC3339)
	valid := 0
	for _, d := range c.devices {
		if d.Valid {
			valid++
		}
	}
	c.log("INFO", "poll", fmt.Sprintf("Read %d rooms, %d devices (%d valid). Radio allowance used: %d%%", len(c.state.Rooms), len(c.devices), valid, c.state.Duty), "", "")
}

func (c *Client) expireDemo(now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	// Demo polling supplies a synthetic Cube clock, without touching hardware.
	zone, e := time.LoadLocation(c.state.CubeTimezone)
	if e != nil {
		zone = time.UTC
	}
	c.state.CubeTime = now.In(zone).Format("2006-01-02T15:04")
	c.state.CubeTimeReadAt = now.Format(time.RFC3339)
	c.state.LastSync = now.Format(time.RFC3339)
	for room, end := range c.demoEnds {
		if now.Before(end) {
			continue
		}
		for _, d := range c.devices {
			if d.RoomID != room {
				continue
			}
			d.Mode = "auto"
			local := now.In(end.Location())
			day := (int(local.Weekday()) + 1) % 7
			minute := local.Hour()*60 + local.Minute()
			if len(d.Schedule) == 7 {
				for _, p := range d.Schedule[day] {
					if minute < p.Until {
						v := p.Temperature
						d.Target = &v
						break
					}
				}
			}
		}
		delete(c.demoEnds, room)
	}
}

func (c *Client) SetTimezone(zone string) error {
	if zone == "" {
		return nil
	}
	if _, e := time.LoadLocation(zone); e != nil {
		return e
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.timezoneOverride = zone
	c.state.CubeTimezone = zone
	c.state.TimezoneOverride = zone
	return nil
}

func (c *Client) SetLogger(l *diagnostics.Logger) { c.logger = l }
func (c *Client) log(level, component, message, device, op string) {
	if c.logger != nil {
		c.logger.Add(level, component, message, device, op)
	}
}

func (c *Client) RequestRefresh() {
	select {
	case c.refreshRequests <- struct{}{}:
		c.log("INFO", "poll", "Manual poll requested", "", "")
	default:
	}
}
