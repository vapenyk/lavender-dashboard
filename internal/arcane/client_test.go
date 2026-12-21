package arcane

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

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
	_, containers, err := New(server.URL, "test-key", "").Containers(context.Background())
	if err != nil || len(containers) != 2 {
		t.Fatalf("containers: %v, %v", containers, err)
	}
}
