package lidlconnect_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/avakarev/lidl-connect-exporter/internal/lidlconnect"
)

func TestAccountValidate(t *testing.T) {
	cases := []struct {
		name    string
		acc     lidlconnect.Account
		wantErr string
	}{
		{name: "valid", acc: lidlconnect.Account{Name: "alias", Username: "usr", Password: "pwd"}},
		{name: "missing username", acc: lidlconnect.Account{Name: "alias", Password: "pwd"}, wantErr: "username is required but missing"},
		{name: "missing password", acc: lidlconnect.Account{Name: "alias", Username: "usr"}, wantErr: "password is required but missing"},
		// Name rules belong to internal/config: the client doesn't need a name to log in.
		{name: "missing name", acc: lidlconnect.Account{Username: "usr", Password: "pwd"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.acc.Validate()
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}
