package history

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"maxcontrol/internal/cube"
)

func value(v float64) *float64 { return &v }
func fixture(now time.Time) cube.State {
	return cube.State{Connected: true, LastSync: now.Format(time.RFC3339), Rooms: []cube.Room{{ID: 1, Name: "Room"}}, Devices: []*cube.Device{
		{RoomID: 1, Type: 1, Valid: true, Actual: value(20), Target: value(21), TemperatureReported: true, ActualUpdated: now.Format(time.RFC3339)},
		{RoomID: 1, Type: 1, Valid: true, Actual: value(22), Target: value(21)},
	}}
}
func query(t *testing.T, s *Store, now time.Time) Result {
	t.Helper()
	r, e := s.Query(now.Add(-time.Hour).Unix(), now.Add(time.Hour).Unix(), 1440)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func TestRoomHistoryPersistsDeduplicatesAndUsesWall(t *testing.T) {
	dir := t.TempDir()
	s, e := Open(dir, DefaultBytes)
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now().UTC().Truncate(time.Minute)
	snap := fixture(now)
	if e = s.Capture(snap, now); e != nil {
		t.Fatal(e)
	}
	s.Capture(snap, now.Add(15*time.Second))
	r := query(t, s, now)
	if len(r.Series) != 1 || len(r.Series[0].Points) != 1 {
		t.Fatal("duplicate minute", r)
	}
	p := r.Series[0].Points[0]
	if *p.Actual != 21 || *p.Target != 21 || !p.Cached {
		t.Fatal("incorrect room aggregation", p)
	}
	snap.Devices = append(snap.Devices, &cube.Device{RoomID: 1, Type: 3, Valid: true, Actual: value(19.5), Target: value(21), TemperatureReported: true, ActualUpdated: now.Add(time.Minute).Format(time.RFC3339)})
	later := now.Add(time.Minute)
	snap.LastSync = later.Format(time.RFC3339)
	s.Capture(snap, later)
	s, e = Open(dir, DefaultBytes)
	if e != nil {
		t.Fatal(e)
	}
	s.Capture(snap, later)
	r = query(t, s, now)
	points := r.Series[0].Points
	if len(points) != 2 || *points[1].Actual != 19.5 || points[1].Cached {
		t.Fatal("wall/restart", points)
	}
}
func TestMissingMixedAndOfflineSamplesAreNeverInvented(t *testing.T) {
	s, _ := Open(t.TempDir(), DefaultBytes)
	now := time.Now().UTC().Truncate(time.Minute)
	snap := fixture(now)
	snap.Devices[0].Actual = nil
	snap.Devices[1].Target = value(19)
	s.Capture(snap, now)
	p := query(t, s, now).Series[0].Points[0]
	if p.Actual == nil || *p.Actual != 22 || p.Target != nil || !p.Mixed {
		t.Fatal("mixed target or missing reading invented", p)
	}
	snap.Devices[1].Actual = value(math.NaN())
	later := now.Add(time.Minute)
	snap.LastSync = later.Format(time.RFC3339)
	s.Capture(snap, later)
	snap.Connected = false
	s.Capture(snap, now.Add(2*time.Minute))
	snap.Connected = true
	s.Capture(snap, now.Add(4*time.Minute)) // stale snapshot
	points := query(t, s, now).Series[0].Points
	if points[1].Actual != nil || !points[2].Offline || points[2].Target != nil || !points[3].Offline {
		t.Fatal("unavailable data plotted", points)
	}
}
func TestCapEvictsOldestAndRestartRetainsNewest(t *testing.T) {
	dir := t.TempDir()
	limit := int64(160)
	s, _ := Open(dir, limit)
	now := time.Now().UTC().Truncate(time.Minute)
	for i := 0; i < 20; i++ {
		at := now.Add(time.Duration(i) * time.Minute)
		snap := fixture(at)
		snap.Devices[0].Actual = value(float64(i))
		snap.Devices[1].Actual = nil
		if e := s.Capture(snap, at); e != nil {
			t.Fatal(e)
		}
		files, _ := os.ReadDir(filepath.Join(dir, "history"))
		var total int64
		for _, f := range files {
			info, _ := f.Info()
			total += info.Size()
		}
		if total > limit {
			t.Fatalf("disk cap exceeded: %d > %d", total, limit)
		}
	}
	s, e := Open(dir, limit)
	if e != nil {
		t.Fatal(e)
	}
	r := query(t, s, now)
	points := r.Series[0].Points
	if points[len(points)-1].At != now.Add(19*time.Minute).Unix() || r.Bytes > limit {
		t.Fatal("latest data lost", r)
	}
}
func TestRecoveryTruncatesPartialTailAndSkipsBadCRC(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir, DefaultBytes)
	now := time.Now().UTC().Truncate(time.Minute)
	s.Capture(fixture(now), now)
	path := s.chunks[0].path
	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
	f.Write([]byte{1, 2, 3})
	f.Close()
	s, e := Open(dir, DefaultBytes)
	if e != nil {
		t.Fatal(e)
	}
	info, _ := os.Stat(path)
	if info.Size() != int64(len(magic)+recordSize) {
		t.Fatal("partial tail not removed")
	}
	b, _ := os.ReadFile(path)
	b[len(magic)+10] ^= 0xff
	os.WriteFile(path, b, 0600)
	s, e = Open(dir, DefaultBytes)
	if e != nil {
		t.Fatal(e)
	}
	if len(query(t, s, now).Series) != 0 {
		t.Fatal("corrupt record returned invented temperature")
	}
}
func TestDownsamplingKeepsGapsAndLatestTarget(t *testing.T) {
	s, _ := Open(t.TempDir(), DefaultBytes)
	now := time.Now().UTC().Truncate(time.Minute)
	for i := 0; i < 4; i++ {
		at := now.Add(time.Duration(i) * time.Minute)
		snap := fixture(at)
		snap.Devices = snap.Devices[:1]
		snap.Devices[0].Actual = value(float64(18 + i))
		snap.Devices[0].Target = value(float64(20 + i))
		if i == 1 {
			snap.Devices[0].Actual = nil
		}
		s.Capture(snap, at)
	}
	r, e := s.Query(now.Unix(), now.Add(4*time.Minute).Unix(), 2)
	if e != nil {
		t.Fatal(e)
	}
	p := r.Series[0].Points
	if len(p) != 2 || p[0].Actual != nil || *p[0].Target != 21 || *p[1].Actual != 20.5 || *p[1].Target != 23 {
		t.Fatal("incorrect downsampling", p)
	}
}
func TestBadHeaderAndIOFailureRemainVisible(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir, DefaultBytes)
	now := time.Now().UTC().Truncate(time.Minute)
	s.Capture(fixture(now), now)
	os.Remove(s.chunks[0].path)
	os.Mkdir(s.chunks[0].path, 0700)
	if e := s.Capture(fixture(now.Add(time.Minute)), now.Add(time.Minute)); e == nil {
		t.Fatal("write error hidden")
	}
	if _, e := s.Query(now.Add(-time.Minute).Unix(), now.Add(time.Hour).Unix(), 100); e == nil {
		t.Fatal("read error hidden")
	}
	dir = t.TempDir()
	os.Mkdir(filepath.Join(dir, "history"), 0700)
	os.WriteFile(filepath.Join(dir, "history", "00000000000000000001.bin"), []byte("bad"), 0600)
	if _, e := Open(dir, DefaultBytes); e == nil {
		t.Fatal("unknown format overwritten")
	}
}
func TestQueryValidationAndSmallerCap(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir, DefaultBytes)
	now := time.Now().UTC().Truncate(time.Minute)
	s.Capture(fixture(now), now)
	for _, rangeArgs := range [][3]int64{{0, 0, 10}, {0, 367 * 86400, 10}, {0, 3600, 0}, {0, 3600, 1441}} {
		if _, e := s.Query(rangeArgs[0], rangeArgs[1], int(rangeArgs[2])); e == nil {
			t.Fatal("invalid query accepted")
		}
	}
	if _, e := Open(dir, 10); e == nil {
		t.Fatal("impossible cap accepted")
	}
	s, e := Open(dir, 32)
	if e != nil {
		t.Fatal(e)
	}
	if r := query(t, s, now); r.Bytes > 32 {
		t.Fatal("reduced cap ignored")
	}
}

