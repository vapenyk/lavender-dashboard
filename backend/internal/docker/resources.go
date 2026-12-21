package docker

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/moby/moby/api/types/container"
	moby "github.com/moby/moby/client"
)

type worker struct {
	cancel     context.CancelFunc
	sample     *ResourceSample
	historyKey string
}

type Collector struct {
	mu      sync.RWMutex
	workers map[string]*worker
}

func (c *Collector) Update(ctx context.Context, client *Client, containers []Container) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.workers == nil {
		c.workers = make(map[string]*worker)
	}
	running := map[string]bool{}
	historyKeys := HistoryKeys(containers)
	for _, row := range containers {
		if row.State != "running" {
			continue
		}
		running[row.ID] = true
		if w := c.workers[row.ID]; w != nil {
			w.historyKey = historyKeys[row.ID]
			continue
		}
		workerCtx, cancel := context.WithCancel(ctx)
		w := &worker{cancel: cancel, historyKey: historyKeys[row.ID]}
		c.workers[row.ID] = w
		go c.watch(workerCtx, client, row.ID, w)
	}
	for id, w := range c.workers {
		if !running[id] {
			w.cancel()
			delete(c.workers, id)
		}
	}
}

func (c *Collector) Current(id string) *ResourceSample {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if w := c.workers[id]; w != nil && w.sample != nil && time.Since(w.sample.SampleTime) <= 20*time.Second {
		return w.sample
	}
	return nil
}

func (c *Collector) HistorySamples() map[string]*ResourceSample {
	c.mu.RLock()
	defer c.mu.RUnlock()
	samples := make(map[string]*ResourceSample, len(c.workers))
	for _, w := range c.workers {
		if w.sample != nil && time.Since(w.sample.SampleTime) <= 20*time.Second {
			samples[w.historyKey] = w.sample
		}
	}
	return samples
}

func (c *Collector) watch(ctx context.Context, client *Client, id string, w *worker) {
	for ctx.Err() == nil {
		c.stream(ctx, client, id, w)
		select {
		case <-ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
	}
}

func (c *Collector) stream(ctx context.Context, client *Client, id string, w *worker) {
	streamCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	timer := time.AfterFunc(20*time.Second, cancel)
	defer timer.Stop()
	result, err := client.api.ContainerStats(streamCtx, id, moby.ContainerStatsOptions{Stream: true})
	if err != nil {
		return
	}
	defer result.Body.Close()
	decoder := json.NewDecoder(result.Body)
	var previous *container.StatsResponse
	for streamCtx.Err() == nil {
		var current container.StatsResponse
		if err := decoder.Decode(&current); err != nil {
			return
		}
		timer.Reset(20 * time.Second)
		if current.Read.IsZero() {
			current.Read = time.Now()
		}
		sample := sampleStats(current, previous)
		previous = &current
		c.mu.Lock()
		if c.workers[id] == w {
			w.sample = sample
		}
		c.mu.Unlock()
	}
}

func counterRate(current, previous uint64, elapsed float64) *float64 {
	if elapsed <= 0 || current < previous {
		return nil
	}
	rate := float64(current-previous) / elapsed
	return &rate
}

func cpuPercent(current, previous container.CPUStats) *float64 {
	total, old := current.CPUUsage.TotalUsage, previous.CPUUsage.TotalUsage
	if current.SystemUsage <= previous.SystemUsage || total < old {
		return nil
	}
	cpus := current.OnlineCPUs
	if cpus == 0 {
		cpus = uint32(len(current.CPUUsage.PercpuUsage))
	}
	if cpus == 0 {
		return nil
	}
	value := float64(total-old) / float64(current.SystemUsage-previous.SystemUsage) * float64(cpus) * 100
	return &value
}

func memoryUsage(stats container.MemoryStats) uint64 {
	// Docker CLI uses the appropriate inactive file cache for both cgroup versions.
	if cache, ok := stats.Stats["total_inactive_file"]; ok && cache < stats.Usage {
		return stats.Usage - cache
	}
	if cache, ok := stats.Stats["inactive_file"]; ok && cache < stats.Usage {
		return stats.Usage - cache
	}
	return stats.Usage
}

func blockTotals(stats container.BlkioStats) (read, write uint64) {
	for _, row := range stats.IoServiceBytesRecursive {
		switch strings.ToLower(row.Op) {
		case "read":
			read += row.Value
		case "write":
			write += row.Value
		}
	}
	return
}

func networkRates(now, prev map[string]container.NetworkStats, elapsed float64) (rx, tx *float64) {
	if len(now) == 0 || len(now) != len(prev) || elapsed <= 0 {
		return nil, nil
	}
	var received, sent uint64
	for name, n := range now {
		old, ok := prev[name]
		if !ok || n.RxBytes < old.RxBytes || n.TxBytes < old.TxBytes {
			return nil, nil
		}
		received += n.RxBytes - old.RxBytes
		sent += n.TxBytes - old.TxBytes
	}
	r, t := float64(received)/elapsed, float64(sent)/elapsed
	return &r, &t
}

func sampleStats(current container.StatsResponse, previous *container.StatsResponse) *ResourceSample {
	pids := current.PidsStats.Current
	read, write := blockTotals(current.BlkioStats)
	s := &ResourceSample{MemoryUsageBytes: memoryUsage(current.MemoryStats), MemoryLimitBytes: current.MemoryStats.Limit, BlockReadBytes: read, BlockWriteBytes: write, PIDs: &pids, SampleTime: current.Read, Source: "live"}
	if previous != nil {
		elapsed := current.Read.Sub(previous.Read).Seconds()
		s.CPUPercent = cpuPercent(current.CPUStats, previous.CPUStats)
		s.NetworkRxBytesPerSec, s.NetworkTxBytesPerSec = networkRates(current.Networks, previous.Networks, elapsed)
		oldRead, oldWrite := blockTotals(previous.BlkioStats)
		if current.BlkioStats.IoServiceBytesRecursive != nil && previous.BlkioStats.IoServiceBytesRecursive != nil {
			s.BlockReadBytesPerSec = counterRate(read, oldRead, elapsed)
			s.BlockWriteBytesPerSec = counterRate(write, oldWrite, elapsed)
		}
	}
	return s
}
