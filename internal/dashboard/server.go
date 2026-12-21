package dashboard

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"time"

	"github.com/vapenyk/lavender-dashboard/internal/apps"
	"github.com/vapenyk/lavender-dashboard/internal/arcane"
	"github.com/vapenyk/lavender-dashboard/internal/cloudflare"
	"github.com/vapenyk/lavender-dashboard/internal/host"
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
	s := &state{value: snapshot{Name: cfg.Name, LANHost: cfg.LANHost, TailscaleHost: cfg.TailscaleHost, Apps: []apps.App{}, Resources: []apps.ResourceRow{}, Hardware: host.ReadHardware(), Arcane: "connecting", Cloudflare: cfState}}
	client := arcane.New(cfg.ArcaneURL, cfg.ArcaneKey, cfg.AgentID)
	cf := cloudflare.New(cfg.CloudflaredURL, cfg.CFAccount, cfg.CFTunnel, cfg.CFToken)
	go refresh(s, client, cf, cfg)
	static, err := fs.Sub(assets, "web")
	if err != nil {
		return err
	}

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
		data, err := client.History(r.Context(), v.AgentID, id, window)
		if err != nil {
			http.Error(w, "container history unavailable", 502)
			return
		}
		jsonResponse(w, data)
	})
	mux.HandleFunc("GET /api/events", func(w http.ResponseWriter, r *http.Request) { stream(s, w, r) })
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok\n")) })
	mux.HandleFunc("GET /icons/{name}", apps.IconHandler())
	mux.Handle("GET /", http.FileServer(http.FS(static)))
	server := &http.Server{Addr: ":8090", Handler: secureHeaders(mux), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32 << 10}
	log.Print("Lavender dashboard listening on :8090")
	return server.ListenAndServe()
}
