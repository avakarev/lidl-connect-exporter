// Command server starts server, monitors balance / consumption status, and exposes these data as metrics
package main

import (
	"context"
	"os/signal"
	"syscall"

	"github.com/avakarev/go-util/buildmeta"
	"github.com/avakarev/go-util/envutil"
	"github.com/avakarev/go-util/zerologutil"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/rs/zerolog/log"

	"github.com/avakarev/lidl-connect-exporter/internal/exporter"
	"github.com/avakarev/lidl-connect-exporter/internal/lidlconnect"
	"github.com/avakarev/lidl-connect-exporter/internal/metrics"
)

const (
	defaultHTTPPort    = "9100"
	defaultMetricsPath = "/metrics"
)

func main() {
	zerologutil.MustInit()
	log.Info().Str("ref", buildmeta.Ref).Str("commit", buildmeta.Commit).Msg("build meta")

	client := lidlconnect.NewClient(&lidlconnect.Account{
		Username: envutil.MustStr("LIDL_CONNECT_USERNAME"),
		Password: envutil.MustStr("LIDL_CONNECT_PASSWORD"),
		Name:     "default",
	}, envutil.StrDef("LIDL_CONNECT_HOST", lidlconnect.DefaultAPIHost))
	addr := ":" + envutil.StrDef("HTTP_PORT", defaultHTTPPort)
	path := envutil.StrDef("METRICS_PATH", defaultMetricsPath)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// The default registerer is what metrics.Serve exposes, next to the Go runtime and process metrics.
	recorder, err := metrics.NewRecorder(prometheus.DefaultRegisterer)
	if err != nil {
		log.Fatal().Err(err).Send()
	}
	scheduler, err := exporter.NewScheduler(client, recorder)
	if err != nil {
		log.Fatal().Err(err).Send()
	}

	serveErr := metrics.Serve(ctx, addr, path)
	if err := scheduler.Shutdown(); err != nil {
		log.Error().Err(err).Msg("scheduler shutdown")
	}
	if serveErr != nil {
		log.Fatal().Err(serveErr).Send()
	}
}
