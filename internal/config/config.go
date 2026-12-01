package config

import (
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server     ServerConfig               `yaml:"server"`
	Agent      AgentConfig                `yaml:"agent"`
	Output     OutputConfig               `yaml:"output"`
	Collectors map[string]CollectorConfig `yaml:"collectors"`
}

type ServerConfig struct {
	ListenAddress string `yaml:"listen_address"`
}

type AgentConfig struct {
	Interval   time.Duration `yaml:"interval"`
	StaleAfter time.Duration `yaml:"stale_after"`
}

type OutputConfig struct {
	Minimum        int     `yaml:"minimum"`
	Maximum        int     `yaml:"maximum"`
	SmoothingAlpha float64 `yaml:"smoothing_alpha"`
}

type CollectorConfig struct {
	Enabled           bool    `yaml:"enabled"`
	Weight            float64 `yaml:"weight"`
	CriticalThreshold float64 `yaml:"critical_threshold"`
}

func Default() Config {
	return Config{
		Server: ServerConfig{ListenAddress: ":8080"},
		Agent: AgentConfig{
			Interval:   5 * time.Second,
			StaleAfter: 20 * time.Second,
		},
		Output: OutputConfig{
			Minimum:        1,
			Maximum:        100,
			SmoothingAlpha: 0.3,
		},
		Collectors: map[string]CollectorConfig{
			"cpu":    {Enabled: true, Weight: 0.7, CriticalThreshold: 0.95},
			"memory": {Enabled: true, Weight: 0.3, CriticalThreshold: 0.95},
		},
	}
}

func Load(path string) (Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return Config{}, fmt.Errorf("open config: %w", err)
	}
	defer f.Close()

	cfg := Default()
	decoder := yaml.NewDecoder(f)
	decoder.KnownFields(true)
	if err := decoder.Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("decode config: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return Config{}, errors.New("decode config: multiple YAML documents are not supported")
		}
		return Config{}, fmt.Errorf("decode config: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) Validate() error {
	if c.Server.ListenAddress == "" {
		return errors.New("server.listen_address must not be empty")
	}
	if c.Agent.Interval <= 0 {
		return errors.New("agent.interval must be positive")
	}
	if c.Agent.StaleAfter <= 0 {
		return errors.New("agent.stale_after must be positive")
	}
	if c.Agent.StaleAfter <= c.Agent.Interval {
		return errors.New("agent.stale_after must be greater than agent.interval")
	}
	if c.Output.Minimum < 0 {
		return errors.New("output.minimum must not be negative")
	}
	if c.Output.Maximum < c.Output.Minimum {
		return errors.New("output.maximum must be at least output.minimum")
	}
	if c.Output.SmoothingAlpha <= 0 || c.Output.SmoothingAlpha > 1 {
		return errors.New("output.smoothing_alpha must be in (0, 1]")
	}

	enabled := 0
	for name, collector := range c.Collectors {
		if name != "cpu" && name != "memory" {
			return fmt.Errorf("collectors.%s is not supported", name)
		}
		if !collector.Enabled {
			continue
		}
		enabled++
		if collector.Weight <= 0 {
			return fmt.Errorf("collectors.%s.weight must be positive", name)
		}
		if collector.CriticalThreshold <= 0 || collector.CriticalThreshold > 1 {
			return fmt.Errorf("collectors.%s.critical_threshold must be in (0, 1]", name)
		}
	}
	if enabled == 0 {
		return errors.New("at least one collector must be enabled")
	}
	return nil
}
