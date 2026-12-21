package apps

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/vapenyk/lavender-dashboard/backend/internal/cloudflare"
	"github.com/vapenyk/lavender-dashboard/backend/internal/docker"
)

func TestDiscovery(t *testing.T) {
	var containers []docker.Container
	err := json.Unmarshal([]byte(`[
	  {"id":"ex","image":"excalidraw/excalidraw:latest","names":["/excalidraw"],"state":"running","labels":{"com.docker.compose.project":"excalidraw","com.docker.compose.service":"excalidraw","com.getarcaneapp.arcane.icon":"https://cdn.jsdelivr.net/gh/selfhst/icons@main/svg/excalidraw.svg"},"ports":[{"privatePort":80,"publicPort":8080,"type":"tcp","ip":"0.0.0.0"}]},
	  {"id":"ts","image":"tailscale/tailscale:latest","names":["/tailscale"],"state":"running","hostConfig":{"networkMode":"host"},"labels":{"lavender.port":"5252"}},
	  {"id":"cf","image":"cloudflare/cloudflared:latest","names":["/cloudflared"],"state":"running"},
	  {"id":"dash","image":"lavender-dashboard:local","names":["/dashboard"],"state":"running","labels":{"lavender.hidden":"true"}}
	]`), &containers)
	if err != nil {
		t.Fatal(err)
	}
	apps := Build(containers, []cloudflare.Route{{Hostname: "excalidraw.example.com", Service: "http://excalidraw:80"}}, "", "", nil)
	if len(apps) != 3 {
		t.Fatalf("got %d apps", len(apps))
	}
	for _, app := range apps {
		switch app.ID {
		case "ex":
			if app.Name != "Excalidraw" || app.IconDark != "/icons/excalidraw.svg" || !reflect.DeepEqual(app.PublicURLs, []string{"https://excalidraw.example.com"}) || len(app.Ports) != 1 || app.Ports[0].Public != 8080 {
				t.Fatalf("wrong Excalidraw metadata: %+v", app)
			}
		case "ts":
			if len(app.Ports) != 1 || app.Ports[0].Public != 5252 {
				t.Fatalf("wrong Tailscale ports: %+v", app.Ports)
			}
		case "cf":
			if len(app.Ports) != 0 || len(app.PublicURLs) != 0 {
				t.Fatal("cloudflared has an invented link")
			}
		}
	}
}

func TestCatalogMetadataAndHostPorts(t *testing.T) {
	catalog := &Catalog{}
	catalog.replace([]iconEntry{
		{Name: "Example", Reference: "example", SVG: "Yes", Light: "Yes", Dark: "Yes"},
		{Name: "Brand", Reference: "brand", SVG: "Yes", Light: "Yes", Dark: "Yes"},
		{Name: "PNG Only", Reference: "png-only", PNG: "Yes"},
	})
	containers := []docker.Container{
		{ID: "direct", Image: "registry.example/owner/example:latest", State: "running"},
		{ID: "namespace", Image: "brand/connector:latest", State: "running"},
		{ID: "png", Image: "owner/png-only:latest", State: "running"},
		{ID: "host", Image: "owner/unknown:latest", State: "running", Labels: map[string]string{"lavender.name": "Custom"}},
	}
	containers[3].HostConfig.NetworkMode = "host"
	rows := Build(containers, nil, "", "", catalog)
	byID := map[string]App{}
	for _, row := range rows {
		byID[row.ID] = row
	}
	if byID["direct"].Name != "Example" || byID["direct"].IconDark != "/icons/example.svg?theme=dark" {
		t.Fatalf("direct catalog: %+v", byID["direct"])
	}
	if byID["namespace"].Name != "Connector" || byID["namespace"].IconLight != "/icons/brand.svg?theme=light" {
		t.Fatalf("namespace fallback: %+v", byID["namespace"])
	}
	if byID["png"].IconDark != "/icons/png-only.png" || len(byID["host"].Ports) != 0 {
		t.Fatal("PNG or host-mode link fallback")
	}
	if !chromatic([]byte("<svg fill='#aBc123'/>")) || chromatic([]byte("<svg fill='#fff' stroke='#000000'/>")) {
		t.Fatal("color detection")
	}
}

func TestManagerDiscovery(t *testing.T) {
	containers := []docker.Container{
		{ID: "arcane", Image: "ghcr.io/getarcaneapp/manager:latest", Names: []string{"/arcane"}, State: "running", Labels: map[string]string{"lavender.hidden": "true"}, Ports: []docker.Port{{Private: 3552, Public: 3552, Protocol: "tcp"}}},
		{ID: "portainer", Image: "portainer/portainer-ce:latest", Names: []string{"/portainer"}, State: "running", Ports: []docker.Port{{Private: 9000, Public: 9000, Protocol: "tcp"}}},
		{ID: "custom", Image: "owner/my-panel:latest", Names: []string{"/my-panel"}, State: "running", Labels: map[string]string{"lavender.manager": "true", "lavender.manager-path": "stacks", "lavender.hidden": "true"}, Ports: []docker.Port{{Private: 8080, Public: 8080, Protocol: "tcp"}}},
		{ID: "optout", Image: "louislam/dockge:1", Names: []string{"/dockge"}, State: "running", Labels: map[string]string{"lavender.manager": "false"}},
		{ID: "stopped", Image: "ghcr.io/moghtech/komodo-core:latest", Names: []string{"/komodo"}, State: "exited"},
	}
	apps := Build(containers, nil, "", "", nil)
	if len(apps) != 3 {
		t.Fatalf("expected 3 visible apps, got %d", len(apps))
	}
	managers := Managers(containers, nil, "", "", nil)
	byID := map[string]App{}
	for _, m := range managers {
		byID[m.ID] = m
	}
	if len(managers) != 3 {
		t.Fatalf("expected 3 running managers, got %+v", managers)
	}
	if byID["arcane"].ManagerPath != "/projects" {
		t.Fatalf("unexpected arcane manager: %+v", byID["arcane"])
	}
	if byID["portainer"].ManagerPath != "" {
		t.Fatalf("unexpected portainer manager: %+v", byID["portainer"])
	}
	if byID["custom"].ManagerPath != "/stacks" {
		t.Fatalf("unexpected custom manager: %+v", byID["custom"])
	}
}
