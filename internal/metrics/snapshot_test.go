package metrics_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/avakarev/lidl-connect-exporter/internal/lidlconnect"
	"github.com/avakarev/lidl-connect-exporter/internal/metrics"
)

func TestStatus(t *testing.T) {
	r, _ := newRecorder(t)
	require.Empty(t, r.Status())

	// Accounts are listed in the order of their first ForAccount call, not by name.
	bob, alice := r.ForAccount("bob"), r.ForAccount("alice")
	// Another call for a known name adds no account: the result below lists alice once.
	r.ForAccount("alice").MeterBalance(&lidlconnect.BalanceInfo{CurrentCustomer: lidlconnect.Customer{Balance: 100}})

	success := time.Unix(1700000000, 0)
	failure := success.Add(time.Minute)
	for _, rec := range []*metrics.AccountRecorder{alice, bob} {
		rec.MeterPollInterval(metrics.SourceBalance, time.Hour)
		rec.MeterPollInterval(metrics.SourceTariff, 6*time.Hour)
		rec.MeterPollInterval(metrics.SourceConsumptions, 30*time.Minute)
	}
	alice.MeterBalance(&lidlconnect.BalanceInfo{CurrentCustomer: lidlconnect.Customer{Balance: 701}})
	alice.MeterLastSuccess(metrics.SourceBalance, success)
	alice.MeterBookedTariff(&lidlconnect.BookedTariff{Name: "Data S", BasicFee: 299})
	alice.MeterLastSuccess(metrics.SourceTariff, success)
	alice.MeterConsumptions([]lidlconnect.ConsumptionsForUnit{
		{FormattedUnit: "MB", Type: "DATA", Consumed: 1, Left: 2, Max: 3},
	})
	alice.MeterConsumptions([]lidlconnect.ConsumptionsForUnit{{
		FormattedUnit:  "GB",
		Type:           "DATA",
		Consumed:       1.05,
		Left:           6.68,
		Max:            7.73,
		ExpirationDate: "2027-01-02T00:00:00+01:00",
	}})
	alice.MeterLastSuccess(metrics.SourceConsumptions, success)
	// A failure after a success keeps the data.
	alice.MeterLastFailure(metrics.SourceBalance, failure)
	bob.MeterLastFailure(metrics.SourceBalance, failure)

	expiresAt, err := time.Parse(time.RFC3339, "2027-01-02T00:00:00+01:00")
	require.NoError(t, err)
	require.Equal(t, []metrics.AccountStatus{
		{
			Name: "bob",
			Balance: metrics.SourceStatus[metrics.Balance]{
				Refresh: metrics.Refresh{Interval: time.Hour, LastFailure: failure},
			},
			Tariff:       metrics.SourceStatus[metrics.Tariff]{Refresh: metrics.Refresh{Interval: 6 * time.Hour}},
			Consumptions: metrics.SourceStatus[[]metrics.Consumption]{Refresh: metrics.Refresh{Interval: 30 * time.Minute}},
		},
		{
			Name: "alice",
			Balance: metrics.SourceStatus[metrics.Balance]{
				Refresh: metrics.Refresh{Interval: time.Hour, LastSuccess: success, LastFailure: failure},
				Data:    &metrics.Balance{AmountCents: 701},
			},
			Tariff: metrics.SourceStatus[metrics.Tariff]{
				Refresh: metrics.Refresh{Interval: 6 * time.Hour, LastSuccess: success},
				Data:    &metrics.Tariff{Name: "Data S", FeeCents: 299},
			},
			// The MB consumption of the first update is gone.
			Consumptions: metrics.SourceStatus[[]metrics.Consumption]{
				Refresh: metrics.Refresh{Interval: 30 * time.Minute, LastSuccess: success},
				Data: &[]metrics.Consumption{{
					Type: "DATA", Unit: "GB", Consumed: 1.05, Left: 6.68, Max: 7.73, ExpiresAt: expiresAt,
				}},
			},
		},
	}, r.Status())
}

func TestStatusEmptyConsumptionsAreData(t *testing.T) {
	r, _ := newRecorder(t)
	r.ForAccount("alice").MeterConsumptions(nil)

	data := r.Status()[0].Consumptions.Data
	require.NotNil(t, data, "a poll without consumptions is data, unlike no poll yet")
	require.Empty(t, *data)
}

func TestStatusReturnsCopy(t *testing.T) {
	r, _ := newRecorder(t)
	alice := r.ForAccount("alice")
	alice.MeterBalance(&lidlconnect.BalanceInfo{CurrentCustomer: lidlconnect.Customer{Balance: 701}})
	alice.MeterBookedTariff(&lidlconnect.BookedTariff{Name: "Data S", BasicFee: 299})
	alice.MeterConsumptions([]lidlconnect.ConsumptionsForUnit{{FormattedUnit: "GB", Type: "DATA", Max: 7}})

	status := r.Status()
	status[0].Name = "mallory"
	status[0].Balance.Data.AmountCents = 0
	status[0].Tariff.Data.Name = "changed"
	(*status[0].Consumptions.Data)[0].Max = 0

	again := r.Status()[0]
	require.Equal(t, "alice", again.Name)
	require.Equal(t, int64(701), again.Balance.Data.AmountCents)
	require.Equal(t, "Data S", again.Tariff.Data.Name)
	require.InDelta(t, 7.0, (*again.Consumptions.Data)[0].Max, 0)
}
