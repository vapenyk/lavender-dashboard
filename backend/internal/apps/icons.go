package apps

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"regexp"
	"strconv"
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

func (i *iconStore) load(ctx context.Context, slug, format string) ([]byte, bool) {
	key := slug + "." + format
	i.mu.Lock()
	entry, ok := i.entries[key]
	i.mu.Unlock()
	if ok && time.Now().Before(entry.expires) {
		return entry.bytes, true
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, catalogBase+format+"/"+key, nil)
	if err != nil {
		return nil, false
	}
	res, err := i.client.Do(req)
	if err != nil {
		return nil, false
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, false
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 512*1024+1))
	if err != nil || len(data) > 512*1024 {
		return nil, false
	}
	if format == "svg" && !bytes.Contains(data, []byte("<svg")) {
		return nil, false
	}
	if format == "png" && !bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
		return nil, false
	}
	i.mu.Lock()
	if len(i.entries) >= 100 {
		clear(i.entries)
	}
	i.entries[key] = cachedIcon{data, time.Now().Add(24 * time.Hour)}
	i.mu.Unlock()
	return data, true
}

// Keep colored catalog icons. Select a contrast variant for monochrome icons
// using the catalog's theme metadata, with no application-specific exceptions.
var hexColors = regexp.MustCompile(`(?i)#[0-9a-f]{6}\b|#[0-9a-f]{3}\b`)

func chromatic(svg []byte) bool {
	for _, match := range hexColors.FindAll(svg, -1) {
		value := string(match[1:])
		if len(value) == 3 {
			value = string([]byte{value[0], value[0], value[1], value[1], value[2], value[2]})
		}
		color, err := strconv.ParseUint(value, 16, 32)
		if err != nil {
			continue
		}
		r, g, b := uint8(color>>16), uint8(color>>8), uint8(color)
		if max(r, g, b)-min(r, g, b) > 12 {
			return true
		}
	}
	return false
}

func (i *iconStore) serve(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	index := strings.LastIndex(name, ".")
	if index < 0 {
		http.NotFound(w, r)
		return
	}
	slug, format := name[:index], name[index+1:]
	if !validSlug(slug) || (format != "svg" && format != "png") {
		http.NotFound(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	data, ok := i.load(ctx, slug, format)
	if !ok {
		w.Header().Set("Cache-Control", "public, max-age=300")
		http.Redirect(w, r, "/fallback.svg", http.StatusTemporaryRedirect)
		return
	}
	if format == "svg" && !chromatic(data) {
		variant := ""
		switch r.URL.Query().Get("theme") {
		case "dark":
			variant = "-light"
		case "light":
			variant = "-dark"
		}
		if variant != "" {
			if themed, ok := i.load(ctx, slug+variant, format); ok {
				data = themed
			}
		}
	}
	contentType := "image/svg+xml"
	if format == "png" {
		contentType = "image/png"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	w.Write(data)
}
