package config_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/avakarev/lidl-connect-exporter/internal/config"
	"github.com/avakarev/lidl-connect-exporter/internal/lidlconnect"
)

func TestAccounts(t *testing.T) {
	cases := []struct {
		name    string
		environ []string
		want    []*lidlconnect.Account
		wantErr string
	}{
		{
			name:    "none",
			environ: []string{"HOME=/root"},
			wantErr: "no account configured: set LCE_ACCOUNT_<ID>=name=username:password",
		},
		{
			name: "multiple, ordered by env var",
			environ: []string{
				"LCE_ACCOUNT_2=bob=0152:pwd2",
				"LCE_API_HOST=api.test.host",
				"LCE_ACCOUNT_1=alice=0151:pwd1",
			},
			want: []*lidlconnect.Account{
				{Name: "alice", Username: "0151", Password: "pwd1"},
				{Name: "bob", Username: "0152", Password: "pwd2"},
			},
		},
		{
			name:    "password with separators",
			environ: []string{"LCE_ACCOUNT_A=alice=0151:p=w:d,"},
			want:    []*lidlconnect.Account{{Name: "alice", Username: "0151", Password: "p=w:d,"}},
		},
		{
			name:    "bad format names the var only",
			environ: []string{"LCE_ACCOUNT_1=0151:secret"},
			wantErr: "LCE_ACCOUNT_1: bad format: expected name=username:password",
		},
		{
			name:    "empty value",
			environ: []string{"LCE_ACCOUNT_1="},
			wantErr: "LCE_ACCOUNT_1: bad format: expected name=username:password",
		},
		{
			name:    "no separators",
			environ: []string{"LCE_ACCOUNT_1=foobar"},
			wantErr: "LCE_ACCOUNT_1: bad format: expected name=username:password",
		},
		{
			name:    "missing credentials",
			environ: []string{"LCE_ACCOUNT_1=alice="},
			wantErr: "LCE_ACCOUNT_1: bad format: expected name=username:password",
		},
		{
			// Without the check, the name would be "0151:p": a credential leak into the account label.
			name:    "missing name, password with separators names the var only",
			environ: []string{"LCE_ACCOUNT_1=0151:p=w:d"},
			wantErr: `LCE_ACCOUNT_1: name must not contain ":": expected name=username:password`,
		},
		{
			name:    "missing name, password ending with separators",
			environ: []string{"LCE_ACCOUNT_1=0151:p=w:"},
			wantErr: `LCE_ACCOUNT_1: name must not contain ":": expected name=username:password`,
		},
		{
			name:    "empty name",
			environ: []string{"LCE_ACCOUNT_1==0151:pwd"},
			wantErr: "LCE_ACCOUNT_1: name is required but missing",
		},
		{
			name:    "leading whitespace in name",
			environ: []string{"LCE_ACCOUNT_1= alice=0151:pwd"},
			wantErr: "LCE_ACCOUNT_1: name must not start or end with whitespace",
		},
		{
			name:    "trailing whitespace in name",
			environ: []string{"LCE_ACCOUNT_1=alice\t=0151:pwd"},
			wantErr: "LCE_ACCOUNT_1: name must not start or end with whitespace",
		},
		{
			name:    "inner whitespace in name is fine",
			environ: []string{"LCE_ACCOUNT_1=alice work=0151:pwd"},
			want:    []*lidlconnect.Account{{Name: "alice work", Username: "0151", Password: "pwd"}},
		},
		{
			// A label value must be valid UTF-8, or recording the account panics.
			name:    "invalid UTF-8 in name",
			environ: []string{"LCE_ACCOUNT_1=al\xffce=0151:pwd"},
			wantErr: "LCE_ACCOUNT_1: name must be valid UTF-8",
		},
		{
			name:    "non-ASCII name is fine",
			environ: []string{"LCE_ACCOUNT_1=jürgen=0151:pwd"},
			want:    []*lidlconnect.Account{{Name: "jürgen", Username: "0151", Password: "pwd"}},
		},
		{
			name:    "name is the username",
			environ: []string{"LCE_ACCOUNT_1=0151=0151:pwd"},
			wantErr: "LCE_ACCOUNT_1: name must differ from the username",
		},
		{
			name:    "missing password",
			environ: []string{"LCE_ACCOUNT_1=alice=0151:"},
			wantErr: "LCE_ACCOUNT_1: password is required but missing",
		},
		{
			name:    "missing id",
			environ: []string{"LCE_ACCOUNT_=alice=0151:pwd"},
			wantErr: "LCE_ACCOUNT_: missing <ID> suffix",
		},
		{
			name:    "duplicate name",
			environ: []string{"LCE_ACCOUNT_1=alice=0151:pwd1", "LCE_ACCOUNT_2=alice=0152:pwd2"},
			wantErr: `LCE_ACCOUNT_2: account name "alice" is already used by LCE_ACCOUNT_1`,
		},
		{
			name:    "duplicate username",
			environ: []string{"LCE_ACCOUNT_1=alice=0151:pwd1", "LCE_ACCOUNT_2=bob=0151:pwd1"},
			wantErr: "LCE_ACCOUNT_2: username is already used by LCE_ACCOUNT_1",
		},
		{
			name:    "removed vars are not an account",
			environ: []string{"LIDL_CONNECT_USERNAME=0151", "LIDL_CONNECT_PASSWORD=pwd", "LIDL_CONNECT_ACCOUNT_1=alice=0151:pwd"},
			wantErr: "no account configured: set LCE_ACCOUNT_<ID>=name=username:password",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			accounts, err := config.Accounts(tc.environ)
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
				require.Nil(t, accounts)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.want, accounts)
		})
	}
}
