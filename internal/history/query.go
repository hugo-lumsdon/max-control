// Queries aggregate retained observations without changing the underlying files.
package history

import (
	"fmt"
	"math"
	"sort"
)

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
