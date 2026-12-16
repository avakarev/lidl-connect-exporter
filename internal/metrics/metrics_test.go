package metrics_test

import (
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/require"

	"github.com/avakarev/lidl-connect-exporter/internal/lidlconnect"
	"github.com/avakarev/lidl-connect-exporter/internal/metrics"
)

func newRecorder(t *testing.T) (*metrics.Recorder, *prometheus.Registry) {
	t.Helper()
	reg := prometheus.NewRegistry()
	r, err := metrics.NewRecorder(reg)
	require.NoError(t, err)
	return r, reg
}

func TestNewRecorderRegistersOnce(t *testing.T) {
	_, reg := newRecorder(t)
	_, err := metrics.NewRecorder(reg)
	require.Error(t, err)
}

func TestMeterBalance(t *testing.T) {
	r, reg := newRecorder(t)
	r.MeterBalance(&lidlconnect.BalanceInfo{CurrentCustomer: lidlconnect.Customer{Balance: 701}})

	require.NoError(t, testutil.GatherAndCompare(reg, strings.NewReader(`
# HELP lidl_connect_balance The state of the balance
# TYPE lidl_connect_balance gauge
lidl_connect_balance 7.01
`), "lidl_connect_balance"))
}

func TestMeterBookedTariffDropsPreviousTariff(t *testing.T) {
	r, reg := newRecorder(t)
	r.MeterBookedTariff(&lidlconnect.BookedTariff{Name: "Data S", BasicFee: 299})
	r.MeterBookedTariff(&lidlconnect.BookedTariff{Name: "Data M", BasicFee: 699})

	require.NoError(t, testutil.GatherAndCompare(reg, strings.NewReader(`
# HELP lidl_connect_booked_tariff_fee Booked tariff fee
# TYPE lidl_connect_booked_tariff_fee gauge
lidl_connect_booked_tariff_fee{name="Data M"} 6.99
`), "lidl_connect_booked_tariff_fee"))
}

func TestMeterConsumptions(t *testing.T) {
	r, reg := newRecorder(t)
	r.MeterConsumptions([]lidlconnect.ConsumptionsForUnit{
		{FormattedUnit: "MB", Type: "DATA", Consumed: 1, Left: 2, Max: 3},
	})
	r.MeterConsumptions([]lidlconnect.ConsumptionsForUnit{{
		FormattedUnit:  "GB",
		Type:           "DATA",
		Consumed:       1.1,
		Left:           6.63,
		Max:            7.73,
		ExpirationDate: time.Now().Add(time.Hour).Format(time.RFC3339),
	}})

	// The MB series of the first update is gone.
	require.NoError(t, testutil.GatherAndCompare(reg, strings.NewReader(`
# HELP lidl_connect_consumption_consumed Consumption consumed
# TYPE lidl_connect_consumption_consumed gauge
lidl_connect_consumption_consumed{type="DATA",unit="GB"} 1.1
# HELP lidl_connect_consumption_left Consumption left
# TYPE lidl_connect_consumption_left gauge
lidl_connect_consumption_left{type="DATA",unit="GB"} 6.63
# HELP lidl_connect_consumption_max Consumption max
# TYPE lidl_connect_consumption_max gauge
lidl_connect_consumption_max{type="DATA",unit="GB"} 7.73
`), "lidl_connect_consumption_consumed", "lidl_connect_consumption_left", "lidl_connect_consumption_max"))

	expires, err := reg.Gather()
	require.NoError(t, err)
	for _, mf := range expires {
		if mf.GetName() != "lidl_connect_consumption_expires_in_sec" {
			continue
		}
		require.Len(t, mf.GetMetric(), 1)
		require.InDelta(t, time.Hour.Seconds(), mf.GetMetric()[0].GetGauge().GetValue(), 5)
		return
	}
	t.Fatal("lidl_connect_consumption_expires_in_sec not gathered")
}
