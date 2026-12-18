// Package lidlconnect is a client for the (unofficial) LIDL Connect customer API.
package lidlconnect

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// DefaultAPIHost is the host of the production LIDL Connect API.
const DefaultAPIHost = "api.lidl-connect.de"

// requestTimeout bounds every API call, so a stalled connection cannot block a scheduled job forever.
const requestTimeout = 30 * time.Second

// Client is a LIDL Connect API client for one account. It logs in lazily, on the first 401.
//
// It is safe for concurrent use: requests are serialized, which also keeps the load on the upstream API low.
type Client struct {
	mu      sync.Mutex  // serializes requests and guards header, which is mutated on login
	header  http.Header // sent with every request
	baseURL string
	http    *http.Client
	account *Account
}

// NewClient returns a client that authenticates as acc against host.
// An empty host selects DefaultAPIHost.
func NewClient(acc *Account, host string) *Client {
	if host == "" {
		host = DefaultAPIHost
	}
	return &Client{
		header:  http.Header{"Content-Type": []string{"application/json"}},
		baseURL: "https://" + host,
		// The nil Transport resolves to http.DefaultTransport on every request, which tests replace with httpmock.
		http:    &http.Client{Timeout: requestTimeout},
		account: acc,
	}
}

// AccountName returns the name of the client's account. It is safe to expose, unlike the credentials.
func (c *Client) AccountName() string {
	return c.account.Name
}

// post sends payload as JSON to path (which starts with "/") and returns the response status.
// Cancelling ctx aborts the request.
// The body is decoded into destPtr only on 200 OK: error responses are often not JSON,
// and decoding them would hide the status behind a decode error.
// Callers must hold c.mu.
func (c *Client) post(ctx context.Context, path string, payload, destPtr any) (int, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return 0, fmt.Errorf("encode %s request: %w", path, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return 0, fmt.Errorf("new %s request: %w", path, err)
	}
	req.Header = c.header.Clone()

	resp, err := c.http.Do(req)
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
