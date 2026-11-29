package cube

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"strings"
	"testing"
	"time"
)

func TestScheduleRoundTrip(t *testing.T) {
	p := []Period{{365, 16}, {550, 19}, {1015, 16}, {1440, 19}}
	commands, e := Program("0fc380", 1, 2, p)
	if e != nil {
		t.Fatal(e)
	}
	var words []byte
	for i, s := range commands {
		b, e := base64.StdEncoding.DecodeString(strings.TrimSpace(strings.TrimPrefix(s, "s:")))
		if e != nil {
			t.Fatal(e)
		}
		if b[10] != byte(2|i<<4) {
			t.Fatalf("bad day/part: %x", b)
		}
		words = append(words, b[11:]...)
	}
	if len(words) != 14 {
		t.Fatal(len(words))
	}
	config := make([]byte, 211)
	for day := 0; day < 7; day++ {
		copy(config[29+26*day:], words)
	}
	d := Device{Type: 1}
	if e = Configuration(&d, config); e != nil {
		t.Fatal(e)
	}
	for i, v := range p {
		if d.Schedule[2][i] != v {
			t.Fatalf("roundtrip: %#v", d.Schedule)
		}
	}
}
func TestScheduleThirteenPeriods(t *testing.T) {
	var p []Period
	for i := 1; i <= 12; i++ {
		p = append(p, Period{i * 60, 20})
	}
	p = append(p, Period{1440, 16})
	s, e := Program("123456", 1, 6, p)
	if e != nil || len(s) != 2 {
		t.Fatalf("%v %v", s, e)
	}
	p[1].Until = 60
	if _, e = Program("123456", 1, 6, p); e == nil {
		t.Fatal("accepted overlapping periods")
	}
	p = []Period{{1440, 20.2}}
	if e = ValidateDay(p); e == nil {
		t.Fatal("accepted off-grid temperature")
	}
}
func TestInvalidLiveDoesNotInventTemperatures(t *testing.T) {
	b, _ := Decode("Cxva0wkAAAAAAAAA")
	d := &Device{Address: "1bdad3", Type: 1}
	if e := Live(b, map[string]*Device{d.Address: d}, "now"); e != nil {
		t.Fatal(e)
	}
	if d.Valid || d.Target != nil || d.Actual != nil {
		t.Fatal("uninitialised device appeared live")
	}
}
func TestLiveFlagsAndTemperature(t *testing.T) {
	b := []byte{11, 0x12, 0x34, 0x56, 9, 0x12, 0x19, 42, 41, 0, 203, 0}
	d := &Device{Type: 1}
	if e := Live(b, map[string]*Device{"123456": d}, "now"); e != nil {
		t.Fatal(e)
	}
	if !d.Valid || d.Mode != "manual" || *d.Target != 20.5 || *d.Actual != 20.3 || *d.Valve != 42 {
		t.Fatalf("%+v", d)
	}
}
func TestRejectTruncatedInput(t *testing.T) {
	for n := 0; n < 20; n++ {
		_, _, _ = Metadata(make([]byte, n))
		_ = Live(make([]byte, n), map[string]*Device{}, "")
		_ = Configuration(&Device{Type: 1}, make([]byte, n))
	}
}
func TestSetpointValidation(t *testing.T) {
	if _, e := Setpoint("123456", 1, 20.1, "auto"); e == nil {
		t.Fatal("off grid accepted")
	}
	s, e := Setpoint("123456", 1, 20, "manual")
	if e != nil {
		t.Fatal(e)
	}
	b, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(strings.TrimPrefix(s, "s:")))
	if b[len(b)-1] != 0x68 {
		t.Fatalf("wrong packed mode/temperature: %x", b)
	}
}

func TestDocumentedProgramWordsAndRoomAddressing(t *testing.T) {
	commands, e := Program("0fc380", 1, 2, []Period{{365, 16}, {550, 19}, {1015, 16}, {1440, 19}})
	if e != nil {
		t.Fatal(e)
	}
	b, _ := Decode(strings.TrimSpace(strings.TrimPrefix(commands[0], "s:")))
	if got := hex.EncodeToString(b[:19]); got != "0004100000000fc380010240494c6e40cb4d20" {
		t.Fatalf("documented packet prefix: %s", got)
	}
}

