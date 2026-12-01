package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/eth-cscs/lbcd-ng/internal/agent"
	"github.com/eth-cscs/lbcd-ng/internal/collector"
	"github.com/eth-cscs/lbcd-ng/internal/config"
	"github.com/eth-cscs/lbcd-ng/internal/server"
	"github.com/eth-cscs/lbcd-ng/internal/weight"
)

var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	configPath := flag.String("config", "/etc/lbcd-ng/config.yaml", "path to the YAML configuration")
	showVersion := flag.Bool("version", false, "print version information")
	flag.Parse()
	if *showVersion {
		fmt.Printf("lbcd-ng %s (commit %s, built %s)\n", version, commit, date)
		return
	}
	if err := run(*configPath); err != nil {
		slog.Error("lbcd-ng stopped", "error", err)
		os.Exit(1)
	}
}

func run(configPath string) error {
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}
	calculator, err := weight.New(weight.Config{
		Minimum: cfg.Output.Minimum,
		Maximum: cfg.Output.Maximum,
		Alpha:   cfg.Output.SmoothingAlpha,
	})
	if err != nil {
		return err
	}
	collectors := map[string]collector.Collector{
		"cpu":    collector.NewCPU(),
		"memory": collector.NewMemory(),
	}
	sources := make([]agent.Source, 0, len(cfg.Collectors))
	for name, collectorConfig := range cfg.Collectors {
		if !collectorConfig.Enabled {
			continue
		}
		sources = append(sources, agent.Source{
			Collector:         collectors[name],
			Weight:            collectorConfig.Weight,
			CriticalThreshold: collectorConfig.CriticalThreshold,
		})
	}
	weightAgent, err := agent.New(cfg.Agent.Interval, sources, calculator)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go weightAgent.Run(ctx)

	httpServer := &http.Server{
		Addr:              cfg.Server.ListenAddress,
		Handler:           server.New(weightAgent, cfg.Agent.StaleAfter),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		slog.Info("lbcd-ng listening", "address", cfg.Server.ListenAddress)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case <-ctx.Done():
	case err := <-errCh:
		stop()
		return fmt.Errorf("HTTP server: %w", err)
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return httpServer.Shutdown(shutdownCtx)
}
