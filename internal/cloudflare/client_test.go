package cloudflare

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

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
	routes, found, err := New(server.URL, "", "", "").Local(context.Background(), nil)
	if err != nil || !found || len(routes) != 2 || routes[0].Hostname != "excalidraw.example.com" {
		t.Fatalf("local config: %v, %v, %v", routes, found, err)
	}
}
