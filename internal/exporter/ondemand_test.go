package exporter_test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"sync"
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

// newOnDemand returns an on-demand refresher for alice (healthy) and bob (failing), and its recorder.
func newOnDemand(t *testing.T) (*exporter.OnDemand, *metrics.Recorder, *prometheus.Registry) {
	t.Helper()
	httpmock.Activate()
	t.Cleanup(httpmock.DeactivateAndReset)
	mockHealthyAccount(t, aliceHost)
	mockFailingAccount(bobHost)

	reg := prometheus.NewRegistry()
	recorder, err := metrics.NewRecorder(reg)
	require.NoError(t, err)
	clients := []*lidlconnect.Client{
		lidlconnect.NewClient(&lidlconnect.Account{Name: "alice", Username: "0151", Password: "pwd"}, aliceHost),
		lidlconnect.NewClient(&lidlconnect.Account{Name: "bob", Username: "0152", Password: "wrong"}, bobHost),
	}
	return exporter.NewOnDemand(clients, recorder), recorder, reg
}

// refreshes returns the sources' refresh states of the named account.
func refreshes(t *testing.T, recorder *metrics.Recorder, account string) map[string]metrics.Refresh {
	t.Helper()
	for _, a := range recorder.Status() {
		if a.Name == account {
			return map[string]metrics.Refresh{
				"balance":      a.Balance.Refresh,
				"tariff":       a.Tariff.Refresh,
				"consumptions": a.Consumptions.Refresh,
			}
		}
	}
	t.Fatalf("account %q not in status", account)
	return nil
}

// callsTo returns how many requests the mocks got for method and url, whichever responder (matcher) answered them.
func callsTo(method, url string) int {
	key := method + " " + url
	n := 0
	for k, c := range httpmock.GetCallCountInfo() {
		// Responders with a matcher are counted under the key followed by the matcher's name.
		if k == key || strings.HasPrefix(k, key+" ") {
			n += c
		}
	}
	return n
}

func TestOnDemandFetchesNothingUpFront(t *testing.T) {
	_, _, reg := newOnDemand(t)
	require.Zero(t, httpmock.GetTotalCallCount())

	// The max age is exported as the poll interval, and the last-success series exist at 0.
	n, err := testutil.GatherAndCount(reg, "lidl_connect_last_success_timestamp_seconds")
	require.NoError(t, err)
	require.Equal(t, 6, n)
	families, err := reg.Gather()
	require.NoError(t, err)
	for _, mf := range families {
		if mf.GetName() != "lidl_connect_poll_interval_seconds" {
			continue
		}
		require.Len(t, mf.GetMetric(), 6)
		for _, m := range mf.GetMetric() {
			require.InDelta(t, (5 * time.Minute).Seconds(), m.GetGauge().GetValue(), 0)
		}
	}
}

func TestOnDemandRefreshesStaleSourcesOnly(t *testing.T) {
	od, recorder, _ := newOnDemand(t)
	aliceQueries := func() int { return callsTo(http.MethodPost, "https://"+aliceHost+"/api/graphql") }
	bobLogins := func() int { return callsTo(http.MethodPost, "https://"+bobHost+"/api/token") }

	od.Refresh(t.Context())
	require.Equal(t, 3, aliceQueries())
	require.Equal(t, 3, bobLogins(), "bob tries to log in once per source")
	for source, r := range refreshes(t, recorder, "alice") {
		require.False(t, r.LastSuccess.IsZero(), "alice %s", source)
		require.True(t, r.LastFailure.IsZero(), "alice %s", source)
	}
	for source, r := range refreshes(t, recorder, "bob") {
		require.True(t, r.LastSuccess.IsZero(), "bob %s", source)
		require.False(t, r.LastFailure.IsZero(), "bob %s", source)
	}
	require.NotNil(t, recorder.Status()[0].Balance.Data)

	// Within the max age nothing is fetched again: neither alice's fresh data nor bob's failed sources.
	total := httpmock.GetTotalCallCount()
	od.Refresh(t.Context())
	require.Equal(t, total, httpmock.GetTotalCallCount())

	// Once the max age has passed, every source is fetched again.
	exporter.SetMaxAge(od, 0)
	od.Refresh(t.Context())
	require.Equal(t, 6, aliceQueries())
	require.Equal(t, 6, bobLogins())
}

func TestOnDemandConcurrentRefreshesFetchOnce(t *testing.T) {
	od, _, _ := newOnDemand(t)

	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() { od.Refresh(t.Context()) })
	}
	wg.Wait()

	require.Equal(t, 3, callsTo(http.MethodPost, "https://"+aliceHost+"/api/graphql"))
	require.Equal(t, 3, callsTo(http.MethodPost, "https://"+bobHost+"/api/token"))
}

func TestOnDemandContextEnd(t *testing.T) {
	for name, tt := range map[string]struct {
		ctx func(t *testing.T) context.Context
		// wantFailed are the sources recorded as failed. The others are neither attempted nor recorded,
		// so the next refresh fetches them.
		wantFailed []string
	}{
		"cancelled (shutdown) attempts nothing": {
			ctx: func(t *testing.T) context.Context {
				ctx, cancel := context.WithCancel(t.Context())
				cancel()
				return ctx
			},
		},
		"past the deadline fails the source in flight only": {
			ctx: func(t *testing.T) context.Context {
				ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
				t.Cleanup(cancel)
				return ctx
			},
			// The first job; the deadline passes while it waits for the API.
			wantFailed: []string{"consumptions"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			od, recorder, _ := newOnDemand(t)
			aliceQueries := func() int { return callsTo(http.MethodPost, "https://"+aliceHost+"/api/graphql") }
			// The API never answers: only the context ends the requests.
			httpmock.Reset()
			httpmock.RegisterResponder(http.MethodPost, "https://"+aliceHost+"/api/graphql", func(req *http.Request) (*http.Response, error) {
				<-req.Context().Done()
				return nil, req.Context().Err()
			})

			od.Refresh(tt.ctx(t))
			require.Equal(t, len(tt.wantFailed), aliceQueries(), "only the source in flight is attempted")
			for source, r := range refreshes(t, recorder, "alice") {
				require.True(t, r.LastSuccess.IsZero(), source)
				require.Equal(t, slices.Contains(tt.wantFailed, source), !r.LastFailure.IsZero(), source)
			}

			// The API recovers: the next refresh fetches the sources that weren't attempted,
			// but not the failed ones, whose attempt is within the max age.
			httpmock.Reset()
			mockHealthyAccount(t, aliceHost)
			od.Refresh(t.Context())
			require.Equal(t, 3-len(tt.wantFailed), aliceQueries())
			for source, r := range refreshes(t, recorder, "alice") {
				failed := slices.Contains(tt.wantFailed, source)
				require.Equal(t, failed, r.LastSuccess.IsZero(), source)
				require.Equal(t, failed, !r.LastFailure.IsZero(), source)
			}
		})
	}
}
