package apps

import (
	"context"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/vapenyk/lavender-dashboard/backend/internal/httpclient"
)

func IconHandler() http.HandlerFunc {
	store := &iconStore{entries: make(map[string]cachedIcon), client: httpclient.New()}
	return store.serve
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
