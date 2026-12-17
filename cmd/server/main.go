// Command server polls the LIDL Connect API on a schedule and exposes the results as Prometheus metrics.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/avakarev/go-util/buildmeta"
	"github.com/avakarev/go-util/envutil"
	"github.com/avakarev/go-util/zerologutil"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/rs/zerolog/log"

	"github.com/avakarev/lidl-connect-exporter/internal/config"
	"github.com/avakarev/lidl-connect-exporter/internal/exporter"
	"github.com/avakarev/lidl-connect-exporter/internal/metrics"
)

const (
	defaultMetricsPort = "9100"
	defaultMetricsPath = "/metrics"
)

func main() {
	zerologutil.MustInit()
	log.Info().Str("ref", buildmeta.Ref).Str("commit", buildmeta.Commit).Msg("build meta")

	// log.Fatal exits without running deferred calls, so all cleanup lives in run.
	if err := run(); err != nil {
		log.Fatal().Err(err).Send()
	}
}

// run reads the configuration, starts polling and serves metrics until SIGINT/SIGTERM.
func run() error {
	clients, err := config.Clients(os.Environ())
	if err != nil {
		return err
	}
	names := make([]string, len(clients))
	for i, client := range clients {
		names[i] = client.AccountName()
	}
	log.Info().Strs("accounts", names).Msg("accounts configured")

	addr := ":" + envutil.StrDef("LCE_METRICS_PORT", defaultMetricsPort)
	path := envutil.StrDef("LCE_METRICS_PATH", defaultMetricsPath)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// The default registerer is what metrics.Serve exposes, next to the Go runtime and process metrics.
	recorder, err := metrics.NewRecorder(prometheus.DefaultRegisterer)
	if err != nil {
		return err
	}
	scheduler, err := exporter.NewScheduler(clients, recorder)
	if err != nil {
		return err
	}
	defer func() {
		if err := scheduler.Shutdown(); err != nil {
			log.Error().Err(err).Msg("scheduler shutdown")
		}
	}()

	return metrics.Serve(ctx, addr, path)
}
