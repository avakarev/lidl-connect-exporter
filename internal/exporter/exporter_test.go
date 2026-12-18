package exporter_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jarcoal/httpmock"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/require"

	"github.com/avakarev/lidl-connect-exporter/internal/exporter"
	"github.com/avakarev/lidl-connect-exporter/internal/lidlconnect"
	"github.com/avakarev/lidl-connect-exporter/internal/metrics"
)

// Each account talks to its own host, so the mocks can tell their requests apart.
const (
	aliceHost = "alice.test.host"
	bobHost   = "bob.test.host"
)

// readFixture returns the content of a file in the lidlconnect test fixtures.
func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("..", "lidlconnect", "test", "fixtures", name)) // #nosec G304
	require.NoError(t, err)
	return body
}

// mockHealthyAccount makes every query against host succeed with its fixture.
// The queries share one endpoint, so each is matched by a field only its body contains.
func mockHealthyAccount(t *testing.T, host string) {
	t.Helper()
	url := "https://" + host + "/api/graphql"
	for field, fixture := range map[string]string{
		"currentCustomer":     "balance_info.json",
		"bookedTariff":        "booked_tariff.json",
		"consumptionsForUnit": "consumptions.json",
	} {
		httpmock.RegisterMatcherResponder(http.MethodPost, url,
			httpmock.BodyContainsString(field),
			httpmock.NewBytesResponder(http.StatusOK, readFixture(t, fixture)))
	}
}

// mockFailingAccount makes every query against host fail: the API asks to log in and rejects the credentials.
func mockFailingAccount(host string) {
	httpmock.RegisterResponder(http.MethodPost, "https://"+host+"/api/graphql",
		httpmock.NewStringResponder(http.StatusUnauthorized, "Unauthorized"))
	httpmock.RegisterResponder(http.MethodPost, "https://"+host+"/api/token",
		httpmock.NewStringResponder(http.StatusUnauthorized, "Unauthorized"))
}

// lastSuccess returns the gathered lidl_connect_last_success_timestamp_seconds values by account and source.
func lastSuccess(t *testing.T, reg *prometheus.Registry) map[string]map[string]float64 {
	t.Helper()
	families, err := reg.Gather()
	require.NoError(t, err)
	values := make(map[string]map[string]float64)
	for _, mf := range families {
		if mf.GetName() != "lidl_connect_last_success_timestamp_seconds" {
			continue
		}
		for _, m := range mf.GetMetric() {
			labels := make(map[string]string, len(m.GetLabel()))
			for _, l := range m.GetLabel() {
				labels[l.GetName()] = l.GetValue()
			}
			if values[labels["account"]] == nil {
				values[labels["account"]] = make(map[string]float64)
			}
			values[labels["account"]][labels["source"]] = m.GetGauge().GetValue()
		}
	}
	return values
}

