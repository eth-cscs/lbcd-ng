package agent

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/eth-cscs/lbcd-ng/internal/collector"
	"github.com/eth-cscs/lbcd-ng/internal/weight"
)

type Source struct {
	Collector         collector.Collector
	Weight            float64
	CriticalThreshold float64
}

type Snapshot struct {
	State               string             `json:"state"`
	Ready               bool               `json:"ready"`
	Weight              int                `json:"weight"`
	WeightText          string             `json:"-"`
	WeightedLoad        float64            `json:"weighted_load"`
	SmoothedLoad        float64            `json:"smoothed_load"`
	Metrics             map[string]float64 `json:"metrics,omitempty"`
	Critical            bool               `json:"critical"`
	CriticalBy          string             `json:"critical_by,omitempty"`
	UpdatedAt           *time.Time         `json:"updated_at,omitempty"`
	CheckedAt           *time.Time         `json:"checked_at,omitempty"`
	ConsecutiveFailures int                `json:"consecutive_failures"`
	LastError           string             `json:"last_error,omitempty"`
}

type Agent struct {
	interval   time.Duration
	sources    []Source
	calculator *weight.Calculator
	snapshot   atomic.Pointer[Snapshot]
}

func New(interval time.Duration, sources []Source, calculator *weight.Calculator) (*Agent, error) {
	if interval <= 0 {
		return nil, errors.New("interval must be positive")
	}
	if len(sources) == 0 {
		return nil, errors.New("at least one source is required")
	}
	if calculator == nil {
		return nil, errors.New("calculator is required")
	}
	a := &Agent{interval: interval, sources: sources, calculator: calculator}
	a.snapshot.Store(&Snapshot{State: "starting", WeightText: "0\n"})
	return a, nil
}

func (a *Agent) Snapshot() Snapshot {
	return *a.snapshot.Load()
}

func (a *Agent) Run(ctx context.Context) {
	a.Poll(ctx)
	ticker := time.NewTicker(a.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.Poll(ctx)
		}
	}
}

func (a *Agent) Poll(ctx context.Context) {
	checkedAt := time.Now().UTC()
	metrics := make(map[string]float64, len(a.sources))
	inputs := make([]weight.Input, 0, len(a.sources))
	var failures []string
	for _, source := range a.sources {
		load, err := source.Collector.Collect(ctx)
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", source.Collector.Name(), err))
			continue
		}
		name := source.Collector.Name()
		metrics[name] = load
		inputs = append(inputs, weight.Input{
			Name:              name,
			Load:              load,
			Weight:            source.Weight,
			CriticalThreshold: source.CriticalThreshold,
		})
	}
	if len(failures) > 0 {
		a.storeFailure(checkedAt, strings.Join(failures, "; "))
		return
	}
	result, err := a.calculator.Update(inputs)
	if err != nil {
		a.storeFailure(checkedAt, err.Error())
		return
	}
	state := "ready"
	if result.Critical {
		state = "critical"
	}
	updatedAt := checkedAt
	a.snapshot.Store(&Snapshot{
		State:        state,
		Ready:        true,
		Weight:       result.Weight,
		WeightText:   strconv.Itoa(result.Weight) + "\n",
		WeightedLoad: result.WeightedLoad,
		SmoothedLoad: result.SmoothedLoad,
		Metrics:      metrics,
		Critical:     result.Critical,
		CriticalBy:   result.CriticalBy,
		UpdatedAt:    &updatedAt,
		CheckedAt:    &checkedAt,
	})
}

func (a *Agent) storeFailure(checkedAt time.Time, message string) {
	previous := a.Snapshot()
	state := "degraded"
	if !previous.Ready {
		state = "starting"
	}
	previous.State = state
	previous.CheckedAt = &checkedAt
	previous.ConsecutiveFailures++
	previous.LastError = message
	a.snapshot.Store(&previous)
}
