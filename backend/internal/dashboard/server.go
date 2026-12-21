package dashboard

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/vapenyk/lavender-dashboard/backend/internal/apps"
	"github.com/vapenyk/lavender-dashboard/backend/internal/cloudflare"
	"github.com/vapenyk/lavender-dashboard/backend/internal/docker"
	"github.com/vapenyk/lavender-dashboard/backend/internal/history"
	"github.com/vapenyk/lavender-dashboard/backend/internal/host"
)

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
	delta := r.URL.Query().Get("delta") == "1"
	var previous map[string]json.RawMessage
	for {
		b, fields, err := s.encodedSnapshot()
		if err != nil {
			return
		}
		if delta && previous != nil {
			b, err = encodeDelta(previous, fields)
			if err != nil {
				return
			}
		}
		previous = fields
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

func encodeDelta(previous, current map[string]json.RawMessage) ([]byte, error) {
	changed := make(map[string]json.RawMessage)
	for name, value := range current {
		if !bytes.Equal(previous[name], value) {
			changed[name] = value
		}
	}
	return json.Marshal(changed)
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

func Run(assets fs.FS) error {
	cfg := loadConfig()
	cfState := "not configured"
	if cfg.CFAccount != "" && cfg.CFToken != "" {
		cfState = "connecting"
	}
	s := &state{value: snapshot{Name: cfg.Name, LANHost: cfg.LANHost, TailscaleHost: cfg.TailscaleHost, Apps: []apps.App{}, Managers: []apps.App{}, Resources: []apps.ResourceRow{}, Hardware: host.ReadHardware(), Docker: "connecting", Cloudflare: cfState}}
	client, err := docker.New()
	if err != nil {
		return err
	}
	defer client.Close()
	records, err := history.Open(cfg.HistoryPath)
	if err != nil {
		log.Printf("Persistent history unavailable: %v", err)
	}
	defer func() {
		if err := records.Close(); err != nil {
			log.Printf("History close: %v", err)
		}
	}()
	cf := cloudflare.New(cfg.CloudflaredURL, cfg.CFAccount, cfg.CFTunnel, cfg.CFToken)
	collector := &docker.Collector{}
	catalog := &apps.Catalog{}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var workers sync.WaitGroup
	workers.Go(func() { refreshHost(ctx, s, cfg) })
	workers.Go(func() { refreshContainers(ctx, s, client, collector, cf, cfg, catalog) })
	workers.Go(func() { catalog.Run(ctx) })
	workers.Go(func() {
		ticker := time.NewTicker(history.SampleInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				if err := records.Record(collector.HistorySamples(), now); err != nil {
					log.Printf("History recording: %v", err)
				}
			}
		}
	})
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/snapshot", func(w http.ResponseWriter, r *http.Request) { jsonResponse(w, s.get()) })
	mux.HandleFunc("GET /api/history/{id}", func(w http.ResponseWriter, r *http.Request) {
		v := s.get()
		id := r.PathValue("id")
		historyKey := ""
		for _, row := range v.Resources {
			if row.ID == id {
				historyKey = row.HistoryKey
				break
			}
		}
		if historyKey == "" {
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
		maxPoints := 0
		if value := r.URL.Query().Get("maxPoints"); value != "" {
			n, err := strconv.Atoi(value)
			if err != nil || n < 0 || n > 10080 {
				http.Error(w, "invalid point limit", http.StatusBadRequest)
				return
			}
			maxPoints = n
		}
		data, err := records.QueryWithLimit(r.Context(), historyKey, id, window, time.Now(), maxPoints)
		if err != nil {
			http.Error(w, "container history unavailable", 502)
			return
		}
		jsonResponse(w, data)
	})
	mux.HandleFunc("GET /api/events", func(w http.ResponseWriter, r *http.Request) { stream(s, w, r) })
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok\n")) })
	mux.HandleFunc("GET /icons/{name}", apps.IconHandler())
	static, err := staticAssets(assets)
	if err != nil {
		stop()
		workers.Wait()
		return err
	}
	mux.Handle("GET /", static)
	server := &http.Server{Addr: ":8090", Handler: secureHeaders(mux), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32 << 10}
	log.Print("Lavender dashboard listening on :8090")
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
	}()
	err = server.ListenAndServe()
	stop()
	workers.Wait()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
