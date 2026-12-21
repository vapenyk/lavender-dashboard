package arcane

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
			sample := ResourceSample{CPUPercent: &cpu, MemoryUsageBytes: 25 << 20, SampleTime: now.Add(time.Duration(i) * time.Second), BlockReadBytes: uint64(100 + i*200)}
			batch := struct{ Samples map[string]*ResourceSample }{map[string]*ResourceSample{"one": &sample}}
			if err := wsjson.Write(r.Context(), conn, batch); err != nil {
				t.Error(err)
				return
			}
		}
		_ = conn.Close(websocket.StatusNormalClosure, "test complete")
	}))
	defer server.Close()
	collector := &Collector{key: "local", samples: make(map[string]*ResourceSample)}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = collector.stream(ctx, New(server.URL, "test-key", ""), "local", "local", []string{"one"})
	sample := collector.Current("one")
	if sample == nil || sample.CPUPercent == nil || *sample.CPUPercent != 2.4 || sample.MemoryUsageBytes != 25<<20 || sample.BlockReadBytesPerSec == nil || *sample.BlockReadBytesPerSec != 200 || sample.Source != "live" {
		t.Fatalf("unexpected sample: %+v", sample)
	}
}
