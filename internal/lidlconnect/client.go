package lidlconnect

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/avakarev/go-util/httputil"
)

// DefaultAPIHost is lidl-connect api host
const DefaultAPIHost = "api.lidl-connect.de"

// requestTimeout bounds every api call, so a stalled connection cannot block a scheduled job forever
const requestTimeout = 30 * time.Second

// Client implements api client
//
// It is safe for concurrent use: requests are serialized, which also keeps the load on the upstream api low.
type Client struct {
	mu      sync.Mutex // guards base.Header, which is mutated on login
	base    httputil.Client
	Account *Account
}

// NewClient returns new client value with given credentials.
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
		Account: acc,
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

// login fetches a fresh token and stores it in the auth header.
// Callers must hold c.mu.
func (c *Client) login() error {
	t, err := c.fetchToken()
	if err != nil {
		return err
	}
	c.base.Header.Set("Authorization", "Bearer "+t.AccessToken)
	return nil
}

// graphql posts the payload and decodes the response into destPtr.
// On 401 it logs in and retries once.
func (c *Client) graphql(payload any, destPtr any) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	status, err := c.post(graphqlPath, payload, destPtr)
	if err != nil {
		return err
	}
	if status == http.StatusUnauthorized {
		if err := c.login(); err != nil {
			return fmt.Errorf("login: %w", err)
		}
		if status, err = c.post(graphqlPath, payload, destPtr); err != nil {
			return err
		}
	}
	return httputil.ExpectStatus(http.StatusOK, status)
}
