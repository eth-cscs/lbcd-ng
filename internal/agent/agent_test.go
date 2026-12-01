package agent

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/eth-cscs/lbcd-ng/internal/weight"
)

type fakeCollector struct {
	name string
	load float64
	err  error
}

func (f *fakeCollector) Name() string { return f.name }
func (f *fakeCollector) Collect(context.Context) (float64, error) {
	return f.load, f.err
}

func TestPollPublishesCachedWeight(t *testing.T) {
	metric := &fakeCollector{name: "cpu", load: 0.5}
	calculator, _ := weight.New(weight.Config{Minimum: 1, Maximum: 100, Alpha: 1})
	agent, err := New(time.Second, []Source{{Collector: metric, Weight: 1, CriticalThreshold: 0.9}}, calculator)
	if err != nil {
		t.Fatal(err)
	}
	agent.Poll(context.Background())
	snapshot := agent.Snapshot()
	if !snapshot.Ready || snapshot.Weight != 50 || snapshot.WeightText != "50\n" {
		t.Fatalf("unexpected snapshot: %+v", snapshot)
	}

	metric.err = errors.New("read failed")
	agent.Poll(context.Background())
	snapshot = agent.Snapshot()
	if snapshot.State != "degraded" || snapshot.WeightText != "50\n" || snapshot.ConsecutiveFailures != 1 {
		t.Fatalf("unexpected failure snapshot: %+v", snapshot)
	}
}

func TestPollDoesNotBecomeReadyWithPartialMetrics(t *testing.T) {
	calculator, _ := weight.New(weight.Config{Minimum: 1, Maximum: 100, Alpha: 1})
	agent, _ := New(time.Second, []Source{
		{Collector: &fakeCollector{name: "cpu", err: errors.New("warming up")}, Weight: 1, CriticalThreshold: 0.9},
		{Collector: &fakeCollector{name: "memory", load: 0.5}, Weight: 1, CriticalThreshold: 0.9},
	}, calculator)
	agent.Poll(context.Background())
	if snapshot := agent.Snapshot(); snapshot.Ready || snapshot.WeightText != "0\n" {
		t.Fatalf("unexpected snapshot: %+v", snapshot)
	}
}
