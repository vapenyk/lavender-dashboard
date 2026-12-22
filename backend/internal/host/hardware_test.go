package host

import (
	"testing"

	"github.com/vapenyk/lavender-dashboard/backend/internal/sensors"
)

func TestCPUDelta(t *testing.T) {
	value := cpuPercent(cpuTimes{total: 200, idle: 120}, cpuTimes{total: 100, idle: 50})
	if value == nil || *value != 30 {
		t.Fatalf("wrong CPU usage: %v", value)
	}
	if cpuPercent(cpuTimes{total: 10, idle: 5}, cpuTimes{}) != nil {
		t.Fatal("first sample should be unavailable")
	}
}

func TestCPUTemperatureAlert(t *testing.T) {
	cpuTemp, lowerCPU, otherTemp := 92.0, 85.0, 95.0
	chips := []sensors.Chip{
		{Name: "coretemp", Source: sensors.HwmonSource, Readings: []sensors.Reading{
			{Kind: "temperature", Value: &cpuTemp, Alerts: []sensors.Alert{{Level: "warning"}}},
			{Kind: "temperature", Value: &lowerCPU, Alerts: []sensors.Alert{{Level: "critical"}}},
		}},
		{Name: "nvme", Source: sensors.HwmonSource, Readings: []sensors.Reading{
			{Kind: "temperature", Value: &otherTemp, Alerts: []sensors.Alert{{Level: "critical"}}},
		}},
	}
	var collector Collector
	metrics := collector.Read(chips)
	if metrics.CPUTemperature == nil || *metrics.CPUTemperature != cpuTemp || metrics.CPUTemperatureAlert != "critical" {
		t.Fatalf("incorrect CPU temperature or alert: %+v", metrics)
	}
	chips[0].Readings[1].Alerts = nil
	metrics = collector.Read(chips)
	if metrics.CPUTemperatureAlert != "warning" {
		t.Fatalf("unrelated sensor changed CPU alert: %q", metrics.CPUTemperatureAlert)
	}
	chips[0].Readings[0].Alerts = nil
	if metrics = collector.Read(chips); metrics.CPUTemperatureAlert != "" {
		t.Fatalf("stale CPU alert: %q", metrics.CPUTemperatureAlert)
	}
}
