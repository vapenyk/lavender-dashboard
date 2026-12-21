package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

func TestResourceStream(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != "test-key" || r.URL.Path != "/api/agents/local/ws/containers/stats" {
			t.Error("unexpected stats request")
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.CloseNow()
		var subscription struct {
			IDs []string `json:"containerIds"`
		}
		if err := wsjson.Read(r.Context(), conn, &subscription); err != nil || len(subscription.IDs) != 1 || subscription.IDs[0] != "one" {
			t.Errorf("subscription: %+v, %v", subscription, err)
			return
		}
		now := time.Now()
		cpu := 2.4
		for i := 0; i < 2; i++ {
			sample := resourceSample{CPUPercent: &cpu, MemoryUsageBytes: 25 << 20, SampleTime: now.Add(time.Duration(i) * time.Second), BlockReadBytes: uint64(100 + i*200)}
			batch := struct{ Samples map[string]*resourceSample }{map[string]*resourceSample{"one": &sample}}
			if err := wsjson.Write(r.Context(), conn, batch); err != nil {
				t.Error(err)
				return
			}
		}
		_ = conn.Close(websocket.StatusNormalClosure, "test complete")
	}))
	defer server.Close()
	collector := &resourceCollector{key: "local", samples: make(map[string]*resourceSample)}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = collector.stream(ctx, newAPI(config{ArcaneURL: server.URL, ArcaneKey: "test-key"}), "local", "local", []string{"one"})
	sample := collector.current("one")
	if sample == nil || sample.CPUPercent == nil || *sample.CPUPercent != 2.4 || sample.MemoryUsageBytes != 25<<20 || sample.BlockReadBytesPerSec == nil || *sample.BlockReadBytesPerSec != 200 || sample.Source != "live" {
		t.Fatalf("unexpected sample: %+v", sample)
	}
}

func TestCPUDelta(t *testing.T) {
	value := cpuPercent(cpuTimes{total: 200, idle: 120}, cpuTimes{total: 100, idle: 50})
	if value == nil || *value != 30 {
		t.Fatalf("wrong CPU usage: %v", value)
	}
	if cpuPercent(cpuTimes{total: 10, idle: 5}, cpuTimes{}) != nil {
		t.Fatal("first sample should be unavailable")
	}
}
