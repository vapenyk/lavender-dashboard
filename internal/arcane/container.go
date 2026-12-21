package arcane

import (
	"strings"
)

type Port struct {
	IP       string `json:"ip"`
	Private  int    `json:"privatePort"`
	Public   int    `json:"publicPort"`
	Protocol string `json:"type"`
}

type Container struct {
	ID, Image, State, Status  string
	Names                     []string
	Labels                    map[string]string
	Ports                     []Port
	IconLightURL, IconDarkURL string
	HostConfig                struct{ NetworkMode string }
	NetworkSettings           struct {
		Networks map[string]struct {
			Aliases, DNSNames []string
			IPAddress         string
		}
	}
	ResourceSample *ResourceSample
	Hidden         bool
}

func ImageSlug(image string) string {
	parts := strings.Split(strings.Split(image, "@")[0], "/")
	name := strings.Split(parts[len(parts)-1], ":")[0]
	if name == "latest" || name == "manager" || name == "server" {
		if len(parts) > 1 {
			name = parts[len(parts)-2]
		}
	}
	name = strings.TrimSuffix(name, "-app")
	if name == "getarcaneapp" {
		name = "arcane"
	}
	return strings.ToLower(name)
}

func ContainerName(c Container) string {
	if len(c.Names) > 0 {
		return strings.TrimPrefix(c.Names[0], "/")
	}
	return ImageSlug(c.Image)
}
