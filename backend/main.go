package main

import (
	"log"

	"github.com/vapenyk/lavender-dashboard/backend/internal/dashboard"
	"github.com/vapenyk/lavender-dashboard/frontend"
)

func main() {
	log.Fatal(dashboard.Run(frontend.Assets))
}
