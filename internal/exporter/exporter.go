// Package exporter fetches data from the LIDL Connect API and records the results as metrics,
// either on a schedule (NewScheduler) or on demand (NewOnDemand).
package exporter

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/go-co-op/gocron/v2"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"

	"github.com/avakarev/lidl-connect-exporter/internal/lidlconnect"
	"github.com/avakarev/lidl-connect-exporter/internal/metrics"
)

// Polling intervals per data source.
const (
	consumptionsInterval = 30 * time.Minute
	balanceInterval      = time.Hour
	tariffInterval       = 6 * time.Hour
)

// job polls one data source of one account.
type job struct {
	source   metrics.Source
	interval time.Duration
	run      func(context.Context) error
}

// poll returns a job body which fetches a value and, on success, records it.
// On error nothing is recorded, so the gauges keep their last values.
func poll[T any](fetch func(context.Context) (T, error), record func(T)) func(context.Context) error {
	return func(ctx context.Context) error {
		v, err := fetch(ctx)
		if err != nil {
			return err
		}
		record(v)
		return nil
	}
}

// runJob runs j and records the outcome into rec: the last-success time on success,
// an error log and the last-failure time on failure.
// A cancelled ctx (shutdown) records nothing and only logs at debug level; a ctx past its deadline is a failure.
func runJob(ctx context.Context, j job, rec *metrics.AccountRecorder, logger zerolog.Logger) {
	err := j.run(ctx)
	if err == nil {
		rec.MeterLastSuccess(j.source, time.Now())
		return
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		logger.Debug().Err(err).Str("source", string(j.source)).Msg("poll cancelled")
		return
	}
	logger.Error().Err(err).Str("source", string(j.source)).Send()
	rec.MeterLastFailure(j.source, time.Now())
}

// jobs pairs each query of the client with the method recording its result into rec.
func jobs(client *lidlconnect.Client, rec *metrics.AccountRecorder) []job {
	return []job{
		{source: metrics.SourceConsumptions, interval: consumptionsInterval, run: poll(client.GetConsumptions, rec.MeterConsumptions)},
		{source: metrics.SourceBalance, interval: balanceInterval, run: poll(client.GetBalanceInfo, rec.MeterBalance)},
		{source: metrics.SourceTariff, interval: tariffInterval, run: poll(client.GetBookedTariff, rec.MeterBookedTariff)},
	}
}

// NewScheduler returns a started scheduler which keeps the metrics of every client's account up to date.
// Every job runs once immediately, so metrics are populated without waiting for the first interval.
// Jobs of different accounts run independently: a failing account doesn't affect the others.
// Each job's interval is exported per account and source.
// Each job updates the last-success or last-failure time of its account and source (see runJob).
// The caller is responsible for calling Shutdown on the result, which cancels the requests in flight.
func NewScheduler(clients []*lidlconnect.Client, recorder *metrics.Recorder) (gocron.Scheduler, error) {
	// Duration jobs don't depend on the time zone, so the scheduler keeps its default location.
	scheduler, err := gocron.NewScheduler()
	if err != nil {
		return nil, fmt.Errorf("new scheduler: %w", err)
	}
	for _, client := range clients {
		account := client.AccountName()
		rec := recorder.ForAccount(account)
		logger := log.With().Str("account", account).Logger()
		for _, j := range jobs(client, rec) {
			rec.InitLastSuccess(j.source)
			rec.MeterPollInterval(j.source, j.interval)
			// gocron passes a context which it cancels on Shutdown.
			task := gocron.NewTask(func(ctx context.Context) {
				runJob(ctx, j, rec, logger)
			})
			if _, err := scheduler.NewJob(gocron.DurationJob(j.interval), task, gocron.WithStartAt(gocron.WithStartImmediately())); err != nil {
				err = fmt.Errorf("schedule %s job of account %q: %w", j.source, account, err)
				return nil, errors.Join(err, scheduler.Shutdown())
			}
		}
	}
	scheduler.Start()
	return scheduler, nil
}
