package cube

import (
	"net"
	"testing"
)

func TestDiscoveryPacketAndIdentity(t *testing.T) {
	request, e := discoveryRequest("", 'I')
	if e != nil || string(request) != "eQ3Max*\x00**********I" {
		t.Fatal(request, e)
	}
	packet := append([]byte("eQ3MaxApJEQ0123456>I"), 0, 9, 0x7f, 0x2c, 1, 0x13)
	cube, e := discoveryReply(packet, net.ParseIP("192.0.2.10"))
	if e != nil || cube.Serial != "JEQ0123456" || cube.Address != "192.0.2.10:62910" {
		t.Fatal(cube, e)
	}
	if _, e = chooseDiscovered([]DiscoveredCube{cube, {Serial: "JEQ0123457", Address: "192.0.2.11:62910"}}, ""); e == nil {
		t.Fatal("arbitrary Cube selected")
	}
	if _, e = chooseDiscovered([]DiscoveredCube{cube}, "OTHER12345"); e == nil {
		t.Fatal("wrong serial accepted")
	}
	for n := 0; n < 26; n++ {
		if _, e = discoveryReply(packet[:n], net.ParseIP("192.0.2.10")); e == nil {
			t.Fatal("truncated discovery accepted")
		}
	}
}
func TestConnectionSettingsPersistAndPreserveTimezone(t *testing.T) {
	dir := t.TempDir()
	c := New("192.0.2.1:62910", dir, true)
	if e := c.SaveTimezoneOverride("Europe/London"); e != nil {
		t.Fatal(e)
	}
	if e := c.SaveConnection("manual", "192.0.2.10", "JEQ0123456"); e != nil {
		t.Fatal(e)
	}
	restarted := New("192.0.2.1:62910", dir, false)
	s := restarted.Snapshot()
	if s.Address != "192.0.2.10:62910" || s.TimezoneOverride != "Europe/London" || s.ExpectedSerial != "JEQ0123456" {
		t.Fatalf("settings lost: %+v", s)
	}
	if e := restarted.SaveConnection("auto", "", "OTHER12345"); e == nil {
		t.Fatal("silently changed physical Cube")
	}
	if e := restarted.ingest("H:OTHER12345,123456,0113,0,0,00,32"); e == nil {
		t.Fatal("address reuse accepted")
	}
}
func TestInvalidAddressAndConcurrentConnectionChange(t *testing.T) {
	for _, address := range []string{"", "http://example.org", "example.org:0", "example.org:65536", "bad host:62910"} {
		if _, e := normalizeAddress(address); e == nil {
			t.Fatal("accepted", address)
		}
	}
	c := New("192.0.2.1:62910", t.TempDir(), true)
	c.ioMu.Lock()
	e := c.SaveConnection("manual", "192.0.2.2", "")
	c.ioMu.Unlock()
	if e == nil {
		t.Fatal("connection changed during IO")
	}
	_, _ = c.Submit(c.state.Devices[0].Address, "resume", 0, "", nil)
	if e = c.SaveConnection("manual", "192.0.2.2", ""); e == nil {
		t.Fatal("connection changed with queued operation")
	}
}

func TestAutomaticConnectionKeepsLastKnownRoutedAddress(t *testing.T) {
	dir := t.TempDir()
	c := New("192.0.2.10:62910", dir, true)
	if e := c.SaveConnection("auto", "192.0.2.10", "JEQ0123456"); e != nil {
		t.Fatal(e)
	}
	restarted := New("192.0.2.11:62910", dir, false)
	s := restarted.Snapshot()
	if s.ConnectionMode != "auto" || s.Address != "192.0.2.10:62910" || s.ExpectedSerial != "JEQ0123456" {
		t.Fatal("routed address or serial lost", s)
	}
}
