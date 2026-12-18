package web_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	"github.com/avakarev/lidl-connect-exporter/internal/lidlconnect"
	"github.com/avakarev/lidl-connect-exporter/internal/metrics"
	"github.com/avakarev/lidl-connect-exporter/internal/web"
)

var (
	success = time.Unix(1700000000, 0)
	failure = success.Add(time.Minute)
)

// rfc3339 formats t as the status API does.
func rfc3339(t time.Time) string {
	return t.Local().Format(time.RFC3339)
}

// newRecorder returns a recorder with three accounts: alice is ok, bob is failing, carol is pending.
func newRecorder(t *testing.T) *metrics.Recorder {
	t.Helper()
	r, err := metrics.NewRecorder(prometheus.NewRegistry())
	require.NoError(t, err)
	alice, bob, carol := r.ForAccount("alice"), r.ForAccount("bob"), r.ForAccount("carol")
	for _, rec := range []*metrics.AccountRecorder{alice, bob, carol} {
		rec.MeterPollInterval(metrics.SourceBalance, time.Hour)
		rec.MeterPollInterval(metrics.SourceTariff, 6*time.Hour)
		rec.MeterPollInterval(metrics.SourceConsumptions, 30*time.Minute)
	}

	alice.MeterBalance(&lidlconnect.BalanceInfo{CurrentCustomer: lidlconnect.Customer{Balance: 701}})
	alice.MeterBookedTariff(&lidlconnect.BookedTariff{Name: "<script>alert(1)</script>", BasicFee: 299})
	alice.MeterConsumptions([]lidlconnect.ConsumptionsForUnit{{
		FormattedUnit:  "GB",
		Type:           "DATA",
		Consumed:       1.05,
		Left:           6.68,
		Max:            7.73,
		ExpirationDate: "2027-01-02T00:00:00+01:00",
	}, {
		FormattedUnit:  "MIN",
		Type:           "VOICE",
		Max:            100,
		ExpirationDate: "unparsable",
	}})
	for _, source := range []metrics.Source{metrics.SourceBalance, metrics.SourceTariff, metrics.SourceConsumptions} {
		alice.MeterLastSuccess(source, success)
		bob.MeterLastFailure(source, failure)
	}
	return r
}

func get(t *testing.T, handler http.Handler, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, httptest.NewRequestWithContext(t.Context(), method, path, nil))
	return rr
}

func newHandler(t *testing.T, opts web.Options) http.Handler {
	t.Helper()
	handler, err := web.NewHandler(t.Context(), opts)
	require.NoError(t, err)
	return handler
}

func noStatus() []metrics.AccountStatus { return nil }

func noRefresh(context.Context) {}

