// Package gpu discovers graphics devices and their available kernel telemetry.
package gpu

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/vapenyk/lavender-dashboard/backend/internal/sysfs"
)

type Device struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Driver      string   `json:"driver"`
	PCI         string   `json:"pci,omitempty"`
	CurrentMHz  *float64 `json:"currentMHz,omitempty"`
	MaximumMHz  *float64 `json:"maximumMHz,omitempty"`
	Usage       *float64 `json:"usage,omitempty"`
	Temperature *float64 `json:"temperature,omitempty"`
	MemoryUsed  *float64 `json:"memoryUsed,omitempty"`
	MemoryTotal *float64 `json:"memoryTotal,omitempty"`
	Power       *float64 `json:"powerW,omitempty"`
}

var adreno = regexp.MustCompile(`qcom,adreno-([0-9]+)\.[0-9]+`)
var drmNode = regexp.MustCompile(`^(card[0-9]+|renderD[0-9]+)$`)

func driver(path string) string {
	link, err := os.Readlink(path + "/driver")
	if err != nil {
		return ""
	}
	return filepath.Base(link)
}

func Read(root string) []Device {
	devices := []Device{}
	positions := map[string]int{}
	add := func(path, freq, card string, render bool) {
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil {
			return
		}
		if index, ok := positions[resolved]; ok {
			if freq != "" {
				applyFrequency(&devices[index], freq)
			}
			if card != "" {
				applyGTFrequency(&devices[index], card)
			}
			return
		}
		d := Device{ID: resolved, Driver: driver(resolved)}
		compatible := sysfs.Text(resolved + "/of_node/compatible")
		vendor := strings.TrimPrefix(sysfs.Text(resolved+"/vendor"), "0x")
		product := strings.TrimPrefix(sysfs.Text(resolved+"/device"), "0x")
		if vendor != "" && product != "" && strings.HasPrefix(sysfs.Text(resolved+"/class"), "0x03") {
			d.PCI = vendor + ":" + product
			d.Name = sysfs.Text(resolved + "/product_name")
			if d.Name == "" {
				d.Name = pciName(d.PCI)
			}
			if d.Name == "" {
				d.Name = "PCI " + d.PCI
			}
		} else if match := adreno.FindStringSubmatch(compatible); len(match) > 0 {
			d.Name = "Adreno " + match[1]
		} else if render && d.Driver != "msm_dpu" && d.Driver != "msm" {
			d.Name = strings.Split(compatible, "\x00")[0]
			if d.Name == "" {
				d.Name = d.Driver
			}
			if d.Name == "" {
				return
			}
		} else {
			return
		}
		if freq != "" {
			applyFrequency(&d, freq)
		}
		for _, child := range sysfs.Glob(resolved + "/devfreq/*") {
			applyFrequency(&d, child)
		}
		d.Usage = sysfs.Number(resolved+"/gpu_busy_percent", 1)
		d.MemoryUsed = sysfs.Number(resolved+"/mem_info_vram_used", 1)
		d.MemoryTotal = sysfs.Number(resolved+"/mem_info_vram_total", 1)
		if card != "" {
			applyGTFrequency(&d, card)
		}
		applyGTFrequency(&d, resolved)
		for _, gt := range sysfs.Glob(resolved + "/tile*/gt*/freq0") {
			d.CurrentMHz = sysfs.First(d.CurrentMHz, sysfs.Number(gt+"/cur_freq", 1))
			d.MaximumMHz = sysfs.First(d.MaximumMHz, sysfs.Number(gt+"/max_freq", 1))
		}
		for _, hw := range sysfs.Glob(resolved + "/hwmon/hwmon*") {
			d.Temperature = sysfs.First(d.Temperature, sysfs.Number(hw+"/temp1_input", 1000))
			d.Power = sysfs.First(d.Power, sysfs.Number(hw+"/power1_average", 1e6), sysfs.Number(hw+"/power1_input", 1e6))
			d.CurrentMHz = sysfs.First(d.CurrentMHz, sysfs.Number(hw+"/freq1_input", 1e6))
		}
		if d.CurrentMHz == nil && d.Driver == "amdgpu" {
			for _, line := range strings.Split(sysfs.Text(resolved+"/pp_dpm_sclk"), "\n") {
				fields := strings.Fields(line)
				if len(fields) >= 3 && fields[len(fields)-1] == "*" {
					if mhz, err := strconv.ParseFloat(strings.TrimSuffix(strings.ToLower(fields[1]), "mhz"), 64); err == nil {
						d.CurrentMHz = &mhz
					}
				}
			}
		}
		positions[resolved] = len(devices)
		devices = append(devices, d)
	}
	for _, node := range sysfs.Glob(root + "/class/drm/*") {
		base := filepath.Base(node)
		if drmNode.MatchString(base) {
			card := ""
			if strings.HasPrefix(base, "card") {
				card = node
			}
			add(node+"/device", "", card, strings.HasPrefix(base, "renderD"))
		}
	}
	for _, freq := range sysfs.Glob(root + "/class/devfreq/*") {
		add(freq+"/device", freq, "", false)
	}
	if len(devices) == 1 && devices[0].Temperature == nil {
		for _, zone := range sysfs.Glob(root + "/class/thermal/thermal_zone*") {
			if strings.Contains(strings.ToLower(sysfs.Text(zone+"/type")), "gpu") {
				temp := sysfs.Number(zone+"/temp", 1000)
				if temp != nil && (devices[0].Temperature == nil || *temp > *devices[0].Temperature) {
					devices[0].Temperature = temp
				}
			}
		}
	}
	return devices
}

