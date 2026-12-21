package gpu

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAdrenoDiscovery(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"class/devfreq/gpu/cur_freq": "19200000", "class/devfreq/gpu/max_freq": "588000000",
		"devices/gpu/of_node/compatible":   "qcom,adreno-512.0\x00qcom,adreno\x00",
		"class/thermal/thermal_zone8/type": "gpu-thermal", "class/thermal/thermal_zone8/temp": "42000",
		"class/drm/card1/device/of_node/compatible": "qcom,sdm660-mdp5",
	}
	for name, value := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(value), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(root, "devices/gpu"), filepath.Join(root, "class/devfreq/gpu/device")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/drivers/msm_dpu", filepath.Join(root, "class/drm/card1/device/driver")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "class/drm/card1"), filepath.Join(root, "class/drm/renderD128")); err != nil {
		t.Fatal(err)
	}
	rows := Read(root)
	if len(rows) != 1 || rows[0].Name != "Adreno 512" || rows[0].CurrentMHz == nil || *rows[0].CurrentMHz != 19.2 || rows[0].Temperature == nil || *rows[0].Temperature != 42 || rows[0].Usage != nil {
		t.Fatalf("unexpected GPUs: %+v", rows)
	}
}

func TestIntelDRMCardFrequencies(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"devices/pci0000:00/0000:00:02.0/vendor":  "0x8086",
		"devices/pci0000:00/0000:00:02.0/device":  "0x7d55",
		"devices/pci0000:00/0000:00:02.0/class":   "0x030000",
		"class/drm/card1/gt_cur_freq_mhz":         "800",
		"class/drm/card1/gt_max_freq_mhz":         "2200",
		"class/drm/card1/gt/gt0/rps_cur_freq_mhz": "750",
		"class/drm/card1/gt/gt0/rps_max_freq_mhz": "2200",
	}
	for name, value := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(value), 0644); err != nil {
			t.Fatal(err)
		}
	}
	pciDev := filepath.Join(root, "devices/pci0000:00/0000:00:02.0")
	if err := os.Symlink("/drivers/i915", filepath.Join(pciDev, "driver")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(pciDev, filepath.Join(root, "class/drm/card1/device")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "class/drm/renderD128"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(pciDev, filepath.Join(root, "class/drm/renderD128/device")); err != nil {
		t.Fatal(err)
	}
	rows := Read(root)
	if len(rows) != 1 || rows[0].Driver != "i915" || rows[0].CurrentMHz == nil || *rows[0].CurrentMHz != 800 || rows[0].MaximumMHz == nil || *rows[0].MaximumMHz != 2200 {
		t.Fatalf("unexpected Intel GPU: %+v", rows)
	}
}
