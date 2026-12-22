// Package frontend embeds the static dashboard assets into the Go binary.
package frontend

import "embed"

//go:embed *.html *.svg assets/* styles/* js/* partials/* vendor/*
var Assets embed.FS
