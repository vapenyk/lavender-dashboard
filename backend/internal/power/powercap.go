package power

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vapenyk/lavender-dashboard/backend/internal/sysfs"
)

type energySample struct {
	joules float64
	at     time.Time
}
type powercap struct{ previous map[string]energySample }

func (p *powercap) Read(_ context.Context, root string) []Reading {
	now := time.Now()
	next := map[string]energySample{}
	seen := map[string]bool{}
	var readings []Reading
	// The class contains links to zones and subzones, depending on kernel version.
	var visit func(string)
	visit = func(path string) {
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil || seen[resolved] {
			return
		}
		seen[resolved] = true
		name := sysfs.Text(resolved + "/name")
		energy := sysfs.Number(resolved+"/energy_uj", 1e6)
		if _, err := os.Stat(resolved + "/energy_uj"); name != "" && err == nil {
			kind := "domain"
			if strings.HasPrefix(name, "package-") {
				kind = "cpu"
			}
			r := Reading{ID: "powercap:" + filepath.Base(resolved), Name: name, Kind: kind, Source: "Linux powercap · " + strings.Split(filepath.Base(resolved), ":")[0]}
			if old, ok := p.previous[resolved]; ok && energy != nil {
				delta := *energy - old.joules
				if delta < 0 {
					if limit := sysfs.Number(resolved+"/max_energy_range_uj", 1e6); limit != nil {
						delta += *limit
					}
				}
				if delta >= 0 && now.After(old.at) {
					watts := delta / now.Sub(old.at).Seconds()
					r.Power = &watts
				}
			}
			if energy != nil {
				next[resolved] = energySample{*energy, now}
			}
			readings = append(readings, r)
		}
		for _, child := range sysfs.Glob(resolved + "/*:*") {
			visit(child)
		}
	}
	for _, path := range sysfs.Glob(root + "/class/powercap/*") {
		visit(path)
	}
	p.previous = next
	return readings
}
