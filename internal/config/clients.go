package config

import (
	"strings"

	"github.com/avakarev/lidl-connect-exporter/internal/lidlconnect"
)

// APIHostEnv overrides the API host, lidlconnect.DefaultAPIHost if unset or empty.
const APIHostEnv = "LCE_API_HOST"

// Clients returns one API client per account defined in environ (see Accounts), in the same order.
// They talk to the host set by APIHostEnv.
func Clients(environ []string) ([]*lidlconnect.Client, error) {
	accounts, err := Accounts(environ)
	if err != nil {
		return nil, err
	}
	host := lookup(environ, APIHostEnv) // NewClient selects the default host for ""
	clients := make([]*lidlconnect.Client, len(accounts))
	for i, acc := range accounts {
		clients[i] = lidlconnect.NewClient(acc, host)
	}
	return clients, nil
}

// lookup returns the value of the env var key in environ, or "" if it isn't set.
func lookup(environ []string, key string) string {
	for _, kv := range environ {
		if k, v, ok := strings.Cut(kv, "="); ok && k == key {
			return v
		}
	}
	return ""
}
