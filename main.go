package main

import (
	"bufio"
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
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

//go:embed web/*
var assets embed.FS

type metrics struct {
	CPU         float64 `json:"cpu"`
	MemoryUsed  uint64  `json:"memoryUsed"`
	MemoryTotal uint64  `json:"memoryTotal"`
	DiskUsed    uint64  `json:"diskUsed"`
	DiskTotal   uint64  `json:"diskTotal"`
	Uptime      uint64  `json:"uptime"`
}

type snapshot struct {
	Name             string    `json:"name"`
	LANHost          string    `json:"lanHost"`
	TailscaleHost    string    `json:"tailscaleHost"`
	Apps             []app     `json:"apps"`
	Metrics          metrics   `json:"metrics"`
	Arcane           string    `json:"arcane"`
	Cloudflare       string    `json:"cloudflare"`
	CloudflareSource string    `json:"cloudflareSource"`
	UpdatedAt        time.Time `json:"updatedAt"`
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

func readMetrics(lastTotal, lastIdle *uint64) metrics {
	var m metrics
	if b, err := os.ReadFile("/proc/stat"); err == nil {
		fields := strings.Fields(strings.SplitN(string(b), "\n", 2)[0])
		var total, idle uint64
		for i, v := range fields[1:] {
			if i >= 8 {
				break
			}
			n, _ := strconv.ParseUint(v, 10, 64)
			total += n
			if i == 3 || i == 4 {
				idle += n
			}
		}
		if *lastTotal > 0 && total > *lastTotal && idle >= *lastIdle {
			delta := total - *lastTotal
			idleDelta := idle - *lastIdle
			if idleDelta <= delta {
				m.CPU = 100 * float64(delta-idleDelta) / float64(delta)
			}
		}
		*lastTotal, *lastIdle = total, idle
	}
	if f, err := os.Open("/proc/meminfo"); err == nil {
		var available uint64
		scan := bufio.NewScanner(f)
		for scan.Scan() {
			parts := strings.Fields(scan.Text())
			if len(parts) < 2 {
				continue
			}
			n, _ := strconv.ParseUint(parts[1], 10, 64)
			switch parts[0] {
			case "MemTotal:":
				m.MemoryTotal = n * 1024
			case "MemAvailable:":
				available = n * 1024
			}
		}
		f.Close()
		if available <= m.MemoryTotal {
			m.MemoryUsed = m.MemoryTotal - available
		}
	}
	var disk syscall.Statfs_t
	if syscall.Statfs("/", &disk) == nil {
		m.DiskTotal = disk.Blocks * uint64(disk.Bsize)
		m.DiskUsed = m.DiskTotal - disk.Bavail*uint64(disk.Bsize)
	}
	if b, err := os.ReadFile("/proc/uptime"); err == nil {
		fields := strings.Fields(string(b))
		if len(fields) > 0 {
			seconds, _ := strconv.ParseFloat(fields[0], 64)
			m.Uptime = uint64(seconds)
		}
	}
	return m
}

func refresh(s *state, c apiClient) {
	var lastTotal, lastIdle uint64
	var routes []route
	var nextCloudflare time.Time
	var lastContainers []container
	for {
		v := s.get()
		v.Metrics = readMetrics(&lastTotal, &lastIdle)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		containers, err := c.containers(ctx)
		cancel()
		if err != nil {
			v.Arcane = "unavailable"
			log.Printf("Arcane refresh: %v", err)
		} else {
			lastContainers = containers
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
		v.Apps = buildApps(lastContainers, routes, c.cfg)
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
	s := &state{value: snapshot{Name: cfg.Name, LANHost: cfg.LANHost, TailscaleHost: cfg.TailscaleHost, Apps: []app{}, Arcane: "connecting", Cloudflare: cfState}}
	go refresh(s, newAPI(cfg))
	static, err := fs.Sub(assets, "web")
	if err != nil {
		log.Fatal(err)
	}
	icons := &iconStore{entries: make(map[string]cachedIcon), client: newAPI(cfg).http}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/snapshot", func(w http.ResponseWriter, r *http.Request) { jsonResponse(w, s.get()) })
	mux.HandleFunc("GET /api/events", func(w http.ResponseWriter, r *http.Request) { stream(s, w, r) })
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok\n")) })
	mux.HandleFunc("GET /icons/{name}", icons.serve)
	mux.Handle("GET /", http.FileServer(http.FS(static)))
	server := &http.Server{Addr: ":8090", Handler: secureHeaders(mux), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32 << 10}
	log.Print("Lavender dashboard listening on :8090")
	log.Fatal(server.ListenAndServe())
}
