package lidlconnect_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/jarcoal/httpmock"
	"github.com/stretchr/testify/require"
)

func TestGraphQLErrors(t *testing.T) {
	balance, err := newMockedClient(t, "graphql_errors.json").GetBalanceInfo(t.Context())
	require.EqualError(t, err, `get balance info: graphql: Cannot query field "balance" on type "Customer".`)
	require.Nil(t, balance)
}

func TestLoginOnUnauthorized(t *testing.T) {
	activateHTTPMock(t)
	// Unauthenticated requests get a 401 with a non-JSON body; with a token they succeed.
	httpmock.RegisterResponder(http.MethodPost, graphqlURL,
		httpmock.NewStringResponder(http.StatusUnauthorized, "Unauthorized"))
	httpmock.RegisterMatcherResponder(http.MethodPost, graphqlURL,
		httpmock.HeaderIs("Authorization", "Bearer secret-token"),
		httpmock.NewBytesResponder(http.StatusOK, readFixture(t, "balance_info.json")))
	httpmock.RegisterResponder(http.MethodPost, tokenURL,
		httpmock.NewStringResponder(http.StatusOK, `{"access_token":"secret-token"}`))

	client := newTestClient()

	balance, err := client.GetBalanceInfo(t.Context())
	require.NoError(t, err)
	require.Equal(t, int64(701), balance.CurrentCustomer.Balance)

	// The token is reused: the second call doesn't log in again.
	_, err = client.GetBalanceInfo(t.Context())
	require.NoError(t, err)
	require.Equal(t, 1, httpmock.GetCallCountInfo()["POST "+tokenURL])
}

func TestLoginFailure(t *testing.T) {
	activateHTTPMock(t)
	httpmock.RegisterResponder(http.MethodPost, graphqlURL,
		httpmock.NewStringResponder(http.StatusUnauthorized, ""))
	httpmock.RegisterResponder(http.MethodPost, tokenURL,
		httpmock.NewStringResponder(http.StatusBadRequest, "<html>bad credentials</html>"))

	_, err := newTestClient().GetBalanceInfo(t.Context())
	require.EqualError(t, err, "get balance info: login: fetch token: expected 200 http response status code, but got 400")
}

func TestLoginWithoutAccessToken(t *testing.T) {
	activateHTTPMock(t)
	httpmock.RegisterResponder(http.MethodPost, graphqlURL,
		httpmock.NewStringResponder(http.StatusUnauthorized, ""))
	httpmock.RegisterResponder(http.MethodPost, tokenURL,
		httpmock.NewStringResponder(http.StatusOK, `{}`))

	_, err := newTestClient().GetBalanceInfo(t.Context())
	require.EqualError(t, err, "get balance info: login: fetch token: response has no access token")
	// The query isn't retried with an empty token.
	require.Equal(t, 1, httpmock.GetCallCountInfo()["POST "+graphqlURL])
}

func TestCancelledContext(t *testing.T) {
	// The API never answers: only cancelling the context ends the request.
	activateHTTPMock(t)
	httpmock.RegisterResponder(http.MethodPost, graphqlURL, func(req *http.Request) (*http.Response, error) {
		<-req.Context().Done()
		return nil, req.Context().Err()
	})

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	_, err := newTestClient().GetBalanceInfo(ctx)
	require.ErrorIs(t, err, context.DeadlineExceeded)
}
