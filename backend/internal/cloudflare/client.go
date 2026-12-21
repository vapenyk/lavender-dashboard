package cloudflare

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/vapenyk/lavender-dashboard/backend/internal/docker"
	"github.com/vapenyk/lavender-dashboard/backend/internal/httpclient"
)

type Route struct{ Hostname, Service, Path string }

type Client struct {
	http                             *http.Client
	localURL, account, tunnel, token string
}

func New(localURL, account, tunnel, token string) Client {
	return Client{http: httpclient.New(), localURL: localURL, account: account, tunnel: tunnel, token: token}
}

func (c Client) HasAPI() bool { return c.account != "" && c.token != "" }

// cloudflared exposes its active ingress configuration on the internal
// metrics server. Docker supplies container addresses, so no Docker socket
// or Cloudflare API token is required when that network is reachable.
func (c Client) Local(ctx context.Context, containers []docker.Container) ([]Route, bool, error) {
	getConfig := func(base string) ([]Route, error) {
		requestCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		var response struct{ Config *struct{ Ingress []Route } }
		if err := httpclient.Get(requestCtx, c.http, strings.TrimRight(base, "/")+"/config", "", "", &response); err != nil {
			return nil, err
		}
		if response.Config == nil {
			return nil, fmt.Errorf("cloudflared configuration is missing")
		}
		return response.Config.Ingress, nil
	}
	if c.localURL != "" {
		address := httpclient.URL(c.localURL)
		if address == "" {
			return nil, true, fmt.Errorf("invalid CLOUDFLARED_URL")
		}
		routes, err := getConfig(address)
		return routes, true, err
	}

	found := false
	var all []Route
	for _, container := range containers {
		if docker.ImageSlug(container.Image) != "cloudflared" || container.State != "running" {
			continue
		}
		found = true
		var addresses []string
		for _, network := range container.NetworkSettings.Networks {
			for _, address := range []string{network.IPAddress, network.IPv6Address} {
				ip, err := netip.ParseAddr(address)
				if err == nil && ip.IsPrivate() {
					addresses = append(addresses, ip.String())
				}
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

func (c Client) Remote(ctx context.Context) ([]Route, error) {
	if c.account == "" || c.token == "" {
		return nil, nil
	}
	base := "https://api.cloudflare.com/client/v4/accounts/" + url.PathEscape(c.account) + "/cfd_tunnel"
	var ids []string
	if c.tunnel != "" {
		ids = []string{c.tunnel}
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
			if err := httpclient.Get(ctx, c.http, fmt.Sprintf("%s?is_deleted=false&per_page=100&page=%d", base, p), "Authorization", "Bearer "+c.token, &tunnels); err != nil {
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
	var routes []Route
	for _, id := range ids {
		var response struct {
			Success bool
			Result  struct{ Config struct{ Ingress []Route } }
		}
		if err := httpclient.Get(ctx, c.http, base+"/"+url.PathEscape(id)+"/configurations", "Authorization", "Bearer "+c.token, &response); err != nil {
			return nil, err
		}
		if !response.Success {
			return nil, fmt.Errorf("Cloudflare configuration request failed")
		}
		routes = append(routes, response.Result.Config.Ingress...)
	}
	return routes, nil
}
