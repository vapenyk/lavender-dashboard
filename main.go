package main

import (
	"embed"
	"log"

	"github.com/vapenyk/lavender-dashboard/internal/dashboard"
)

//go:embed web/*
var assets embed.FS

func main() {
	log.Fatal(dashboard.Run(assets))
}
