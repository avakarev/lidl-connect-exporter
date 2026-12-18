package lidlconnect

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/avakarev/go-util/httputil"
)

const tokenPath = "/api/token"

// tokenRequest is the body of an OAuth2 password grant request to the token endpoint.
type tokenRequest struct {
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"` // #nosec G117
	GrantType    string `json:"grant_type"`
	Password     string `json:"password"` // #nosec G117
	Username     string `json:"username"`
}

// tokenResponse is the part of the token endpoint response the client uses.
type tokenResponse struct {
	AccessToken string `json:"access_token"` // #nosec G117
}

// login fetches a fresh token and stores it in the auth header.
// Callers must hold c.mu.
func (c *Client) login(ctx context.Context) error {
	t, err := c.fetchToken(ctx)
	if err != nil {
		return err
	}
	c.header.Set("Authorization", "Bearer "+t.AccessToken)
	return nil
}

// fetchToken requests an access token for the client's account (OAuth2 password grant).
// Callers must hold c.mu.
func (c *Client) fetchToken(ctx context.Context) (*tokenResponse, error) {
	if err := c.account.Validate(); err != nil {
		return nil, err
	}
	req := &tokenRequest{
		ClientID:     "lidl",
		ClientSecret: "lidl",
		GrantType:    "password",
		Username:     c.account.Username,
		Password:     c.account.Password,
	}

	var resp tokenResponse
	status, err := c.post(ctx, tokenPath, req, &resp)
	if err != nil {
		return nil, err
	}
	if err := httputil.ExpectStatus(http.StatusOK, status); err != nil {
		return nil, fmt.Errorf("fetch token: %w", err)
	}
	// Without this check, the retry would be sent with "Bearer " and fail with a misleading 401.
	if resp.AccessToken == "" {
		return nil, errors.New("fetch token: response has no access token")
	}
	return &resp, nil
}
