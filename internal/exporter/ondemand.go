package exporter

import (
	"context"
	"sync"
	"time"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"

	"github.com/avakarev/lidl-connect-exporter/internal/lidlconnect"
	"github.com/avakarev/lidl-connect-exporter/internal/metrics"
)

// onDemandMaxAge is how old a source's last refresh attempt may be before Refresh fetches it again.
// Failed attempts count too, so a failing account (e.g. a wrong password) isn't retried on every request.
// It caps the upstream load at one request per source and account per max age, however often Refresh is called.
const onDemandMaxAge = 5 * time.Minute

// OnDemand fetches data only when asked to, and at most once per source and account per max age.
// Its methods are safe for concurrent use.
type OnDemand struct {
	accounts []*onDemandAccount
	maxAge   time.Duration
}

type onDemandAccount struct {
	rec    *metrics.AccountRecorder
	logger zerolog.Logger
	jobs   []job

	// mu is held for a whole refresh of the account: a concurrent Refresh waits for it,
	// then finds the data fresh instead of fetching it again.
	mu          sync.Mutex
	lastAttempt map[metrics.Source]time.Time
}

// NewOnDemand returns a refresher for every client's account. It makes no API calls itself; Refresh does.
// The max age is exported as each source's poll interval, and every last-success series starts at 0.
func NewOnDemand(clients []*lidlconnect.Client, recorder *metrics.Recorder) *OnDemand {
	o := &OnDemand{maxAge: onDemandMaxAge}
	for _, client := range clients {
		account := client.AccountName()
		rec := recorder.ForAccount(account)
		a := &onDemandAccount{
			rec:         rec,
			logger:      log.With().Str("account", account).Logger(),
			jobs:        jobs(client, rec),
			lastAttempt: make(map[metrics.Source]time.Time),
		}
		// The jobs' poll intervals don't apply: the max age decides when a source is fetched.
		for _, j := range a.jobs {
			rec.InitLastSuccess(j.source)
			rec.MeterPollInterval(j.source, o.maxAge)
		}
		o.accounts = append(o.accounts, a)
	}
	return o
}

// Refresh fetches every source whose last attempt is older than the max age, accounts concurrently,
// and returns once they are done. Outcomes are recorded like scheduled polls (see runJob):
// a fetch that runs past ctx's deadline is a failure, a cancelled one records nothing.
// Once ctx is done, the account's remaining sources aren't attempted and stay stale, so the next Refresh fetches them.
func (o *OnDemand) Refresh(ctx context.Context) {
	var wg sync.WaitGroup
	for _, a := range o.accounts {
		wg.Go(func() { a.refresh(ctx, o.maxAge) })
	}
	wg.Wait()
}

func (a *onDemandAccount) refresh(ctx context.Context, maxAge time.Duration) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, j := range a.jobs {
		// The sources share ctx. Without this check, a slow source would make the remaining ones fail
		// without a real attempt and keep them from being fetched for the max age.
		if ctx.Err() != nil {
			return
		}
		if last, ok := a.lastAttempt[j.source]; ok && time.Since(last) < maxAge {
			continue
		}
		runJob(ctx, j, a.rec, a.logger)
		a.lastAttempt[j.source] = time.Now()
	}
}
