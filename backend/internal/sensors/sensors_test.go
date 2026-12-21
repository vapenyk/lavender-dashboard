package sensors

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

func makeFixture(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, value := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(value), 0644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestHwmonUnitsLimitsAndAlarms(t *testing.T) {
	root := t.TempDir()
	chip := "class/hwmon/hwmon3/"
	makeFixture(t, root, map[string]string{
		chip + "name":        "test_chip",
		chip + "temp1_input": "82000", chip + "temp1_label": "Package", chip + "temp1_max": "80000", chip + "temp1_crit": "100000",
		chip + "fan1_input": "0", chip + "fan1_min": "0",
		chip + "in0_input": "12000", chip + "in0_min": "11000", chip + "in0_max": "13000",
		chip + "curr1_input": "-1500", chip + "power1_average": "12500000", chip + "power1_average_max": "10000000",
		chip + "energy1_input": "3600000000", chip + "humidity1_input": "50500", chip + "pwm1": "128",
		chip + "intrusion0_alarm": "1", chip + "freq1_input": "588000000",
		chip + "temp2_input": "98000", chip + "temp2_crit": "90000", chip + "temp2_crit_alarm": "0",
		chip + "temp3_input": "100000", chip + "temp3_fault": "1",
		chip + "temp4_input": "42000", chip + "temp4_enable": "0",
	})
	chips := Read(root)
	if len(chips) != 1 || chips[0].Name != "test_chip" {
		t.Fatalf("unexpected chips: %+v", chips)
	}
	rows := map[string]Reading{}
	for _, r := range chips[0].Readings {
		rows[r.ID] = r
	}
	want := map[string]float64{"temp1": 82, "fan1": 0, "in0": 12, "curr1": -1.5, "power1": 12.5, "energy1": 3600, "humidity1": 50.5, "pwm1": 128 / 2.55, "intrusion0": 1, "freq1": 588}
	for name, value := range want {
		r := rows[name]
		if r.Value == nil || math.Abs(*r.Value-value) > 1e-6 {
			t.Errorf("%s: expected %f, got %+v", name, value, r)
		}
	}
	if len(rows["temp1"].Alerts) != 1 || rows["temp1"].Alerts[0].Level != "warning" || len(rows["temp1"].Limits) != 2 {
		t.Fatal("temperature limit was not reported")
	}
	if len(rows["temp2"].Alerts) != 0 {
		t.Fatal("explicit kernel alarm should take priority")
	}
	if rows["temp3"].Value != nil || len(rows["temp3"].Alerts) != 1 {
		t.Fatal("fault reading must not be trusted")
	}
	if _, ok := rows["temp4"]; ok {
		t.Fatal("disabled sensor should not be shown")
	}
	if len(rows["fan1"].Alerts) != 0 {
		t.Fatal("zero RPM is valid without a minimum alarm")
	}
	if len(rows["power1"].Alerts) != 1 || rows["intrusion0"].Alerts[0].Level != "critical" {
		t.Fatal("average power or intrusion alarm missing")
	}
}

func TestThermalWrapperDeduplication(t *testing.T) {
	root := t.TempDir()
	zone := "class/thermal/thermal_zone0/"
	hwmon := "class/hwmon/hwmon0/"
	makeFixture(t, root, map[string]string{
		zone + "type": "cpu-thermal", zone + "temp": "85000", zone + "trip_point_0_temp": "80000", zone + "trip_point_0_type": "hot",
		zone + "trip_point_1_temp": "75000", zone + "trip_point_1_type": "passive",
		zone + "trip_point_2_temp": "100000", zone + "trip_point_2_type": "critical",
		hwmon + "name": "cpu_thermal", hwmon + "temp1_input": "85000",
	})
	if err := os.Symlink(filepath.Join(root, zone), filepath.Join(root, hwmon, "device")); err != nil {
		t.Fatal(err)
	}
	chips := Read(root)
	if len(chips) != 1 || chips[0].Source != ThermalSource || len(chips[0].Readings) != 1 {
		t.Fatalf("duplicate thermal wrappers: %+v", chips)
	}
	r := chips[0].Readings[0]
	if len(r.Limits) != 3 || len(r.Alerts) != 1 || r.Alerts[0].Level != "warning" {
		t.Fatalf("thermal trips: %+v", r)
	}
}

func TestSupplyTemperatureAlarmThresholds(t *testing.T) {
	root := t.TempDir()
	chip := "class/hwmon/hwmon1/"
	makeFixture(t, root, map[string]string{
		chip + "name":        "battery",
		chip + "temp1_input": "27000",
		chip + "temp1_min":   "0", chip + "temp1_max": "55000",
		chip + "temp1_min_alarm": "15000", chip + "temp1_max_alarm": "45000",
	})
	if err := os.MkdirAll(filepath.Join(root, "class/power_supply"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, chip, "device"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "class/power_supply"), filepath.Join(root, chip, "device/subsystem")); err != nil {
		t.Fatal(err)
	}
	r := Read(root)[0].Readings[0]
	if len(r.Alerts) != 0 || len(r.Limits) != 4 {
		t.Fatalf("power supply threshold treated as boolean: %+v", r)
	}
	makeFixture(t, root, map[string]string{chip + "temp1_input": "46000"})
	r = Read(root)[0].Readings[0]
	if len(r.Alerts) != 1 || r.Alerts[0].Level != "warning" {
		t.Fatalf("power supply warning missing: %+v", r)
	}
}
