// Package history retains recent Docker samples and persistent minute averages.
package history

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/vapenyk/lavender-dashboard/backend/internal/docker"
	_ "modernc.org/sqlite"
)

const (
	SampleInterval = 5 * time.Second
	flushInterval  = 5 * time.Minute
	retention      = 7 * 24 * time.Hour
	ringCapacity   = int(time.Hour/SampleInterval) + 1
)

type Point struct {
	Timestamp             time.Time `json:"timestamp"`
	IntervalSeconds       int       `json:"intervalSeconds,omitempty"`
	CPUPercent            *float64  `json:"cpuPercent"`
	MemoryUsedBytes       uint64    `json:"memoryUsedBytes"`
	MemoryLimitBytes      uint64    `json:"memoryLimitBytes"`
	NetworkRxBytesPerSec  *float64  `json:"networkRxBytesPerSecond"`
	NetworkTxBytesPerSec  *float64  `json:"networkTxBytesPerSecond"`
	BlockReadBytesPerSec  *float64  `json:"blockReadBytesPerSecond"`
	BlockWriteBytesPerSec *float64  `json:"blockWriteBytesPerSecond"`
}

type History struct {
	Enabled               bool               `json:"enabled"`
	BucketSeconds         int                `json:"bucketSeconds"`
	SampleIntervalSeconds int                `json:"sampleIntervalSeconds"`
	HasMinuteAverages     bool               `json:"hasMinuteAverages"`
	RecordedPoints        int                `json:"recordedPoints"`
	Averages              map[string]float64 `json:"averages"`
	Points                []Point            `json:"points"`
	From                  time.Time          `json:"from"`
	To                    time.Time          `json:"to"`
}

type ring struct {
	points []Point
	next   int
	last   time.Time
}

func (r *ring) append(p Point) {
	if len(r.points) < ringCapacity {
		r.points = append(r.points, p)
	} else {
		r.points[r.next] = p
	}
	r.next = (r.next + 1) % ringCapacity
	r.last = p.Timestamp
}

func (r *ring) since(from time.Time) []Point {
	result := make([]Point, 0, len(r.points))
	start := 0
	if len(r.points) == ringCapacity {
		start = r.next
	}
	for i := range r.points {
		p := r.points[(start+i)%len(r.points)]
		if !p.Timestamp.Before(from) {
			result = append(result, p)
		}
	}
	return result
}

var metricNames = []string{"cpu", "memory", "limit", "rx", "tx", "read", "write"}

type stat struct {
	sum   float64
	count int64
}
type aggregate [7]stat
type bucketKey struct {
	id     string
	minute int64
}

func (a *aggregate) add(p Point) {
	memory, limit := float64(p.MemoryUsedBytes), float64(p.MemoryLimitBytes)
	values := []*float64{p.CPUPercent, &memory, &limit, p.NetworkRxBytesPerSec, p.NetworkTxBytesPerSec, p.BlockReadBytesPerSec, p.BlockWriteBytesPerSec}
	for i, v := range values {
		if v != nil {
			a[i].sum += *v
			a[i].count++
		}
	}
}

func (a *aggregate) merge(other aggregate) {
	for i, value := range other {
		a[i].sum += value.sum
		a[i].count += value.count
	}
}

func (a aggregate) point(minute int64) Point {
	mean := func(i int) *float64 {
		if a[i].count == 0 {
			return nil
		}
		v := a[i].sum / float64(a[i].count)
		return &v
	}
	var memory, limit uint64
	if v := mean(1); v != nil {
		memory = uint64(*v)
	}
	if v := mean(2); v != nil {
		limit = uint64(*v)
	}
	return Point{Timestamp: time.Unix(minute, 0).UTC(), IntervalSeconds: 60, CPUPercent: mean(0), MemoryUsedBytes: memory, MemoryLimitBytes: limit, NetworkRxBytesPerSec: mean(3), NetworkTxBytesPerSec: mean(4), BlockReadBytesPerSec: mean(5), BlockWriteBytesPerSec: mean(6)}
}

type Store struct {
	mu        sync.Mutex
	db        *sql.DB
	rings     map[string]*ring
	pending   map[bucketKey]*aggregate
	columns   []string
	upsert    string
	nextPrune time.Time
	nextFlush time.Time
}

