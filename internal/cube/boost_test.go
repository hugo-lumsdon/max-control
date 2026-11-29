package cube

import (
	"encoding/hex"
	"strings"
	"testing"
	"time"
)

func TestBoostDurationPacketsPreserveEachValvesCalibration(t *testing.T) {
	c := New("", t.TempDir(), true)
	first := c.state.Devices[0]
	first.ValveConfig = []byte{0x30, 0x0c, 0xff, 0x11}
	second := *first
	second.Address = "abcdef"
	second.ValveConfig = []byte{0x2a, 0x66, 0xc0, 0x22}
	c.devices[second.Address] = &second
	c.state.Devices = append(c.state.Devices, &second)
	wires, err := c.boostCommandsLocked(first.RoomID, 60)
	if err != nil || len(wires) != 2 {
		t.Fatal(wires, err)
	}
	for i, expected := range []string{"f00cff11", "ea66c022"} {
		b, err := Decode(strings.TrimSpace(strings.TrimPrefix(wires[i], "s:")))
		if err != nil || b[1] != 0 || b[2] != 0x12 || hex.EncodeToString(b[10:]) != expected {
			t.Fatalf("packet %x: %v", b, err)
		}
	}
	if first.ValveConfig[0] != 0x30 || second.ValveConfig[0] != 0x2a {
		t.Fatal("mutated cached settings before readback")
	}
	op := &Operation{Device: first.Address, Kind: "boost-config", BoostMinutes: 60}
	if c.matchesLocked(op) {
		t.Fatal("confirmed unchanged duration")
	}
	for _, d := range []*Device{first, &second} {
		minutes := 60
		d.BoostMinutes = &minutes
	}
	if !c.matchesLocked(op) {
		t.Fatal("did not verify both valves")
	}
	for _, value := range []float64{0, 7, 35, 65, 5.5} {
		if _, err := c.Submit(first.Address, "boost-config", value, "", nil); err == nil {
			t.Fatal("accepted invalid duration", value)
		}
	}
}

func TestBoostConfigurationReadAndAutomaticDemoExpiry(t *testing.T) {
	d := &Device{Type: 1}
	b := make([]byte, 211)
	b[25] = 0xf0
	if err := Configuration(d, b); err != nil || d.BoostMinutes == nil || *d.BoostMinutes != 60 {
		t.Fatal(d.BoostMinutes, err)
	}
	c := New("", t.TempDir(), true)
	device := c.state.Devices[0]
	before := *device.Target
	op, err := c.Submit(device.Address, "mode", 0, "boost", nil)
	if err != nil {
		t.Fatal(err)
	}
	c.execute(op)
	if op.AppliedAt == "" || op.BoostDurations[device.Address] != 5 || device.Mode != "boost" {
		t.Fatal(op)
	}
	c.expireDemo(time.Now().Add(6 * time.Minute))
	if device.Mode != "auto" || *device.Target != before {
		t.Fatal("Boost did not restore prior state")
	}
}
