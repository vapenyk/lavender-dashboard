package power

import (
	"context"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/vapenyk/lavender-dashboard/backend/internal/sysfs"
)

type hwmon struct{}

var powerAttribute = regexp.MustCompile(`^power[0-9]+_(average|input)$`)

func (hwmon) Read(_ context.Context, root string) []Reading {
	var readings []Reading
	for _, path := range sysfs.Glob(root + "/class/hwmon/hwmon*") {
		name := sysfs.Text(path + "/name")
		seen := map[string]bool{}
		for _, attribute := range sysfs.Glob(path + "/power*") {
			base := filepath.Base(attribute)
			if !powerAttribute.MatchString(base) {
				continue
			}
			channel := strings.Split(base, "_")[0]
			if seen[channel] {
				continue
			}
			seen[channel] = true
			watts := sysfs.First(scaled(path, channel+"_average"), scaled(path, channel+"_input"))
			if watts == nil {
				continue
			}
			label := sysfs.Text(path + "/" + channel + "_label")
			if label == "" {
				label = channel
			}
			r := Reading{ID: "hwmon:" + filepath.Base(path) + ":" + channel, Name: name + " · " + label, Kind: "sensor", Source: "Linux hwmon", Power: watts}
			// INA2xx exposes bus voltage and current on paired channels.
			if (name == "ina219" || name == "ina226" || name == "ina230" || name == "ina231" || name == "ina220" || name == "ina234" || name == "ina260" || name == "sy24655") && channel == "power1" {
				r.Voltage = sysfs.Number(path+"/in1_input", 1000)
				r.Current = sysfs.Number(path+"/curr1_input", 1000)
			}
			readings = append(readings, r)
		}
	}
	return readings
}
