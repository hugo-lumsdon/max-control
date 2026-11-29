// Package history records bounded, minute-resolution Cube observations in flat files.
package history

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"maxcontrol/internal/cube"
)

const (
	DefaultBytes = 16 * 1024 * 1024
	recordSize   = 16
	chunkBytes   = 64 * 1024
	magic        = "MAXHIST1"
	actualFlag   = 1
	targetFlag   = 2
	cachedFlag   = 4
	mixedFlag    = 8
	offlineFlag  = 16
)

type Point struct {
	At      int64    `json:"at"`
	Actual  *float64 `json:"actual"`
	Target  *float64 `json:"target"`
	Cached  bool     `json:"cached"`
	Mixed   bool     `json:"mixed"`
	Offline bool     `json:"offline"`
}
type Series struct {
	Room   int     `json:"room"`
	Points []Point `json:"points"`
}
type Result struct {
	Series   []Series `json:"series"`
	Bytes    int64    `json:"bytes"`
	Limit    int64    `json:"limit"`
	Oldest   int64    `json:"oldest"`
	Interval int64    `json:"interval"`
	Error    string   `json:"error"`
}
type chunk struct {
	id   uint64
	path string
	size int64
}
type Store struct {
	mu        sync.Mutex
	dir       string
	limit     int64
	chunks    []chunk
	bytes     int64
	last      map[int]int64
	lastError string
}

