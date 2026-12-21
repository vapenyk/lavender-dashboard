package host

import (
	"testing"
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
