//go:build linux

package collector

import (
	"context"
	"errors"
	"math"
	"testing"
)

func TestCPUCollectUsesCounterDelta(t *testing.T) {
	samples := [][]byte{
		[]byte("cpu  100 0 100 700 100 0 0 0 0 0\n"),
		[]byte("cpu  150 0 150 750 100 0 0 0 0 0\n"),
	}
	cpu := &CPU{readFile: func(string) ([]byte, error) {
		result := samples[0]
		samples = samples[1:]
		return result, nil
	}}
	if _, err := cpu.Collect(context.Background()); !errors.Is(err, ErrWarmup) {
		t.Fatalf("expected warmup error, got %v", err)
	}
	load, err := cpu.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(load-2.0/3.0) > 0.0001 {
		t.Fatalf("load = %f, want %f", load, 2.0/3.0)
	}
}

func TestParseMemoryLoad(t *testing.T) {
	load, err := parseMemoryLoad([]byte("MemTotal: 1000 kB\nMemFree: 50 kB\nMemAvailable: 250 kB\n"))
	if err != nil {
		t.Fatal(err)
	}
	if load != 0.75 {
		t.Fatalf("load = %f, want 0.75", load)
	}
}

func TestParseCPUTimesDoesNotDoubleCountGuest(t *testing.T) {
	times, err := parseCPUTimes([]byte("cpu  100 20 30 400 10 5 5 10 50 10\n"))
	if err != nil {
		t.Fatal(err)
	}
	if times.total != 580 {
		t.Fatalf("total = %d, want 580", times.total)
	}
}
