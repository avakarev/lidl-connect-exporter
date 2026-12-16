package lidlconnect_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/avakarev/lidl-connect-exporter/internal/lidlconnect"
)

func TestParseAccount(t *testing.T) {
	const badFormat = "bad format: expected name=usr:pwd"

	cases := []struct {
		name    string
		input   string
		want    *lidlconnect.Account
		wantErr string
	}{
		{name: "empty", input: "", wantErr: badFormat},
		{name: "no separators", input: "foobar", wantErr: badFormat},
		{name: "missing name", input: "usr:pwd", wantErr: badFormat},
		{name: "missing credentials", input: "alias=", wantErr: badFormat},
		{
			name:  "valid",
			input: "alias=usr:pwd",
			want:  &lidlconnect.Account{Name: "alias", Username: "usr", Password: "pwd"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			acc, err := lidlconnect.ParseAccount(tc.input)
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
				require.Nil(t, acc)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.want, acc)
		})
	}
}
