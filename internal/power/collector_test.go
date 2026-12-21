package power

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func fixture(t *testing.T, root string, files map[string]string) {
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

func TestQualcommFullBattery(t *testing.T) {
	for _, pmic := range []string{"pm660", "pmi8998"} {
		t.Run(pmic, func(t *testing.T) {
			root := t.TempDir()
			charger := "class/power_supply/" + pmic + "-charger/"
			battery := "class/power_supply/bat/"
			iio := "bus/iio/devices/iio:device7/"
			fixture(t, root, map[string]string{
				charger + "type": "USB", charger + "online": "1", charger + "status": "Full", charger + "voltage_now": "0", charger + "current_now": "0",
				battery + "type": "Battery", battery + "status": "Full", battery + "voltage_now": "4200000", battery + "current_now": "-10000",
				iio + "name": pmic + "-rradc", iio + "in_voltage3_label": "usbin_v", iio + "in_voltage3_raw": "250", iio + "in_voltage3_scale": "20000",
				iio + "in_current5_label": "usbin_i", iio + "in_current5_raw": "30", iio + "in_current5_scale": "4000",
			})
			s := New("", "").Collect(context.Background(), root)
			if len(s.Readings) != 2 || s.Input == nil || math.Abs(*s.Input-.6) > 1e-6 || s.System == nil || math.Abs(*s.System-.642) > 1e-6 {
				t.Fatalf("unexpected readings: %+v", s)
			}
			if s.Charge == nil || *s.Charge != 0 || s.Discharge == nil || math.Abs(*s.Discharge-.042) > 1e-6 {
				t.Fatalf("incorrect battery flow: %+v", s)
			}
			fixture(t, root, map[string]string{charger + "voltage_now": "5000000", charger + "current_now": "200000"})
			s = New("", "").Collect(context.Background(), root)
			if s.Input == nil || *s.Input != 1 {
				t.Fatalf("standard reading must win: %+v", s)
			}
		})
	}
}

func TestPowercapWrapAndDuplicatePackage(t *testing.T) {
	root := t.TempDir()
	zone := "class/powercap/intel-rapl:0/"
	fixture(t, root, map[string]string{zone + "name": "package-0", zone + "energy_uj": "1000000", zone + "max_energy_range_uj": "10000000"})
	p := &powercap{}
	if rows := p.Read(context.Background(), root); len(rows) != 1 || rows[0].Power != nil {
		t.Fatalf("first sample: %v", rows)
	}
	path := filepath.Join(root, zone)
	p.previous[path] = energySample{9, time.Now().Add(-time.Second)}
	rows := p.Read(context.Background(), root)
	if rows[0].Power == nil || math.Abs(*rows[0].Power-2) > .1 {
		t.Fatalf("wrap: %v", rows[0].Power)
	}
	s := Snapshot{Readings: append(rows, rows[0])}
	s.summarize()
	if s.CPU == nil || *s.CPU != *rows[0].Power {
		t.Fatal("double-counted package")
	}
}

func TestAmbiguousInputs(t *testing.T) {
	on := true
	watts := 5.0
	s := Snapshot{Readings: []Reading{{Kind: "input", Online: &on, Power: &watts}, {Kind: "input", Online: &on, Power: &watts}, {Kind: "battery", Power: &watts}}}
	s.summarize()
	if s.Input != nil || s.System != nil {
		t.Fatal("ambiguous inputs must remain unavailable")
	}
}
