package host

import (
	"os"
	"runtime"
	"strconv"
	"strings"

	"github.com/vapenyk/lavender-dashboard/backend/internal/sysfs"
)

type Hardware struct {
	Model        string `json:"model"`
	CPUModel     string `json:"cpuModel"`
	Architecture string `json:"architecture"`
	OS           string `json:"os"`
	Kernel       string `json:"kernel"`
	Cores        int    `json:"cores"`
}

func SysRoot() string {
	if _, err := os.Stat("/host/sys/devices"); err == nil {
		return "/host/sys"
	}
	return "/sys"
}

func cpuInfo() (string, string, int) {
	var model, board string
	var count int
	for _, line := range strings.Split(sysfs.Text("/proc/cpuinfo"), "\n") {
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
		for _, line := range strings.Split(sysfs.Text(path), "\n") {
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

func ReadHardware() Hardware {
	sys := SysRoot()
	cpu, board, count := cpuInfo()
	soc := first(sysfs.Text(sys+"/devices/soc0/machine"), sysfs.Text(sys+"/devices/soc0/soc_id"))
	family := sysfs.Text(sys + "/devices/soc0/family")
	if soc != "" && family != "" && !strings.Contains(strings.ToLower(soc), strings.ToLower(family)) {
		soc = family + " " + soc
	}
	model := first(sysfs.Text(sys+"/firmware/devicetree/base/model"), sysfs.Text(sys+"/class/dmi/id/product_name"), board)
	return Hardware{
		Model: model, CPUModel: first(cpu, soc), Architecture: runtime.GOARCH,
		OS: operatingSystem(), Kernel: sysfs.Text("/proc/sys/kernel/osrelease"), Cores: count,
	}
}

func first(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
