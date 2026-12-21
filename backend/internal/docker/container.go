// Package docker discovers local Docker containers and collects their statistics.
package docker

import (
	"strings"
	"time"
)

type Port struct {
	IP       string `json:"ip"`
	Private  int    `json:"privatePort"`
	Public   int    `json:"publicPort"`
	Protocol string `json:"type"`
}

type Network struct {
	Aliases, DNSNames      []string
	IPAddress, IPv6Address string
}

type Container struct {
	ID, Image, State, Status string
	Names                    []string
	Labels                   map[string]string
	Ports                    []Port
	HostConfig               struct{ NetworkMode string }
	NetworkSettings          struct{ Networks map[string]Network }
	ResourceSample           *ResourceSample
}

// ImageParts returns the repository components without a registry, tag or digest.
func ImageParts(image string) []string {
	if before, _, ok := strings.Cut(image, "@"); ok {
		image = before
	}
	parts := strings.Split(image, "/")
	parts[len(parts)-1] = strings.SplitN(parts[len(parts)-1], ":", 2)[0]
	if len(parts) > 1 && (strings.ContainsAny(parts[0], ".:") || parts[0] == "localhost") {
		parts = parts[1:]
	}
	return parts
}

func ImageSlug(image string) string {
	parts := ImageParts(image)
	return strings.ToLower(parts[len(parts)-1])
}

func ContainerName(c Container) string {
	if len(c.Names) > 0 {
		return strings.TrimPrefix(c.Names[0], "/")
	}
	return ImageSlug(c.Image)
}

// CPU percentages follow Docker's convention of 100% per logical processor.
type ResourceSample struct {
	CPUPercent            *float64  `json:"cpuPercent"`
	MemoryUsageBytes      uint64    `json:"memoryUsageBytes"`
	MemoryLimitBytes      uint64    `json:"memoryLimitBytes"`
	NetworkRxBytesPerSec  *float64  `json:"networkRxBytesPerSecond"`
	NetworkTxBytesPerSec  *float64  `json:"networkTxBytesPerSecond"`
	BlockReadBytes        uint64    `json:"blockReadBytes"`
	BlockWriteBytes       uint64    `json:"blockWriteBytes"`
	BlockReadBytesPerSec  *float64  `json:"blockReadBytesPerSecond"`
	BlockWriteBytesPerSec *float64  `json:"blockWriteBytesPerSecond"`
	PIDs                  *uint64   `json:"pids"`
	SampleTime            time.Time `json:"sampleTime"`
	Source                string    `json:"source"`
}
