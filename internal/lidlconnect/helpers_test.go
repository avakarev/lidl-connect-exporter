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

const testHost = "api.test.host"

// newMockedClient returns a client whose graphql endpoint replies with the given fixture.
// No real network calls are made.
func newMockedClient(t *testing.T, fixture string) *lidlconnect.Client {
	t.Helper()

	httpmock.Activate()
	t.Cleanup(httpmock.DeactivateAndReset)

	body, err := os.ReadFile(filepath.Join("test", "fixtures", fixture)) // #nosec G304
	require.NoError(t, err)
	httpmock.RegisterResponder(http.MethodPost, "https://"+testHost+"/api/graphql",
		httpmock.NewBytesResponder(http.StatusOK, body))

	acc := &lidlconnect.Account{Username: "usr", Password: "pwd", Name: "test"}
	return lidlconnect.NewClient(acc, testHost)
}
