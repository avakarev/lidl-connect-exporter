package exporter

import "time"

// SetMaxAge changes the max age of o, so tests can expire its data without waiting.
func SetMaxAge(o *OnDemand, maxAge time.Duration) {
	o.maxAge = maxAge
}
