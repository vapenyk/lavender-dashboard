package host

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/vapenyk/lavender-dashboard/backend/internal/sensors"
	"github.com/vapenyk/lavender-dashboard/backend/internal/sysfs"
)

type Metrics struct {
	CPU                 *float64        `json:"cpu"`
	MemoryUsed          uint64          `json:"memoryUsed"`
	MemoryTotal         uint64          `json:"memoryTotal"`
	MemoryAvailable     uint64          `json:"memoryAvailable"`
	DiskUsed            uint64          `json:"diskUsed"`
	DiskTotal           uint64          `json:"diskTotal"`
	DiskAvailable       uint64          `json:"diskAvailable"`
	SwapUsed            uint64          `json:"swapUsed"`
	SwapTotal           uint64          `json:"swapTotal"`
	Uptime              uint64          `json:"uptime"`
	Load                []float64       `json:"load"`
	CPUTemperature      *float64        `json:"cpuTemperature"`
	CPUTemperatureAlert string          `json:"cpuTemperatureAlert,omitempty"`
	Cores               []CPUCore       `json:"cores"`
	Sensors             []ThermalSensor `json:"sensors"`
	Batteries           []BatteryInfo   `json:"batteries"`
}

type CPUCore struct {
	ID         int      `json:"id"`
	Usage      *float64 `json:"usage"`
	CurrentMHz *float64 `json:"currentMHz"`
	MaximumMHz *float64 `json:"maximumMHz"`
}

type ThermalSensor struct {
	Name string  `json:"name"`
	Temp float64 `json:"temp"`
}

type BatteryInfo struct {
	Name     string   `json:"name"`
	Capacity *float64 `json:"capacity"`
	Status   string   `json:"status"`
}

func readNumber(path string) *float64 { return sysfs.Number(path, 1) }

type cpuTimes struct{ total, idle uint64 }

func cpuPercent(now, before cpuTimes) *float64 {
	if before.total == 0 || now.total <= before.total || now.idle < before.idle {
		return nil
	}
	delta, idle := now.total-before.total, now.idle-before.idle
	if idle > delta {
		return nil
	}
	percent := float64(delta-idle) * 100 / float64(delta)
	return &percent
}

type Collector struct{ previous map[string]cpuTimes }

func (c *Collector) Read(chips []sensors.Chip) Metrics {
	if c.previous == nil {
		c.previous = make(map[string]cpuTimes)
	}
	previous := c.previous
	m := Metrics{Cores: []CPUCore{}, Sensors: []ThermalSensor{}, Batteries: []BatteryInfo{}}
	sys := SysRoot()
	for _, line := range strings.Split(sysfs.Text("/proc/stat"), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || !strings.HasPrefix(fields[0], "cpu") {
			continue
		}
		label := fields[0]
		var current cpuTimes
		for i, v := range fields[1:] {
			if i >= 8 {
				break
			} // guest time is already included in user time
			n, _ := strconv.ParseUint(v, 10, 64)
			current.total += n
			if i == 3 || i == 4 {
				current.idle += n
			}
		}
		usage := cpuPercent(current, previous[label])
		previous[label] = current
		if label == "cpu" {
			m.CPU = usage
			continue
		}
		id, err := strconv.Atoi(strings.TrimPrefix(label, "cpu"))
		if err != nil {
			continue
		}
		base := filepath.Join(sys, "devices/system/cpu", label, "cpufreq")
		core := CPUCore{ID: id, Usage: usage}
		if freq := readNumber(base + "/scaling_cur_freq"); freq != nil {
			mhz := *freq / 1000
			core.CurrentMHz = &mhz
		}
		if freq := readNumber(base + "/cpuinfo_max_freq"); freq != nil {
			mhz := *freq / 1000
			core.MaximumMHz = &mhz
		}
		m.Cores = append(m.Cores, core)
	}
	if f, err := os.Open("/proc/meminfo"); err == nil {
		var available uint64
		var swapFree uint64
		scan := bufio.NewScanner(f)
		for scan.Scan() {
			fields := strings.Fields(scan.Text())
			if len(fields) < 2 {
				continue
			}
			n, _ := strconv.ParseUint(fields[1], 10, 64)
			switch fields[0] {
			case "MemTotal:":
				m.MemoryTotal = n * 1024
			case "MemAvailable:":
				available = n * 1024
			case "SwapTotal:":
				m.SwapTotal = n * 1024
			case "SwapFree:":
				swapFree = n * 1024
			}
		}
		f.Close()
		if available <= m.MemoryTotal {
			m.MemoryUsed = m.MemoryTotal - available
			m.MemoryAvailable = available
		}
		if swapFree <= m.SwapTotal {
			m.SwapUsed = m.SwapTotal - swapFree
		}
	}
	var disk syscall.Statfs_t
	if syscall.Statfs("/", &disk) == nil {
		m.DiskTotal = disk.Blocks * uint64(disk.Bsize)
		m.DiskUsed = (disk.Blocks - disk.Bfree) * uint64(disk.Bsize)
		m.DiskAvailable = disk.Bavail * uint64(disk.Bsize)
	}
	if fields := strings.Fields(sysfs.Text("/proc/uptime")); len(fields) > 0 {
		seconds, _ := strconv.ParseFloat(fields[0], 64)
		m.Uptime = uint64(seconds)
	}
	if fields := strings.Fields(sysfs.Text("/proc/loadavg")); len(fields) >= 3 {
		for _, part := range fields[:3] {
			if n, err := strconv.ParseFloat(part, 64); err == nil {
				m.Load = append(m.Load, n)
			}
		}
	}
	for _, chip := range chips {
		for _, reading := range chip.Readings {
			if reading.Kind != "temperature" || reading.Value == nil {
				continue
			}
			value := *reading.Value
			if chip.Source == sensors.ThermalSource {
				m.Sensors = append(m.Sensors, ThermalSensor{Name: reading.Name, Temp: value})
			}
			name := strings.ToLower(reading.Name)
			// CPU zones and CPU-specific hwmon drivers provide the host summary.
			cpu := chip.Source == sensors.ThermalSource && (strings.Contains(name, "cpu") || strings.Contains(name, "pkg_temp"))
			switch chip.Name {
			case "coretemp", "k10temp", "zenpower", "cpu_thermal":
				cpu = true
			}
			if cpu {
				if m.CPUTemperature == nil || value > *m.CPUTemperature {
					m.CPUTemperature = &value
				}
				for _, alert := range reading.Alerts {
					if alert.Level == "critical" || (alert.Level == "warning" && m.CPUTemperatureAlert == "") {
						m.CPUTemperatureAlert = alert.Level
					}
				}
			}
		}
	}
	return m
}
