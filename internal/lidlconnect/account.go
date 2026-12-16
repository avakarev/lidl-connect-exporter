package lidlconnect

import (
	"errors"
	"strings"
)

var errBadAccountFormat = errors.New("bad format: expected name=usr:pwd")

// Account holds account credentials
type Account struct {
	Name     string
	Username string
	Password string // #nosec G117
}

// Validate checks account validity
func (acc *Account) Validate() error {
	if acc.Username == "" {
		return errors.New("username is required but missing")
	}
	if acc.Password == "" {
		return errors.New("password is required but missing")
	}
	if acc.Name == "" {
		return errors.New("name is required but missing")
	}
	return nil
}

// ParseAccount parses an account string of the form name=usr:pwd
func ParseAccount(accStr string) (*Account, error) {
	name, creds, ok := strings.Cut(accStr, "=")
	if !ok {
		return nil, errBadAccountFormat
	}

	usr, pwd, ok := strings.Cut(creds, ":")
	if !ok {
		return nil, errBadAccountFormat
	}

	acc := &Account{
		Name:     name,
		Username: usr,
		Password: pwd,
	}

	if err := acc.Validate(); err != nil {
		return nil, err
	}
	return acc, nil
}
