package history

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/vapenyk/lavender-dashboard/backend/internal/docker"
)

func TestPersistentMinuteAverages(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Minute)
	start := now.Add(-2 * time.Minute)
	cpu, other := 10.0, 30.0
	sample := map[string]*docker.ResourceSample{"test": {SampleTime: start, CPUPercent: &cpu, MemoryUsageBytes: 100, MemoryLimitBytes: 1000}}
	if err := store.Record(sample, start); err != nil {
		t.Fatal(err)
	}
	// Repeated current samples must not count twice.
	if err := store.Record(sample, start.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	sample["test"] = &docker.ResourceSample{SampleTime: start.Add(5 * time.Second), CPUPercent: &other, MemoryUsageBytes: 300, MemoryLimitBytes: 1000}
	if err := store.Record(sample, start.Add(5*time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := store.Record(nil, now); err != nil {
		t.Fatal(err)
	}
	raw, err := store.Query(context.Background(), "test", "1h", now)
	if err != nil || len(raw.Points) != 2 {
		t.Fatalf("raw history: %+v %v", raw, err)
	}
	long, err := store.Query(context.Background(), "test", "7d", now)
	if err != nil || len(long.Points) != 1 || long.Points[0].CPUPercent == nil || *long.Points[0].CPUPercent != 20 || long.Points[0].MemoryUsedBytes != 200 {
		t.Fatalf("minute average: %+v %v", long, err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	persisted, err := store.Query(context.Background(), "test", "1h", now)
	if err != nil || len(persisted.Points) != 1 || persisted.Points[0].MemoryUsedBytes != 200 {
		t.Fatalf("persisted history: %+v %v", persisted, err)
	}
	if _, err := store.Query(context.Background(), "test", "invalid", now); err == nil {
		t.Fatal("invalid range accepted")
	}
}

func TestHistoryRetentionAndMemoryFallback(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Now().UTC().Truncate(time.Minute)
	before := now.Add(-retention - time.Hour)
	if err := store.Record(map[string]*docker.ResourceSample{"gone": {SampleTime: before}}, before); err != nil {
		t.Fatal(err)
	}
	if err := store.Record(nil, before.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := store.Record(nil, now); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := store.db.QueryRow("SELECT count(*) FROM minute_samples").Scan(&count); err != nil || count != 0 {
		t.Fatalf("expired row not pruned: %d %v", count, err)
	}
	memory, _ := Open("")
	if err := memory.Record(map[string]*docker.ResourceSample{"live": {SampleTime: now}}, now); err != nil {
		t.Fatal(err)
	}
	raw, _ := memory.Query(context.Background(), "live", "1h", now)
	long, _ := memory.Query(context.Background(), "live", "6h", now)
	if len(raw.Points) != 1 || !raw.Enabled || long.Enabled {
		t.Fatal("memory fallback ranges incorrect")
	}
}

func TestBatchedWritesAndLegacyHistory(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	start := time.Now().UTC().Truncate(time.Minute)
	cpu := 10.0
	for i, id := range []string{"old-container", "compose-service", "compose-service", "compose-service"} {
		when := start.Add(time.Duration(i) * time.Minute)
		if err := store.Record(map[string]*docker.ResourceSample{id: {
			SampleTime: when, CPUPercent: &cpu, MemoryUsageBytes: 100,
		}}, when); err != nil {
			t.Fatal(err)
		}
	}
	var count int
	if err := store.db.QueryRow("SELECT count(*) FROM minute_samples").Scan(&count); err != nil || count != 0 {
		t.Fatalf("wrote incomplete batch: %d %v", count, err)
	}
	upgraded, err := store.QueryWithLegacy(context.Background(), "compose-service", "old-container", "6h", start.Add(4*time.Minute))
	if err != nil || len(upgraded.Points) != 4 || !upgraded.HasMinuteAverages {
		t.Fatalf("legacy and pending points: %+v %v", upgraded, err)
	}
	if err := store.Record(nil, start.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := store.db.QueryRow("SELECT count(*) FROM minute_samples").Scan(&count); err != nil || count != 4 {
		t.Fatalf("completed batch: %d %v", count, err)
	}
	replaced, err := store.QueryWithLegacy(context.Background(), "compose-service", "new-container", "6h", start.Add(5*time.Minute))
	if err != nil || len(replaced.Points) != 3 {
		t.Fatalf("service history after replacement: %+v %v", replaced, err)
	}
}

func TestMixedResolutionAverageAndPointLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	start := time.Now().UTC().Truncate(time.Minute)
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	low, high := 10.0, 30.0
	for i := 0; i < 12; i++ {
		when := start.Add(time.Duration(i) * SampleInterval)
		if err := store.Record(map[string]*docker.ResourceSample{"cid": {
			SampleTime: when, CPUPercent: &low, MemoryUsageBytes: 100,
		}}, when); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	when := start.Add(time.Minute)
	if err := store.Record(map[string]*docker.ResourceSample{"cid": {
		SampleTime: when, CPUPercent: &high, MemoryUsageBytes: 300,
	}}, when); err != nil {
		t.Fatal(err)
	}
	mixed, err := store.Query(context.Background(), "cid", "1h", when)
	if err != nil || len(mixed.Points) != 2 || mixed.Averages["cpuPercent"] != (12*low+high)/13 {
		t.Fatalf("mixed average: %+v %v", mixed, err)
	}
	long, err := store.QueryWithLimit(context.Background(), "cid", "cid", "7d", when, 1)
	if err != nil || long.RecordedPoints != 2 || long.BucketSeconds != 120 || long.Averages["cpuPercent"] != mixed.Averages["cpuPercent"] {
		t.Fatalf("limited history: %+v %v", long, err)
	}
}