func TestStatusJSON(t *testing.T) {
	pending := `{"interval_seconds": %d, "last_success": null, "last_failure": null}`
	failing := `{"interval_seconds": %d, "last_success": null, "last_failure": %q}`
	ok := `{"interval_seconds": %d, "last_success": %q, "last_failure": null}`

	for _, tt := range []struct {
		name string
		opts web.Options
		// want is the expected body without generated_at, which is the time of the request.
		want string
	}{
		{
			name: "ok, failing and pending accounts",
			opts: web.Options{Mode: web.ModePoll, Status: newRecorder(t).Status},
			want: `{
		"mode": "poll",
		"accounts": [
			{
				"name": "alice",
				"balance": {"refresh": ` + fmt.Sprintf(ok, 3600, rfc3339(success)) + `, "data": {"amount_cents": 701}},
				"tariff": {"refresh": ` + fmt.Sprintf(ok, 21600, rfc3339(success)) + `, "data": {"name": "<script>alert(1)</script>", "fee_cents": 299}},
				"consumptions": {"refresh": ` + fmt.Sprintf(ok, 1800, rfc3339(success)) + `, "data": [
					{"type": "DATA", "unit": "GB", "consumed": 1.05, "left": 6.68, "max": 7.73, "expires_at": "` + rfc3339(time.Date(2027, 1, 2, 0, 0, 0, 0, time.FixedZone("", 3600))) + `"},
					{"type": "VOICE", "unit": "MIN", "consumed": 0, "left": 0, "max": 100, "expires_at": null}
				]}
			},
			{
				"name": "bob",
				"balance": {"refresh": ` + fmt.Sprintf(failing, 3600, rfc3339(failure)) + `, "data": null},
				"tariff": {"refresh": ` + fmt.Sprintf(failing, 21600, rfc3339(failure)) + `, "data": null},
				"consumptions": {"refresh": ` + fmt.Sprintf(failing, 1800, rfc3339(failure)) + `, "data": null}
			},
			{
				"name": "carol",
				"balance": {"refresh": ` + fmt.Sprintf(pending, 3600) + `, "data": null},
				"tariff": {"refresh": ` + fmt.Sprintf(pending, 21600) + `, "data": null},
				"consumptions": {"refresh": ` + fmt.Sprintf(pending, 1800) + `, "data": null}
			}
		]
	}`,
		},
		{
			name: "no accounts encode as []",
			opts: web.Options{Mode: web.ModePoll, Status: noStatus},
			want: `{"mode": "poll", "accounts": []}`,
		},
		{
			name: "on-demand mode",
			opts: web.Options{Mode: web.ModeOnDemand, Status: noStatus, Refresh: noRefresh},
			want: `{"mode": "on_demand", "accounts": []}`,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rr := get(t, newHandler(t, tt.opts), http.MethodGet, "/api/v1/status")

			require.Equal(t, http.StatusOK, rr.Code)
			require.Equal(t, "application/json", rr.Header().Get("Content-Type"))
			require.Equal(t, "no-store", rr.Header().Get("Cache-Control"))

			// generated_at is the time of the request: check it parses, then compare the rest.
			var body map[string]any
			require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
			generatedAt, err := time.Parse(time.RFC3339, body["generated_at"].(string))
			require.NoError(t, err)
			require.WithinDuration(t, time.Now(), generatedAt, 5*time.Second)
			delete(body, "generated_at")
			got, err := json.Marshal(body)
			require.NoError(t, err)
			require.JSONEq(t, tt.want, string(got))
		})
	}
}

func TestRefreshBeforeStatus(t *testing.T) {
	for _, tt := range []struct {
		name          string
		mode          web.Mode
		path          string
		wantRefreshes int
	}{
		{"status in on-demand mode", web.ModeOnDemand, "/api/v1/status", 1},
		{"page in on-demand mode", web.ModeOnDemand, "/", 1},
		{"status in poll mode", web.ModePoll, "/api/v1/status", 0},
		{"page in poll mode", web.ModePoll, "/", 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			appCtx, stop := context.WithCancel(t.Context())
			defer stop()
			refreshes := 0
			handler, err := web.NewHandler(appCtx, web.Options{
				Mode:   tt.mode,
				Status: newRecorder(t).Status,
				Refresh: func(ctx context.Context) {
					refreshes++
					_, hasDeadline := ctx.Deadline()
					require.True(t, hasDeadline, "a refresh is bounded")
					// The refresh lives as long as the application, not the request.
					stop()
					require.Error(t, ctx.Err())
				},
			})
			require.NoError(t, err)

			require.Equal(t, http.StatusOK, get(t, handler, http.MethodGet, tt.path).Code)
			require.Equal(t, tt.wantRefreshes, refreshes)
		})
	}
}

