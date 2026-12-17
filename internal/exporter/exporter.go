// Package exporter polls the LIDL Connect API on a schedule and records the results as metrics.
package exporter

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/go-co-op/gocron/v2"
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
// Each successful job updates the last-success time of its account and source; a failed one only logs.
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
				if err := j.run(ctx); err != nil {
					if ctx.Err() != nil {
						logger.Debug().Err(err).Str("source", string(j.source)).Msg("poll cancelled")
						return
					}
					logger.Error().Err(err).Str("source", string(j.source)).Send()
					return
				}
				rec.MeterLastSuccess(j.source, time.Now())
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
