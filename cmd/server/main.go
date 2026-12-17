// Command server polls the LIDL Connect API on a schedule (or on demand, with LCE_POLL_ENABLED=false)
// and serves the results as Prometheus metrics, a status page and a status JSON API.
package main

import (
	"context"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"github.com/avakarev/go-util/buildmeta"
	"github.com/avakarev/go-util/envutil"
	"github.com/avakarev/go-util/zerologutil"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/rs/zerolog/log"

	"github.com/avakarev/lidl-connect-exporter/internal/config"
	"github.com/avakarev/lidl-connect-exporter/internal/exporter"
	"github.com/avakarev/lidl-connect-exporter/internal/metrics"
	"github.com/avakarev/lidl-connect-exporter/internal/web"
)

const defaultHTTPPort = 9100

func main() {
	zerologutil.MustInit()
	log.Info().Str("ref", buildmeta.Ref).Str("commit", buildmeta.Commit).Msg("build meta")

	// log.Fatal exits without running deferred calls, so all cleanup lives in run.
	if err := run(); err != nil {
		log.Fatal().Err(err).Send()
	}
}

// run reads the configuration, starts polling (unless disabled) and serves HTTP until SIGINT/SIGTERM.
func run() error {
	port, err := envutil.PortDef("LCE_HTTP_PORT", defaultHTTPPort)
	if err != nil {
		return err
	}
	pollEnabled, err := envutil.BoolDef("LCE_POLL_ENABLED", true)
	if err != nil {
		return err
	}
	clients, err := config.Clients(os.Environ())
	if err != nil {
		return err
	}
	names := make([]string, len(clients))
	for i, client := range clients {
		names[i] = client.AccountName()
	}
	log.Info().Strs("accounts", names).Msg("accounts configured")

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// The default registerer is what /metrics exposes, next to the Go runtime and process metrics.
	recorder, err := metrics.NewRecorder(prometheus.DefaultRegisterer)
	if err != nil {
		return err
	}
	opts := web.Options{Mode: web.ModePoll, Status: recorder.Status}
	if pollEnabled {
		scheduler, err := exporter.NewScheduler(clients, recorder)
		if err != nil {
			return err
		}
		defer func() {
			if err := scheduler.Shutdown(); err != nil {
				log.Error().Err(err).Msg("scheduler shutdown")
			}
		}()
	} else {
		log.Info().Msg("polling disabled: data is fetched on status requests")
		opts.Mode = web.ModeOnDemand
		opts.Refresh = exporter.NewOnDemand(clients, recorder).Refresh
	}

	return web.Serve(ctx, ":"+strconv.Itoa(port), opts)
}
