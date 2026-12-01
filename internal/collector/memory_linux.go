//go:build linux

package collector

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
)

type Memory struct {
	readFile func(string) ([]byte, error)
}

func NewMemory() *Memory {
	return &Memory{readFile: os.ReadFile}
}

func (*Memory) Name() string { return "memory" }

func (m *Memory) Collect(ctx context.Context) (float64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	data, err := m.readFile("/proc/meminfo")
	if err != nil {
		return 0, fmt.Errorf("read /proc/meminfo: %w", err)
	}
	return parseMemoryLoad(data)
}

func parseMemoryLoad(data []byte) (float64, error) {
	values := make(map[string]uint64, 2)
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		var name, unit string
		var value uint64
		if _, err := fmt.Sscan(scanner.Text(), &name, &value, &unit); err != nil {
			continue
		}
		if name == "MemTotal:" || name == "MemAvailable:" {
			values[name] = value
		}
	}
	if err := scanner.Err(); err != nil {
		return 0, fmt.Errorf("scan /proc/meminfo: %w", err)
	}
	total, totalOK := values["MemTotal:"]
	available, availableOK := values["MemAvailable:"]
	if !totalOK || !availableOK || total == 0 {
		return 0, errors.New("MemTotal or MemAvailable missing from /proc/meminfo")
	}
	if available > total {
		return 0, errors.New("MemAvailable exceeds MemTotal")
	}
	return float64(total-available) / float64(total), nil
}
