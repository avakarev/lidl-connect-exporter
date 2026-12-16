package lidlconnect

import (
	"fmt"
	"net/http"

	"github.com/avakarev/go-util/httputil"
)

const tokenPath = "/api/token"

// tokenRequest represents client credentials sent to the token endpoint
type tokenRequest struct {
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"` // #nosec G117
	GrantType    string `json:"grant_type"`
	Password     string `json:"password"` // #nosec G117
	Username     string `json:"username"`
}

// tokenResponse represents api auth token response
type tokenResponse struct {
	AccessToken string `json:"access_token"` // #nosec G117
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

// fetchToken requests an access token for the client's account (OAuth2 password grant)
func (c *Client) fetchToken() (*tokenResponse, error) {
	if err := c.Account.Validate(); err != nil {
		return nil, err
	}
	req := &tokenRequest{
		ClientID:     "lidl",
		ClientSecret: "lidl",
		GrantType:    "password",
		Username:     c.Account.Username,
		Password:     c.Account.Password,
	}

	var resp tokenResponse
	status, err := c.post(tokenPath, req, &resp)
	if err != nil {
		return nil, err
	}
	if err := httputil.ExpectStatus(http.StatusOK, status); err != nil {
		return nil, fmt.Errorf("fetch token: %w", err)
	}
	return &resp, nil
}
