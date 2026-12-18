package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"time"

	"github.com/rs/zerolog/log"

	"github.com/avakarev/lidl-connect-exporter/internal/metrics"
)

// The types below are the v1 status API: field names and meanings are a public contract (see README).

type statusResponse struct {
	GeneratedAt string        `json:"generated_at"`
	Mode        Mode          `json:"mode"`
	Accounts    []accountJSON `json:"accounts"`
}

type accountJSON struct {
	Name         string                        `json:"name"`
	Balance      sourceJSON[balanceJSON]       `json:"balance"`
	Tariff       sourceJSON[tariffJSON]        `json:"tariff"`
	Consumptions sourceJSON[[]consumptionJSON] `json:"consumptions"`
}

type sourceJSON[T any] struct {
	Refresh refreshJSON `json:"refresh"`
	// Data is null until the source's first successful refresh.
	Data *T `json:"data"`
}

type refreshJSON struct {
	IntervalSeconds int64 `json:"interval_seconds"`
	// RFC 3339 timestamps, null if there was none.
	LastSuccess *string `json:"last_success"`
	LastFailure *string `json:"last_failure"`
}

type balanceJSON struct {
	AmountCents int64 `json:"amount_cents"`
}

type tariffJSON struct {
	Name     string `json:"name"`
	FeeCents int64  `json:"fee_cents"`
}

type consumptionJSON struct {
	Type     string  `json:"type"`
	Unit     string  `json:"unit"`
	Consumed float64 `json:"consumed"`
	Left     float64 `json:"left"`
	Max      float64 `json:"max"`
	// RFC 3339 timestamp, null if the API's expiration date can't be parsed.
	ExpiresAt *string `json:"expires_at"`
}

// serveJSON serves the status of all accounts as JSON.
func (s *statusSource) serveJSON(w http.ResponseWriter, _ *http.Request) {
	resp := newStatusResponse(s.opts.Mode, s.get(w), time.Now())

	// Encoded up front, so a failure can still be answered with an error status.
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	if err := enc.Encode(resp); err != nil {
		log.Error().Err(err).Msg("encode status")
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if _, err := w.Write(buf.Bytes()); err != nil {
		log.Debug().Err(err).Msg("write status")
	}
}

func newStatusResponse(mode Mode, accounts []metrics.AccountStatus, now time.Time) statusResponse {
	resp := statusResponse{
		GeneratedAt: now.Format(time.RFC3339),
		Mode:        mode,
		Accounts:    make([]accountJSON, 0, len(accounts)),
	}
	for _, a := range accounts {
		acc := accountJSON{
			Name:         a.Name,
			Balance:      sourceJSON[balanceJSON]{Refresh: newRefreshJSON(a.Balance.Refresh)},
			Tariff:       sourceJSON[tariffJSON]{Refresh: newRefreshJSON(a.Tariff.Refresh)},
			Consumptions: sourceJSON[[]consumptionJSON]{Refresh: newRefreshJSON(a.Consumptions.Refresh)},
		}
		if b := a.Balance.Data; b != nil {
			acc.Balance.Data = &balanceJSON{AmountCents: b.AmountCents}
		}
		if t := a.Tariff.Data; t != nil {
			acc.Tariff.Data = &tariffJSON{Name: t.Name, FeeCents: t.FeeCents}
		}
		if cs := a.Consumptions.Data; cs != nil {
			// Non-nil, so no consumptions encode as [], not null.
			data := make([]consumptionJSON, 0, len(*cs))
			for _, c := range *cs {
				data = append(data, consumptionJSON{
					Type:      c.Type,
					Unit:      c.Unit,
					Consumed:  c.Consumed,
					Left:      c.Left,
					Max:       c.Max,
					ExpiresAt: timestamp(c.ExpiresAt),
				})
			}
			acc.Consumptions.Data = &data
		}
		resp.Accounts = append(resp.Accounts, acc)
	}
	return resp
}

func newRefreshJSON(r metrics.Refresh) refreshJSON {
	return refreshJSON{
		IntervalSeconds: int64(r.Interval / time.Second),
		LastSuccess:     timestamp(r.LastSuccess),
		LastFailure:     timestamp(r.LastFailure),
	}
}

// timestamp formats t as RFC 3339 in the process time zone, or returns nil for the zero time.
func timestamp(t time.Time) *string {
	if t.IsZero() {
		return nil
	}
	s := t.Local().Format(time.RFC3339)
	return &s
}
