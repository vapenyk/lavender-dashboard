package main

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

// Arcane reports Docker CPU percentages: 100% represents one logical CPU.
type resourceSample struct {
	CPUPercent            *float64  `json:"cpuPercent"`
	MemoryUsageBytes      uint64    `json:"memoryUsageBytes"`
	MemoryLimitBytes      uint64    `json:"memoryLimitBytes"`
	NetworkRxBytesPerSec  *float64  `json:"networkRxBytesPerSecond"`
	NetworkTxBytesPerSec  *float64  `json:"networkTxBytesPerSecond"`
	BlockReadBytes        uint64    `json:"blockReadBytes"`
	BlockWriteBytes       uint64    `json:"blockWriteBytes"`
	BlockReadBytesPerSec  *float64  `json:"blockReadBytesPerSecond"`
	BlockWriteBytesPerSec *float64  `json:"blockWriteBytesPerSecond"`
	PIDs                  *uint64   `json:"pids"`
	SampleTime            time.Time `json:"sampleTime"`
	Source                string    `json:"source"`
}

type resourcePoint struct {
	Timestamp             time.Time `json:"timestamp"`
	CPUPercent            *float64  `json:"cpuPercent"`
	MemoryUsedBytes       uint64    `json:"memoryUsedBytes"`
	MemoryLimitBytes      uint64    `json:"memoryLimitBytes"`
	NetworkRxBytesPerSec  *float64  `json:"networkRxBytesPerSecond"`
	NetworkTxBytesPerSec  *float64  `json:"networkTxBytesPerSecond"`
	BlockReadBytesPerSec  *float64  `json:"blockReadBytesPerSecond"`
	BlockWriteBytesPerSec *float64  `json:"blockWriteBytesPerSecond"`
}

type containerHistory struct {
	Enabled               bool            `json:"enabled"`
	BucketSeconds         int             `json:"bucketSeconds"`
	SampleIntervalSeconds int             `json:"sampleIntervalSeconds"`
	Points                []resourcePoint `json:"points"`
	From                  time.Time       `json:"from"`
	To                    time.Time       `json:"to"`
}

type resourceRow struct {
	ID      string          `json:"id"`
	Name    string          `json:"name"`
	Project string          `json:"project"`
	Image   string          `json:"image"`
	State   string          `json:"state"`
	Sample  *resourceSample `json:"sample"`
}

func resources(containers []container) []resourceRow {
	rows := make([]resourceRow, 0, len(containers))
	for _, c := range containers {
		name := first(c.Labels["lavender.name"], displayName(first(c.Labels["com.docker.compose.service"], containerName(c))))
		if c.Labels["lavender.hidden"] == "true" {
			// Still account for this container in resource totals.
			name = first(c.Labels["lavender.name"], displayName(containerName(c)))
		}
		rows = append(rows, resourceRow{ID: c.ID, Name: name, Project: c.Labels["com.docker.compose.project"], Image: c.Image, State: c.State, Sample: c.ResourceSample})
	}
	sort.Slice(rows, func(i, j int) bool { return strings.ToLower(rows[i].Name) < strings.ToLower(rows[j].Name) })
	return rows
}

func (c apiClient) containerHistory(ctx context.Context, agent, id, window string) (containerHistory, error) {
	var response struct {
		Success bool
		Data    containerHistory
	}
	address := strings.TrimRight(c.cfg.ArcaneURL, "/") + "/api/agents/" + url.PathEscape(agent) + "/containers/" + url.PathEscape(id) + "/metrics?range=" + url.QueryEscape(window)
	err := c.get(ctx, address, "X-Api-Key", c.cfg.ArcaneKey, &response)
	if err == nil && !response.Success {
		err = fmt.Errorf("unsuccessful metrics response")
	}
	return response.Data, err
}

type resourceCollector struct {
	mu      sync.RWMutex
	key     string
	cancel  context.CancelFunc
	samples map[string]*resourceSample
}

func (r *resourceCollector) update(c apiClient, agent string, containers []container) {
	var ids []string
	for _, container := range containers {
		if container.State == "running" {
			ids = append(ids, container.ID)
		}
	}
	sort.Strings(ids)
	key := agent + ":" + strings.Join(ids, ",")
	r.mu.Lock()
	defer r.mu.Unlock()
	if key == r.key {
		return
	}
	if r.cancel != nil {
		r.cancel()
	}
	r.key = key
	r.samples = make(map[string]*resourceSample)
	if len(ids) == 0 || agent == "" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	r.cancel = cancel
	// Arcane's batch subscription supports up to 500 container IDs.
	const batchLimit = 500
	for offset := 0; offset < len(ids); offset += batchLimit {
		go r.watch(ctx, c, agent, key, ids[offset:min(offset+batchLimit, len(ids))])
	}
}

