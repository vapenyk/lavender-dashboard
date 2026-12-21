package apps

import (
	"sort"
	"strings"

	"github.com/vapenyk/lavender-dashboard/backend/internal/arcane"
)

type ResourceRow struct {
	ID      string                 `json:"id"`
	Name    string                 `json:"name"`
	Project string                 `json:"project"`
	Image   string                 `json:"image"`
	State   string                 `json:"state"`
	Sample  *arcane.ResourceSample `json:"sample"`
}

func Resources(containers []arcane.Container) []ResourceRow {
	rows := make([]ResourceRow, 0, len(containers))
	for _, c := range containers {
		name := first(c.Labels["lavender.name"], displayName(first(c.Labels["com.docker.compose.service"], arcane.ContainerName(c))))
		if c.Labels["lavender.hidden"] == "true" {
			// Still account for this container in resource totals.
			name = first(c.Labels["lavender.name"], displayName(arcane.ContainerName(c)))
		}
		rows = append(rows, ResourceRow{ID: c.ID, Name: name, Project: c.Labels["com.docker.compose.project"], Image: c.Image, State: c.State, Sample: c.ResourceSample})
	}
	sort.Slice(rows, func(i, j int) bool { return strings.ToLower(rows[i].Name) < strings.ToLower(rows[j].Name) })
	return rows
}
