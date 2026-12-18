package web

import (
	"bytes"
	_ "embed" // for the page template
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/rs/zerolog/log"

	"github.com/avakarev/lidl-connect-exporter/internal/metrics"
)

// The page's markup is for humans and not a public API, unlike the JSON.
//
//go:embed page.html.tmpl
var pageHTML string

// html/template escapes every value for its context: account and tariff names come from config and upstream.
var pageTemplate = template.Must(template.New("page").Parse(pageHTML))

// The page has no styles, scripts or images, so it can forbid them all.
const pageCSP = "default-src 'none'"

const (
	pageTimeFormat = "2006-01-02 15:04:05 MST"
	pageDateFormat = time.DateOnly
)

type pageData struct {
	GeneratedAt    string
	Mode           Mode
	MetricsEnabled bool
	Accounts       []pageAccount
}

type pageAccount struct {
	Name    string
	Sources []pageSource
}

type pageSource struct {
	Name        string
	Value       []string // one line each
	State       string
	LastSuccess string
	LastFailure string
	Interval    string
}

// servePage serves the status of all accounts as an HTML page.
func (s *statusSource) servePage(w http.ResponseWriter, _ *http.Request) {
	data := newPageData(s.opts.Mode, s.get(w), time.Now())

	// Rendered up front, so a failure can still be answered with an error status.
	var buf bytes.Buffer
	if err := pageTemplate.Execute(&buf, data); err != nil {
		log.Error().Err(err).Msg("render status page")
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", pageCSP)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if _, err := w.Write(buf.Bytes()); err != nil {
		log.Debug().Err(err).Msg("write status page")
	}
}

func newPageData(mode Mode, accounts []metrics.AccountStatus, now time.Time) pageData {
	data := pageData{
		GeneratedAt:    now.Format(pageTimeFormat),
		Mode:           mode,
		MetricsEnabled: mode == ModePoll,
		Accounts:       make([]pageAccount, 0, len(accounts)),
	}
	for _, a := range accounts {
		var balance, tariff, consumptions []string
		if b := a.Balance.Data; b != nil {
			balance = []string{euros(b.AmountCents)}
		}
		if t := a.Tariff.Data; t != nil {
			tariff = []string{fmt.Sprintf("%s (%s)", t.Name, euros(t.FeeCents))}
		}
		if cs := a.Consumptions.Data; cs != nil {
			consumptions = make([]string, 0, len(*cs))
			for _, c := range *cs {
				consumptions = append(consumptions, consumptionLine(c))
			}
			if len(consumptions) == 0 {
				consumptions = []string{"none"}
			}
		}
		// Named like the source label of the metrics and the status JSON's fields.
		data.Accounts = append(data.Accounts, pageAccount{
			Name: a.Name,
			Sources: []pageSource{
				newPageSource(metrics.SourceBalance, balance, a.Balance.Refresh),
				newPageSource(metrics.SourceTariff, tariff, a.Tariff.Refresh),
				newPageSource(metrics.SourceConsumptions, consumptions, a.Consumptions.Refresh),
			},
		})
	}
	return data
}

func newPageSource(source metrics.Source, value []string, r metrics.Refresh) pageSource {
	if value == nil {
		value = []string{"no data"}
	}
	return pageSource{
		Name:        string(source),
		Value:       value,
		State:       state(r),
		LastSuccess: pageTime(r.LastSuccess),
		LastFailure: pageTime(r.LastFailure),
		Interval:    duration(r.Interval),
	}
}

// state names the state of a source in words, so it reads without styling or colour.
func state(r metrics.Refresh) string {
	switch {
	case r.LastSuccess.IsZero() && r.LastFailure.IsZero():
		return "pending"
	case r.LastFailure.After(r.LastSuccess):
		return "failing"
	default:
		return "ok"
	}
}

// consumptionLine describes one consumption, e.g. "DATA: 1.05 / 7.73 GB used, 6.68 GB left, expires 2027-01-02".
func consumptionLine(c metrics.Consumption) string {
	line := fmt.Sprintf("%s: %s / %s %s used, %s %s left",
		c.Type, number(c.Consumed), number(c.Max), c.Unit, number(c.Left), c.Unit)
	if !c.ExpiresAt.IsZero() {
		line += ", expires " + c.ExpiresAt.Local().Format(pageDateFormat)
	}
	return line
}

func pageTime(t time.Time) string {
	if t.IsZero() {
		return "never"
	}
	return t.Local().Format(pageTimeFormat)
}

const centsPerEuro = 100

func euros(cents int64) string {
	return fmt.Sprintf("%.2f €", float64(cents)/centsPerEuro)
}

// number formats v without exponent or trailing zeros.
func number(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// duration formats d without zero minutes or seconds: "30m", "6h", "1h30m".
func duration(d time.Duration) string {
	s := d.String()
	if strings.HasSuffix(s, "m0s") {
		s = strings.TrimSuffix(s, "0s")
	}
	if strings.HasSuffix(s, "h0m") {
		s = strings.TrimSuffix(s, "0m")
	}
	return s
}
