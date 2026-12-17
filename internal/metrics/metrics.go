// Package metrics defines the exported Prometheus metrics and serves them over HTTP.
package metrics

import (
	"fmt"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/rs/zerolog/log"

	"github.com/avakarev/lidl-connect-exporter/internal/lidlconnect"
)

// namespace prefixes every metric name.
const namespace = "lidl_connect"

// accountLabel is set on every metric to the account name. Credentials are never used as labels.
const accountLabel = "account"

// centsPerEuro converts API amounts (cents) to euros.
const centsPerEuro = 100

// consumptionLabels follow the account label on every consumption gauge.
var consumptionLabels = []string{"unit", "type"}

// Source is a polled data source of an account. It is exported as the source label
// of lidl_connect_last_success_timestamp_seconds, so its values are part of the metrics API.
type Source string

// The data sources the exporter polls.
const (
	SourceConsumptions Source = "consumptions"
	SourceBalance      Source = "balance"
	SourceTariff       Source = "tariff"
)

// Recorder owns the exporter's gauges. Data is recorded per account via ForAccount.
// Its methods are safe for concurrent use.
type Recorder struct {
	balance             *prometheus.GaugeVec
	bookedTariff        *prometheus.GaugeVec
	consumptionConsumed *prometheus.GaugeVec
	consumptionLeft     *prometheus.GaugeVec
	consumptionMax      *prometheus.GaugeVec
	consumptionExpires  *prometheus.GaugeVec
	lastSuccess         *prometheus.GaugeVec
	pollInterval        *prometheus.GaugeVec

	// Gauges whose extra labels come from upstream, so their series come and go.
	tariffs      *seriesGroup
	consumptions *seriesGroup
}

// NewRecorder creates the gauges and registers them with reg.
func NewRecorder(reg prometheus.Registerer) (*Recorder, error) {
	r := &Recorder{
		balance:             newGauge("balance", "The state of the balance"),
		bookedTariff:        newGauge("booked_tariff_fee", "Booked tariff fee", "name"),
		consumptionConsumed: newGauge("consumption_consumed", "Consumption consumed", consumptionLabels...),
		consumptionLeft:     newGauge("consumption_left", "Consumption left", consumptionLabels...),
		consumptionMax:      newGauge("consumption_max", "Consumption max", consumptionLabels...),
		consumptionExpires:  newGauge("consumption_expires_in_sec", "Consumption expires in seconds", consumptionLabels...),
		// Labelled "source", not "job": Prometheus sets its own job label on scrape.
		lastSuccess: newGauge("last_success_timestamp_seconds",
			"Unix time of the last successful poll of the data source, 0 if it hasn't succeeded yet", "source"),
		// Same labels as lastSuccess, so staleness alerts can compare the two series one-to-one.
		pollInterval: newGauge("poll_interval_seconds", "Interval between polls of the data source in seconds", "source"),
	}
	r.tariffs = newSeriesGroup(r.bookedTariff)
	// MeterConsumptions sets the values in this order.
	r.consumptions = newSeriesGroup(r.consumptionConsumed, r.consumptionLeft, r.consumptionMax, r.consumptionExpires)

	for _, c := range []prometheus.Collector{
		r.balance,
		r.bookedTariff,
		r.consumptionConsumed,
		r.consumptionLeft,
		r.consumptionMax,
		r.consumptionExpires,
		r.lastSuccess,
		r.pollInterval,
	} {
		if err := reg.Register(c); err != nil {
			return nil, fmt.Errorf("register metric: %w", err)
		}
	}
	return r, nil
}

// newGauge returns a gauge labelled by account, followed by the given labels.
func newGauge(name, help string, labels ...string) *prometheus.GaugeVec {
	return prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: namespace,
		Name:      name,
		Help:      help,
	}, append([]string{accountLabel}, labels...))
}

// ForAccount returns a recorder which records into the series of the named account.
func (r *Recorder) ForAccount(name string) *AccountRecorder {
	return &AccountRecorder{r: r, name: name}
}

// AccountRecorder records polled API data of one account. It only touches that account's series.
// Its methods are safe for concurrent use.
type AccountRecorder struct {
	r    *Recorder
	name string
}

// InitLastSuccess exports the last-success series of source at 0 unless it already exists,
// so a source that never succeeds (e.g. wrong password) is visible instead of missing.
func (a *AccountRecorder) InitLastSuccess(source Source) {
	a.r.lastSuccess.WithLabelValues(a.name, string(source)).Add(0)
}

// MeterLastSuccess sets the time of the last successful poll of source.
func (a *AccountRecorder) MeterLastSuccess(source Source, t time.Time) {
	a.r.lastSuccess.WithLabelValues(a.name, string(source)).Set(float64(t.UnixNano()) / float64(time.Second))
}

// MeterPollInterval sets the interval between polls of source.
func (a *AccountRecorder) MeterPollInterval(source Source, interval time.Duration) {
	a.r.pollInterval.WithLabelValues(a.name, string(source)).Set(interval.Seconds())
}

// MeterBalance sets the balance gauge, in euros.
func (a *AccountRecorder) MeterBalance(b *lidlconnect.BalanceInfo) {
	value := float64(b.CurrentCustomer.Balance) / centsPerEuro
	a.r.balance.WithLabelValues(a.name).Set(value)
	log.Debug().Str("account", a.name).Float64("balance", value).Msg("balance metering")
}

// MeterBookedTariff sets the fee of the booked tariff, in euros, and drops any previous tariff's series.
func (a *AccountRecorder) MeterBookedTariff(t *lidlconnect.BookedTariff) {
	value := float64(t.BasicFee) / centsPerEuro
	a.r.tariffs.update(a.name, func(set setSeries) {
		set([]string{t.Name}, value)
	})
	log.Debug().Str("account", a.name).Float64("fee", value).Str("name", t.Name).Msg("tariff metering")
}

// MeterConsumptions replaces the consumption gauges with the given consumptions,
// dropping the series of consumptions which are no longer reported.
func (a *AccountRecorder) MeterConsumptions(consumptions []lidlconnect.ConsumptionsForUnit) {
	now := time.Now()
	a.r.consumptions.update(a.name, func(set setSeries) {
		for _, c := range consumptions {
			expiresIn := c.ExpiresIn(now).Seconds()
			// In the order of the gauges of the group: consumed, left, max, expires.
			set([]string{c.FormattedUnit, c.Type}, c.Consumed, c.Left, c.Max, expiresIn)
			log.Debug().
				Str("account", a.name).
				Float64("consumed", c.Consumed).
				Float64("left", c.Left).
				Float64("max", c.Max).
				Float64("expires", expiresIn).
				Str("unit", c.FormattedUnit).
				Str("type", c.Type).
				Msg("consumptions metering")
		}
	})
}