func TestPage(t *testing.T) {
	recorder := newRecorder(t)

	for _, tt := range []struct {
		name    string
		opts    web.Options
		want    []string
		notWant []string
	}{
		{
			name: "poll mode",
			opts: web.Options{Mode: web.ModePoll, Status: recorder.Status},
			want: []string{
				"poll mode",
				`<a href="/api/v1/status">`,
				`<a href="/metrics">`,
				"<h2>alice</h2>", "<h2>bob</h2>", "<h2>carol</h2>",
				`<th scope="row">balance</th>`, `<th scope="row">tariff</th>`, `<th scope="row">consumptions</th>`,
				"7.01 €",
				"&lt;script&gt;alert(1)&lt;/script&gt; (2.99 €)",
				"DATA: 1.05 / 7.73 GB used, 6.68 GB left, expires " +
					time.Date(2027, 1, 2, 0, 0, 0, 0, time.FixedZone("", 3600)).Local().Format(time.DateOnly),
				"VOICE: 0 / 100 MIN used, 0 MIN left<", // no expiry: the date is unparsable
				"<td>ok</td>", "<td>failing</td>", "<td>pending</td>",
				"<td>1h</td>", "<td>6h</td>", "<td>30m</td>",
				"<td>" + success.Local().Format("2006-01-02 15:04:05 MST") + "</td>",
				"<td>never</td>",
				"<td>no data</td>",
			},
			notWant: []string{"<script>"}, // names are escaped
		},
		{
			name:    "on-demand mode doesn't link to the unavailable metrics",
			opts:    web.Options{Mode: web.ModeOnDemand, Status: recorder.Status, Refresh: noRefresh},
			want:    []string{"on_demand mode", `<a href="/api/v1/status">`},
			notWant: []string{`href="/metrics"`, "<script>"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rr := get(t, newHandler(t, tt.opts), http.MethodGet, "/")

			require.Equal(t, http.StatusOK, rr.Code)
			require.Equal(t, "text/html; charset=utf-8", rr.Header().Get("Content-Type"))
			require.Equal(t, "no-store", rr.Header().Get("Cache-Control"))
			require.Equal(t, "default-src 'none'", rr.Header().Get("Content-Security-Policy"))
			require.Equal(t, "nosniff", rr.Header().Get("X-Content-Type-Options"))

			body := rr.Body.String()
			for _, want := range tt.want {
				require.Contains(t, body, want)
			}
			for _, notWant := range tt.notWant {
				require.NotContains(t, body, notWant)
			}
		})
	}
}

func TestRoutes(t *testing.T) {
	poll := newHandler(t, web.Options{Mode: web.ModePoll, Status: noStatus})
	onDemand := newHandler(t, web.Options{Mode: web.ModeOnDemand, Status: noStatus, Refresh: noRefresh})

	for _, tt := range []struct {
		name    string
		handler http.Handler
		method  string
		path    string
		want    int
	}{
		{"metrics in poll mode", poll, http.MethodGet, "/metrics", http.StatusOK},
		{"metrics in on-demand mode", onDemand, http.MethodGet, "/metrics", http.StatusServiceUnavailable},
		{"page", poll, http.MethodGet, "/", http.StatusOK},
		{"status", poll, http.MethodGet, "/api/v1/status", http.StatusOK},
		{"head", poll, http.MethodHead, "/api/v1/status", http.StatusOK},
		{"unknown path", poll, http.MethodGet, "/foo", http.StatusNotFound},
		{"unknown path in on-demand mode", onDemand, http.MethodGet, "/foo", http.StatusNotFound},
		{"post status", poll, http.MethodPost, "/api/v1/status", http.StatusMethodNotAllowed},
		{"post page", poll, http.MethodPost, "/", http.StatusMethodNotAllowed},
	} {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, get(t, tt.handler, tt.method, tt.path).Code)
		})
	}

	body := get(t, onDemand, http.MethodGet, "/metrics").Body.String()
	require.True(t, strings.HasPrefix(body, "metrics are unavailable"), body)
}

func TestNewHandlerRejectsInvalidOptions(t *testing.T) {
	for name, opts := range map[string]web.Options{
		"no status":              {Mode: web.ModePoll},
		"on-demand without hook": {Mode: web.ModeOnDemand, Status: noStatus},
		"unknown mode":           {Mode: "push", Status: noStatus},
		"no mode":                {Status: noStatus},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := web.NewHandler(t.Context(), opts)
			require.Error(t, err)
		})
	}
}
