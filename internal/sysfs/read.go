// Package sysfs reads optional numeric and textual Linux hardware attributes.
package sysfs

import (
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func Text(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(strings.Trim(string(data), "\x00"))
}

func Number(path string, divisor float64) *float64 {
	value, err := strconv.ParseFloat(Text(path), 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return nil
	}
	value /= divisor
	return &value
}

func Glob(pattern string) []string {
	paths, _ := filepath.Glob(pattern)
	return paths
}

func First(values ...*float64) *float64 {
	for _, value := range values {
		if value != nil {
			return value
		}
	}
	return nil
}
