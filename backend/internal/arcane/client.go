package arcane

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/vapenyk/lavender-dashboard/backend/internal/httpclient"
)

type Client struct {
	http              *http.Client
	url, key, agentID string
}

func New(url, key, agentID string) Client {
	return Client{http: httpclient.New(), url: url, key: key, agentID: agentID}
}

type page[T any] struct {
	Data       []T
	Pagination struct{ HasNextPage bool }
	Success    bool
}

func listArcane[T any](ctx context.Context, c Client, path string) ([]T, error) {
	var results []T
	for start := 0; ; {
		var p page[T]
		separator := "?"
		if strings.Contains(path, "?") {
			separator = "&"
		}
		address := fmt.Sprintf("%s/api/%s%sstart=%d&limit=100", strings.TrimRight(c.url, "/"), path, separator, start)
		if err := httpclient.Get(ctx, c.http, address, "X-Api-Key", c.key, &p); err != nil {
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

func (c Client) Containers(ctx context.Context) (string, []Container, error) {
	if c.key == "" {
		return "", nil, fmt.Errorf("Arcane API key is missing")
	}
	agent := c.agentID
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
	rows, err := listArcane[Container](ctx, c, "agents/"+url.PathEscape(agent)+"/containers?includeHidden=true&includeInternal=true")
	return agent, rows, err
}
