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

// centsPerEuro converts API amounts (cents) to euros.
const centsPerEuro = 100

// Recorder owns the exporter's gauges and records polled API data into them.
// Its methods are safe for concurrent use.
type Recorder struct {
	balance             prometheus.Gauge
	bookedTariff        *prometheus.GaugeVec
	consumptionConsumed *prometheus.GaugeVec
	consumptionLeft     *prometheus.GaugeVec
	consumptionMax      *prometheus.GaugeVec
	consumptionExpires  *prometheus.GaugeVec
}

// NewRecorder creates the gauges and registers them with reg.
func NewRecorder(reg prometheus.Registerer) (*Recorder, error) {
	r := &Recorder{
		balance: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: namespace,
			Name:      "balance",
			Help:      "The state of the balance",
		}),
		bookedTariff: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Namespace: namespace,
			Name:      "booked_tariff_fee",
			Help:      "Booked tariff fee",
		}, []string{"name"}),
		consumptionConsumed: newConsumptionGauge("consumption_consumed", "Consumption consumed"),
		consumptionLeft:     newConsumptionGauge("consumption_left", "Consumption left"),
		consumptionMax:      newConsumptionGauge("consumption_max", "Consumption max"),
		consumptionExpires:  newConsumptionGauge("consumption_expires_in_sec", "Consumption expires in seconds"),
	}
	for _, c := range []prometheus.Collector{
		r.balance,
		r.bookedTariff,
		r.consumptionConsumed,
		r.consumptionLeft,
		r.consumptionMax,
		r.consumptionExpires,
	} {
		if err := reg.Register(c); err != nil {
			return nil, fmt.Errorf("register metric: %w", err)
		}
	}
	return r, nil
}

// newConsumptionGauge returns a gauge labelled by consumption unit and type.
func newConsumptionGauge(name, help string) *prometheus.GaugeVec {
	return prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: namespace,
		Name:      name,
		Help:      help,
	}, []string{"unit", "type"})
}

// MeterBalance sets the balance gauge, in euros.
func (r *Recorder) MeterBalance(b *lidlconnect.BalanceInfo) {
	value := float64(b.CurrentCustomer.Balance) / centsPerEuro
	r.balance.Set(value)
	log.Debug().Float64("balance", value).Msg("balance metering")
}

// MeterBookedTariff sets the fee of the booked tariff, in euros, and drops any previous tariff's series.
func (r *Recorder) MeterBookedTariff(t *lidlconnect.BookedTariff) {
	value := float64(t.BasicFee) / centsPerEuro
	// drop series of a previously booked tariff
	r.bookedTariff.Reset()
	r.bookedTariff.WithLabelValues(t.Name).Set(value)
	log.Debug().Float64("fee", value).Str("name", t.Name).Msg("tariff metering")
}

// MeterConsumptions replaces the consumption gauges with the given consumptions.
func (r *Recorder) MeterConsumptions(consumptions []lidlconnect.ConsumptionsForUnit) {
	now := time.Now()
	// drop series of consumptions which are no longer reported
	for _, g := range []*prometheus.GaugeVec{r.consumptionConsumed, r.consumptionLeft, r.consumptionMax, r.consumptionExpires} {
		g.Reset()
	}
	for _, c := range consumptions {
		expiresIn := c.ExpiresIn(now).Seconds()
		r.consumptionConsumed.WithLabelValues(c.FormattedUnit, c.Type).Set(c.Consumed)
		r.consumptionLeft.WithLabelValues(c.FormattedUnit, c.Type).Set(c.Left)
		r.consumptionMax.WithLabelValues(c.FormattedUnit, c.Type).Set(c.Max)
		r.consumptionExpires.WithLabelValues(c.FormattedUnit, c.Type).Set(expiresIn)
		log.Debug().
			Float64("consumed", c.Consumed).
			Float64("left", c.Left).
			Float64("max", c.Max).
			Float64("expires", expiresIn).
			Str("unit", c.FormattedUnit).
			Str("type", c.Type).
			Msg("consumptions metering")
	}
}
