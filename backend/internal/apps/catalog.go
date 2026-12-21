package apps

import (
	"context"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/vapenyk/lavender-dashboard/backend/internal/docker"
	"github.com/vapenyk/lavender-dashboard/backend/internal/httpclient"
)

const catalogBase = "https://cdn.jsdelivr.net/gh/selfhst/icons@main/"

type iconEntry struct {
	Name      string
	Reference string
	SVG       string
	PNG       string
	Light     string
	Dark      string
}

type Catalog struct {
	mu      sync.RWMutex
	entries map[string]iconEntry
}

func (c *Catalog) Run(ctx context.Context) {
	client := httpclient.New()
	for ctx.Err() == nil {
		var entries []iconEntry
		interval := 24 * time.Hour
		if err := httpclient.Get(ctx, client, catalogBase+"index.json", "", "", &entries); err != nil {
			log.Printf("Icon catalog refresh: %v", err)
			interval = 5 * time.Minute
		} else {
			c.replace(entries)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

func (c *Catalog) replace(entries []iconEntry) {
	index := make(map[string]iconEntry, len(entries)*2)
	for _, entry := range entries {
		if !validSlug(entry.Reference) {
			continue
		}
		index[entry.Reference] = entry
		key := slug(entry.Name)
		if key != "" {
			if _, ok := index[key]; !ok {
				index[key] = entry
			}
		}
	}
	c.mu.Lock()
	c.entries = index
	c.mu.Unlock()
}

func slug(value string) string {
	return strings.ToLower(strings.Trim(strings.NewReplacer(" ", "-", "_", "-").Replace(value), "-"))
}

func (c *Catalog) lookup(values ...string) (iconEntry, bool) {
	if c == nil {
		return iconEntry{}, false
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	for _, name := range values {
		if entry, ok := c.entries[slug(name)]; ok {
			return entry, true
		}
	}
	return iconEntry{}, false
}

func (c *Catalog) identify(container docker.Container) (iconEntry, bool) {
	service := container.Labels["com.docker.compose.service"]
	entry, ok := c.lookup(container.Labels["org.opencontainers.image.title"], docker.ImageSlug(container.Image), service, docker.ContainerName(container))
	if ok {
		return entry, true
	}
	// A repository namespace can supply a brand icon, but only a direct
	// match supplies the application's display name.
	parts := docker.ImageParts(container.Image)
	if len(parts) > 1 {
		entry, _ = c.lookup(parts[len(parts)-2])
	}
	return entry, false
}

func appName(c docker.Container, catalog *Catalog) string {
	entry, direct := catalog.identify(c)
	title := ""
	if direct {
		title = entry.Name
	}
	return first(c.Labels["lavender.name"], c.Labels["org.opencontainers.image.title"], title, displayName(first(c.Labels["com.docker.compose.service"], docker.ContainerName(c))))
}
