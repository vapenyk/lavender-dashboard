package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestDiscovery(t *testing.T) {
	var containers []container
	err := json.Unmarshal([]byte(`[
	  {"id":"ex","image":"excalidraw/excalidraw:latest","names":["/excalidraw"],"state":"running","labels":{"com.docker.compose.project":"excalidraw","com.docker.compose.service":"excalidraw","com.getarcaneapp.arcane.icon":"https://cdn.jsdelivr.net/gh/selfhst/icons@main/svg/excalidraw.svg"},"ports":[{"privatePort":80,"publicPort":8080,"type":"tcp","ip":"0.0.0.0"}]},
	  {"id":"ts","image":"tailscale/tailscale:latest","names":["/tailscale"],"state":"running","hostConfig":{"networkMode":"host"}},
	  {"id":"cf","image":"cloudflare/cloudflared:latest","names":["/cloudflared"],"state":"running"},
	  {"id":"dash","image":"lavender-dashboard:local","names":["/dashboard"],"state":"running","labels":{"lavender.hidden":"true"}}
	]`), &containers)
	if err != nil {
		t.Fatal(err)
	}
	apps := buildApps(containers, []route{{Hostname: "excalidraw.example.com", Service: "http://excalidraw:80"}}, config{})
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

func TestArcanePagination(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != "test-key" {
			t.Error("missing API key")
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/api/agents":
			w.Write([]byte(`{"success":true,"data":[{"id":"local","localDockerEnabled":true}],"pagination":{"hasNextPage":false}}`))
		case "/api/agents/local/containers":
			if r.URL.Query().Get("start") == "0" {
				w.Write([]byte(`{"success":true,"data":[{"id":"one"}],"pagination":{"hasNextPage":true}}`))
			} else {
				w.Write([]byte(`{"success":true,"data":[{"id":"two"}],"pagination":{"hasNextPage":false}}`))
			}
		default:
			t.Error("unexpected request")
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	_, containers, err := newAPI(config{ArcaneURL: server.URL, ArcaneKey: "test-key"}).containers(context.Background())
	if err != nil || len(containers) != 2 {
		t.Fatalf("containers: %v, %v", containers, err)
	}
}

func TestLocalCloudflaredConfig(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/config" || r.Header.Get("Authorization") != "" || r.Header.Get("X-Api-Key") != "" {
			t.Error("unexpected request or credentials on local config")
			w.WriteHeader(400)
			return
		}
		w.Write([]byte(`{"version":3,"config":{"ingress":[{"hostname":"excalidraw.example.com","service":"http://excalidraw:80"},{"service":"http_status:404"}]}}`))
	}))
	defer server.Close()
	routes, found, err := newAPI(config{CloudflaredURL: server.URL}).localCloudflare(context.Background(), nil)
	if err != nil || !found || len(routes) != 2 || routes[0].Hostname != "excalidraw.example.com" {
		t.Fatalf("local config: %v, %v, %v", routes, found, err)
	}
}
