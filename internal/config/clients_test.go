package config_test

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/jarcoal/httpmock"
	"github.com/stretchr/testify/require"

	"github.com/avakarev/lidl-connect-exporter/internal/config"
	"github.com/avakarev/lidl-connect-exporter/internal/lidlconnect"
)

func TestClients(t *testing.T) {
	fixture, err := os.ReadFile(filepath.Join("..", "lidlconnect", "test", "fixtures", "balance_info.json")) // #nosec G304
	require.NoError(t, err)

	cases := []struct {
		name     string
		environ  []string
		wantHost string
	}{
		{
			name:     "default host",
			environ:  []string{"LCE_ACCOUNT_2=bob=0152:pwd2", "LCE_ACCOUNT_1=alice=0151:pwd1"},
			wantHost: lidlconnect.DefaultAPIHost,
		},
		{
			name:     "empty host selects the default",
			environ:  []string{"LCE_API_HOST=", "LCE_ACCOUNT_2=bob=0152:pwd2", "LCE_ACCOUNT_1=alice=0151:pwd1"},
			wantHost: lidlconnect.DefaultAPIHost,
		},
		{
			name:     "host from env",
			environ:  []string{"LCE_API_HOST=api.test.host", "LCE_ACCOUNT_2=bob=0152:pwd2", "LCE_ACCOUNT_1=alice=0151:pwd1"},
			wantHost: "api.test.host",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			httpmock.Activate()
			t.Cleanup(httpmock.DeactivateAndReset)
			httpmock.RegisterResponder(http.MethodPost, "https://"+tc.wantHost+"/api/graphql",
				httpmock.NewBytesResponder(http.StatusOK, fixture))

			clients, err := config.Clients(tc.environ)
			require.NoError(t, err)

			// One client per account, in env var order, each talking to the expected host.
			names := make([]string, len(clients))
			for i, client := range clients {
				names[i] = client.AccountName()
				_, err := client.GetBalanceInfo(t.Context())
				require.NoError(t, err, names[i])
			}
			require.Equal(t, []string{"alice", "bob"}, names)
			require.Equal(t, len(clients), httpmock.GetTotalCallCount())
		})
	}
}

func TestClientsAccountsError(t *testing.T) {
	clients, err := config.Clients([]string{"LCE_API_HOST=api.test.host"})
	require.EqualError(t, err, "no account configured: set LCE_ACCOUNT_<ID>=name=username:password")
	require.Nil(t, clients)
}
