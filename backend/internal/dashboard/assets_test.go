package dashboard

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestStaticAssetEncodingAndRevalidation(t *testing.T) {
	css := strings.Repeat(".card { color: black; }\n", 100)
	handler, err := staticAssets(fstest.MapFS{"style.css": {Data: []byte(css)}})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "/style.css", nil)
	request.Header.Set("Accept-Encoding", "gzip")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Header().Get("Content-Encoding") != "gzip" || response.Header().Get("Vary") != "Accept-Encoding" {
		t.Fatalf("compressed response: %d %v", response.Code, response.Header())
	}
	reader, err := gzip.NewReader(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := io.ReadAll(reader)
	reader.Close()
	if err != nil || string(decoded) != css {
		t.Fatalf("invalid decoded asset: %v", err)
	}
	request.Header.Set("If-None-Match", response.Header().Get("ETag"))
	cached := httptest.NewRecorder()
	handler.ServeHTTP(cached, request)
	if cached.Code != http.StatusNotModified || cached.Body.Len() != 0 {
		t.Fatalf("cache revalidation: %d", cached.Code)
	}
	request.Header.Set("Accept-Encoding", "gzip;q=0")
	plain := httptest.NewRecorder()
	handler.ServeHTTP(plain, request)
	if plain.Code != http.StatusOK || plain.Header().Get("Content-Encoding") != "" || plain.Body.String() != css {
		t.Fatalf("plain response: %d", plain.Code)
	}
}

func TestSnapshotDelta(t *testing.T) {
	s := &state{value: snapshot{Name: "example", Docker: "connecting"}}
	full, first, err := s.encodedSnapshot()
	if err != nil || len(full) == 0 {
		t.Fatal(err)
	}
	s.update(func(v *snapshot) { v.Docker = "connected" })
	_, second, err := s.encodedSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	diff, err := encodeDelta(first, second)
	if err != nil || string(diff) != `{"docker":"connected"}` {
		t.Fatalf("unexpected delta: %s %v", diff, err)
	}
	diff, err = encodeDelta(second, second)
	if err != nil || string(diff) != "{}" {
		t.Fatalf("unexpected heartbeat: %s %v", diff, err)
	}
}
