package dashboard

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"text/template"
	"time"
)

type staticAsset struct {
	body, compressed          []byte
	contentType, tag, gzipTag string
}

// Compress text assets once in memory and revalidate them by content. A new
// image can release updated assets immediately without relying on cache expiry.
func staticAssets(assets fs.FS) (http.Handler, error) {
	files := make(map[string]staticAsset)
	err := fs.WalkDir(assets, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		// Partials are only used to build index.html.
		if strings.HasPrefix(name, "partials/") {
			return nil
		}
		body, err := readAsset(assets, name)
		if err != nil {
			return err
		}
		file := staticAsset{body: body, contentType: mime.TypeByExtension(path.Ext(name)), tag: fmt.Sprintf("\"%x\"", sha256.Sum256(body))}
		switch path.Ext(name) {
		case ".css", ".js", ".html", ".svg":
			var compressed bytes.Buffer
			writer := gzip.NewWriter(&compressed)
			if _, err := writer.Write(body); err != nil {
				return err
			}
			if err := writer.Close(); err != nil {
				return err
			}
			if compressed.Len() < len(body) {
				file.compressed = compressed.Bytes()
				file.gzipTag = fmt.Sprintf("\"%x\"", sha256.Sum256(file.compressed))
			}
		}
		files["/"+name] = file
		return nil
	})
	if err != nil {
		return nil, err
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := r.URL.Path
		if name == "/" {
			name = "/index.html"
		}
		file, ok := files[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		body, tag := file.body, file.tag
		w.Header().Set("Cache-Control", "no-cache")
		if file.contentType != "" {
			w.Header().Set("Content-Type", file.contentType)
		}
		if len(file.compressed) > 0 {
			w.Header().Add("Vary", "Accept-Encoding")
			if acceptsGzip(r.Header.Get("Accept-Encoding")) {
				body, tag = file.compressed, file.gzipTag
				w.Header().Set("Content-Encoding", "gzip")
			}
		}
		w.Header().Set("ETag", tag)
		http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(body))
	}), nil
}

// readAsset returns a file as served. index.html is assembled from partials.
func readAsset(assets fs.FS, name string) ([]byte, error) {
	if name != "index.html" {
		return fs.ReadFile(assets, name)
	}
	patterns := []string{name}
	if found, _ := fs.Glob(assets, "partials/*.html"); len(found) > 0 {
		patterns = append(patterns, "partials/*.html")
	}
	page, err := template.ParseFS(assets, patterns...)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	err = page.Execute(&out, nil)
	return out.Bytes(), err
}

func acceptsGzip(header string) bool {
	wildcard := false
	for _, value := range strings.Split(header, ",") {
		parts := strings.Split(value, ";")
		coding := strings.TrimSpace(parts[0])
		if coding != "gzip" && coding != "*" {
			continue
		}
		quality := 1.0
		for _, parameter := range parts[1:] {
			key, val, ok := strings.Cut(strings.TrimSpace(parameter), "=")
			if ok && key == "q" {
				quality, _ = strconv.ParseFloat(val, 64)
			}
		}
		if coding == "gzip" {
			return quality > 0
		}
		wildcard = quality > 0
	}
	return wildcard
}
