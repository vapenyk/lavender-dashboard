package docker

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
)

func TestDockerDiscovery(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	var inspections atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("API-Version", "1.48")
		path := strings.TrimPrefix(r.URL.Path, "/v1.48")
		switch path {
		case "/_ping":
			w.Write([]byte("OK"))
		case "/containers/json":
			if r.URL.Query().Get("all") != "1" {
				t.Error("expected all containers")
			}
			w.Write([]byte(`[{"Id":"` + id + `","Names":["/demo"],"Image":"repo/demo:1","State":"running","Status":"Up 1 hour","Labels":{"com.docker.compose.service":"demo"},"Ports":[{"IP":"0.0.0.0","PrivatePort":80,"PublicPort":8080,"Type":"tcp"},{"IP":"::","PrivatePort":80,"PublicPort":8080,"Type":"tcp"}],"NetworkSettings":{"Networks":{"bridge":{"EndpointID":"endpoint","IPAddress":"172.20.0.2"}}}}]`))
		case "/containers/" + id + "/json":
			inspections.Add(1)
			w.Write([]byte(`{"Id":"` + id + `","Config":{"Env":["SECRET=must-not-leak"]},"NetworkSettings":{"Networks":{"bridge":{"EndpointID":"endpoint","IPAddress":"172.20.0.2","Aliases":["alias"],"DNSNames":["demo","alias"]}}}}`))
		default:
			t.Errorf("unexpected Docker request %s %s", r.Method, r.URL)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	t.Setenv("DOCKER_HOST", "tcp://"+strings.TrimPrefix(server.URL, "http://"))
	t.Setenv("DOCKER_API_VERSION", "")
	cli, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer cli.Close()
	for range 2 {
		rows, err := cli.Containers(context.Background())
		if err != nil || len(rows) != 1 {
			t.Fatalf("containers: %v %v", rows, err)
		}
		if len(rows[0].Ports) != 1 || rows[0].Ports[0].Public != 8080 {
			t.Fatalf("duplicate ports: %+v", rows[0].Ports)
		}
		if len(rows[0].NetworkSettings.Networks["bridge"].Aliases) != 1 {
			t.Fatal("inspect aliases missing")
		}
		raw, _ := json.Marshal(rows)
		if strings.Contains(string(raw), "must-not-leak") {
			t.Fatal("inspection data leaked")
		}
	}
	if inspections.Load() != 1 {
		t.Fatalf("inspected unchanged container %d times", inspections.Load())
	}
}

func TestDockerStats(t *testing.T) {
	then := time.Now()
	prev := container.StatsResponse{Read: then, CPUStats: container.CPUStats{SystemUsage: 1000, CPUUsage: container.CPUUsage{TotalUsage: 100}}}
	prev.Networks = map[string]container.NetworkStats{"eth0": {RxBytes: 100, TxBytes: 100}}
	prev.BlkioStats.IoServiceBytesRecursive = []container.BlkioStatEntry{{Op: "Read", Value: 100}, {Op: "Write", Value: 200}}
	current := container.StatsResponse{Read: then.Add(2 * time.Second), CPUStats: container.CPUStats{SystemUsage: 1400, OnlineCPUs: 4, CPUUsage: container.CPUUsage{TotalUsage: 120}}, MemoryStats: container.MemoryStats{Usage: 1000, Limit: 2000, Stats: map[string]uint64{"inactive_file": 100}}}
	current.Networks = map[string]container.NetworkStats{"eth0": {RxBytes: 500, TxBytes: 300}}
	current.BlkioStats.IoServiceBytesRecursive = []container.BlkioStatEntry{{Op: "Read", Value: 300}, {Op: "write", Value: 600}}
	s := sampleStats(current, &prev)
	if s.CPUPercent == nil || *s.CPUPercent != 20 || s.MemoryUsageBytes != 900 || s.NetworkRxBytesPerSec == nil || *s.NetworkRxBytesPerSec != 200 || s.BlockWriteBytesPerSec == nil || *s.BlockWriteBytesPerSec != 200 {
		t.Fatalf("incorrect stats: %+v", s)
	}
	if sampleStats(current, nil).CPUPercent != nil {
		t.Fatal("first sample should not invent CPU delta")
	}
	if usage := memoryUsage(container.MemoryStats{Usage: 1000, Stats: map[string]uint64{"total_inactive_file": 200}}); usage != 800 {
		t.Fatal("cgroup v1 cache")
	}
	if usage := memoryUsage(container.MemoryStats{Usage: 100, Stats: map[string]uint64{"inactive_file": 200}}); usage != 100 {
		t.Fatal("invalid cache underflow")
	}
	current.Networks["eth0"] = container.NetworkStats{RxBytes: 1, TxBytes: 1}
	if s := sampleStats(current, &prev); s.NetworkRxBytesPerSec != nil {
		t.Fatal("counter reset should be unavailable")
	}
}

func TestStatsWorkerLifecycle(t *testing.T) {
	const id = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	disconnected := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("API-Version", "1.48")
		if r.URL.Path == "/_ping" {
			w.Write([]byte("OK"))
			return
		}
		if !strings.HasSuffix(r.URL.Path, "/containers/"+id+"/stats") {
			t.Error(r.URL.Path)
			w.WriteHeader(404)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		encoder := json.NewEncoder(w)
		now := time.Now()
		for i := range 2 {
			_ = encoder.Encode(container.StatsResponse{Read: now.Add(time.Duration(i) * time.Millisecond), CPUStats: container.CPUStats{SystemUsage: uint64(1000 + i*100), OnlineCPUs: 2, CPUUsage: container.CPUUsage{TotalUsage: uint64(100 + i*10)}}})
			w.(http.Flusher).Flush()
		}
		<-r.Context().Done()
		disconnected <- struct{}{}
	}))
	defer server.Close()
	t.Setenv("DOCKER_HOST", "tcp://"+strings.TrimPrefix(server.URL, "http://"))
	t.Setenv("DOCKER_API_VERSION", "")
	cli, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer cli.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := &Collector{}
	c.Update(ctx, cli, []Container{{ID: id, State: "running"}})
	deadline := time.Now().Add(time.Second * 3)
	for time.Now().Before(deadline) {
		if s := c.Current(id); s != nil && s.CPUPercent != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if s := c.Current(id); s == nil || s.CPUPercent == nil {
		t.Fatal("missing live sample")
	}
	c.Update(ctx, cli, []Container{{ID: id, State: "exited"}})
	if c.Current(id) != nil {
		t.Fatal("stopped container retained stats")
	}
	select {
	case <-disconnected:
	case <-time.After(3 * time.Second):
		t.Fatal("stream not canceled")
	}
}

func TestHistoryKeysComposeReplica(t *testing.T) {
	labels := map[string]string{
		"com.docker.compose.project":          "project",
		"com.docker.compose.service":          "web",
		"com.docker.compose.container-number": "1",
	}
	old := Container{ID: "old", Labels: labels}
	replacement := Container{ID: "new", Labels: labels}
	stable := HistoryKeys([]Container{old})["old"]
	if stable == old.ID || HistoryKeys([]Container{replacement})["new"] != stable {
		t.Fatal("same Compose replica should keep its history identity")
	}
	overlapping := HistoryKeys([]Container{old, replacement})
	if overlapping["old"] != "old" || overlapping["new"] != "new" {
		t.Fatal("ambiguous replicas must retain distinct identities")
	}
	if HistoryKeys([]Container{{ID: "standalone"}})["standalone"] != "standalone" {
		t.Fatal("standalone containers must preserve their instance identity")
	}
}
