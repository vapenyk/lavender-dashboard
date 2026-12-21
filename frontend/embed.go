// Package frontend embeds the static dashboard assets into the Go binary.
package frontend

import "embed"

//go:embed *.html *.svg assets/* styles/* js/* vendor/*
var Assets embed.FS
