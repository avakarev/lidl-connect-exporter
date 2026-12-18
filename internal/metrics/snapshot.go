package metrics

import (
	"fmt"
	"slices"
	"time"
)

// AccountStatus is the recorded state of one account: per data source, when it was refreshed and its last data.
// It is what the status endpoints render; the gauges carry the same data for Prometheus.
type AccountStatus struct {
	Name         string
	Balance      SourceStatus[Balance]
	Tariff       SourceStatus[Tariff]
	Consumptions SourceStatus[[]Consumption]
}

// SourceStatus is the recorded state of one data source of an account.
type SourceStatus[T any] struct {
	Refresh Refresh
	// Data is the result of the last successful refresh, nil until the first one.
	// A failed refresh keeps it, like it keeps the gauges.
	Data *T
}

// Refresh describes how a data source is kept up to date.
type Refresh struct {
	// Interval is how often the source is refreshed (poll mode) or how old it may get before a refresh (on-demand mode).
	Interval time.Duration
	// LastSuccess and LastFailure are the times of the last successful and failed refresh, zero if there was none.
	LastSuccess time.Time
	LastFailure time.Time
}

// Balance is the prepaid credit of an account.
type Balance struct {
	AmountCents int64
}

// Tariff is the booked tariff of an account.
type Tariff struct {
	Name     string
	FeeCents int64
}

// Consumption is the usage of one consumption type in one unit.
type Consumption struct {
	Type     string
	Unit     string
	Consumed float64
	Left     float64
	Max      float64
	// ExpiresAt is zero if the API's expiration date cannot be parsed.
	ExpiresAt time.Time
}

// refresh returns the refresh state of source. An unknown source is a programming error.
func (s *AccountStatus) refresh(source Source) *Refresh {
	switch source {
	case SourceBalance:
		return &s.Balance.Refresh
	case SourceTariff:
		return &s.Tariff.Refresh
	case SourceConsumptions:
		return &s.Consumptions.Refresh
	}
	panic(fmt.Sprintf("metrics: unknown source %q", source))
}

// clone returns a deep copy of s, so callers can't reach the recorder's state.
func (s *AccountStatus) clone() AccountStatus {
	c := *s
	c.Balance.Data = clonePtr(s.Balance.Data)
	c.Tariff.Data = clonePtr(s.Tariff.Data)
	if s.Consumptions.Data != nil {
		consumptions := slices.Clone(*s.Consumptions.Data)
		c.Consumptions.Data = &consumptions
	}
	return c
}

func clonePtr[T any](p *T) *T {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

// Status returns a copy of the recorded state of every account, in the order the accounts were first passed to ForAccount.
func (r *Recorder) Status() []AccountStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	status := make([]AccountStatus, len(r.accounts))
	for i, s := range r.accounts {
		status[i] = s.clone()
	}
	return status
}

// updateStatus calls update with the account's status, under the recorder's lock.
func (a *AccountRecorder) updateStatus(update func(s *AccountStatus)) {
	a.r.mu.Lock()
	defer a.r.mu.Unlock()
	update(a.status)
}
