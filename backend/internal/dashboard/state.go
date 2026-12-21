package dashboard

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/vapenyk/lavender-dashboard/backend/internal/apps"
	"github.com/vapenyk/lavender-dashboard/backend/internal/arcane"
	"github.com/vapenyk/lavender-dashboard/backend/internal/cloudflare"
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
	Power            power.Snapshot     `json:"power"`
	Sensors          []sensors.Chip     `json:"sensors"`
	GPUs             []gpu.Device       `json:"gpus"`
	Metrics          host.Metrics       `json:"metrics"`
	Hardware         host.Hardware      `json:"hardware"`
	Resources        []apps.ResourceRow `json:"resources"`
	AgentID          string             `json:"-"`
	Arcane           string             `json:"arcane"`
	Cloudflare       string             `json:"cloudflare"`
	CloudflareSource string             `json:"cloudflareSource"`
	UpdatedAt        time.Time          `json:"updatedAt"`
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

func refresh(s *state, c arcane.Client, cf cloudflare.Client, cfg config) {
	hostCollector := &host.Collector{}
	collector := &arcane.Collector{}
	powerCollector := power.New(cfg.NUTAddress, cfg.NUTUPS)
	var routes []cloudflare.Route
	var nextCloudflare time.Time
	var lastContainers []arcane.Container
	for {
		v := s.get()
		v.Sensors = sensors.Read(host.SysRoot())
		v.Metrics = hostCollector.Read(v.Sensors)
		v.Power = powerCollector.Collect(context.Background(), host.SysRoot())
		v.GPUs = gpu.Read(host.SysRoot())
		for _, reading := range v.Power.Readings {
			if reading.Kind == "battery" {
				v.Metrics.Batteries = append(v.Metrics.Batteries, host.BatteryInfo{Name: reading.Name, Capacity: reading.Capacity, Status: reading.Status})
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		agent, containers, err := c.Containers(ctx)
		cancel()
		if err != nil {
			v.Arcane = "unavailable"
			log.Printf("Arcane refresh: %v", err)
		} else {
			lastContainers = containers
			v.AgentID = agent
			collector.Update(c, agent, containers)
			v.Arcane = "connected"
			v.UpdatedAt = time.Now()
		}
		if time.Now().After(nextCloudflare) {
			localCtx, stop := context.WithTimeout(context.Background(), 12*time.Second)
			discovered, hasLocal, localErr := cf.Local(localCtx, lastContainers)
			stop()
			switch {
			case hasLocal && localErr == nil:
				routes = discovered
				v.Cloudflare, v.CloudflareSource = "connected", "local"
			case cf.HasAPI():
				apiCtx, stop := context.WithTimeout(context.Background(), 25*time.Second)
				remote, apiErr := cf.Remote(apiCtx)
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
			if sample := collector.Current(lastContainers[i].ID); sample != nil {
				lastContainers[i].ResourceSample = sample
			} else if sample := lastContainers[i].ResourceSample; sample != nil && time.Since(sample.SampleTime) > 2*time.Minute {
				lastContainers[i].ResourceSample = nil
			}
		}
		v.Apps = apps.Build(lastContainers, routes, cfg.LANHost, cfg.TailscaleHost)
		v.Resources = apps.Resources(lastContainers)
		s.set(v)
		time.Sleep(5 * time.Second)
	}
}