func (r *resourceCollector) current(id string) *resourceSample {
	r.mu.RLock()
	defer r.mu.RUnlock()
	sample := r.samples[id]
	if sample == nil || time.Since(sample.SampleTime) > 2*time.Minute {
		return nil
	}
	return sample
}

func (r *resourceCollector) publish(key string, samples map[string]*resourceSample) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if key != r.key {
		return
	}
	for id, sample := range samples {
		if sample != nil {
			r.samples[id] = sample
		}
	}
}

func (r *resourceCollector) watch(ctx context.Context, c apiClient, agent, key string, ids []string) {
	for ctx.Err() == nil {
		if err := r.stream(ctx, c, agent, key, ids); ctx.Err() == nil && err != nil {
			// Older Arcane versions and temporary WebSocket failures can still use
			// the persisted resource history without demanding extra permissions.
			for _, id := range ids {
				if ctx.Err() != nil {
					return
				}
				history, err := c.containerHistory(ctx, agent, id, "1h")
				if err != nil || len(history.Points) == 0 {
					continue
				}
				p := history.Points[len(history.Points)-1]
				r.publish(key, map[string]*resourceSample{id: {
					CPUPercent: p.CPUPercent, MemoryUsageBytes: p.MemoryUsedBytes, MemoryLimitBytes: p.MemoryLimitBytes,
					NetworkRxBytesPerSec: p.NetworkRxBytesPerSec, NetworkTxBytesPerSec: p.NetworkTxBytesPerSec,
					BlockReadBytesPerSec: p.BlockReadBytesPerSec, BlockWriteBytesPerSec: p.BlockWriteBytesPerSec,
					SampleTime: p.Timestamp, Source: "history",
				}})
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(10 * time.Second):
		}
	}
}

func counterRate(current, previous uint64, elapsed float64) *float64 {
	if elapsed <= 0 || current < previous {
		return nil
	}
	rate := float64(current-previous) / elapsed
	return &rate
}

func (r *resourceCollector) stream(ctx context.Context, c apiClient, agent, key string, ids []string) error {
	address, err := url.Parse(strings.TrimRight(c.cfg.ArcaneURL, "/") + "/api/agents/" + url.PathEscape(agent) + "/ws/containers/stats")
	if err != nil {
		return err
	}
	if address.Scheme == "https" {
		address.Scheme = "wss"
	} else {
		address.Scheme = "ws"
	}
	headers := http.Header{"X-Api-Key": []string{c.cfg.ArcaneKey}}
	dialCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	conn, _, err := websocket.Dial(dialCtx, address.String(), &websocket.DialOptions{
		HTTPClient: &http.Client{CheckRedirect: c.http.CheckRedirect}, HTTPHeader: headers,
	})
	cancel()
	if err != nil {
		return err
	}
	defer conn.CloseNow()
	conn.SetReadLimit(4 << 20)
	if err := wsjson.Write(ctx, conn, struct {
		IDs []string `json:"containerIds"`
	}{ids}); err != nil {
		return err
	}
	previous := make(map[string]*resourceSample)
	for ctx.Err() == nil {
		var batch struct {
			Timestamp time.Time
			Samples   map[string]*resourceSample
			Error     string
		}
		readCtx, stop := context.WithTimeout(ctx, 15*time.Second)
		err = wsjson.Read(readCtx, conn, &batch)
		stop()
		if err != nil {
			return err
		}
		if batch.Error != "" {
			return fmt.Errorf("resource sampling failed")
		}
		for id, sample := range batch.Samples {
			if sample == nil {
				continue
			}
			if sample.SampleTime.IsZero() {
				sample.SampleTime = batch.Timestamp
			}
			if sample.SampleTime.IsZero() {
				sample.SampleTime = time.Now()
			}
			if old := previous[id]; old != nil {
				elapsed := sample.SampleTime.Sub(old.SampleTime).Seconds()
				sample.BlockReadBytesPerSec = counterRate(sample.BlockReadBytes, old.BlockReadBytes, elapsed)
				sample.BlockWriteBytesPerSec = counterRate(sample.BlockWriteBytes, old.BlockWriteBytes, elapsed)
			}
			sample.Source = "live"
			previous[id] = sample
		}
		r.publish(key, batch.Samples)
	}
	return ctx.Err()
}
