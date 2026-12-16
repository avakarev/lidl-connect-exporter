package lidlconnect_test

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/jarcoal/httpmock"
	"github.com/stretchr/testify/require"

	"github.com/avakarev/lidl-connect-exporter/internal/lidlconnect"
)

const (
	testHost   = "api.test.host"
	graphqlURL = "https://" + testHost + "/api/graphql"
	tokenURL   = "https://" + testHost + "/api/token"
)

// readFixture returns the content of a file in test/fixtures
func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("test", "fixtures", name)) // #nosec G304
	require.NoError(t, err)
	return body
}

// newTestClient returns a client for testHost with valid dummy credentials
func newTestClient() *lidlconnect.Client {
	acc := &lidlconnect.Account{Username: "usr", Password: "pwd", Name: "test"}
	return lidlconnect.NewClient(acc, testHost)
}

// activateHTTPMock routes all HTTP calls of the test through httpmock.
// No real network calls are made.
func activateHTTPMock(t *testing.T) {
	t.Helper()
	httpmock.Activate()
	t.Cleanup(httpmock.DeactivateAndReset)
}

// newMockedClient returns a client whose graphql endpoint replies with the given fixture
func newMockedClient(t *testing.T, fixture string) *lidlconnect.Client {
	t.Helper()
	activateHTTPMock(t)
	httpmock.RegisterResponder(http.MethodPost, graphqlURL,
		httpmock.NewBytesResponder(http.StatusOK, readFixture(t, fixture)))
	return newTestClient()
}