// Open returns a usable in-memory store even if persistent storage fails.
func Open(path string) (*Store, error) {
	s := &Store{rings: make(map[string]*ring), pending: make(map[bucketKey]*aggregate)}
	if path == "" {
		return s, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return s, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return s, err
	}
	db.SetMaxOpenConns(1)
	var columns, assignments, definitions []string
	for _, name := range metricNames {
		for _, suffix := range []string{"sum", "count"} {
			col := name + "_" + suffix
			typ := "REAL"
			if suffix == "count" {
				typ = "INTEGER"
			}
			columns = append(columns, col)
			definitions = append(definitions, col+" "+typ+" NOT NULL")
			assignments = append(assignments, col+"="+col+"+excluded."+col)
		}
	}
	schema := "CREATE TABLE IF NOT EXISTS minute_samples (container_id TEXT NOT NULL, bucket INTEGER NOT NULL," + strings.Join(definitions, ",") + ",PRIMARY KEY(container_id,bucket)); CREATE INDEX IF NOT EXISTS minute_samples_bucket ON minute_samples(bucket)"
	for _, statement := range []string{"PRAGMA journal_mode=WAL", "PRAGMA synchronous=NORMAL", "PRAGMA temp_store=MEMORY", "PRAGMA busy_timeout=3000", schema} {
		if _, err := db.Exec(statement); err != nil {
			db.Close()
			return s, err
		}
	}
	s.db = db
	s.columns = columns
	s.upsert = "INSERT INTO minute_samples(container_id,bucket," + strings.Join(columns, ",") + ") VALUES(" + strings.TrimSuffix(strings.Repeat("?,", len(columns)+2), ",") + ") ON CONFLICT(container_id,bucket) DO UPDATE SET " + strings.Join(assignments, ",")
	return s, nil
}

func (s *Store) Record(samples map[string]*docker.ResourceSample, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cutoff := now.Add(-time.Hour)
	for id, r := range s.rings {
		if r.last.Before(cutoff) {
			delete(s.rings, id)
		}
	}
	for id, sample := range samples {
		if sample == nil || sample.SampleTime.Before(cutoff) || sample.SampleTime.After(now.Add(time.Minute)) {
			continue
		}
		r := s.rings[id]
		if r == nil {
			r = &ring{}
			s.rings[id] = r
		}
		if !sample.SampleTime.After(r.last) {
			continue
		}
		p := Point{Timestamp: sample.SampleTime.UTC(), IntervalSeconds: int(SampleInterval.Seconds()), CPUPercent: sample.CPUPercent, MemoryUsedBytes: sample.MemoryUsageBytes, MemoryLimitBytes: sample.MemoryLimitBytes, NetworkRxBytesPerSec: sample.NetworkRxBytesPerSec, NetworkTxBytesPerSec: sample.NetworkTxBytesPerSec, BlockReadBytesPerSec: sample.BlockReadBytesPerSec, BlockWriteBytesPerSec: sample.BlockWriteBytesPerSec}
		r.append(p)
		if s.db != nil {
			key := bucketKey{id: id, minute: p.Timestamp.Truncate(time.Minute).Unix()}
			a := s.pending[key]
			if a == nil {
				a = &aggregate{}
				s.pending[key] = a
			}
			a.add(p)
		}
	}
	return s.flush(now, false)
}

