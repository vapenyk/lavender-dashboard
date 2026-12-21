package sensors

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/vapenyk/lavender-dashboard/backend/internal/sysfs"
)

type measurementType struct {
	kind, unit string
	divisor    float64
}

var measurementTypes = map[string]measurementType{
	"temp":      {"temperature", "°C", 1000},
	"fan":       {"fan", "RPM", 1},
	"in":        {"voltage", "V", 1000},
	"curr":      {"current", "A", 1000},
	"power":     {"power", "W", 1e6},
	"energy":    {"energy", "J", 1e6},
	"humidity":  {"humidity", "%", 1000},
	"pwm":       {"pwm", "%", 2.55},
	"freq":      {"frequency", "MHz", 1e6},
	"intrusion": {"intrusion", "", 1},
}
var channelPattern = regexp.MustCompile(`^([a-z]+[0-9]+)(?:_(.+))?$`)
var typePattern = regexp.MustCompile(`^[a-z]+`)

type threshold struct {
	suffix, label, level string
	low                  bool
}

var thresholds = []threshold{
	{"min", "Minimum", "warning", true},
	{"max", "Maximum", "warning", false},
	{"lcrit", "Critical minimum", "critical", true},
	{"crit", "Critical maximum", "critical", false},
	{"lemergency", "Emergency minimum", "critical", true},
	{"emergency", "Emergency maximum", "critical", false},
	{"average_min", "Average minimum", "warning", true},
	{"average_max", "Average maximum", "warning", false},
	{"cap", "Power cap", "", false},
	{"rated_min", "Rated minimum", "", true},
	{"rated_max", "Rated maximum", "", false},
}

func readHwmon(path, device, root string) Chip {
	chip := Chip{ID: filepath.Base(path), Name: sysfs.Text(path + "/name"), Source: HwmonSource}
	if chip.Name == "" {
		chip.Name = chip.ID
	}
	if device != "" {
		chip.Device = strings.TrimPrefix(device, root+"/")
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return chip
	}
	channels := map[string]map[string]string{}
	for _, entry := range entries {
		match := channelPattern.FindStringSubmatch(entry.Name())
		if len(match) == 0 {
			continue
		}
		channel, suffix := match[1], match[2]
		if _, ok := measurementTypes[typePattern.FindString(channel)]; !ok {
			continue
		}
		if channels[channel] == nil {
			channels[channel] = map[string]string{}
		}
		channels[channel][suffix] = filepath.Join(path, entry.Name())
	}
	subsystem, _ := filepath.EvalSymlinks(path + "/device/subsystem")
	supply := filepath.Base(subsystem) == "power_supply"
	names := make([]string, 0, len(channels))
	for name := range channels {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		reading, ok := readChannel(name, channels[name], supply)
		if ok {
			chip.Readings = append(chip.Readings, reading)
		}
	}
	return chip
}

func readChannel(name string, attrs map[string]string, supply bool) (Reading, bool) {
	typ := measurementTypes[typePattern.FindString(name)]
	r := Reading{ID: name, Name: sysfs.Text(attrs["label"]), Kind: typ.kind, Unit: typ.unit}
	if r.Name == "" {
		r.Name = name
	}
	if n := sysfs.Number(attrs["enable"], 1); n != nil && *n == 0 {
		return r, false
	}
	candidates := []string{"input", "average"}
	if typ.kind == "pwm" {
		candidates = []string{""}
	}
	if typ.kind == "intrusion" {
		candidates = []string{"alarm"}
	}
	for _, suffix := range candidates {
		if path := attrs[suffix]; path != "" {
			r.Value = sysfs.Number(path, typ.divisor)
			r.Attribute = filepath.Base(path)
			if r.Value != nil {
				break
			}
		}
	}
	if typ.kind == "intrusion" {
		if r.Value != nil && *r.Value == 1 {
			r.Alerts = append(r.Alerts, Alert{"critical", "Chassis intrusion detected"})
		}
		return r, r.Value != nil && (*r.Value == 0 || *r.Value == 1)
	}
	if n := sysfs.Number(attrs["fault"], 1); n != nil && *n == 1 {
		r.Alerts = append(r.Alerts, Alert{"critical", "Sensor fault"})
		r.Value = nil
	}
	// Respect the kernel's explicit alarms, including hysteresis and disabled limits.
	// Compare with the reported threshold only if its alarm flag is absent.
	for _, t := range thresholds {
		value := sysfs.Number(attrs[t.suffix], typ.divisor)
		if value != nil {
			r.Limits = append(r.Limits, Limit{Name: t.label, Value: *value})
		}
		flag := sysfs.Number(attrs[t.suffix+"_alarm"], 1)
		level := t.level
		if level == "" {
			level = "warning"
		}
		// power_supply_hwmon maps these attributes to TEMP_ALERT_MIN/MAX
		// values in millidegrees, unlike the normal boolean hwmon ABI.
		if supply && typ.kind == "temperature" && (t.suffix == "min" || t.suffix == "max") && flag != nil {
			alertLimit := *flag / typ.divisor
			label := "Alert " + strings.ToLower(t.label)
			r.Limits = append(r.Limits, Limit{Name: label, Value: alertLimit})
			if r.Value != nil && ((t.low && *r.Value < alertLimit) || (!t.low && *r.Value > alertLimit)) {
				r.Alerts = append(r.Alerts, Alert{"warning", label + " crossed"})
			}
			flag = nil
		}
		if flag != nil && (*flag == 0 || *flag == 1) {
			if *flag == 1 {
				r.Alerts = append(r.Alerts, Alert{level, t.label + " alarm"})
			}
			continue
		}
		if t.level == "" || value == nil || r.Value == nil {
			continue
		}
		if strings.HasPrefix(t.suffix, "average_") && !strings.HasSuffix(r.Attribute, "_average") {
			continue
		}
		// An average reading is comparable with average bounds; explicit alarm
		// flags still apply regardless of which measurement is displayed.
		if !strings.HasPrefix(t.suffix, "average_") && strings.HasSuffix(r.Attribute, "_average") && typ.kind == "power" {
			continue
		}
		if (t.low && *r.Value < *value) || (!t.low && *r.Value > *value) {
			message := "Above " + strings.ToLower(t.label)
			if t.low {
				message = "Below " + strings.ToLower(t.label)
			}
			r.Alerts = append(r.Alerts, Alert{t.level, message})
		}
	}
	if n := sysfs.Number(attrs["alarm"], 1); n != nil && *n == 1 && len(r.Alerts) == 0 {
		r.Alerts = append(r.Alerts, Alert{"warning", "Channel alarm"})
	}
	return r, r.Value != nil || len(r.Alerts) > 0
}
