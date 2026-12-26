package dashboard

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"html/template"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"
)

type staticAsset struct {
	body, compressed          []byte
	contentType, tag, gzipTag string
}

func dashboardAssets(assets fs.FS) (http.Handler, error) {
	page, err := template.ParseFS(assets, "templates/*.html")
	if err != nil {
		return nil, fmt.Errorf("parse dashboard templates: %w", err)
	}
	var html bytes.Buffer
	if err := page.ExecuteTemplate(&html, "index.html", nil); err != nil {
		return nil, fmt.Errorf("render dashboard shell: %w", err)
	}
	public, err := fs.Sub(assets, "static")
	if err != nil {
		return nil, err
	}
	return staticAssets(public, html.Bytes())
}

func prepareAsset(name string, body []byte) (staticAsset, error) {
	ext := path.Ext(name)
	file := staticAsset{body: body, contentType: mime.TypeByExtension(ext), tag: fmt.Sprintf("\"%x\"", sha256.Sum256(body))}
	switch ext {
	case ".css", ".js", ".html", ".svg":
		var compressed bytes.Buffer
		writer := gzip.NewWriter(&compressed)
		if _, err := writer.Write(body); err != nil {
			return staticAsset{}, err
		}
		if err := writer.Close(); err != nil {
			return staticAsset{}, err
		}
		if compressed.Len() < len(body) {
			file.compressed = compressed.Bytes()
			file.gzipTag = fmt.Sprintf("\"%x\"", sha256.Sum256(file.compressed))
		}
	}
	return file, nil
}

// Compress text assets once in memory and revalidate them by content.
func staticAssets(public fs.FS, html []byte) (http.Handler, error) {
	page, err := prepareAsset("index.html", html)
	if err != nil {
		return nil, err
	}
	files := map[string]staticAsset{"/index.html": page}
	err = fs.WalkDir(public, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		body, err := fs.ReadFile(public, name)
		if err != nil {
			return err
		}
		file, err := prepareAsset(name, body)
		if err != nil {
			return err
		}
		if name == "index.html" {
			return fmt.Errorf("public index.html conflicts with the dashboard template")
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