func (s *Store) flush(now time.Time, all bool) error {
	if s.db == nil {
		return nil
	}
	prune := !now.Before(s.nextPrune)
	if !all && !prune && now.Before(s.nextFlush) {
		return nil
	}
	minute := now.Truncate(time.Minute).Unix()
	cutoff := now.Add(-retention).Unix()
	var keys []bucketKey
	for key := range s.pending {
		if key.minute < cutoff {
			delete(s.pending, key)
			continue
		}
		if all || key.minute < minute {
			keys = append(keys, key)
		}
	}
	if len(keys) == 0 && !prune {
		s.nextFlush = now.Add(flushInterval)
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, key := range keys {
		values := []any{key.id, key.minute}
		for _, v := range s.pending[key] {
			values = append(values, v.sum, v.count)
		}
		if _, err := tx.Exec(s.upsert, values...); err != nil {
			return err
		}
	}
	if prune {
		if _, err := tx.Exec("DELETE FROM minute_samples WHERE bucket < ?", cutoff); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	for _, key := range keys {
		delete(s.pending, key)
	}
	if prune {
		s.nextPrune = now.Add(time.Hour)
	}
	s.nextFlush = now.Add(flushInterval)
	return nil
}

func duration(window string) (time.Duration, error) {
	switch window {
	case "1h":
		return time.Hour, nil
	case "6h":
		return 6 * time.Hour, nil
	case "24h":
		return 24 * time.Hour, nil
	case "7d":
		return retention, nil
	}
	return 0, fmt.Errorf("invalid history range")
}

func (s *Store) Query(ctx context.Context, id, window string, now time.Time) (History, error) {
	return s.QueryWithLegacy(ctx, id, id, window, now)
}

// QueryWithLegacy includes any existing instance-ID history from before
// Compose identity-based recording. Existing database rows are never rewritten.
func (s *Store) QueryWithLegacy(ctx context.Context, id, legacyID, window string, now time.Time) (History, error) {
	return s.QueryWithLimit(ctx, id, legacyID, window, now, 0)
}

// QueryWithLimit optionally combines minute averages into larger time buckets.
// Original counts and sums are retained for accurate range averages.
func (s *Store) QueryWithLimit(ctx context.Context, id, legacyID, window string, now time.Time, maxPoints int) (History, error) {
	span, err := duration(window)
	if err != nil {
		return History{}, err
	}
	h := History{Enabled: true, SampleIntervalSeconds: int(SampleInterval.Seconds()), BucketSeconds: 60, From: now.Add(-span).UTC(), To: now.UTC(), Points: []Point{}}
	s.mu.Lock()
	defer s.mu.Unlock()
	var raw []Point
	if window == "1h" {
		if r := s.rings[id]; r != nil {
			raw = r.since(h.From)
		}
		if legacyID != id {
			if r := s.rings[legacyID]; r != nil {
				raw = append(raw, r.since(h.From)...)
				sort.Slice(raw, func(i, j int) bool { return raw[i].Timestamp.Before(raw[j].Timestamp) })
			}
		}
		h.BucketSeconds = int(SampleInterval.Seconds())
	} else if s.db == nil {
		h.Enabled = false
		return h, nil
	}
	minutes := map[int64]aggregate{}
	from := h.From.Truncate(time.Minute).Unix()
	end := h.To.Truncate(time.Minute).Unix()
	if len(raw) > 0 {
		end = raw[0].Timestamp.Truncate(time.Minute).Unix() - 1
	}
	if s.db != nil {
		rows, err := s.db.QueryContext(ctx, "SELECT bucket,"+strings.Join(s.columns, ",")+" FROM minute_samples WHERE container_id IN (?,?) AND bucket BETWEEN ? AND ? ORDER BY bucket", id, legacyID, from, end)
		if err != nil {
			return h, err
		}
		for rows.Next() {
			var minute int64
			var a aggregate
			dest := []any{&minute}
			for i := range a {
				dest = append(dest, &a[i].sum, &a[i].count)
			}
			if err := rows.Scan(dest...); err != nil {
				rows.Close()
				return h, err
			}
			combined := minutes[minute]
			for i, v := range a {
				combined[i].sum += v.sum
				combined[i].count += v.count
			}
			minutes[minute] = combined
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return h, err
		}
	}
	for key, pending := range s.pending {
		if (key.id != id && key.id != legacyID) || key.minute < from || key.minute > end {
			continue
		}
		a := minutes[key.minute]
		for i, v := range pending {
			a[i].sum += v.sum
			a[i].count += v.count
		}
		minutes[key.minute] = a
	}
	keys := make([]int64, 0, len(minutes))
	for minute := range minutes {
		keys = append(keys, minute)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	h.HasMinuteAverages = len(keys) > 0
	h.RecordedPoints = len(keys) + len(raw)
	var total aggregate
	for _, minute := range keys {
		total.merge(minutes[minute])
	}
	for _, point := range raw {
		total.add(point)
	}
	h.Averages = make(map[string]float64)
	for i, name := range []string{"cpuPercent", "memoryUsedBytes", "memoryLimitBytes", "networkRxBytesPerSecond", "networkTxBytesPerSecond", "blockReadBytesPerSecond", "blockWriteBytesPerSecond"} {
		if total[i].count > 0 {
			h.Averages[name] = total[i].sum / float64(total[i].count)
		}
	}
	bucketSeconds := int64(60)
	if window != "1h" && maxPoints > 0 && len(keys) > maxPoints {
		bucketSeconds *= int64((len(keys) + maxPoints - 1) / maxPoints)
		h.BucketSeconds = int(bucketSeconds)
	}
	for i := 0; i < len(keys); {
		minute := keys[i]
		bucketEnd := (minute/bucketSeconds + 1) * bucketSeconds
		var combined aggregate
		for ; i < len(keys) && keys[i] < bucketEnd; i++ {
			if keys[i] > minute && keys[i]-keys[i-1] > 60 {
				break
			}
			combined.merge(minutes[keys[i]])
		}
		p := combined.point(minute)
		p.IntervalSeconds = int(bucketSeconds)
		if p.Timestamp.Before(h.From) {
			p.Timestamp = h.From
		}
		h.Points = append(h.Points, p)
	}
	h.Points = append(h.Points, raw...)
	return h, nil
}

func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return nil
	}
	err := s.flush(time.Now(), true)
	closeErr := s.db.Close()
	if err != nil {
		return err
	}
	return closeErr
}
