//go:build linux

package collector

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

var ErrWarmup = errors.New("collector is warming up")

type cpuTimes struct {
	total uint64
	idle  uint64
}

type CPU struct {
	readFile func(string) ([]byte, error)
	previous *cpuTimes
}

func NewCPU() *CPU {
	return &CPU{readFile: os.ReadFile}
}

func (*CPU) Name() string { return "cpu" }

func (c *CPU) Collect(ctx context.Context) (float64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	data, err := c.readFile("/proc/stat")
	if err != nil {
		return 0, fmt.Errorf("read /proc/stat: %w", err)
	}
	current, err := parseCPUTimes(data)
	if err != nil {
		return 0, err
	}
	if c.previous == nil {
		c.previous = &current
		return 0, ErrWarmup
	}
	previous := *c.previous
	c.previous = &current
	if current.total <= previous.total {
		return 0, errors.New("CPU counters did not advance")
	}
	totalDelta := current.total - previous.total
	var idleDelta uint64
	if current.idle >= previous.idle {
		idleDelta = current.idle - previous.idle
	}
	if idleDelta > totalDelta {
		return 0, errors.New("invalid CPU counter delta")
	}
	return float64(totalDelta-idleDelta) / float64(totalDelta), nil
}

func parseCPUTimes(data []byte) (cpuTimes, error) {
	line, _, _ := strings.Cut(string(data), "\n")
	fields := strings.Fields(line)
	if len(fields) < 5 || fields[0] != "cpu" {
		return cpuTimes{}, errors.New("invalid aggregate CPU line in /proc/stat")
	}
	values := make([]uint64, 0, len(fields)-1)
	for _, field := range fields[1:] {
		value, err := strconv.ParseUint(field, 10, 64)
		if err != nil {
			return cpuTimes{}, fmt.Errorf("parse CPU counter %q: %w", field, err)
		}
		values = append(values, value)
	}
	// guest and guest_nice are already included in user and nice, so summing
	// fields beyond steal would count that time twice.
	totalFields := len(values)
	if totalFields > 8 {
		totalFields = 8
	}
	var total uint64
	for _, value := range values[:totalFields] {
		total += value
	}
	idle := values[3]
	if len(values) > 4 {
		idle += values[4]
	}
	return cpuTimes{total: total, idle: idle}, nil
}
