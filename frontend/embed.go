// Package frontend embeds the static dashboard assets into the Go binary.
package frontend

import "embed"

//go:embed *.html *.css *.js *.svg vendor/*
var Assets embed.FS
