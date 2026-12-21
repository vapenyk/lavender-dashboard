package apps

import (
	"sort"
	"strings"

	"github.com/vapenyk/lavender-dashboard/backend/internal/docker"
)

type ResourceRow struct {
	ID            string                 `json:"id"`
	Name          string                 `json:"name"`
	Project       string                 `json:"project"`
	Image         string                 `json:"image"`
	Service       string                 `json:"service"`
	ContainerName string                 `json:"containerName"`
	IconLight     string                 `json:"iconLight"`
	IconDark      string                 `json:"iconDark"`
	HistoryKey    string                 `json:"-"`
	State         string                 `json:"state"`
	Sample        *docker.ResourceSample `json:"sample"`
}

func Resources(containers []docker.Container, catalog *Catalog) []ResourceRow {
	rows := make([]ResourceRow, 0, len(containers))
	historyKeys := docker.HistoryKeys(containers)
	for _, c := range containers {
		name := appName(c, catalog)
		if c.Labels["lavender.hidden"] == "true" {
			// Still account for this container in resource totals.
			name = first(c.Labels["lavender.name"], displayName(docker.ContainerName(c)))
		}
		light, dark := containerIcons(c, catalog)
		rows = append(rows, ResourceRow{
			ID: c.ID, Name: name, Project: c.Labels["com.docker.compose.project"],
			Service: c.Labels["com.docker.compose.service"], ContainerName: docker.ContainerName(c),
			Image: c.Image, State: c.State, Sample: c.ResourceSample, HistoryKey: historyKeys[c.ID],
			IconLight: light, IconDark: dark,
		})
	}
	sort.Slice(rows, func(i, j int) bool { return strings.ToLower(rows[i].Name) < strings.ToLower(rows[j].Name) })
	return rows
}
