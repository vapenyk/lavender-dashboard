package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

type config struct {
	ArcaneURL, ArcaneKey, AgentID, Name, LANHost, TailscaleHost string
	CFAccount, CFTunnel, CFToken, CloudflaredURL                string
}

type port struct {
	IP       string `json:"ip"`
	Private  int    `json:"privatePort"`
	Public   int    `json:"publicPort"`
	Protocol string `json:"type"`
}

type container struct {
	ID, Image, State, Status  string
	Names                     []string
	Labels                    map[string]string
	Ports                     []port
	IconLightURL, IconDarkURL string
	HostConfig                struct{ NetworkMode string }
	NetworkSettings           struct {
		Networks map[string]struct {
			Aliases, DNSNames []string
			IPAddress         string
		}
	}
	ResourceSample *resourceSample
	Hidden         bool
}

type app struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Image      string   `json:"image"`
	Project    string   `json:"project"`
	State      string   `json:"state"`
	Status     string   `json:"status"`
	IconLight  string   `json:"iconLight"`
	IconDark   string   `json:"iconDark"`
	Ports      []port   `json:"ports"`
	Scheme     string   `json:"scheme"`
	PublicURLs []string `json:"publicUrls"`
	CPU        *float64 `json:"cpu,omitempty"`
	Memory     *uint64  `json:"memory,omitempty"`
}

type route struct{ Hostname, Service, Path string }

type apiClient struct {
	http *http.Client
	cfg  config
}

func (c apiClient) get(ctx context.Context, address, header, key string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	if key != "" {
		req.Header.Set(header, key)
	}
	req.Header.Set("Accept", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(out)
}

type page[T any] struct {
	Data       []T
	Pagination struct{ HasNextPage bool }
	Success    bool
}

func listArcane[T any](ctx context.Context, c apiClient, path string) ([]T, error) {
	var results []T
	for start := 0; ; {
		var p page[T]
		separator := "?"
		if strings.Contains(path, "?") {
			separator = "&"
		}
		address := fmt.Sprintf("%s/api/%s%sstart=%d&limit=100", strings.TrimRight(c.cfg.ArcaneURL, "/"), path, separator, start)
		if err := c.get(ctx, address, "X-Api-Key", c.cfg.ArcaneKey, &p); err != nil {
			return nil, err
		}
		if !p.Success {
			return nil, fmt.Errorf("Arcane returned an unsuccessful response")
		}
		results = append(results, p.Data...)
		if !p.Pagination.HasNextPage {
			return results, nil
		}
		if len(p.Data) == 0 || len(results) > 10000 {
			return nil, fmt.Errorf("unexpected pagination")
		}
		start += len(p.Data)
	}
}

func (c apiClient) containers(ctx context.Context) (string, []container, error) {
	if c.cfg.ArcaneKey == "" {
		return "", nil, fmt.Errorf("Arcane API key is missing")
	}
	agent := c.cfg.AgentID
	if agent == "" {
		type environment struct {
			ID                 string
			LocalDockerEnabled bool
		}
		envs, err := listArcane[environment](ctx, c, "agents")
		if err != nil {
			return "", nil, err
		}
		for _, env := range envs {
			if env.LocalDockerEnabled {
				agent = env.ID
				break
			}
		}
		if agent == "" && len(envs) == 1 {
			agent = envs[0].ID
		}
		if agent == "" {
			return "", nil, fmt.Errorf("set ARCANE_AGENT_ID to select an environment")
		}
	}
	rows, err := listArcane[container](ctx, c, "agents/"+url.PathEscape(agent)+"/containers?includeHidden=true&includeInternal=true")
	return agent, rows, err
}

// cloudflared exposes its active ingress configuration on the internal
// metrics server. Arcane supplies container addresses, so no Docker socket
// or Cloudflare API token is required when that network is reachable.
func (c apiClient) localCloudflare(ctx context.Context, containers []container) ([]route, bool, error) {
	getConfig := func(base string) ([]route, error) {
		requestCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		var response struct{ Config *struct{ Ingress []route } }
		if err := c.get(requestCtx, strings.TrimRight(base, "/")+"/config", "", "", &response); err != nil {
			return nil, err
		}
		if response.Config == nil {
			return nil, fmt.Errorf("cloudflared configuration is missing")
		}
		return response.Config.Ingress, nil
	}
	if c.cfg.CloudflaredURL != "" {
		address := httpURL(c.cfg.CloudflaredURL)
		if address == "" {
			return nil, true, fmt.Errorf("invalid CLOUDFLARED_URL")
		}
		routes, err := getConfig(address)
		return routes, true, err
	}

	found := false
	var all []route
	for _, container := range containers {
		if imageSlug(container.Image) != "cloudflared" || container.State != "running" {
			continue
		}
		found = true
		var addresses []string
		for _, network := range container.NetworkSettings.Networks {
			ip, err := netip.ParseAddr(network.IPAddress)
			if err == nil && ip.IsPrivate() {
				addresses = append(addresses, ip.String())
			}
		}
		sort.Strings(addresses)
		reachable := false
		for _, ip := range addresses {
			for n := 20241; n <= 20245; n++ {
				base := "http://" + net.JoinHostPort(ip, strconv.Itoa(n))
				routes, err := getConfig(base)
				if err == nil {
					all = append(all, routes...)
					reachable = true
					break
				}
				if ctx.Err() != nil {
					return nil, true, ctx.Err()
				}
			}
			if reachable {
				break
			}
		}
		if !reachable {
			return nil, true, fmt.Errorf("cloudflared metrics endpoint unreachable; join its Docker network")
		}
	}
	return all, found, nil
}

func (c apiClient) cloudflare(ctx context.Context) ([]route, error) {
	if c.cfg.CFAccount == "" || c.cfg.CFToken == "" {
		return nil, nil
	}
	base := "https://api.cloudflare.com/client/v4/accounts/" + url.PathEscape(c.cfg.CFAccount) + "/cfd_tunnel"
	var ids []string
	if c.cfg.CFTunnel != "" {
		ids = []string{c.cfg.CFTunnel}
	} else {
		var tunnels struct {
			Success bool
			Result  []struct {
				ID        string
				ConfigSrc string `json:"config_src"`
			}
			ResultInfo struct {
				TotalPages int `json:"total_pages"`
			} `json:"result_info"`
		}
		for p := 1; ; p++ {
			if err := c.get(ctx, fmt.Sprintf("%s?is_deleted=false&per_page=100&page=%d", base, p), "Authorization", "Bearer "+c.cfg.CFToken, &tunnels); err != nil {
				return nil, err
			}
			if !tunnels.Success {
				return nil, fmt.Errorf("Cloudflare tunnel list failed")
			}
			for _, t := range tunnels.Result {
				if t.ConfigSrc != "local" {
					ids = append(ids, t.ID)
				}
			}
			if p >= tunnels.ResultInfo.TotalPages {
				break
			}
		}
	}
	var routes []route
	for _, id := range ids {
		var response struct {
			Success bool
			Result  struct{ Config struct{ Ingress []route } }
		}
		if err := c.get(ctx, base+"/"+url.PathEscape(id)+"/configurations", "Authorization", "Bearer "+c.cfg.CFToken, &response); err != nil {
			return nil, err
		}
		if !response.Success {
			return nil, fmt.Errorf("Cloudflare configuration request failed")
		}
		routes = append(routes, response.Result.Config.Ingress...)
	}
	return routes, nil
}

func httpURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	return u.String()
}

