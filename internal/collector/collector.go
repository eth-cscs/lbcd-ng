package collector

import "context"

type Collector interface {
	Name() string
	Collect(context.Context) (float64, error)
}
