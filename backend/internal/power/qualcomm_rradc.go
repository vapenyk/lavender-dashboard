package power

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/vapenyk/lavender-dashboard/backend/internal/sysfs"
)

// These Qualcomm RRADC drivers expose USB ADC channels in micro-units.
type qualcommRRADC struct{}

func (qualcommRRADC) Read(_ context.Context, root string) []Reading {
	var readings []Reading
	for _, device := range sysfs.Glob(root + "/bus/iio/devices/iio:device*") {
		name := sysfs.Text(device + "/name")
		if name != "pm660-rradc" && name != "pmi8998-rradc" {
			continue
		}
		charger := strings.TrimSuffix(name, "-rradc") + "-charger"
		supply := root + "/class/power_supply/" + charger
		if online := sysfs.Number(supply+"/online", 1); online == nil || *online != 1 {
			continue
		}
		var voltage, current *float64
		for _, label := range sysfs.Glob(device + "/in_*_label") {
			kind := sysfs.Text(label)
			if kind != "usbin_v" && kind != "usbin_i" {
				continue
			}
			base := strings.TrimSuffix(label, "_label")
			raw, scale := sysfs.Number(base+"_raw", 1), sysfs.Number(base+"_scale", 1)
			if raw == nil || scale == nil {
				continue
			}
			if offset := sysfs.Number(base+"_offset", 1); offset != nil {
				*raw += *offset
			}
			value := *raw * *scale / 1e6
			if kind == "usbin_v" {
				voltage = &value
			} else {
				current = &value
			}
		}
		if voltage == nil || *voltage <= 0 || current == nil || *current < 0 {
			continue
		}
		online := true
		readings = append(readings, Reading{ID: "power_supply:" + filepath.Base(supply), Name: charger, Kind: "input", Source: "Qualcomm " + name, Online: &online, Status: sysfs.Text(supply + "/status"), Voltage: voltage, Current: current, Power: product(voltage, current)})
	}
	return readings
}