func first(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func imageSlug(image string) string {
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

func iconURL(raw, slug string) string {
	if u := httpURL(raw); u != "" {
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

func containerName(c container) string {
	if len(c.Names) > 0 {
		return strings.TrimPrefix(c.Names[0], "/")
	}
	return imageSlug(c.Image)
}

func routeMatches(r route, c container, hostnames []string) bool {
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
	aliases := []string{containerName(c), c.Labels["com.docker.compose.service"]}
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

func buildApps(containers []container, routes []route, cfg config) []app {
	out := make([]app, 0, len(containers))
	routeMap := make(map[string][]string)
	for _, r := range routes {
		var matches []string
		for _, c := range containers {
			if routeMatches(r, c, []string{cfg.LANHost, cfg.TailscaleHost, "localhost", "127.0.0.1", "host.docker.internal"}) {
				matches = append(matches, c.ID)
			}
		}
		if len(matches) == 1 {
			if public := httpURL("https://" + r.Hostname); public != "" {
				routeMap[matches[0]] = append(routeMap[matches[0]], public)
			}
		}
	}
	for _, c := range containers {
		l := c.Labels
		if c.Hidden || l["lavender.hidden"] == "true" || l["com.getarcaneapp.arcane.hidden"] == "true" {
			continue
		}
		name := containerName(c)
		service := first(l["com.docker.compose.service"], name)
		icon := first(l["com.getarcaneapp.arcane.icon"], l["arcane.icon"])
		a := app{ID: c.ID, Name: first(l["lavender.name"], displayName(service)), Image: c.Image, Project: l["com.docker.compose.project"], State: c.State, Status: c.Status, Scheme: "http", Ports: []port{}, PublicURLs: []string{}}
		a.IconLight = iconURL(first(c.IconDarkURL, l["com.getarcaneapp.arcane.icon-dark"], icon), imageSlug(c.Image))
		a.IconDark = iconURL(first(c.IconLightURL, l["com.getarcaneapp.arcane.icon-light"], icon), imageSlug(c.Image))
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
			if value == "" && imageSlug(c.Image) == "tailscale" {
				value = "5252"
			}
			if n, err := strconv.Atoi(value); err == nil && n > 0 && n <= 65535 {
				a.Ports = append(a.Ports, port{Public: n, Protocol: "tcp"})
			}
		}
		if l["lavender.scheme"] == "https" {
			a.Scheme = "https"
		}
		if p, err := strconv.Atoi(l["lavender.port"]); err == nil && p > 0 {
			sort.SliceStable(a.Ports, func(i, j int) bool { return a.Ports[i].Public == p && a.Ports[j].Public != p })
		}
		if public := httpURL(first(l["lavender.public-url"], l["dash.cf"])); public != "" {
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

func newAPI(cfg config) apiClient {
	return apiClient{cfg: cfg, http: &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }}}
}