func TestFailingAccountDoesNotAffectOthers(t *testing.T) {
	httpmock.Activate()
	t.Cleanup(httpmock.DeactivateAndReset)
	mockHealthyAccount(t, aliceHost)
	mockFailingAccount(bobHost)

	reg := prometheus.NewRegistry()
	recorder, err := metrics.NewRecorder(reg)
	require.NoError(t, err)

	// bob comes first, so a failure that stopped the remaining accounts would leave alice unrecorded.
	clients := []*lidlconnect.Client{
		lidlconnect.NewClient(&lidlconnect.Account{Name: "bob", Username: "0152", Password: "wrong"}, bobHost),
		lidlconnect.NewClient(&lidlconnect.Account{Name: "alice", Username: "0151", Password: "pwd"}, aliceHost),
	}
	scheduler, err := exporter.NewScheduler(clients, recorder)
	require.NoError(t, err)
	// Registered after httpmock's cleanup, so it runs first: no job outlives the mocks.
	t.Cleanup(func() { require.NoError(t, scheduler.Shutdown()) })

	// Every job runs once at start-up: alice's 3 jobs succeed, bob tries to log in once per job.
	start := time.Now()
	bobLogins := "POST https://" + bobHost + "/api/token"
	require.Eventually(t, func() bool {
		succeeded := 0
		for _, v := range lastSuccess(t, reg)["alice"] {
			if v > 0 {
				succeeded++
			}
		}
		return succeeded == 3 && httpmock.GetCallCountInfo()[bobLogins] == 3
	}, 5*time.Second, 10*time.Millisecond)

	// Both accounts export a last-success time per source: alice's is the time of the run,
	// bob's stays 0 so the failing account is visible.
	last := lastSuccess(t, reg)
	sources := []string{"balance", "consumptions", "tariff"}
	for _, source := range sources {
		require.InDelta(t, float64(start.Unix()), last["alice"][source], 5, "alice %s", source)
		require.Zero(t, last["bob"][source], "bob %s", source)
	}
	require.Len(t, last["alice"], len(sources))
	require.Len(t, last["bob"], len(sources))

	// The status records bob's failures and none for alice.
	for _, account := range recorder.Status() {
		for source, refresh := range map[string]metrics.Refresh{
			"balance":      account.Balance.Refresh,
			"tariff":       account.Tariff.Refresh,
			"consumptions": account.Consumptions.Refresh,
		} {
			if account.Name == "bob" {
				require.False(t, refresh.LastFailure.IsZero(), "bob %s", source)
			} else {
				require.True(t, refresh.LastFailure.IsZero(), "alice %s", source)
			}
		}
	}

	// Poll intervals are exported for every account and source, whether its polls succeed or not.
	require.NoError(t, testutil.GatherAndCompare(reg, strings.NewReader(`
# HELP lidl_connect_poll_interval_seconds Interval between polls of the data source in seconds
# TYPE lidl_connect_poll_interval_seconds gauge
lidl_connect_poll_interval_seconds{account="alice",source="balance"} 3600
lidl_connect_poll_interval_seconds{account="alice",source="consumptions"} 1800
lidl_connect_poll_interval_seconds{account="alice",source="tariff"} 21600
lidl_connect_poll_interval_seconds{account="bob",source="balance"} 3600
lidl_connect_poll_interval_seconds{account="bob",source="consumptions"} 1800
lidl_connect_poll_interval_seconds{account="bob",source="tariff"} 21600
`), "lidl_connect_poll_interval_seconds"))

	// alice's data series are all set; bob, whose jobs all failed, has none.
	require.NoError(t, testutil.GatherAndCompare(reg, strings.NewReader(`
# HELP lidl_connect_balance The state of the balance
# TYPE lidl_connect_balance gauge
lidl_connect_balance{account="alice"} 7.01
# HELP lidl_connect_booked_tariff_fee Booked tariff fee
# TYPE lidl_connect_booked_tariff_fee gauge
lidl_connect_booked_tariff_fee{account="alice",name="Data S"} 2.99
# HELP lidl_connect_consumption_consumed Consumption consumed
# TYPE lidl_connect_consumption_consumed gauge
lidl_connect_consumption_consumed{account="alice",type="DATA",unit="GB"} 1.05
# HELP lidl_connect_consumption_left Consumption left
# TYPE lidl_connect_consumption_left gauge
lidl_connect_consumption_left{account="alice",type="DATA",unit="GB"} 6.68
# HELP lidl_connect_consumption_max Consumption max
# TYPE lidl_connect_consumption_max gauge
lidl_connect_consumption_max{account="alice",type="DATA",unit="GB"} 7.73
`),
		"lidl_connect_balance",
		"lidl_connect_booked_tariff_fee",
		"lidl_connect_consumption_consumed",
		"lidl_connect_consumption_left",
		"lidl_connect_consumption_max",
	))
}

func TestShutdownCancelsRequestsInFlight(t *testing.T) {
	httpmock.Activate()
	t.Cleanup(httpmock.DeactivateAndReset)
	// The API never answers: only the scheduler cancelling the job's context ends the request.
	httpmock.RegisterResponder(http.MethodPost, "https://"+aliceHost+"/api/graphql", func(req *http.Request) (*http.Response, error) {
		<-req.Context().Done()
		return nil, req.Context().Err()
	})

	recorder, err := metrics.NewRecorder(prometheus.NewRegistry())
	require.NoError(t, err)
	client := lidlconnect.NewClient(&lidlconnect.Account{Name: "alice", Username: "0151", Password: "pwd"}, aliceHost)
	scheduler, err := exporter.NewScheduler([]*lidlconnect.Client{client}, recorder)
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		return httpmock.GetTotalCallCount() > 0
	}, 5*time.Second, 10*time.Millisecond)

	// Without cancellation, the request would block Shutdown until gocron's stop timeout (10s) and fail it.
	start := time.Now()
	require.NoError(t, scheduler.Shutdown())
	require.Less(t, time.Since(start), 5*time.Second)

	// A cancelled poll is no failure.
	for _, r := range []metrics.Refresh{
		recorder.Status()[0].Balance.Refresh,
		recorder.Status()[0].Tariff.Refresh,
		recorder.Status()[0].Consumptions.Refresh,
	} {
		require.True(t, r.LastFailure.IsZero())
	}
}
