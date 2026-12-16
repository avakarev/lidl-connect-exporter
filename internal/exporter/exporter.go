// Package exporter polls the lidl-connect api on a schedule and records the results as metrics
package exporter

import (
	"fmt"
	"time"

	"github.com/avakarev/go-util/timeutil"
	"github.com/go-co-op/gocron/v2"
	"github.com/rs/zerolog/log"

	"github.com/avakarev/lidl-connect-exporter/internal/lidlconnect"
	"github.com/avakarev/lidl-connect-exporter/internal/metrics"
)

// Polling intervals per data source
const (
	consumptionsInterval = 5 * time.Minute
	balanceInterval      = 30 * time.Minute
	tariffInterval       = time.Hour
)

// job is a named unit of polling work
type job struct {
	name     string
	interval time.Duration
	run      func() error
}

func jobs(client *lidlconnect.Client, recorder *metrics.Recorder) []job {
	return []job{
		{"consumptions", consumptionsInterval, func() error {
			v, err := client.GetConsumptions()
			if err != nil {
				return err
			}
			recorder.MeterConsumptions(v)
			return nil
		}},
		{"balance", balanceInterval, func() error {
			v, err := client.GetBalanceInfo()
			if err != nil {
				return err
			}
			recorder.MeterBalance(v)
			return nil
		}},
		{"tariff", tariffInterval, func() error {
			v, err := client.GetBookedTariff()
			if err != nil {
				return err
			}
			recorder.MeterBookedTariff(v)
			return nil
		}},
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
			return nil, fmt.Errorf("schedule %s job: %w", j.name, err)
		}
	}
	scheduler.Start()
	return scheduler, nil
}
