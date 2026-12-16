// Package metrics defines the exported prometheus metrics and serves them over HTTP
package metrics

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/rs/zerolog/log"

	"github.com/avakarev/lidl-connect-exporter/internal/lidlconnect"
)

// Namespace is prometheus metrics namespace
const Namespace = "lidl_connect"

// centsPerEuro converts api amounts (cents) to euros
const centsPerEuro = 100

var (
	balance = prometheus.NewGauge(prometheus.GaugeOpts{
		Namespace: Namespace,
		Name:      "balance",
		Help:      "The state of the balance",
	})

	bookedTariff = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: Namespace,
		Name:      "booked_tariff_fee",
		Help:      "Booked tariff fee",
	}, []string{"name"})

	consumptionConsumed = newConsumptionGauge("consumption_consumed", "Consumption consumed")
	consumptionLeft     = newConsumptionGauge("consumption_left", "Consumption left")
	consumptionMax      = newConsumptionGauge("consumption_max", "Consumption max")
	consumptionExpires  = newConsumptionGauge("consumption_expires_in_sec", "Consumption expires in seconds")
)

func newConsumptionGauge(name, help string) *prometheus.GaugeVec {
	return prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: Namespace,
		Name:      name,
		Help:      help,
	}, []string{"unit", "type"})
}

func init() {
	prometheus.MustRegister(
		balance,
		bookedTariff,
		consumptionConsumed,
		consumptionLeft,
		consumptionMax,
		consumptionExpires,
	)
}

// MeterBalance records balance metrics
func MeterBalance(b *lidlconnect.BalanceInfo) {
	value := float64(b.CurrentCustomer.Balance) / centsPerEuro
	balance.Set(value)
	log.Debug().Float64("balance", value).Msg("balance metering")
}

// MeterBookedTariff records booked tariff metrics
func MeterBookedTariff(t *lidlconnect.BookedTariff) {
	value := float64(t.BasicFee) / centsPerEuro
	// drop series of a previously booked tariff
	bookedTariff.Reset()
	bookedTariff.WithLabelValues(t.Name).Set(value)
	log.Debug().Float64("fee", value).Str("name", t.Name).Msg("tariff metering")
}

// MeterConsumption records consumptions metrics
func MeterConsumption(consumptions []lidlconnect.ConsumptionsForUnit) {
	meterConsumption(consumptions, time.Now())
}

func meterConsumption(consumptions []lidlconnect.ConsumptionsForUnit, now time.Time) {
	// drop series of consumptions which are no longer reported
	for _, g := range []*prometheus.GaugeVec{consumptionConsumed, consumptionLeft, consumptionMax, consumptionExpires} {
		g.Reset()
	}
	for _, c := range consumptions {
		expiresIn := c.ExpiresIn(now).Seconds()
		consumptionConsumed.WithLabelValues(c.FormattedUnit, c.Type).Set(c.Consumed)
		consumptionLeft.WithLabelValues(c.FormattedUnit, c.Type).Set(c.Left)
		consumptionMax.WithLabelValues(c.FormattedUnit, c.Type).Set(c.Max)
		consumptionExpires.WithLabelValues(c.FormattedUnit, c.Type).Set(expiresIn)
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
