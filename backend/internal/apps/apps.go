package apps

import (
	"net/url"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/vapenyk/lavender-dashboard/backend/internal/cloudflare"
	"github.com/vapenyk/lavender-dashboard/backend/internal/docker"
	"github.com/vapenyk/lavender-dashboard/backend/internal/httpclient"
)

type App struct {
	ID            string        `json:"id"`
	Name          string        `json:"name"`
	Image         string        `json:"image"`
	Project       string        `json:"project"`
	Service       string        `json:"service"`
	ContainerName string        `json:"containerName"`
	State         string        `json:"state"`
	Status        string        `json:"status"`
	IconLight     string        `json:"iconLight"`
	IconDark      string        `json:"iconDark"`
	Ports         []docker.Port `json:"ports"`
	Scheme        string        `json:"scheme"`
	PublicURLs    []string      `json:"publicUrls"`
	ManagerPath   string        `json:"managerPath,omitempty"`
	CPU           *float64      `json:"cpu,omitempty"`
	Memory        *uint64       `json:"memory,omitempty"`
}

var knownManagers = []struct {
	slug   string
	needle string
	path   string
}{
	{"arcane", "getarcaneapp/manager", "/projects"},
	{"portainer", "portainer/portainer", ""},
	{"dockge", "louislam/dockge", ""},
	{"komodo", "moghtech/komodo", ""},
}

func sanitizeManagerPath(raw string) string {
	p := strings.TrimSpace(raw)
	if p == "" || p == "/" {
		return ""
	}
	if strings.ContainsAny(p, "\r\n\t ") || strings.HasPrefix(p, "//") {
		return ""
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return p
}

func managerPath(c docker.Container) (string, bool) {
	l := c.Labels
	if l["lavender.manager"] == "false" {
		return "", false
	}
	customPath, hasCustomPath := l["lavender.manager-path"]
	if l["lavender.manager"] == "true" {
		return sanitizeManagerPath(customPath), true
	}
	image := strings.ToLower(strings.SplitN(strings.SplitN(c.Image, "@", 2)[0], ":", 2)[0])
	slug := strings.ToLower(docker.ImageSlug(c.Image))
	for _, m := range knownManagers {
		if slug == m.slug || strings.HasPrefix(slug, m.slug+"-") || (m.needle != "" && strings.Contains(image, m.needle)) {
			if hasCustomPath {
				return sanitizeManagerPath(customPath), true
			}
			return m.path, true
		}
	}
	return "", false
}

func first(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func resolvedIcon(raw string, entry iconEntry, fallback, theme string) string {
	if u := httpclient.URL(raw); u != "" {
		for _, format := range []string{"svg", "png"} {
			prefix := catalogBase + format + "/"
			if strings.HasPrefix(u, prefix) {
				name := strings.TrimPrefix(u, prefix)
				if validSlug(strings.TrimSuffix(name, "."+format)) && strings.HasSuffix(name, "."+format) {
					return "/icons/" + name
				}
			}
		}
		return u
	}
	if validSlug(raw) {
		return "/icons/" + raw + ".svg"
	}
	if entry.Reference != "" {
		if entry.SVG == "Yes" {
			icon := "/icons/" + entry.Reference + ".svg"
			if (theme == "light" && entry.Dark == "Yes") || (theme == "dark" && entry.Light == "Yes") {
				icon += "?theme=" + theme
			}
			return icon
		}
		if entry.PNG == "Yes" {
			return "/icons/" + entry.Reference + ".png"
		}
	}
	if validSlug(fallback) {
		return "/icons/" + fallback + ".svg"
	}
	return "/fallback.svg"
}

func containerIcons(c docker.Container, catalog *Catalog) (light, dark string) {
	l := c.Labels
	entry, _ := catalog.identify(c)
	icon := first(l["lavender.icon"], l["com.getarcaneapp.arcane.icon"], l["arcane.icon"])
	light = resolvedIcon(first(l["lavender.icon-light"], l["com.getarcaneapp.arcane.icon-dark"], icon), entry, docker.ImageSlug(c.Image), "light")
	dark = resolvedIcon(first(l["lavender.icon-dark"], l["com.getarcaneapp.arcane.icon-light"], icon), entry, docker.ImageSlug(c.Image), "dark")
	return
}

func displayName(name string) string {
	words := strings.Fields(strings.NewReplacer("-", " ", "_", " ", ".", " ").Replace(name))
	for i, word := range words {
		if len(word) > 0 {
			r, n := utf8.DecodeRuneInString(word)
			words[i] = string(unicode.ToUpper(r)) + word[n:]
		}
	}
	return strings.Join(words, " ")
}

func routeMatches(r cloudflare.Route, c docker.Container, hostnames []string) bool {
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
	aliases := []string{docker.ContainerName(c), c.Labels["com.docker.compose.service"]}
	for _, network := range c.NetworkSettings.Networks {
		aliases = append(aliases, network.Aliases...)
		aliases = append(aliases, network.DNSNames...)
		aliases = append(aliases, network.IPAddress, network.IPv6Address)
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
			if c.HostConfig.NetworkMode == "host" && c.Labels["lavender.port"] == strconv.Itoa(number) {
				return true
			}
			for _, p := range c.Ports {
				if p.Public == number && p.Protocol == "tcp" {
					return true
				}
			}
		}
	}
	return false
}

func Build(containers []docker.Container, routes []cloudflare.Route, lanHost, tailscaleHost string, catalog *Catalog) []App {
	return buildApps(containers, routes, lanHost, tailscaleHost, catalog, false)
}

func Managers(containers []docker.Container, routes []cloudflare.Route, lanHost, tailscaleHost string, catalog *Catalog) []App {
	return buildApps(containers, routes, lanHost, tailscaleHost, catalog, true)
}

func buildApps(containers []docker.Container, routes []cloudflare.Route, lanHost, tailscaleHost string, catalog *Catalog, onlyManagers bool) []App {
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
		mgrPath, isMgr := managerPath(c)
		if onlyManagers {
			if !isMgr || c.State != "running" {
				continue
			}
		} else if l["lavender.hidden"] == "true" || l["com.getarcaneapp.arcane.hidden"] == "true" {
			continue
		}
		a := App{ID: c.ID, Name: appName(c, catalog), Image: c.Image, Project: l["com.docker.compose.project"], Service: l["com.docker.compose.service"], ContainerName: docker.ContainerName(c), State: c.State, Status: c.Status, Scheme: "http", Ports: []docker.Port{}, PublicURLs: []string{}}
		if isMgr {
			a.ManagerPath = mgrPath
		}
		a.IconLight, a.IconDark = containerIcons(c, catalog)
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
			if n, err := strconv.Atoi(value); err == nil && n > 0 && n <= 65535 {
				a.Ports = append(a.Ports, docker.Port{Public: n, Protocol: "tcp"})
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
