// Package exporter polls the LIDL Connect API on a schedule and records the results as metrics.
package exporter

import (
	"errors"
	"fmt"
	"time"

	"github.com/avakarev/go-util/timeutil"
	"github.com/go-co-op/gocron/v2"
	"github.com/rs/zerolog/log"

	"github.com/avakarev/lidl-connect-exporter/internal/lidlconnect"
	"github.com/avakarev/lidl-connect-exporter/internal/metrics"
)

// Polling intervals per data source.
const (
	consumptionsInterval = 5 * time.Minute
	balanceInterval      = 30 * time.Minute
	tariffInterval       = time.Hour
)

// job is a named unit of polling work.
type job struct {
	name     string
	interval time.Duration
	run      func() error
}

// poll returns a job body which fetches a value and, on success, records it.
// On error nothing is recorded, so the gauges keep their last values.
func poll[T any](fetch func() (T, error), record func(T)) func() error {
	return func() error {
		v, err := fetch()
		if err != nil {
			return err
		}
		record(v)
		return nil
	}
}

// jobs pairs each client query with the Recorder method that records its result.
func jobs(client *lidlconnect.Client, recorder *metrics.Recorder) []job {
	return []job{
		{"consumptions", consumptionsInterval, poll(client.GetConsumptions, recorder.MeterConsumptions)},
		{"balance", balanceInterval, poll(client.GetBalanceInfo, recorder.MeterBalance)},
		{"tariff", tariffInterval, poll(client.GetBookedTariff, recorder.MeterBookedTariff)},
	}
}

// NewScheduler returns a started scheduler which keeps the metrics up to date.
// Every job runs once immediately, so metrics are populated without waiting for the first interval.
// The caller is responsible for calling Shutdown on the result.
func NewScheduler(client *lidlconnect.Client, recorder *metrics.Recorder) (gocron.Scheduler, error) {
	scheduler, err := gocron.NewScheduler(gocron.WithLocation(timeutil.Location))
	if err != nil {
		return nil, fmt.Errorf("new scheduler: %w", err)
	}
	for _, j := range jobs(client, recorder) {
		task := gocron.NewTask(func() {
			if err := j.run(); err != nil {
				log.Error().Err(err).Str("job", j.name).Send()
			}
		})
		if _, err := scheduler.NewJob(gocron.DurationJob(j.interval), task, gocron.WithStartAt(gocron.WithStartImmediately())); err != nil {
			err = fmt.Errorf("schedule %s job: %w", j.name, err)
			return nil, errors.Join(err, scheduler.Shutdown())
		}
	}
	scheduler.Start()
	return scheduler, nil
}