// Open recovers complete records and ignores corrupt records. Only a partial
// trailing record is truncated; no record is trusted without its checksum.
func Open(directory string, limit int64) (*Store, error) {
	if limit < int64(len(magic)+recordSize) {
		return nil, fmt.Errorf("history limit is too small")
	}
	s := &Store{dir: filepath.Join(directory, "history"), limit: limit, last: map[int]int64{}}
	if e := os.MkdirAll(s.dir, 0700); e != nil {
		return nil, e
	}
	entries, e := os.ReadDir(s.dir)
	if e != nil {
		return nil, e
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || len(name) != 24 || !strings.HasSuffix(name, ".bin") {
			continue
		}
		id, e := strconv.ParseUint(strings.TrimSuffix(name, ".bin"), 10, 64)
		if e != nil {
			continue
		}
		path := filepath.Join(s.dir, name)
		f, e := os.Open(path)
		if e != nil {
			return nil, e
		}
		header := make([]byte, len(magic))
		_, e = io.ReadFull(f, header)
		f.Close()
		if e != nil || string(header) != magic {
			return nil, fmt.Errorf("invalid history header in %s", name)
		}
		info, e := os.Stat(path)
		if e != nil {
			return nil, e
		}
		size := int64(len(magic)) + (info.Size()-int64(len(magic)))/recordSize*recordSize
		if size != info.Size() {
			if e := os.Truncate(path, size); e != nil {
				return nil, e
			}
		}
		s.chunks = append(s.chunks, chunk{id, path, size})
		s.bytes += size
	}
	sort.Slice(s.chunks, func(i, j int) bool { return s.chunks[i].id < s.chunks[j].id })
	if e := s.trim(0); e != nil {
		return nil, e
	}
	e = s.scan(func(room int, p Point) {
		if p.At > s.last[room] {
			s.last[room] = p.At
		}
	})
	if e != nil {
		return nil, e
	}
	return s, nil
}
func (s *Store) trim(extra int64) error {
	for s.bytes+extra > s.limit && len(s.chunks) > 0 {
		oldest := s.chunks[0]
		if e := os.Remove(oldest.path); e != nil {
			return e
		}
		s.bytes -= oldest.size
		s.chunks = s.chunks[1:]
	}
	return nil
}
func (s *Store) scan(visit func(int, Point)) error {
	reader := bufio.NewReaderSize(nil, chunkBytes)
	for _, c := range s.chunks {
		f, e := os.Open(c.path)
		if e != nil {
			return e
		}
		if _, e = f.Seek(int64(len(magic)), io.SeekStart); e != nil {
			f.Close()
			return e
		}
		reader.Reset(f)
		b := make([]byte, recordSize)
		for {
			_, e = io.ReadFull(reader, b)
			if e == io.EOF {
				break
			}
			if e != nil {
				f.Close()
				return e
			}
			if crc32.ChecksumIEEE(b[:12]) != binary.LittleEndian.Uint32(b[12:]) {
				continue
			}
			at := int64(binary.LittleEndian.Uint32(b)) * 60
			room := int(binary.LittleEndian.Uint16(b[4:]))
			flags := binary.LittleEndian.Uint16(b[10:])
			p := Point{At: at, Cached: flags&cachedFlag != 0, Mixed: flags&mixedFlag != 0, Offline: flags&offlineFlag != 0}
			if flags&actualFlag != 0 {
				v := float64(int16(binary.LittleEndian.Uint16(b[6:]))) / 100
				p.Actual = &v
			}
			if flags&targetFlag != 0 {
				v := float64(int16(binary.LittleEndian.Uint16(b[8:]))) / 100
				p.Target = &v
			}
			visit(room, p)
		}
		f.Close()
	}
	return nil
}
func (s *Store) append(room int, p Point) error {
	extra := int64(recordSize)
	newChunk := len(s.chunks) == 0 || s.chunks[len(s.chunks)-1].size+extra > chunkBytes
	if newChunk {
		extra += int64(len(magic))
	}
	// Evict before writing, so record files never exceed the configured cap.
	nextID := uint64(1)
	if len(s.chunks) > 0 {
		nextID = s.chunks[len(s.chunks)-1].id + 1
	}
	if e := s.trim(extra); e != nil {
		return e
	}
	if len(s.chunks) == 0 {
		newChunk = true
	}
	if newChunk {
		if e := s.trim(int64(len(magic) + recordSize)); e != nil {
			return e
		}
		path := filepath.Join(s.dir, fmt.Sprintf("%020d.bin", nextID))
		if e := os.WriteFile(path, []byte(magic), 0600); e != nil {
			return e
		}
		s.chunks = append(s.chunks, chunk{nextID, path, int64(len(magic))})
		s.bytes += int64(len(magic))
	}
	b := make([]byte, recordSize)
	binary.LittleEndian.PutUint32(b, uint32(p.At/60))
	binary.LittleEndian.PutUint16(b[4:], uint16(room))
	flags := uint16(0)
	if p.Actual != nil {
		flags |= actualFlag
		binary.LittleEndian.PutUint16(b[6:], uint16(int16(math.Round(*p.Actual*100))))
	}
	if p.Target != nil {
		flags |= targetFlag
		binary.LittleEndian.PutUint16(b[8:], uint16(int16(math.Round(*p.Target*100))))
	}
	if p.Cached {
		flags |= cachedFlag
	}
	if p.Mixed {
		flags |= mixedFlag
	}
	if p.Offline {
		flags |= offlineFlag
	}
	binary.LittleEndian.PutUint16(b[10:], flags)
	binary.LittleEndian.PutUint32(b[12:], crc32.ChecksumIEEE(b[:12]))
	c := &s.chunks[len(s.chunks)-1]
	f, e := os.OpenFile(c.path, os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	// Write at the last known complete boundary: a failed write is safely replaced
	// by the next attempt instead of shifting all subsequent record boundaries.
	_, e = f.WriteAt(b, c.size)
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e == nil {
		e = closeErr
	}
	if e != nil {
		_ = os.Truncate(c.path, c.size)
		return e
	}
	c.size += recordSize
	s.bytes += recordSize
	s.last[room] = p.At
	return nil
}
func temperature(v *float64) bool {
	return v != nil && !math.IsNaN(*v) && !math.IsInf(*v, 0) && *v >= -50 && *v <= 100
}

// Capture uses the same room semantics as the live UI: wall measurement first,
// otherwise available valve readings; a target disagreement is never averaged.
// These are Cube observations, not independent proof of fresh RF measurements.
func (s *Store) Capture(snapshot cube.State, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	at := now.UTC().Truncate(time.Minute).Unix()
	if at < 0 || at/60 > math.MaxUint32 {
		s.lastError = "history clock outside supported range"
		return fmt.Errorf("%s", s.lastError)
	}
	synced, e := time.Parse(time.RFC3339, snapshot.LastSync)
	offline := !snapshot.Connected || e != nil || now.Sub(synced) > 90*time.Second
	for _, room := range snapshot.Rooms {
		if room.ID < 1 || room.ID > 65535 || s.last[room.ID] >= at {
			continue
		}
		p := Point{At: at, Offline: offline}
		var wall *cube.Device
		readings := []*cube.Device{}
		targets := map[float64]bool{}
		if !offline {
			for _, d := range snapshot.Devices {
				if d.RoomID != room.ID || d.Type < 1 || d.Type > 3 || !d.Valid {
					continue
				}
				if temperature(d.Target) {
					targets[*d.Target] = true
				}
				if temperature(d.Actual) {
					if d.Type == 3 {
						wall = d
					} else {
						readings = append(readings, d)
					}
				}
			}
			if wall != nil {
				v := *wall.Actual
				p.Actual = &v
				p.Cached = !wall.TemperatureReported
			} else if len(readings) > 0 {
				v := 0.0
				for _, d := range readings {
					v += *d.Actual
					p.Cached = p.Cached || !d.TemperatureReported
				}
				v /= float64(len(readings))
				p.Actual = &v
			}
			if len(targets) == 1 {
				for v := range targets {
					value := v
					p.Target = &value
				}
			}
			p.Mixed = len(targets) > 1
		}
		if e := s.append(room.ID, p); e != nil {
			s.lastError = e.Error()
			return e
		}
	}
	s.lastError = ""
	return nil
}

// Query bounds the response independently of retention. Downsampled measured
// values are bucket means; targets use the latest observation and stay stepped.
// Missing values break their own series instead of turning into zero degrees.
func (s *Store) Query(from, to int64, buckets int) (Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if from >= to || to-from <= 0 || to-from > 366*86400 || buckets < 1 || buckets > 1440 {
		return Result{}, fmt.Errorf("invalid history range or resolution")
	}
	interval := (to - from + int64(buckets) - 1) / int64(buckets)
	if interval < 60 {
		interval = 60
	}
	type aggregate struct {
		p             Point
		sum           float64
		count         int
		missing       bool
		targetMissing bool
	}
	rooms := map[int]map[int64]*aggregate{}
	result := Result{Series: []Series{}, Bytes: s.bytes, Limit: s.limit, Interval: interval, Error: s.lastError}
	e := s.scan(func(room int, p Point) {
		if result.Oldest == 0 || p.At < result.Oldest {
			result.Oldest = p.At
		}
		if p.At < from || p.At >= to {
			return
		}
		bucket := (p.At - from) / interval
		if rooms[room] == nil {
			rooms[room] = map[int64]*aggregate{}
		}
		a := rooms[room][bucket]
		if a == nil {
			a = &aggregate{}
			rooms[room][bucket] = a
		}
		a.p.At = p.At
		a.p.Target = p.Target
		if p.Target == nil {
			a.targetMissing = true
		}
		a.p.Cached = a.p.Cached || p.Cached
		a.p.Mixed = a.p.Mixed || p.Mixed
		a.p.Offline = a.p.Offline || p.Offline
		if p.Actual != nil {
			a.sum += *p.Actual
			a.count++
		} else {
			a.missing = true
		}
	})
	if e != nil {
		return result, e
	}
	ids := []int{}
	for room := range rooms {
		ids = append(ids, room)
	}
	sort.Ints(ids)
	for _, room := range ids {
		keys := []int64{}
		for k := range rooms[room] {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
		series := Series{Room: room, Points: []Point{}}
		for _, key := range keys {
			a := rooms[room][key]
			if a.targetMissing {
				a.p.Target = nil
			}
			if a.count > 0 && !a.missing {
				v := math.Round(a.sum/float64(a.count)*100) / 100
				a.p.Actual = &v
			}
			series.Points = append(series.Points, a.p)
		}
		result.Series = append(result.Series, series)
	}
	return result, nil
}
