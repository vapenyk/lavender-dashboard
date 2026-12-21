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
