// Package power discovers Linux power telemetry and reports its measurement scope.
package power

import (
	"context"
	"strings"

	"github.com/vapenyk/lavender-dashboard/backend/internal/sysfs"
)

// Reading uses SI units. Battery power is positive while charging and negative
// while discharging. Unavailable measurements are nil.
type Reading struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Kind     string   `json:"kind"`
	Source   string   `json:"source"`
	Status   string   `json:"status,omitempty"`
	Online   *bool    `json:"online,omitempty"`
	Voltage  *float64 `json:"voltageV,omitempty"`
	Current  *float64 `json:"currentA,omitempty"`
	Power    *float64 `json:"powerW,omitempty"`
	Capacity *float64 `json:"capacity,omitempty"`
}

type Snapshot struct {
	Readings  []Reading `json:"readings"`
	Input     *float64  `json:"inputW,omitempty"`
	Charge    *float64  `json:"chargeW,omitempty"`
	Discharge *float64  `json:"dischargeW,omitempty"`
	System    *float64  `json:"systemW,omitempty"`
	CPU       *float64  `json:"cpuW,omitempty"`
	NUTStatus string    `json:"nutStatus,omitempty"`
}

type Provider interface {
	Read(context.Context, string) []Reading
}

type Collector struct {
	providers []Provider
	nut       *nutProvider
}

func New(nutAddress, ups string) *Collector {
	c := &Collector{providers: []Provider{powerSupply{}, qualcommRRADC{}, &powercap{}, hwmon{}}}
	if nutAddress != "" {
		c.nut = &nutProvider{address: nutAddress, ups: ups}
		c.providers = append(c.providers, c.nut)
	}
	return c
}

func (c *Collector) Collect(ctx context.Context, root string) Snapshot {
	s := Snapshot{Readings: []Reading{}}
	positions := map[string]int{}
	for _, provider := range c.providers {
		for _, reading := range provider.Read(ctx, root) {
			if pos, ok := positions[reading.ID]; ok {
				old := s.Readings[pos]
				if old.Power == nil && reading.Power != nil {
					old.Power, old.Voltage, old.Current, old.Source = reading.Power, reading.Voltage, reading.Current, reading.Source
					s.Readings[pos] = old
				}
				continue
			}
			positions[reading.ID] = len(s.Readings)
			s.Readings = append(s.Readings, reading)
		}
	}
	if c.nut != nil {
		s.NUTStatus = c.nut.status
	}
	s.summarize()
	return s
}

func (s *Snapshot) summarize() {
	var batteryNet, charge, discharge, cpu float64
	cpuPackages := map[string]*float64{}
	batteries, measuredBatteries, inputs, measuredCPU := 0, 0, 0, 0
	unknownInput := false
	for _, r := range s.Readings {
		switch r.Kind {
		case "input":
			if r.Online == nil {
				unknownInput = true
				continue
			}
			if !*r.Online {
				continue
			}
			inputs++
			s.Input = r.Power
		case "battery":
			batteries++
			if r.Power == nil {
				continue
			}
			measuredBatteries++
			batteryNet += *r.Power
			if *r.Power > 0 {
				charge += *r.Power
			} else {
				discharge -= *r.Power
			}
		case "cpu":
			// MSR and MMIO RAPL can expose the same physical package.
			if cpuPackages[r.Name] == nil {
				cpuPackages[r.Name] = r.Power
			}
		}
	}
	if inputs != 1 || unknownInput {
		s.Input = nil
	}
	for _, watts := range cpuPackages {
		if watts != nil {
			cpu += *watts
			measuredCPU++
		}
	}
	if len(cpuPackages) > 0 && len(cpuPackages) == measuredCPU {
		s.CPU = &cpu
	}
	if batteries > 0 && batteries == measuredBatteries {
		s.Charge, s.Discharge = &charge, &discharge
		if s.Input != nil {
			estimate := *s.Input - batteryNet
			if estimate >= 0 {
				s.System = &estimate
			}
		} else if inputs == 0 && !unknownInput && batteryNet < 0 {
			estimate := -batteryNet
			s.System = &estimate
		}
	}
}

func scaled(root, name string) *float64 { return sysfs.Number(root+"/"+name, 1e6) }

func product(v, a *float64) *float64 {
	if v == nil || a == nil {
		return nil
	}
	p := *v * *a
	return &p
}

func batterySign(value *float64, status string) *float64 {
	if value == nil {
		return nil
	}
	v := *value
	switch strings.ToLower(status) {
	case "charging":
		if v < 0 {
			v = -v
		}
	case "discharging":
		if v > 0 {
			v = -v
		}
	}
	return &v
}
