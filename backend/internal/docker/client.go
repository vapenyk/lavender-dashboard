package docker

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/moby/moby/api/types/network"
	moby "github.com/moby/moby/client"
)

type networkCache struct {
	signature string
	networks  map[string]Network
	updated   time.Time
}

type Client struct {
	api       *moby.Client
	inspected map[string]networkCache
}

func New() (*Client, error) {
	api, err := moby.New(moby.FromEnv)
	if err != nil {
		return nil, err
	}
	return &Client{api: api, inspected: make(map[string]networkCache)}, nil
}

func (c *Client) Close() error { return c.api.Close() }

func convertNetworks(rows map[string]*network.EndpointSettings) map[string]Network {
	result := make(map[string]Network, len(rows))
	for name, row := range rows {
		if row == nil {
			continue
		}
		n := Network{Aliases: row.Aliases, DNSNames: row.DNSNames}
		if row.IPAddress.IsValid() {
			n.IPAddress = row.IPAddress.String()
		}
		if row.GlobalIPv6Address.IsValid() {
			n.IPv6Address = row.GlobalIPv6Address.String()
		}
		result[name] = n
	}
	return result
}

func networkSignature(rows map[string]*network.EndpointSettings) string {
	var keys []string
	for name, row := range rows {
		if row != nil {
			keys = append(keys, name+":"+row.EndpointID+":"+row.IPAddress.String()+":"+row.GlobalIPv6Address.String())
		}
	}
	sort.Strings(keys)
	return strings.Join(keys, "|")
}

// Containers uses the list endpoint for inventory and refreshes inspected network
// aliases only on topology changes or once a minute. Inspect data containing
// environment variables is discarded immediately.
func (c *Client) Containers(ctx context.Context) ([]Container, error) {
	list, err := c.api.ContainerList(ctx, moby.ContainerListOptions{All: true})
	if err != nil {
		return nil, err
	}
	result := make([]Container, 0, len(list.Items))
	active := map[string]bool{}
	now := time.Now()
	for _, row := range list.Items {
		container := Container{ID: row.ID, Image: row.Image, State: string(row.State), Status: row.Status, Names: row.Names, Labels: row.Labels, Ports: []Port{}}
		container.HostConfig.NetworkMode = row.HostConfig.NetworkMode
		seenPorts := map[Port]bool{}
		for _, p := range row.Ports {
			binding := Port{Private: int(p.PrivatePort), Public: int(p.PublicPort), Protocol: p.Type}
			// IPv4 and IPv6 wildcard publications are the same logical service.
			if p.IP.IsValid() && !p.IP.IsUnspecified() {
				binding.IP = p.IP.String()
			}
			if !seenPorts[binding] {
				container.Ports = append(container.Ports, binding)
				seenPorts[binding] = true
			}
		}
		if row.NetworkSettings != nil {
			networks := row.NetworkSettings.Networks
			container.NetworkSettings.Networks = convertNetworks(networks)
			signature := networkSignature(networks)
			if len(networks) > 0 && container.State == "running" {
				active[row.ID] = true
				cached, ok := c.inspected[row.ID]
				if !ok || cached.signature != signature || now.Sub(cached.updated) >= time.Minute {
					inspectCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
					details, err := c.api.ContainerInspect(inspectCtx, row.ID, moby.ContainerInspectOptions{})
					cancel()
					if err == nil && details.Container.NetworkSettings != nil {
						cached = networkCache{signature: signature, networks: convertNetworks(details.Container.NetworkSettings.Networks), updated: now}
						c.inspected[row.ID] = cached
					}
				}
				if cached.signature == signature && cached.networks != nil {
					container.NetworkSettings.Networks = cached.networks
				}
			}
		}
		result = append(result, container)
	}
	for id := range c.inspected {
		if !active[id] {
			delete(c.inspected, id)
		}
	}
	return result, nil
}
