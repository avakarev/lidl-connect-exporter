// Package lidlconnect is a client for the (unofficial) LIDL Connect customer API.
package lidlconnect

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/avakarev/go-util/httputil"
)

// DefaultAPIHost is the host of the production LIDL Connect API.
const DefaultAPIHost = "api.lidl-connect.de"

// requestTimeout bounds every API call, so a stalled connection cannot block a scheduled job forever.
const requestTimeout = 30 * time.Second

// Client is a LIDL Connect API client for one account. It logs in lazily, on the first 401.
//
// It is safe for concurrent use: requests are serialized, which also keeps the load on the upstream API low.
type Client struct {
	mu      sync.Mutex // serializes requests and guards base.Header, which is mutated on login
	base    httputil.Client
	account *Account
}

// NewClient returns a client that authenticates as acc against host.
// An empty host selects DefaultAPIHost.
func NewClient(acc *Account, host string) *Client {
	if host == "" {
		host = DefaultAPIHost
	}
	return &Client{
		base: httputil.Client{
			BaseURL: "https://" + host,
			Header: http.Header{
				"Content-Type": []string{"application/json"},
			},
			Timeout: requestTimeout,
		},
		account: acc,
	}
}

// post sends payload as JSON and returns the response status.
// The body is decoded into destPtr only on 200 OK: error responses are often not JSON,
// and decoding them would hide the status behind a decode error.
func (c *Client) post(path string, payload, destPtr any) (int, error) {
	resp, err := c.base.Req(http.MethodPost, path, payload)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode, nil
	}
	if err := json.NewDecoder(resp.Body).Decode(destPtr); err != nil {
		return resp.StatusCode, fmt.Errorf("decode %s response: %w", path, err)
	}
	return resp.StatusCode, nil
}