func applyFrequency(d *Device, path string) {
	d.CurrentMHz = sysfs.First(sysfs.Number(path+"/cur_freq", 1e6), d.CurrentMHz)
	d.MaximumMHz = sysfs.First(sysfs.Number(path+"/max_freq", 1e6), d.MaximumMHz)
}

func applyGTFrequency(d *Device, path string) {
	d.CurrentMHz = sysfs.First(d.CurrentMHz, sysfs.Number(path+"/gt_cur_freq_mhz", 1))
	d.MaximumMHz = sysfs.First(d.MaximumMHz, sysfs.Number(path+"/gt_max_freq_mhz", 1))
	// i915 and Xe expose per-GT frequency attributes on newer kernels.
	for _, gt := range sysfs.Glob(path + "/gt/gt*") {
		d.CurrentMHz = sysfs.First(d.CurrentMHz, sysfs.Number(gt+"/rps_cur_freq_mhz", 1))
		d.MaximumMHz = sysfs.First(d.MaximumMHz, sysfs.Number(gt+"/rps_max_freq_mhz", 1))
	}
}

var pciOnce sync.Once
var pciNames map[string]string

func pciName(id string) string {
	pciOnce.Do(func() {
		pciNames = map[string]string{}
		for _, path := range []string{"/usr/share/hwdata/pci.ids", "/usr/share/misc/pci.ids"} {
			file, err := os.Open(path)
			if err != nil {
				continue
			}
			var vendorID, vendorName string
			scan := bufio.NewScanner(file)
			for scan.Scan() {
				line := scan.Text()
				if strings.HasPrefix(line, "C ") {
					break
				}
				if strings.HasPrefix(line, "#") || strings.TrimSpace(line) == "" || strings.HasPrefix(line, "\t\t") {
					continue
				}
				fields := strings.SplitN(strings.TrimSpace(line), "  ", 2)
				if len(fields) != 2 || len(fields[0]) != 4 {
					continue
				}
				if strings.HasPrefix(line, "\t") {
					pciNames[vendorID+":"+fields[0]] = vendorName + " " + strings.TrimSpace(fields[1])
				} else {
					vendorID, vendorName = fields[0], strings.TrimSpace(fields[1])
				}
			}
			file.Close()
			break
		}
	})
	return pciNames[id]
}
