package lidlconnect

import "errors"

// Account holds the login credentials of one SIM.
type Account struct {
	// Name identifies the account. It is exported as the account label, so it must not hold credentials.
	// The client doesn't use it to log in; internal/config validates it.
	Name string
	// Username is the SIM's MSISDN (Rufnummer).
	Username string
	Password string // #nosec G117
}

// Validate reports an error if a credential needed to log in is missing.
func (acc *Account) Validate() error {
	if acc.Username == "" {
		return errors.New("username is required but missing")
	}
	if acc.Password == "" {
		return errors.New("password is required but missing")
	}
	return nil
}
