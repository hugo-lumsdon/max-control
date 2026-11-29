package cube

import (
	"context"
	"fmt"
	"net"
	"sort"
	"strings"
	"time"
)

const discoveryPort = 23272

// DiscoveredCube identifies a physical Cube independently of its DHCP address.
type DiscoveredCube struct {
	Serial  string `json:"serial"`
	Address string `json:"address"`
}

func discoveryRequest(serial string, command byte) ([]byte, error) {
	if serial == "" {
		serial = "**********"
	}
	if len(serial) != 10 || strings.ContainsAny(serial, "\x00\r\n,") {
		return nil, fmt.Errorf("Cube serial must contain ten characters")
	}
	return append([]byte("eQ3Max*\x00"+serial), command), nil
}

func discoveryReply(data []byte, source net.IP) (DiscoveredCube, error) {
	if len(data) < 26 || string(data[:8]) != "eQ3MaxAp" || data[19] != 'I' || source.To4() == nil {
		return DiscoveredCube{}, fmt.Errorf("invalid Cube discovery reply")
	}
	serial := string(data[8:18])
	for _, ch := range serial {
		if !(ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9') {
			return DiscoveredCube{}, fmt.Errorf("invalid Cube serial")
		}
	}
	return DiscoveredCube{Serial: serial, Address: net.JoinHostPort(source.String(), "62910")}, nil
}

// Discover uses the Cube's native UDP discovery packet. It never sends heating
// commands or reconfigures networking. Broadcast discovery stays on the LAN.
func Discover(ctx context.Context, serial string) ([]DiscoveredCube, error) {
	request, e := discoveryRequest(serial, 'I')
	if e != nil {
		return nil, e
	}
	conn, e := net.ListenUDP("udp4", &net.UDPAddr{Port: discoveryPort})
	if e != nil {
		return nil, fmt.Errorf("UDP discovery port unavailable: %w", e)
	}
	defer conn.Close()
	deadline := time.Now().Add(2 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = conn.SetDeadline(deadline)
	destinations := []net.IP{net.IPv4bcast, net.ParseIP("224.0.0.1")}
	interfaces, _ := net.Interfaces()
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addresses, _ := iface.Addrs()
		for _, address := range addresses {
			ip, network, e := net.ParseCIDR(address.String())
			if e != nil || ip.To4() == nil {
				continue
			}
			broadcast := ip.To4()
			for i := range broadcast {
				broadcast[i] |= ^network.Mask[i]
			}
			destinations = append(destinations, broadcast)
		}
	}
	sent := false
	for _, ip := range destinations {
		if _, e := conn.WriteToUDP(request, &net.UDPAddr{IP: ip, Port: discoveryPort}); e == nil {
			sent = true
		}
	}
	if !sent {
		return nil, fmt.Errorf("could not send LAN discovery request")
	}
	found := map[string]DiscoveredCube{}
	buffer := make([]byte, 512)
	for {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		n, source, e := conn.ReadFromUDP(buffer)
		if e != nil {
			if timeout, ok := e.(net.Error); ok && timeout.Timeout() {
				break
			}
			return nil, e
		}
		cube, e := discoveryReply(buffer[:n], source.IP)
		if e == nil && (serial == "" || cube.Serial == serial) {
			found[cube.Serial] = cube
		}
	}
	cubes := make([]DiscoveredCube, 0, len(found))
	for _, cube := range found {
		cubes = append(cubes, cube)
	}
	sort.Slice(cubes, func(i, j int) bool { return cubes[i].Serial < cubes[j].Serial })
	return cubes, nil
}

func (c *Client) Discover(ctx context.Context) ([]DiscoveredCube, error) {
	c.discoveryMu.Lock()
	defer c.discoveryMu.Unlock()
	if c.demo {
		return []DiscoveredCube{{Serial: "SIMULATOR", Address: "127.0.0.1:62910"}}, nil
	}
	return Discover(ctx, "")
}

func chooseDiscovered(cubes []DiscoveredCube, serial string) (DiscoveredCube, error) {
	if serial != "" {
		for _, cube := range cubes {
			if cube.Serial == serial {
				return cube, nil
			}
		}
		return DiscoveredCube{}, fmt.Errorf("Cube %s was not found; check network or enter its IP manually", serial)
	}
	if len(cubes) == 1 {
		return cubes[0], nil
	}
	if len(cubes) == 0 {
		return DiscoveredCube{}, fmt.Errorf("no Cube found on this LAN; enter its IP manually if it is on another subnet")
	}
	return DiscoveredCube{}, fmt.Errorf("several Cubes found; select a serial number in Settings")
}

func (c *Client) discoveredAddress() (string, error) {
	c.mu.Lock()
	serial := c.settings.CubeSerial
	c.mu.Unlock()
	c.discoveryMu.Lock()
	defer c.discoveryMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cubes, e := Discover(ctx, serial)
	if e != nil {
		return "", e
	}
	cube, e := chooseDiscovered(cubes, serial)
	if e != nil {
		return "", e
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.state.Address = cube.Address
	// Pin the physical Cube before any writes. Never choose an arbitrary device
	// just because a former DHCP address has been reused.
	c.settings.CubeSerial = cube.Serial
	c.settings.Address = cube.Address
	c.state.ExpectedSerial = cube.Serial
	if e = c.saveSettingsLocked(c.settings); e != nil {
		return "", e
	}
	return cube.Address, nil
}
