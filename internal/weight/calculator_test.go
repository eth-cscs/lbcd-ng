package weight

import (
	"math"
	"testing"
)

func TestWeightedAverageAndSmoothing(t *testing.T) {
	calculator, err := New(Config{Minimum: 1, Maximum: 100, Alpha: 0.5})
	if err != nil {
		t.Fatal(err)
	}
	first, err := calculator.Update([]Input{
		{Name: "cpu", Load: 0.8, Weight: 3, CriticalThreshold: 0.95},
		{Name: "memory", Load: 0.2, Weight: 1, CriticalThreshold: 0.95},
	})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(first.WeightedLoad-0.65) > 0.0001 || first.Weight != 36 {
		t.Fatalf("unexpected first result: %+v", first)
	}
	second, err := calculator.Update([]Input{
		{Name: "cpu", Load: 0.2, Weight: 3, CriticalThreshold: 0.95},
		{Name: "memory", Load: 0.2, Weight: 1, CriticalThreshold: 0.95},
	})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(second.SmoothedLoad-0.425) > 0.0001 || second.Weight != 58 {
		t.Fatalf("unexpected second result: %+v", second)
	}
}

func TestCriticalMetricForcesZero(t *testing.T) {
	calculator, _ := New(Config{Minimum: 1, Maximum: 100, Alpha: 1})
	result, err := calculator.Update([]Input{
		{Name: "cpu", Load: 0.96, Weight: 1, CriticalThreshold: 0.95},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Weight != 0 || !result.Critical || result.CriticalBy != "cpu" {
		t.Fatalf("unexpected result: %+v", result)
	}
}
