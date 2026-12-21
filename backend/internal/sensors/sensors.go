// Package sensors discovers the read-only Linux hwmon and thermal interfaces.
package sensors

import (
	"path/filepath"
	"strings"

	"github.com/vapenyk/lavender-dashboard/backend/internal/sysfs"
)

const (
	HwmonSource   = "hwmon"
	ThermalSource = "thermal"
)

type Chip struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Device   string    `json:"device,omitempty"`
	Source   string    `json:"source"`
	Readings []Reading `json:"readings"`
}

type Reading struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Kind      string   `json:"kind"`
	Unit      string   `json:"unit,omitempty"`
	Value     *float64 `json:"value,omitempty"`
	Attribute string   `json:"attribute"`
	Limits    []Limit  `json:"limits,omitempty"`
	Alerts    []Alert  `json:"alerts,omitempty"`
}

type Limit struct {
	Name  string  `json:"name"`
	Value float64 `json:"value"`
}

type Alert struct {
	Level   string `json:"level"`
	Message string `json:"message"`
}

func Read(root string) []Chip {
	chips := []Chip{}
	thermal, zonePaths := readThermal(root)
	if len(thermal.Readings) > 0 {
		chips = append(chips, thermal)
	}
	for _, path := range sysfs.Glob(root + "/class/hwmon/hwmon*") {
		// The thermal subsystem can create hwmon wrappers for the same sensor.
		// The thermal zone contains the more complete trip-point metadata.
		device, _ := filepath.EvalSymlinks(path + "/device")
		if zonePaths[device] {
			continue
		}
		chip := readHwmon(path, device, root)
		if len(chip.Readings) > 0 {
			chips = append(chips, chip)
		}
	}
	return chips
}

func readThermal(root string) (Chip, map[string]bool) {
	chip := Chip{ID: "thermal", Name: "Thermal zones", Source: ThermalSource, Readings: []Reading{}}
	paths := map[string]bool{}
	for _, zone := range sysfs.Glob(root + "/class/thermal/thermal_zone*") {
		name := sysfs.Text(zone + "/type")
		value := sysfs.Number(zone+"/temp", 1000)
		if name == "" || value == nil || *value <= -273.15 {
			continue
		}
		if path, err := filepath.EvalSymlinks(zone); err == nil {
			paths[path] = true
		}
		r := Reading{ID: filepath.Base(zone), Name: name, Kind: "temperature", Unit: "°C", Value: value, Attribute: filepath.Base(zone) + "/temp"}
		for _, attr := range sysfs.Glob(zone + "/trip_point_*_temp") {
			typ := sysfs.Text(strings.TrimSuffix(attr, "_temp") + "_type")
			limit := sysfs.Number(attr, 1000)
			if typ == "" || limit == nil || *limit <= -273.15 {
				continue
			}
			r.Limits = append(r.Limits, Limit{Name: typ, Value: *limit})
			if *value < *limit {
				continue
			}
			switch typ {
			case "critical":
				r.Alerts = append(r.Alerts, Alert{Level: "critical", Message: "Critical thermal trip reached"})
			case "hot":
				r.Alerts = append(r.Alerts, Alert{Level: "warning", Message: "Hot thermal trip reached"})
			}
		}
		chip.Readings = append(chip.Readings, r)
	}
	return chip, paths
}