func TestHolidayGoldenDate(t *testing.T) {
	end := time.Date(2011, 8, 29, 2, 0, 0, 0, time.UTC)
	wire, e := Holiday("0fdaed", 1, 19, end)
	if e != nil {
		t.Fatal(e)
	}
	b, _ := Decode(strings.TrimSpace(strings.TrimPrefix(wire, "s:")))
	if got := hex.EncodeToString(b); got != "0004400000000fdaed01a69d0b04" {
		t.Fatalf("holiday encoding: %s", got)
	}
	if _, e = Holiday("0fdaed", 1, 19, end.Add(5*time.Minute)); e == nil {
		t.Fatal("accepted non-half-hour expiry")
	}
}

func TestCubeTimezoneDetection(t *testing.T) {
	b := make([]byte, 238)
	copy(b[214:], "CET")
	binary.BigEndian.PutUint32(b[222:226], 3600)
	binary.BigEndian.PutUint32(b[234:238], 7200)
	if DetectTimezone(b) != "Europe/Berlin" {
		t.Fatal("CET clock not detected")
	}
	binary.BigEndian.PutUint32(b[222:226], 18000)
	if DetectTimezone(b) != "" {
		t.Fatal("guessed an unknown clock")
	}
}

func TestCubeReportedClock(t *testing.T) {
	value, e := DecodeCubeTime("1a0b1d", "0a15")
	if e != nil || value != "2026-11-29T10:21" {
		t.Fatal(value, e)
	}
	value, e = DecodeCubeTime("18021d", "173b")
	if e != nil || value != "2024-02-29T23:59" {
		t.Fatal(value, e)
	}
	for _, fields := range [][2]string{{"19021d", "0100"}, {"1a0d01", "0100"}, {"1a0b1d", "1800"}, {"1a0b1d", "003c"}, {"1a0b1d", "zz00"}, {"1a0b", "0100"}} {
		if _, e := DecodeCubeTime(fields[0], fields[1]); e == nil {
			t.Fatal("accepted invalid clock", fields)
		}
	}
}
func TestHelloClockDoesNotKeepStaleFields(t *testing.T) {
	c := New("unused", t.TempDir(), false)
	_ = c.ingest("H:TEST,123456,0113,0,0,00,32,1a0b1d,0a15,03,0000")
	if c.Snapshot().CubeTime != "2026-11-29T10:21" || c.Snapshot().CubeTimeReadAt == "" {
		t.Fatal("clock not exposed")
	}
	_ = c.ingest("H:TEST,123456,0113,0,0,00,32")
	if c.Snapshot().CubeTime != "" {
		t.Fatal("old clock presented as current")
	}
}

// FHEM's independent MAX implementation sends the day as 0d / 1d hex,
// not 0d / 0(8+d). This fixture guards against issuing day-group commands.
// https://github.com/fhem/fhem-mirror/blob/master/fhem/FHEM/10_MAX.pm
func TestProfileSecondPartUsesHighNibbleNotDayGroups(t *testing.T) {
	periods := []Period{{60, 15}, {120, 16}, {180, 17}, {240, 18}, {300, 19}, {360, 20}, {420, 21}, {1440, 22}}
	commands, err := Program("123456", 6, 1, periods)
	if err != nil || len(commands) != 2 {
		t.Fatal(commands, err)
	}
	first, _ := Decode(strings.TrimSpace(strings.TrimPrefix(commands[0], "s:")))
	second, _ := Decode(strings.TrimSpace(strings.TrimPrefix(commands[1], "s:")))
	if first[10] != 0x01 || second[10] != 0x11 {
		t.Fatalf("wrong Sunday part markers: %02x %02x", first[10], second[10])
	}
	if hex.EncodeToString(second[11:13]) != "5920" {
		t.Fatalf("upper part must start with 22°C until midnight: %x", second)
	}
	short, err := Program("123456", 6, 1, periods[:1])
	if err == nil || short != nil {
		t.Fatal("accepted a day without midnight boundary")
	}
	short, err = Program("123456", 6, 1, []Period{{1440, 21}})
	if err != nil || len(short) != 1 {
		t.Fatal("short programme must not send an upper packet", short, err)
	}
}
