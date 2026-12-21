package power

import (
	"context"
	"math"
	"path/filepath"
	"strings"

	"github.com/vapenyk/lavender-dashboard/backend/internal/sysfs"
)

type powerSupply struct{}

func (powerSupply) Read(_ context.Context, root string) []Reading {
	var readings []Reading
	for _, path := range sysfs.Glob(root + "/class/power_supply/*") {
		name := filepath.Base(path)
		typ := strings.ToLower(sysfs.Text(path + "/type"))
		r := Reading{ID: "power_supply:" + name, Name: name, Source: "Linux power_supply", Status: sysfs.Text(path + "/status")}
		r.Voltage, r.Current = scaled(path, "voltage_now"), scaled(path, "current_now")
		r.Power = scaled(path, "power_now")
		if n := sysfs.Number(path+"/online", 1); n != nil {
			online := *n == 1
			r.Online = &online
		}
		switch typ {
		case "battery":
			if n := sysfs.Number(path+"/present", 1); n != nil && *n == 0 {
				continue
			}
			r.Kind = "battery"
			if strings.EqualFold(sysfs.Text(path+"/scope"), "Device") {
				r.Kind = "sensor"
			}
			r.Capacity = sysfs.Number(path+"/capacity", 1)
			r.Current = batterySign(r.Current, r.Status)
			r.Power = batterySign(sysfs.First(r.Power, product(r.Voltage, r.Current)), r.Status)
			// Full/unknown status does not establish the direction of a power_now magnitude.
			if r.Current == nil && r.Status != "Charging" && r.Status != "Discharging" {
				r.Power = nil
			}
			if r.Current != nil && r.Power != nil && *r.Current != 0 {
				p := math.Copysign(math.Abs(*r.Power), *r.Current)
				r.Power = &p
			}
		case "ups", "mains", "usb", "usb_dcp", "usb_cdp", "usb_aca", "usb_c", "usb_pd", "usb_pd_drp", "wireless", "usb_float", "usb_hvdcp", "usb_hvdcp_3", "apple_brick_id":
			r.Kind = "input"
			if strings.EqualFold(sysfs.Text(path+"/scope"), "Device") {
				r.Kind = "sensor"
			}
			if typ == "ups" {
				r.Kind = "ups"
			}
			if r.Online != nil && *r.Online && r.Voltage != nil && *r.Voltage <= 0 {
				r.Voltage, r.Current = nil, nil
			}
			r.Power = sysfs.First(r.Power, product(r.Voltage, r.Current))
			if r.Power != nil && *r.Power < 0 {
				r.Power = nil
			}
			if r.Online != nil && *r.Online && r.Voltage == nil && r.Power != nil && *r.Power == 0 {
				r.Power = nil
			}
		default:
			continue
		}
		readings = append(readings, r)
	}
	return readings
}
