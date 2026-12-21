package power

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

type nutProvider struct{ address, ups, status string }

func (n *nutProvider) Read(ctx context.Context, _ string) []Reading {
	n.status = "unavailable"
	conn, err := (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, "tcp", n.address)
	if err != nil {
		return nil
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(2 * time.Second))
	scanner := bufio.NewScanner(conn)
	list := func(command string) ([]string, error) {
		if _, err := fmt.Fprintln(conn, "LIST "+command); err != nil {
			return nil, err
		}
		if !scanner.Scan() || scanner.Text() != "BEGIN LIST "+command {
			return nil, fmt.Errorf("invalid NUT list")
		}
		var lines []string
		for scanner.Scan() {
			line := scanner.Text()
			if line == "END LIST "+command {
				return lines, nil
			}
			if len(lines) >= 1024 {
				break
			}
			lines = append(lines, line)
		}
		return nil, fmt.Errorf("incomplete NUT list")
	}
	ups := n.ups
	if ups == "" {
		lines, err := list("UPS")
		if err != nil || len(lines) != 1 {
			return nil
		}
		fields := strings.Fields(lines[0])
		if len(fields) < 2 || fields[0] != "UPS" {
			return nil
		}
		ups = fields[1]
	}
	if ups == "" || strings.ContainsAny(ups, " \t\r\n\"\\") {
		return nil
	}
	lines, err := list("VAR " + ups)
	if err != nil {
		return nil
	}
	vars := map[string]string{}
	for _, line := range lines {
		rest, ok := strings.CutPrefix(line, "VAR "+ups+" ")
		if !ok {
			continue
		}
		key, value, ok := strings.Cut(rest, " ")
		if !ok {
			continue
		}
		if decoded, err := strconv.Unquote(value); err == nil {
			vars[key] = decoded
		}
	}
	number := func(key string) *float64 {
		v, err := strconv.ParseFloat(vars[key], 64)
		if err != nil || v != v || v > 1e15 || v < -1e15 {
			return nil
		}
		return &v
	}
	n.status = "connected"
	source := "NUT · " + ups
	output := number("output.realpower")
	if output == nil {
		output = number("ups.realpower")
	}
	return []Reading{
		{ID: "nut:" + ups + ":output", Name: ups + " output", Kind: "ups", Source: source, Status: vars["ups.status"], Voltage: number("output.voltage"), Current: number("output.current"), Power: output},
		{ID: "nut:" + ups + ":input", Name: ups + " input", Kind: "ups", Source: source, Voltage: number("input.voltage"), Current: number("input.current"), Power: number("input.realpower")},
		{ID: "nut:" + ups + ":battery", Name: ups + " battery", Kind: "ups", Source: source, Voltage: number("battery.voltage"), Capacity: number("battery.charge")},
	}
}
