package lidlconnect_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/avakarev/lidl-connect-exporter/internal/lidlconnect"
)

func TestGetBalanceInfo(t *testing.T) {
	balance, err := newMockedClient(t, "balance_info.json").GetBalanceInfo(t.Context())
	require.NoError(t, err)

	require.Equal(t, &lidlconnect.BalanceInfo{
		CurrentCustomer: lidlconnect.Customer{Balance: 701},
	}, balance)
}
