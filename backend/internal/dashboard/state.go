package dashboard

import (
	"context"
	"encoding/json"
	"log"
	"sync"
	"time"

	"github.com/vapenyk/lavender-dashboard/backend/internal/apps"
	"github.com/vapenyk/lavender-dashboard/backend/internal/cloudflare"
	"github.com/vapenyk/lavender-dashboard/backend/internal/docker"
	"github.com/vapenyk/lavender-dashboard/backend/internal/gpu"
	"github.com/vapenyk/lavender-dashboard/backend/internal/host"
	"github.com/vapenyk/lavender-dashboard/backend/internal/power"
	"github.com/vapenyk/lavender-dashboard/backend/internal/sensors"
)

type snapshot struct {
	Name             string             `json:"name"`
	LANHost          string             `json:"lanHost"`
	TailscaleHost    string             `json:"tailscaleHost"`
	Apps             []apps.App         `json:"apps"`
	Managers         []apps.App         `json:"managers"`
	Power            power.Snapshot     `json:"power"`
	Sensors          []sensors.Chip     `json:"sensors"`
	GPUs             []gpu.Device       `json:"gpus"`
	Metrics          host.Metrics       `json:"metrics"`
	Hardware         host.Hardware      `json:"hardware"`
	Resources        []apps.ResourceRow `json:"resources"`
	Docker           string             `json:"docker"`
	Cloudflare       string             `json:"cloudflare"`
	CloudflareSource string             `json:"cloudflareSource"`
	UpdatedAt        time.Time          `json:"updatedAt"`
	HostUpdatedAt    time.Time          `json:"hostUpdatedAt"`
}

type state struct {
	mu      sync.RWMutex
	value   snapshot
	encoded []byte
	fields  map[string]json.RawMessage
}

func (s *state) get() snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.value
}

func (s *state) update(apply func(*snapshot)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	apply(&s.value)
	s.encoded = nil
	s.fields = nil
}

// Reuse an immutable encoding across all event streams until a collector changes the state.
func (s *state) encodedSnapshot() ([]byte, map[string]json.RawMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.encoded == nil {
		body, err := json.Marshal(s.value)
		if err != nil {
			return nil, nil, err
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(body, &fields); err != nil {
			return nil, nil, err
		}
		s.encoded, s.fields = body, fields
	}
	return s.encoded, s.fields, nil
}

func refreshHost(ctx context.Context, s *state, cfg config) {
	hostCollector := &host.Collector{}
	powerCollector := power.New(cfg.NUTAddress, cfg.NUTUPS)
	root := host.SysRoot()
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		chips := sensors.Read(root)
		metrics := hostCollector.Read(chips)
		power := powerCollector.Collect(ctx, root)
		gpus := gpu.Read(root)
		for _, reading := range power.Readings {
			if reading.Kind == "battery" {
				metrics.Batteries = append(metrics.Batteries, host.BatteryInfo{Name: reading.Name, Capacity: reading.Capacity, Status: reading.Status})
			}
		}
		s.update(func(v *snapshot) {
			v.Sensors, v.Metrics, v.Power, v.GPUs = chips, metrics, power, gpus
			v.HostUpdatedAt = time.Now()
		})
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func refreshContainers(ctx context.Context, s *state, c *docker.Client, collector *docker.Collector, cf cloudflare.Client, cfg config, catalog *apps.Catalog) {
	var routes []cloudflare.Route
	var nextCloudflare time.Time
	var lastContainers []docker.Container
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		requestCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		containers, err := c.Containers(requestCtx)
		cancel()
		dockerStatus := "connected"
		if err != nil {
			dockerStatus = "unavailable"
			log.Printf("Docker discovery: %v", err)
		} else {
			lastContainers = containers
			collector.Update(ctx, c, containers)
		}

		old := s.get()
		cfStatus, cfSource := old.Cloudflare, old.CloudflareSource
		if time.Now().After(nextCloudflare) || (old.Docker != "connected" && dockerStatus == "connected") {
			localCtx, stop := context.WithTimeout(ctx, 12*time.Second)
			discovered, hasLocal, localErr := cf.Local(localCtx, lastContainers)
			stop()
			switch {
			case hasLocal && localErr == nil:
				routes = discovered
				cfStatus, cfSource = "connected", "local"
			case cf.HasAPI():
				apiCtx, stop := context.WithTimeout(ctx, 25*time.Second)
				remote, apiErr := cf.Remote(apiCtx)
				stop()
				if apiErr != nil {
					cfStatus = "unavailable"
					log.Printf("Cloudflare refresh: %v", apiErr)
				} else {
					routes = remote
					cfStatus, cfSource = "connected", "api"
				}
			case hasLocal:
				cfStatus = "unavailable"
				log.Printf("Cloudflared refresh: %v", localErr)
			default:
				if dockerStatus == "connected" {
					routes = nil
					cfStatus, cfSource = "not configured", ""
				}
			}
			nextCloudflare = time.Now().Add(time.Minute)
		}
		for i := range lastContainers {
			lastContainers[i].ResourceSample = nil
			if lastContainers[i].State == "running" {
				lastContainers[i].ResourceSample = collector.Current(lastContainers[i].ID)
			}
		}
		applications := apps.Build(lastContainers, routes, cfg.LANHost, cfg.TailscaleHost, catalog)
		managers := apps.Managers(lastContainers, routes, cfg.LANHost, cfg.TailscaleHost, catalog)
		resources := apps.Resources(lastContainers, catalog)
		s.update(func(v *snapshot) {
			v.Apps, v.Managers, v.Resources = applications, managers, resources
			v.Docker, v.Cloudflare, v.CloudflareSource = dockerStatus, cfStatus, cfSource
			if err == nil {
				v.UpdatedAt = time.Now()
			}
		})
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
