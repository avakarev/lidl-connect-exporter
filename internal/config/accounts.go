// Package config parses environment variables into typed configuration shared by the commands.
// It never reads the environment itself: callers in cmd/ pass it in (e.g. os.Environ()).
package config

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/avakarev/lidl-connect-exporter/internal/lidlconnect"
)

// AccountEnvPrefix starts the name of every account env var: LCE_ACCOUNT_<ID>=name=username:password.
const AccountEnvPrefix = "LCE_ACCOUNT_"

// accountFormat is the format of an account env var value, as spelled in errors and the README.
const accountFormat = "name=username:password"

var (
	errNoAccounts       = errors.New("no account configured: set " + AccountEnvPrefix + "<ID>=" + accountFormat)
	errBadAccountFormat = errors.New("bad format: expected " + accountFormat)
	errNameMissing      = errors.New("name is required but missing")
	errNameIsUsername   = errors.New("name must differ from the username")
	errColonInName      = errors.New(`name must not contain ":": expected ` + accountFormat)
	errSpaceAroundName  = errors.New("name must not start or end with whitespace")
	errNameNotUTF8      = errors.New("name must be valid UTF-8")
)

// Accounts returns the accounts defined in environ (as returned by os.Environ), in lexical env var name order.
//
// Each LCE_ACCOUNT_<ID> env var defines one account as name=username:password.
// At least one account is required; account names and usernames must be unique.
//
// Errors name the offending env var but never include its credentials. Only the account name,
// which is exported as a label anyway, may appear in an error.
func Accounts(environ []string) ([]*lidlconnect.Account, error) {
	env := make(map[string]string)
	for _, kv := range environ {
		if k, v, _ := strings.Cut(kv, "="); strings.HasPrefix(k, AccountEnvPrefix) {
			env[k] = v
		}
	}
	if len(env) == 0 {
		return nil, errNoAccounts
	}
	keys := slices.Sorted(maps.Keys(env))

	accounts := make([]*lidlconnect.Account, 0, len(keys))
	byName := make(map[string]string, len(keys))     // account name -> env var
	byUsername := make(map[string]string, len(keys)) // username -> env var
	for _, k := range keys {
		if k == AccountEnvPrefix {
			return nil, fmt.Errorf("%s: missing <ID> suffix", k)
		}
		acc, err := parseAccount(env[k])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", k, err)
		}
		// The name is a metric label, so it may appear in errors; the username may not.
		if other, ok := byName[acc.Name]; ok {
			return nil, fmt.Errorf("%s: account name %q is already used by %s", k, acc.Name, other)
		}
		if other, ok := byUsername[acc.Username]; ok {
			return nil, fmt.Errorf("%s: username is already used by %s", k, other)
		}
		byName[acc.Name] = k
		byUsername[acc.Username] = k
		accounts = append(accounts, acc)
	}
	return accounts, nil
}

// parseAccount parses and validates an account value of the form name=username:password.
// The name is everything before the first "=", the username everything between it and the next ":".
func parseAccount(s string) (*lidlconnect.Account, error) {
	name, creds, ok := strings.Cut(s, "=")
	if !ok {
		return nil, errBadAccountFormat
	}
	usr, pwd, ok := strings.Cut(creds, ":")
	if !ok {
		return nil, errBadAccountFormat
	}
	acc := &lidlconnect.Account{Name: name, Username: usr, Password: pwd}
	if err := validateName(acc.Name, acc.Username); err != nil {
		return nil, err
	}
	if err := acc.Validate(); err != nil {
		return nil, err
	}
	return acc, nil
}

// validateName rejects account names that can't safely become the account label value:
//   - an empty name, or one equal to the username, which would export the MSISDN;
//   - a name with ":", which hints at a missing name part: in username:password with a "=" in the password,
//     the name would be the username and part of the password;
//   - invalid UTF-8, which would make every recording of the account panic;
//   - surrounding whitespace, which is almost always a typo that yields a confusing label.
func validateName(name, username string) error {
	switch {
	case name == "":
		return errNameMissing
	case strings.Contains(name, ":"):
		return errColonInName
	case name == username:
		return errNameIsUsername
	case !utf8.ValidString(name):
		return errNameNotUTF8
	case strings.TrimSpace(name) != name:
		return errSpaceAroundName
	}
	return nil
}
