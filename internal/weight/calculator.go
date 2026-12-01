package weight

import (
	"errors"
	"fmt"
	"math"
)

type Config struct {
	Minimum int
	Maximum int
	Alpha   float64
}

type Input struct {
	Name              string
	Load              float64
	Weight            float64
	CriticalThreshold float64
}

type Result struct {
	Weight       int
	WeightedLoad float64
	SmoothedLoad float64
	Critical     bool
	CriticalBy   string
}

type Calculator struct {
	config      Config
	initialized bool
	smoothed    float64
}

func New(config Config) (*Calculator, error) {
	if config.Minimum < 0 || config.Maximum < config.Minimum {
		return nil, errors.New("invalid output weight range")
	}
	if config.Alpha <= 0 || config.Alpha > 1 {
		return nil, errors.New("smoothing alpha must be in (0, 1]")
	}
	return &Calculator{config: config}, nil
}

func (c *Calculator) Update(inputs []Input) (Result, error) {
	if len(inputs) == 0 {
		return Result{}, errors.New("no metric inputs")
	}
	var weightedSum, weightSum float64
	criticalBy := ""
	for _, input := range inputs {
		if input.Load < 0 || input.Load > 1 {
			return Result{}, fmt.Errorf("%s load is outside [0, 1]", input.Name)
		}
		if input.Weight <= 0 {
			return Result{}, fmt.Errorf("%s weight must be positive", input.Name)
		}
		weightedSum += input.Load * input.Weight
		weightSum += input.Weight
		if input.Load >= input.CriticalThreshold && criticalBy == "" {
			criticalBy = input.Name
		}
	}
	weightedLoad := weightedSum / weightSum
	if !c.initialized {
		c.smoothed = weightedLoad
		c.initialized = true
	} else {
		c.smoothed = c.config.Alpha*weightedLoad + (1-c.config.Alpha)*c.smoothed
	}

	result := Result{WeightedLoad: weightedLoad, SmoothedLoad: c.smoothed}
	if criticalBy != "" {
		result.Critical = true
		result.CriticalBy = criticalBy
		result.Weight = 0
		return result, nil
	}
	span := c.config.Maximum - c.config.Minimum
	result.Weight = c.config.Maximum - int(math.Round(c.smoothed*float64(span)))
	if result.Weight < c.config.Minimum {
		result.Weight = c.config.Minimum
	}
	if result.Weight > c.config.Maximum {
		result.Weight = c.config.Maximum
	}
	return result, nil
}
