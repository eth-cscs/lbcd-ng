package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadOverridesDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	contents := `
server:
  listen_address: "127.0.0.1:9090"
agent:
  interval: 2s
  stale_after: 9s
output:
  minimum: 5
  maximum: 50
  smoothing_alpha: 0.5
collectors:
  cpu:
    enabled: true
    weight: 3
    critical_threshold: 0.9
  memory:
    enabled: false
    weight: 1
    critical_threshold: 0.8
`
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.ListenAddress != "127.0.0.1:9090" || cfg.Agent.Interval != 2*time.Second {
		t.Fatalf("unexpected config: %+v", cfg)
	}
	if cfg.Output.Minimum != 5 || cfg.Output.Maximum != 50 {
		t.Fatalf("unexpected output config: %+v", cfg.Output)
	}
}

func TestLoadRejectsUnknownField(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("unknown: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := Load(path)
	if err == nil || !strings.Contains(err.Error(), "field unknown not found") {
		t.Fatalf("expected unknown field error, got %v", err)
	}
}

func TestValidateRejectsNoEnabledCollectors(t *testing.T) {
	cfg := Default()
	for name, collector := range cfg.Collectors {
		collector.Enabled = false
		cfg.Collectors[name] = collector
	}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected validation error")
	}
}
