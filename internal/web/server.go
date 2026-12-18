// Package web serves the exporter over HTTP: Prometheus metrics, a status page for humans and the status JSON API.
package web

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/rs/zerolog/log"

	"github.com/avakarev/lidl-connect-exporter/internal/metrics"
)

const (
	readTimeout     = 2 * time.Second
	writeTimeout    = 5 * time.Second
	shutdownTimeout = 5 * time.Second

	// refreshTimeout bounds an on-demand refresh. The status handlers extend their write deadline by it.
	refreshTimeout = 15 * time.Second
)

// Mode is how the data gets fetched. Its values are part of the status API (the "mode" field).
type Mode string

const (
	// ModePoll means a scheduler polls the API in the background; requests only read the recorded data.
	ModePoll Mode = "poll"
	// ModeOnDemand means nothing polls; status requests refresh stale data first. /metrics is unavailable.
	ModeOnDemand Mode = "on_demand"
)

// Options configures the handler.
type Options struct {
	Mode Mode
	// Status returns the recorded state of all accounts (metrics.Recorder.Status).
	Status func() []metrics.AccountStatus
	// Refresh brings stale data up to date. Required in ModeOnDemand, where it runs before every status response;
	// unused in ModePoll.
	Refresh func(ctx context.Context)
}

// NewHandler returns the exporter's routes:
//
//   - GET /metrics: Prometheus metrics of prometheus.DefaultGatherer; 503 in ModeOnDemand
//   - GET /: status page (HTML)
//   - GET /api/v1/status: status (JSON)
//
// Other paths are 404 and other methods 405. ctx is the application's lifetime:
// on-demand refreshes derive from it instead of the request, so a client going away doesn't abort them,
// while shutdown does.
func NewHandler(ctx context.Context, opts Options) (http.Handler, error) {
	switch {
	case opts.Status == nil:
		return nil, errors.New("web: no status source")
	case opts.Mode == ModeOnDemand && opts.Refresh == nil:
		return nil, errors.New("web: on-demand mode needs a refresh")
	case opts.Mode != ModePoll && opts.Mode != ModeOnDemand:
		return nil, fmt.Errorf("web: unknown mode %q", opts.Mode)
	}

	s := &statusSource{ctx: ctx, opts: opts}
	mux := http.NewServeMux()
	if opts.Mode == ModePoll {
		mux.Handle("GET /metrics", promhttp.Handler())
	} else {
		mux.HandleFunc("GET /metrics", metricsUnavailable)
	}
	mux.HandleFunc("GET /{$}", s.servePage)
	mux.HandleFunc("GET /api/v1/status", s.serveJSON)
	return mux, nil
}

// metricsUnavailable answers /metrics when nothing polls: the route exists, but there is nothing to serve.
func metricsUnavailable(w http.ResponseWriter, _ *http.Request) {
	http.Error(w, "metrics are unavailable: polling is disabled", http.StatusServiceUnavailable)
}

// Serve serves NewHandler(ctx, opts) on addr.
// It blocks until ctx is done or the listener fails. On ctx cancellation the server is shut down gracefully.
func Serve(ctx context.Context, addr string, opts Options) error {
	handler, err := NewHandler(ctx, opts)
	if err != nil {
		return err
	}
	// Listening up front makes a busy port fail here, before the server is reported as serving.
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("http server: %w", err) // the error names the address
	}
	server := &http.Server{
		Handler:      handler,
		ReadTimeout:  readTimeout,
		WriteTimeout: writeTimeout,
	}

	errCh := make(chan error, 1)
	go func() { errCh <- server.Serve(ln) }()
	log.Info().Str("addr", ln.Addr().String()).Str("mode", string(opts.Mode)).Msg("start serving http")

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			return err
		}
		if err := <-errCh; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}

// statusSource gets the status for a request, refreshing it first in on-demand mode.
type statusSource struct {
	ctx  context.Context // the application's lifetime
	opts Options
}

// get returns the status, after refreshing stale data in on-demand mode.
func (s *statusSource) get(w http.ResponseWriter) []metrics.AccountStatus {
	if s.opts.Mode == ModeOnDemand {
		// The server-wide write timeout is too short for a refresh. Only these handlers get the longer deadline.
		// Not every ResponseWriter supports deadlines (httptest's doesn't); without one, the server timeout applies.
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(refreshTimeout + writeTimeout))
		ctx, cancel := context.WithTimeout(s.ctx, refreshTimeout)
		s.opts.Refresh(ctx)
		cancel()
	}
	return s.opts.Status()
}
