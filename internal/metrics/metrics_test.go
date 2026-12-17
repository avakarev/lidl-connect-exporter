package metrics_test

import (
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/rs/zerolog"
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

func TestMeterLastSuccess(t *testing.T) {
	r, reg := newRecorder(t)
	alice, bob := r.ForAccount("alice"), r.ForAccount("bob")
	alice.InitLastSuccess(metrics.SourceBalance)
	bob.InitLastSuccess(metrics.SourceBalance)
	alice.MeterLastSuccess(metrics.SourceBalance, time.Unix(1700000000, 500*int64(time.Millisecond)))
	// Initializing again doesn't reset a recorded success.
	alice.InitLastSuccess(metrics.SourceBalance)

	require.NoError(t, testutil.GatherAndCompare(reg, strings.NewReader(`
# HELP lidl_connect_last_success_timestamp_seconds Unix time of the last successful poll of the data source, 0 if it hasn't succeeded yet
# TYPE lidl_connect_last_success_timestamp_seconds gauge
lidl_connect_last_success_timestamp_seconds{account="alice",source="balance"} 1700000000.5
lidl_connect_last_success_timestamp_seconds{account="bob",source="balance"} 0
`), "lidl_connect_last_success_timestamp_seconds"))
}

func TestMeterPollInterval(t *testing.T) {
	r, reg := newRecorder(t)
	r.ForAccount("alice").MeterPollInterval(metrics.SourceConsumptions, 30*time.Minute)
	r.ForAccount("alice").MeterPollInterval(metrics.SourceTariff, 6*time.Hour)
	r.ForAccount("bob").MeterPollInterval(metrics.SourceConsumptions, 1500*time.Millisecond)

	require.NoError(t, testutil.GatherAndCompare(reg, strings.NewReader(`
# HELP lidl_connect_poll_interval_seconds Interval between polls of the data source in seconds
# TYPE lidl_connect_poll_interval_seconds gauge
lidl_connect_poll_interval_seconds{account="alice",source="consumptions"} 1800
lidl_connect_poll_interval_seconds{account="alice",source="tariff"} 21600
lidl_connect_poll_interval_seconds{account="bob",source="consumptions"} 1.5
`), "lidl_connect_poll_interval_seconds"))
}

func TestMeterBalance(t *testing.T) {
	r, reg := newRecorder(t)
	r.ForAccount("alice").MeterBalance(&lidlconnect.BalanceInfo{CurrentCustomer: lidlconnect.Customer{Balance: 701}})
	r.ForAccount("bob").MeterBalance(&lidlconnect.BalanceInfo{CurrentCustomer: lidlconnect.Customer{Balance: 1250}})

	require.NoError(t, testutil.GatherAndCompare(reg, strings.NewReader(`
# HELP lidl_connect_balance The state of the balance
# TYPE lidl_connect_balance gauge
lidl_connect_balance{account="alice"} 7.01
lidl_connect_balance{account="bob"} 12.5
`), "lidl_connect_balance"))
}

func TestMeterBookedTariffDropsPreviousTariff(t *testing.T) {
	r, reg := newRecorder(t)
	alice, bob := r.ForAccount("alice"), r.ForAccount("bob")
	alice.MeterBookedTariff(&lidlconnect.BookedTariff{Name: "Data S", BasicFee: 299})
	bob.MeterBookedTariff(&lidlconnect.BookedTariff{Name: "Data S", BasicFee: 299})
	alice.MeterBookedTariff(&lidlconnect.BookedTariff{Name: "Data M", BasicFee: 699})

	// Only alice's previous tariff is dropped; bob's series is untouched.
	require.NoError(t, testutil.GatherAndCompare(reg, strings.NewReader(`
# HELP lidl_connect_booked_tariff_fee Booked tariff fee
# TYPE lidl_connect_booked_tariff_fee gauge
lidl_connect_booked_tariff_fee{account="alice",name="Data M"} 6.99
lidl_connect_booked_tariff_fee{account="bob",name="Data S"} 2.99
`), "lidl_connect_booked_tariff_fee"))
}

func TestMeterConsumptions(t *testing.T) {
	r, reg := newRecorder(t)
	alice, bob := r.ForAccount("alice"), r.ForAccount("bob")
	alice.MeterConsumptions([]lidlconnect.ConsumptionsForUnit{
		{FormattedUnit: "MB", Type: "DATA", Consumed: 1, Left: 2, Max: 3},
	})
	bob.MeterConsumptions([]lidlconnect.ConsumptionsForUnit{
		{FormattedUnit: "MB", Type: "DATA", Consumed: 4, Left: 5, Max: 9},
	})
	alice.MeterConsumptions([]lidlconnect.ConsumptionsForUnit{{
		FormattedUnit:  "GB",
		Type:           "DATA",
		Consumed:       1.1,
		Left:           6.63,
		Max:            7.73,
		ExpirationDate: time.Now().Add(time.Hour).Format(time.RFC3339),
	}})

	// alice's MB series of the first update is gone; bob's MB series stays.
	require.NoError(t, testutil.GatherAndCompare(reg, strings.NewReader(`
# HELP lidl_connect_consumption_consumed Consumption consumed
# TYPE lidl_connect_consumption_consumed gauge
lidl_connect_consumption_consumed{account="alice",type="DATA",unit="GB"} 1.1
lidl_connect_consumption_consumed{account="bob",type="DATA",unit="MB"} 4
# HELP lidl_connect_consumption_left Consumption left
# TYPE lidl_connect_consumption_left gauge
lidl_connect_consumption_left{account="alice",type="DATA",unit="GB"} 6.63
lidl_connect_consumption_left{account="bob",type="DATA",unit="MB"} 5
# HELP lidl_connect_consumption_max Consumption max
# TYPE lidl_connect_consumption_max gauge
lidl_connect_consumption_max{account="alice",type="DATA",unit="GB"} 7.73
lidl_connect_consumption_max{account="bob",type="DATA",unit="MB"} 9
`), "lidl_connect_consumption_consumed", "lidl_connect_consumption_left", "lidl_connect_consumption_max"))

	expires, err := reg.Gather()
	require.NoError(t, err)
	for _, mf := range expires {
		if mf.GetName() != "lidl_connect_consumption_expires_in_sec" {
			continue
		}
		for _, m := range mf.GetMetric() {
			labels := make(map[string]string, len(m.GetLabel()))
			for _, l := range m.GetLabel() {
				labels[l.GetName()] = l.GetValue()
			}
			if labels["account"] == "alice" {
				require.InDelta(t, time.Hour.Seconds(), m.GetGauge().GetValue(), 5)
				return
			}
		}
	}
	t.Fatal("lidl_connect_consumption_expires_in_sec{account=\"alice\"} not gathered")
}

// Series which change between updates are replaced without a gap: a scrape during an update
// sees the old series, the new ones, or both, but never none.
func TestUpdatesHaveNoScrapeGap(t *testing.T) {
	// The updates below would flood the test output with debug logs.
	level := zerolog.GlobalLevel()
	zerolog.SetGlobalLevel(zerolog.InfoLevel)
	t.Cleanup(func() { zerolog.SetGlobalLevel(level) })

	r, reg := newRecorder(t)
	alice := r.ForAccount("alice")
	tariffs := []*lidlconnect.BookedTariff{{Name: "Data S", BasicFee: 299}, {Name: "Data M", BasicFee: 699}}
	consumptions := [][]lidlconnect.ConsumptionsForUnit{
		{{FormattedUnit: "MB", Type: "DATA", Max: 750}},
		{{FormattedUnit: "GB", Type: "DATA", Max: 7}},
	}
	alice.MeterBookedTariff(tariffs[0])
	alice.MeterConsumptions(consumptions[0])

	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := range 500 {
			alice.MeterBookedTariff(tariffs[i%2])
			alice.MeterConsumptions(consumptions[i%2])
		}
	}()
	t.Cleanup(func() { <-done })

	for {
		select {
		case <-done:
			return
		default:
		}
		n, err := testutil.GatherAndCount(reg, "lidl_connect_booked_tariff_fee")
		require.NoError(t, err)
		require.Positive(t, n, "tariff series missing during an update")
		n, err = testutil.GatherAndCount(reg, "lidl_connect_consumption_max")
		require.NoError(t, err)
		require.Positive(t, n, "consumption series missing during an update")
	}
}
