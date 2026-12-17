package metrics

import (
	"fmt"
	"slices"
	"sync"

	"github.com/prometheus/client_golang/prometheus"
)

// seriesGroup replaces the series of a group of gauges which are always updated together,
// per account, without a gap: an update sets the new series first and only then drops the stale ones,
// so a concurrent scrape never sees the account's series missing.
//
// It remembers the label values (after the account label) of the series each account last set,
// because a GaugeVec can't list its series.
type seriesGroup struct {
	gauges []*prometheus.GaugeVec

	mu   sync.Mutex                     // serializes updates, so concurrent ones can't interleave
	last map[string]map[string][]string // account -> key of label values -> label values
}

// setSeries sets the series with the given label values (after the account label) in every gauge
// of a seriesGroup: values[i] goes to the group's i-th gauge.
type setSeries func(labelValues []string, values ...float64)

func newSeriesGroup(gauges ...*prometheus.GaugeVec) *seriesGroup {
	return &seriesGroup{gauges: gauges, last: make(map[string]map[string][]string)}
}

// update calls fill, which sets the account's current series through set, and then deletes, from every gauge
// of the group, the account's series of the previous update which fill didn't set again.
// Other accounts' series are never touched.
//
// The group tracks the series as set records them, so only what was actually set survives the update.
// set panics if it isn't given one value per gauge of the group: that's a programming error.
func (g *seriesGroup) update(account string, fill func(set setSeries)) {
	g.mu.Lock()
	defer g.mu.Unlock()

	next := make(map[string][]string)
	fill(func(labelValues []string, values ...float64) {
		if len(values) != len(g.gauges) {
			panic(fmt.Sprintf("metrics: %d values for a group of %d gauges", len(values), len(g.gauges)))
		}
		lv := append([]string{account}, labelValues...)
		for i, gauge := range g.gauges {
			gauge.WithLabelValues(lv...).Set(values[i])
		}
		next[seriesKey(labelValues)] = slices.Clone(labelValues)
	})
	for k, lv := range g.last[account] {
		if _, ok := next[k]; ok {
			continue
		}
		for _, gauge := range g.gauges {
			gauge.DeleteLabelValues(append([]string{account}, lv...)...)
		}
	}
	g.last[account] = next
}

// seriesKey returns an unambiguous map key for label values, whatever characters they contain.
func seriesKey(labelValues []string) string {
	return fmt.Sprintf("%q", labelValues)
}
