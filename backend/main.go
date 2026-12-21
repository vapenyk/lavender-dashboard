package main

import (
	"log"

	"github.com/vapenyk/lavender-dashboard/backend/internal/dashboard"
	"github.com/vapenyk/lavender-dashboard/frontend"
)

func main() {
	if err := dashboard.Run(frontend.Assets); err != nil {
		log.Fatal(err)
	}
}