func TestChunkRotationEvictsClosedFilesAndKeepsNewSamples(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir, int64(chunkBytes+128))
	now := time.Now().UTC().Truncate(time.Minute)
	s.Capture(fixture(now), now)
	path := s.chunks[0].path
	b, _ := os.ReadFile(path)
	record := b[len(magic):]
	full := append([]byte{}, []byte(magic)...)
	for len(full)+recordSize <= chunkBytes {
		full = append(full, record...)
	}
	if e := os.WriteFile(path, full, 0600); e != nil {
		t.Fatal(e)
	}
	s, e := Open(dir, int64(chunkBytes+128))
	if e != nil {
		t.Fatal(e)
	}
	for i := 1; i <= 10; i++ {
		at := now.Add(time.Duration(i) * time.Minute)
		if e := s.Capture(fixture(at), at); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := os.Stat(path); !os.IsNotExist(e) {
		t.Fatal("old full chunk was not evicted")
	}
	r := query(t, s, now)
	if r.Bytes > r.Limit || len(r.Series) == 0 {
		t.Fatal("rotation failed", r)
	}
}

func TestRepeatedPacketDoesNotMakeOldMeasurementFresh(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Minute)
	for _, kind := range []int{1, 3} {
		s, err := Open(t.TempDir(), DefaultBytes)
		if err != nil {
			t.Fatal(err)
		}
		snap := fixture(now)
		snap.Devices = snap.Devices[:1]
		d := snap.Devices[0]
		d.Type = kind
		d.ActualUpdated = now.Add(-2 * time.Hour).Format(time.RFC3339)
		if err = s.Capture(snap, now); err != nil {
			t.Fatal(err)
		}
		if !query(t, s, now).Series[0].Points[0].Cached {
			t.Fatal("repeated old packet marked fresh", kind)
		}
		later := now.Add(time.Minute)
		snap.LastSync = later.Format(time.RFC3339)
		d.ActualUpdated = later.Format(time.RFC3339)
		s.Capture(snap, later)
		points := query(t, s, now).Series[0].Points
		if points[1].Cached {
			t.Fatal("new observation marked retained", kind)
		}
	}
}
