package arcane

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
	"github.com/vapenyk/lavender-dashboard/backend/internal/httpclient"
)

// Arcane reports Docker CPU percentages: 100% represents one logical CPU.
type ResourceSample struct {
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

type ResourcePoint struct {
	Timestamp             time.Time `json:"timestamp"`
	CPUPercent            *float64  `json:"cpuPercent"`
	MemoryUsedBytes       uint64    `json:"memoryUsedBytes"`
	MemoryLimitBytes      uint64    `json:"memoryLimitBytes"`
	NetworkRxBytesPerSec  *float64  `json:"networkRxBytesPerSecond"`
	NetworkTxBytesPerSec  *float64  `json:"networkTxBytesPerSecond"`
	BlockReadBytesPerSec  *float64  `json:"blockReadBytesPerSecond"`
	BlockWriteBytesPerSec *float64  `json:"blockWriteBytesPerSecond"`
}

type History struct {
	Enabled               bool            `json:"enabled"`
	BucketSeconds         int             `json:"bucketSeconds"`
	SampleIntervalSeconds int             `json:"sampleIntervalSeconds"`
	Points                []ResourcePoint `json:"points"`
	From                  time.Time       `json:"from"`
	To                    time.Time       `json:"to"`
}

func (c Client) History(ctx context.Context, agent, id, window string) (History, error) {
	var response struct {
		Success bool
		Data    History
	}
	address := strings.TrimRight(c.url, "/") + "/api/agents/" + url.PathEscape(agent) + "/containers/" + url.PathEscape(id) + "/metrics?range=" + url.QueryEscape(window)
	err := httpclient.Get(ctx, c.http, address, "X-Api-Key", c.key, &response)
	if err == nil && !response.Success {
		err = fmt.Errorf("unsuccessful metrics response")
	}
	return response.Data, err
}

type Collector struct {
	mu      sync.RWMutex
	key     string
	cancel  context.CancelFunc
	samples map[string]*ResourceSample
}

func (r *Collector) Update(c Client, agent string, containers []Container) {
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
	r.samples = make(map[string]*ResourceSample)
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

func (r *Collector) Current(id string) *ResourceSample {
	r.mu.RLock()
	defer r.mu.RUnlock()
	sample := r.samples[id]
	if sample == nil || time.Since(sample.SampleTime) > 2*time.Minute {
		return nil
	}
	return sample
}

func (r *Collector) publish(key string, samples map[string]*ResourceSample) {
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

func (r *Collector) watch(ctx context.Context, c Client, agent, key string, ids []string) {
	for ctx.Err() == nil {
		if err := r.stream(ctx, c, agent, key, ids); ctx.Err() == nil && err != nil {
			// Older Arcane versions and temporary WebSocket failures can still use
			// the persisted resource history without demanding extra permissions.
			for _, id := range ids {
				if ctx.Err() != nil {
					return
				}
				history, err := c.History(ctx, agent, id, "1h")
				if err != nil || len(history.Points) == 0 {
					continue
				}
				p := history.Points[len(history.Points)-1]
				r.publish(key, map[string]*ResourceSample{id: {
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

func (r *Collector) stream(ctx context.Context, c Client, agent, key string, ids []string) error {
	address, err := url.Parse(strings.TrimRight(c.url, "/") + "/api/agents/" + url.PathEscape(agent) + "/ws/containers/stats")
	if err != nil {
		return err
	}
	if address.Scheme == "https" {
		address.Scheme = "wss"
	} else {
		address.Scheme = "ws"
	}
	headers := http.Header{"X-Api-Key": []string{c.key}}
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
	previous := make(map[string]*ResourceSample)
	for ctx.Err() == nil {
		var batch struct {
			Timestamp time.Time
			Samples   map[string]*ResourceSample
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
