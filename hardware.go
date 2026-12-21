package main

import (
	"bufio"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

type hardware struct {
	Model        string `json:"model"`
	CPUModel     string `json:"cpuModel"`
	Architecture string `json:"architecture"`
	OS           string `json:"os"`
	Kernel       string `json:"kernel"`
	Cores        int    `json:"cores"`
}

type cpuCore struct {
	ID         int      `json:"id"`
	Usage      *float64 `json:"usage"`
	CurrentMHz *float64 `json:"currentMHz"`
	MaximumMHz *float64 `json:"maximumMHz"`
}

type thermalSensor struct {
	Name string  `json:"name"`
	Temp float64 `json:"temp"`
}

type batteryInfo struct {
	Name     string   `json:"name"`
	Capacity *float64 `json:"capacity"`
	Status   string   `json:"status"`
}

func readText(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(strings.Trim(string(data), "\x00"))
}

func readNumber(path string) *float64 {
	value, err := strconv.ParseFloat(readText(path), 64)
	if err != nil {
		return nil
	}
	return &value
}

func hostSys() string {
	if _, err := os.Stat("/host/sys/devices"); err == nil {
		return "/host/sys"
	}
	return "/sys"
}

func cpuInfo() (string, string, int) {
	var model, board string
	var count int
	for _, line := range strings.Split(readText("/proc/cpuinfo"), "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		switch strings.TrimSpace(key) {
		case "model name", "Processor":
			model = first(model, strings.TrimSpace(value))
		case "Hardware":
			board = first(board, strings.TrimSpace(value))
		case "processor":
			count++
		}
	}
	return model, board, count
}

func operatingSystem() string {
	for _, path := range []string{"/host/os-release", "/etc/os-release"} {
		for _, line := range strings.Split(readText(path), "\n") {
			if value, ok := strings.CutPrefix(line, "PRETTY_NAME="); ok {
				if decoded, err := strconv.Unquote(value); err == nil {
					return decoded
				}
				return strings.Trim(value, "'\"")
			}
		}
	}
	return ""
}

func readHardware() hardware {
	sys := hostSys()
	cpu, board, count := cpuInfo()
	soc := first(readText(sys+"/devices/soc0/machine"), readText(sys+"/devices/soc0/soc_id"))
	family := readText(sys + "/devices/soc0/family")
	if soc != "" && family != "" && !strings.Contains(strings.ToLower(soc), strings.ToLower(family)) {
		soc = family + " " + soc
	}
	model := first(readText(sys+"/firmware/devicetree/base/model"), readText(sys+"/class/dmi/id/product_name"), board)
	return hardware{
		Model: model, CPUModel: first(cpu, soc), Architecture: runtime.GOARCH,
		OS: operatingSystem(), Kernel: readText("/proc/sys/kernel/osrelease"), Cores: count,
	}
}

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

func readMetrics(previous map[string]cpuTimes) metrics {
	m := metrics{Cores: []cpuCore{}, Sensors: []thermalSensor{}, Batteries: []batteryInfo{}}
	sys := hostSys()
	for _, line := range strings.Split(readText("/proc/stat"), "\n") {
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
		core := cpuCore{ID: id, Usage: usage}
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
	if fields := strings.Fields(readText("/proc/uptime")); len(fields) > 0 {
		seconds, _ := strconv.ParseFloat(fields[0], 64)
		m.Uptime = uint64(seconds)
	}
	if fields := strings.Fields(readText("/proc/loadavg")); len(fields) >= 3 {
		for _, part := range fields[:3] {
			if n, err := strconv.ParseFloat(part, 64); err == nil {
				m.Load = append(m.Load, n)
			}
		}
	}
	zones, _ := filepath.Glob(sys + "/class/thermal/thermal_zone*")
	for _, zone := range zones {
		name := readText(zone + "/type")
		temp := readNumber(zone + "/temp")
		if name == "" || temp == nil {
			continue
		}
		value := *temp / 1000
		m.Sensors = append(m.Sensors, thermalSensor{Name: name, Temp: value})
		normalized := strings.ToLower(name)
		if strings.Contains(normalized, "cpu") || strings.Contains(normalized, "pkg_temp") {
			if m.CPUTemperature == nil || value > *m.CPUTemperature {
				v := value
				m.CPUTemperature = &v
			}
		}
	}
	batteries, _ := filepath.Glob(sys + "/class/power_supply/*")
	for _, device := range batteries {
		if !strings.EqualFold(readText(device+"/type"), "Battery") {
			continue
		}
		m.Batteries = append(m.Batteries, batteryInfo{Name: filepath.Base(device), Capacity: readNumber(device + "/capacity"), Status: readText(device + "/status")})
	}
	return m
}
