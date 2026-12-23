package cube

import (
	"bufio"
	"encoding/json"
	"net"
	"sync"
	"time"

	"maxcontrol/internal/diagnostics"
)

// Operation is the durable record of one user intent and its delivery status.
type Operation struct {
	BoostDurations map[string]int `json:"boostDurations,omitempty"`
	BoostMinutes   int            `json:"boostMinutes,omitempty"`
	AppliedAt      string         `json:"appliedAt,omitempty"`
	Serial         string         `json:"cubeSerial"`
	Attempted      bool           `json:"attempted,omitempty"`
	VerifyBy       string         `json:"verifyBy,omitempty"`
	Timezone       string         `json:"timezone,omitempty"`
	ID             string         `json:"id"`
	Device         string         `json:"device"`
	Kind           string         `json:"kind"`
	Status         string         `json:"status"`
	Detail         string         `json:"detail"`
	At             string         `json:"at"`
	Commands       []string       `json:"commands,omitempty"`
	Schedule       [][]Period     `json:"schedule,omitempty"`
	Temperature    float64        `json:"temperature,omitempty"`
	Mode           string         `json:"mode,omitempty"`
	Until          string         `json:"until,omitempty"`
}

// State is a browser-safe snapshot of cached observations and delivery progress.
type State struct {
	Pairing          *Pairing     `json:"pairing,omitempty"`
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

	// A readable but empty configuration is distinct from a transport failure.
	ConfigurationWarning string    `json:"configurationWarning,omitempty"`
	Recovery             *Recovery `json:"recovery,omitempty"`
	CubeTimeEstimated    bool      `json:"cubeTimeEstimated,omitempty"`
	PersistentConnection bool      `json:"persistentConnection"`
}

// Client owns the Cube identity, cached state and serialized hardware worker.
type Client struct {
	pairingCancel chan struct{}
	pairingWindow time.Duration
	pairingPause  time.Duration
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
	metaExpected     int
	metaComplete     bool
	demoEnds         map[int]time.Time
	demoAutoUntil    map[string]time.Time
	demoBoosts       map[string]demoBoost
	cubeTimezoneData []byte
	timezoneOverride string
	logger           *diagnostics.Logger
	refreshRequests  chan struct{}
	// Only ioMu owners may use or replace the persistent polling session.
	session           net.Conn
	sessionReader     *bufio.Reader
	backup            *CubeBackup
	recoveryAttempted bool
	emptyReads        int
	observedConfig    map[string][]byte
	observedLive      map[string]bool
	inventoryProbed   bool
}

// New loads persisted configuration and command recovery state; Run starts I/O.
func New(address, dir string, demo bool) *Client {
	c := &Client{
		state: State{
			Address: address, Rooms: []Room{}, Devices: []*Device{},
			Operations: []*Operation{}, Demo: demo,
		},
		devices: map[string]*Device{}, queue: make(chan *Operation, 20),
		dataDir: dir, demo: demo, demoEnds: map[int]time.Time{}, demoBoosts: map[string]demoBoost{},
		refreshRequests: make(chan struct{}, 1),
		demoAutoUntil:   map[string]time.Time{},
		pairingWindow:   60 * time.Second, pairingPause: 2 * time.Second,
	}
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
	c.loadPairing()
	c.loadCubeBackup()
	return c
}

// Snapshot copies mutable collections so callers cannot race the worker.
func (c *Client) Snapshot() State {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.state.QueueLength = len(c.queue)
	c.state.PollSeconds = 20
	b, _ := json.Marshal(c.state)
	var s State
	_ = json.Unmarshal(b, &s)
	// Derived presentation fields never overwrite reported targets or persist.
	wall, known := scheduleClock(s, time.Now())
	if known {
		read, _ := time.Parse(time.RFC3339, s.CubeTimeReadAt)
		s.CubeTimeEstimated = time.Since(read) > 90*time.Second
		s.CubeTime = wall.Format("2006-01-02T15:04")
	}
	for _, d := range s.Devices {
		d.ScheduledTarget = nil
		d.TargetDiffers = false
		if known {
			if p, ok := schedulePeriod(d, wall); ok {
				v := p.Temperature
				d.ScheduledTarget = &v
				d.TargetDiffers = d.Valid && d.Target != nil && *d.Target != v
			}
		}
	}
	return s
}
func (c *Client) setError(e error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.state.Connected = false
	c.state.Error = e.Error()
	c.reconcileLocked(time.Now())
	c.reconcilePairingLocked(time.Now())
	c.log("ERROR", "connection", e.Error(), "", "")
}

// Run handles normal reads and writes. ioMu also excludes explicit pairing sessions.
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

// RequestRefresh coalesces browser requests without blocking an HTTP handler.
func (c *Client) RequestRefresh() {
	select {
	case c.refreshRequests <- struct{}{}:
		c.log("INFO", "poll", "Manual poll requested", "", "")
	default:
	}
}
