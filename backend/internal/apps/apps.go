package apps

import (
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/vapenyk/lavender-dashboard/backend/internal/arcane"
	"github.com/vapenyk/lavender-dashboard/backend/internal/cloudflare"
	"github.com/vapenyk/lavender-dashboard/backend/internal/httpclient"
)

type App struct {
	ID         string        `json:"id"`
	Name       string        `json:"name"`
	Image      string        `json:"image"`
	Project    string        `json:"project"`
	State      string        `json:"state"`
	Status     string        `json:"status"`
	IconLight  string        `json:"iconLight"`
	IconDark   string        `json:"iconDark"`
	Ports      []arcane.Port `json:"ports"`
	Scheme     string        `json:"scheme"`
	PublicURLs []string      `json:"publicUrls"`
	CPU        *float64      `json:"cpu,omitempty"`
	Memory     *uint64       `json:"memory,omitempty"`
}

func first(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func iconURL(raw, slug string) string {
	if u := httpclient.URL(raw); u != "" {
		// The built-in catalogs are cached through the same-origin endpoint.
		if strings.HasPrefix(u, "https://cdn.jsdelivr.net/gh/selfhst/icons@main/svg/") {
			s := strings.TrimSuffix(strings.TrimPrefix(u, "https://cdn.jsdelivr.net/gh/selfhst/icons@main/svg/"), ".svg")
			if validSlug(s) {
				return "/icons/" + s + ".svg"
			}
		}
		return u
	}
	if validSlug(raw) {
		return "/icons/" + raw + ".svg"
	}
	if validSlug(slug) {
		return "/icons/" + slug + ".svg"
	}
	return "/fallback.svg"
}

func displayName(name string) string {
	special := map[string]string{"excalidraw": "Excalidraw", "cloudflared": "Cloudflare Tunnel", "tailscale": "Tailscale", "arcane": "Arcane", "dashboard": "Lavender Dashboard", "jellyfin": "Jellyfin", "immich": "Immich", "portainer": "Portainer"}
	if v := special[strings.ToLower(name)]; v != "" {
		return v
	}
	words := strings.Fields(strings.NewReplacer("-", " ", "_", " ", ".", " ").Replace(name))
	for i, word := range words {
		if len(word) > 0 {
			words[i] = strings.ToUpper(word[:1]) + word[1:]
		}
	}
	return strings.Join(words, " ")
}

func routeMatches(r cloudflare.Route, c arcane.Container, hostnames []string) bool {
	if r.Hostname == "" || strings.ContainsAny(r.Hostname, "*/?#@") {
		return false
	}
	u, err := url.Parse(r.Service)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	p := u.Port()
	if p == "" {
		if u.Scheme == "https" {
			p = "443"
		} else {
			p = "80"
		}
	}
	number, err := strconv.Atoi(p)
	if err != nil {
		return false
	}
	aliases := []string{arcane.ContainerName(c), c.Labels["com.docker.compose.service"]}
	for _, network := range c.NetworkSettings.Networks {
		aliases = append(aliases, network.Aliases...)
		aliases = append(aliases, network.DNSNames...)
		aliases = append(aliases, network.IPAddress)
	}
	// A container DNS name addresses its internal port, while a host address
	// addresses the published port. The latter is only matched on known hosts.
	for _, alias := range aliases {
		if alias != "" && strings.EqualFold(host, alias) {
			if len(c.Ports) == 0 {
				return true
			}
			for _, p := range c.Ports {
				if p.Private == number && p.Protocol == "tcp" {
					return true
				}
			}
			return false
		}
	}
	for _, h := range hostnames {
		if h != "" && strings.EqualFold(host, h) {
			for _, p := range c.Ports {
				if p.Public == number && p.Protocol == "tcp" {
					return true
				}
			}
		}
	}
	return false
}

func Build(containers []arcane.Container, routes []cloudflare.Route, lanHost, tailscaleHost string) []App {
	out := make([]App, 0, len(containers))
	routeMap := make(map[string][]string)
	for _, r := range routes {
		var matches []string
		for _, c := range containers {
			if routeMatches(r, c, []string{lanHost, tailscaleHost, "localhost", "127.0.0.1", "host.docker.internal"}) {
				matches = append(matches, c.ID)
			}
		}
		if len(matches) == 1 {
			if public := httpclient.URL("https://" + r.Hostname); public != "" {
				routeMap[matches[0]] = append(routeMap[matches[0]], public)
			}
		}
	}
	for _, c := range containers {
		l := c.Labels
		if c.Hidden || l["lavender.hidden"] == "true" || l["com.getarcaneapp.arcane.hidden"] == "true" {
			continue
		}
		name := arcane.ContainerName(c)
		service := first(l["com.docker.compose.service"], name)
		icon := first(l["com.getarcaneapp.arcane.icon"], l["arcane.icon"])
		a := App{ID: c.ID, Name: first(l["lavender.name"], displayName(service)), Image: c.Image, Project: l["com.docker.compose.project"], State: c.State, Status: c.Status, Scheme: "http", Ports: []arcane.Port{}, PublicURLs: []string{}}
		a.IconLight = iconURL(first(c.IconDarkURL, l["com.getarcaneapp.arcane.icon-dark"], icon), arcane.ImageSlug(c.Image))
		a.IconDark = iconURL(first(c.IconLightURL, l["com.getarcaneapp.arcane.icon-light"], icon), arcane.ImageSlug(c.Image))
		// Some catalog slugs differ from container image names. Theme-specific
		// variants keep monochrome icons readable on both backgrounds.
		if a.IconLight == "/icons/cloudflared.svg" {
			a.IconLight = "/icons/cloudflare.svg"
		}
		if a.IconDark == "/icons/cloudflared.svg" {
			a.IconDark = "/icons/cloudflare.svg"
		}
		if a.IconLight == "/icons/tailscale.svg" {
			a.IconLight = "/icons/tailscale-dark.svg"
		}
		if a.IconDark == "/icons/tailscale.svg" {
			a.IconDark = "/icons/tailscale-light.svg"
		}
		if c.ResourceSample != nil {
			a.CPU = c.ResourceSample.CPUPercent
			a.Memory = &c.ResourceSample.MemoryUsageBytes
		}
		for _, p := range c.Ports {
			if p.Protocol == "tcp" && p.Public > 0 && p.Public <= 65535 {
				a.Ports = append(a.Ports, p)
			}
		}
		if c.HostConfig.NetworkMode == "host" && len(a.Ports) == 0 {
			value := l["lavender.port"]
			if value == "" && arcane.ImageSlug(c.Image) == "tailscale" {
				value = "5252"
			}
			if n, err := strconv.Atoi(value); err == nil && n > 0 && n <= 65535 {
				a.Ports = append(a.Ports, arcane.Port{Public: n, Protocol: "tcp"})
			}
		}
		if l["lavender.scheme"] == "https" {
			a.Scheme = "https"
		}
		if p, err := strconv.Atoi(l["lavender.port"]); err == nil && p > 0 {
			sort.SliceStable(a.Ports, func(i, j int) bool { return a.Ports[i].Public == p && a.Ports[j].Public != p })
		}
		if public := httpclient.URL(first(l["lavender.public-url"], l["dash.cf"])); public != "" {
			a.PublicURLs = append(a.PublicURLs, public)
		}
		for _, public := range routeMap[c.ID] {
			found := false
			for _, v := range a.PublicURLs {
				if v == public {
					found = true
					break
				}
			}
			if !found {
				a.PublicURLs = append(a.PublicURLs, public)
			}
		}
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}
