package apps

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/vapenyk/lavender-dashboard/backend/internal/arcane"
	"github.com/vapenyk/lavender-dashboard/backend/internal/cloudflare"
)

func TestDiscovery(t *testing.T) {
	var containers []arcane.Container
	err := json.Unmarshal([]byte(`[
	  {"id":"ex","image":"excalidraw/excalidraw:latest","names":["/excalidraw"],"state":"running","labels":{"com.docker.compose.project":"excalidraw","com.docker.compose.service":"excalidraw","com.getarcaneapp.arcane.icon":"https://cdn.jsdelivr.net/gh/selfhst/icons@main/svg/excalidraw.svg"},"ports":[{"privatePort":80,"publicPort":8080,"type":"tcp","ip":"0.0.0.0"}]},
	  {"id":"ts","image":"tailscale/tailscale:latest","names":["/tailscale"],"state":"running","hostConfig":{"networkMode":"host"}},
	  {"id":"cf","image":"cloudflare/cloudflared:latest","names":["/cloudflared"],"state":"running"},
	  {"id":"dash","image":"lavender-dashboard:local","names":["/dashboard"],"state":"running","labels":{"lavender.hidden":"true"}}
	]`), &containers)
	if err != nil {
		t.Fatal(err)
	}
	apps := Build(containers, []cloudflare.Route{{Hostname: "excalidraw.example.com", Service: "http://excalidraw:80"}}, "", "")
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
