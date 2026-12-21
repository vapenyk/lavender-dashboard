package main

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/vapenyk/lavender-dashboard/internal/gpu"
	"github.com/vapenyk/lavender-dashboard/internal/power"
)

//go:embed web/*
var assets embed.FS

type metrics struct {
	CPU             *float64        `json:"cpu"`
	MemoryUsed      uint64          `json:"memoryUsed"`
	MemoryTotal     uint64          `json:"memoryTotal"`
	MemoryAvailable uint64          `json:"memoryAvailable"`
	DiskUsed        uint64          `json:"diskUsed"`
	DiskTotal       uint64          `json:"diskTotal"`
	DiskAvailable   uint64          `json:"diskAvailable"`
	SwapUsed        uint64          `json:"swapUsed"`
	SwapTotal       uint64          `json:"swapTotal"`
	Uptime          uint64          `json:"uptime"`
	Load            []float64       `json:"load"`
	CPUTemperature  *float64        `json:"cpuTemperature"`
	Cores           []cpuCore       `json:"cores"`
	Sensors         []thermalSensor `json:"sensors"`
	Batteries       []batteryInfo   `json:"batteries"`
}

type snapshot struct {
	Name             string         `json:"name"`
	LANHost          string         `json:"lanHost"`
	TailscaleHost    string         `json:"tailscaleHost"`
	Apps             []app          `json:"apps"`
	Power            power.Snapshot `json:"power"`
	GPUs             []gpu.Device   `json:"gpus"`
	Metrics          metrics        `json:"metrics"`
	Hardware         hardware       `json:"hardware"`
	Resources        []resourceRow  `json:"resources"`
	AgentID          string         `json:"-"`
	Arcane           string         `json:"arcane"`
	Cloudflare       string         `json:"cloudflare"`
	CloudflareSource string         `json:"cloudflareSource"`
	UpdatedAt        time.Time      `json:"updatedAt"`
}

type state struct {
	mu    sync.RWMutex
	value snapshot
}

func (s *state) get() snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.value
}

func (s *state) set(v snapshot) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.value = v
}

func refresh(s *state, c apiClient) {
	previousCPU := make(map[string]cpuTimes)
	collector := &resourceCollector{}
	powerCollector := power.New(os.Getenv("NUT_ADDRESS"), os.Getenv("NUT_UPS"))
	var routes []route
	var nextCloudflare time.Time
	var lastContainers []container
	for {
		v := s.get()
		v.Metrics = readMetrics(previousCPU)
		v.Power = powerCollector.Collect(context.Background(), hostSys())
		v.GPUs = gpu.Read(hostSys())
		for _, reading := range v.Power.Readings {
			if reading.Kind == "battery" {
				v.Metrics.Batteries = append(v.Metrics.Batteries, batteryInfo{Name: reading.Name, Capacity: reading.Capacity, Status: reading.Status})
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		agent, containers, err := c.containers(ctx)
		cancel()
		if err != nil {
			v.Arcane = "unavailable"
			log.Printf("Arcane refresh: %v", err)
		} else {
			lastContainers = containers
			v.AgentID = agent
			collector.update(c, agent, containers)
			v.Arcane = "connected"
			v.UpdatedAt = time.Now()
		}
		if time.Now().After(nextCloudflare) {
			localCtx, stop := context.WithTimeout(context.Background(), 12*time.Second)
			discovered, hasLocal, localErr := c.localCloudflare(localCtx, lastContainers)
			stop()
			switch {
			case hasLocal && localErr == nil:
				routes = discovered
				v.Cloudflare, v.CloudflareSource = "connected", "local"
			case c.cfg.CFAccount != "" && c.cfg.CFToken != "":
				apiCtx, stop := context.WithTimeout(context.Background(), 25*time.Second)
				remote, apiErr := c.cloudflare(apiCtx)
				stop()
				if apiErr != nil {
					v.Cloudflare = "unavailable"
					log.Printf("Cloudflare refresh: %v", apiErr)
				} else {
					routes = remote
					v.Cloudflare, v.CloudflareSource = "connected", "api"
				}
			case hasLocal:
				v.Cloudflare = "unavailable"
				log.Printf("Cloudflared refresh: %v", localErr)
			default:
				if v.Arcane == "connected" {
					routes = nil
					v.Cloudflare, v.CloudflareSource = "not configured", ""
				}
			}
			nextCloudflare = time.Now().Add(time.Minute)
		}
		for i := range lastContainers {
			// Current stream measurements supersede the summary.
			if sample := collector.current(lastContainers[i].ID); sample != nil {
				lastContainers[i].ResourceSample = sample
			} else if sample := lastContainers[i].ResourceSample; sample != nil && time.Since(sample.SampleTime) > 2*time.Minute {
				lastContainers[i].ResourceSample = nil
			}
		}
		v.Apps = buildApps(lastContainers, routes, c.cfg)
		v.Resources = resources(lastContainers)
		s.set(v)
		time.Sleep(5 * time.Second)
	}
}

func jsonResponse(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("response: %v", err)
	}
}

func stream(s *state, w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unavailable", 500)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		b, err := json.Marshal(s.get())
		if err != nil {
			return
		}
		if _, err = fmt.Fprintf(w, "data: %s\n\n", b); err != nil {
			return
		}
		flusher.Flush()
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
		}
	}
}

var slugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{0,79}$`)

func validSlug(s string) bool { return slugPattern.MatchString(s) && !strings.Contains(s, "..") }

type cachedIcon struct {
	bytes   []byte
	expires time.Time
}
type iconStore struct {
	mu      sync.Mutex
	entries map[string]cachedIcon
	client  *http.Client
}

func (i *iconStore) serve(w http.ResponseWriter, r *http.Request) {
	slug := strings.TrimSuffix(r.PathValue("name"), ".svg")
	if !validSlug(slug) {
		http.NotFound(w, r)
		return
	}
	i.mu.Lock()
	entry, ok := i.entries[slug]
	i.mu.Unlock()
	if !ok || time.Now().After(entry.expires) {
		ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
		defer cancel()
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://cdn.jsdelivr.net/gh/selfhst/icons@main/svg/"+slug+".svg", nil)
		res, err := i.client.Do(req)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			http.NotFound(w, r)
			return
		}
		data, err := io.ReadAll(io.LimitReader(res.Body, 256*1024+1))
		if err != nil || len(data) > 256*1024 || !strings.Contains(string(data), "<svg") {
			http.NotFound(w, r)
			return
		}
		entry = cachedIcon{data, time.Now().Add(24 * time.Hour)}
		i.mu.Lock()
		if len(i.entries) >= 100 {
			clear(i.entries)
		}
		i.entries[slug] = entry
		i.mu.Unlock()
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	w.Write(entry.bytes)
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func secureHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' https: http: data:; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
		next.ServeHTTP(w, r)
	})
}

func main() {
	cfg := config{
		ArcaneURL: env("ARCANE_URL", "http://host.docker.internal:3552"), ArcaneKey: os.Getenv("ARCANE_API_KEY"), AgentID: os.Getenv("ARCANE_AGENT_ID"),
		Name: env("DASHBOARD_NAME", "Lavender"), LANHost: env("LAN_HOST", "lavender.local"), TailscaleHost: os.Getenv("TAILSCALE_HOST"),
		CFAccount: os.Getenv("CLOUDFLARE_ACCOUNT_ID"), CFTunnel: os.Getenv("CLOUDFLARE_TUNNEL_ID"), CFToken: os.Getenv("CLOUDFLARE_API_TOKEN"), CloudflaredURL: os.Getenv("CLOUDFLARED_URL"),
	}
	cfState := "not configured"
	if cfg.CFAccount != "" && cfg.CFToken != "" {
		cfState = "connecting"
	}
	s := &state{value: snapshot{Name: cfg.Name, LANHost: cfg.LANHost, TailscaleHost: cfg.TailscaleHost, Apps: []app{}, Resources: []resourceRow{}, Hardware: readHardware(), Arcane: "connecting", Cloudflare: cfState}}
	client := newAPI(cfg)
	go refresh(s, client)
	static, err := fs.Sub(assets, "web")
	if err != nil {
		log.Fatal(err)
	}
	icons := &iconStore{entries: make(map[string]cachedIcon), client: newAPI(cfg).http}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/snapshot", func(w http.ResponseWriter, r *http.Request) { jsonResponse(w, s.get()) })
	mux.HandleFunc("GET /api/history/{id}", func(w http.ResponseWriter, r *http.Request) {
		v := s.get()
		id := r.PathValue("id")
		found := false
		for _, row := range v.Resources {
			if row.ID == id {
				found = true
				break
			}
		}
		if !found || v.AgentID == "" {
			http.NotFound(w, r)
			return
		}
		window := r.URL.Query().Get("range")
		if window == "" {
			window = "1h"
		}
		switch window {
		case "1h", "6h", "24h", "7d":
		default:
			http.Error(w, "invalid history range", 400)
			return
		}
		data, err := client.containerHistory(r.Context(), v.AgentID, id, window)
		if err != nil {
			http.Error(w, "container history unavailable", 502)
			return
		}
		jsonResponse(w, data)
	})
	mux.HandleFunc("GET /api/events", func(w http.ResponseWriter, r *http.Request) { stream(s, w, r) })
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok\n")) })
	mux.HandleFunc("GET /icons/{name}", icons.serve)
	mux.Handle("GET /", http.FileServer(http.FS(static)))
	server := &http.Server{Addr: ":8090", Handler: secureHeaders(mux), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32 << 10}
	log.Print("Lavender dashboard listening on :8090")
	log.Fatal(server.ListenAndServe())
}
