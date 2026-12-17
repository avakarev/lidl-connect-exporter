package lidlconnect_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/avakarev/lidl-connect-exporter/internal/lidlconnect"
)

func TestGetBookedTariff(t *testing.T) {
	tariff, err := newMockedClient(t, "booked_tariff.json").GetBookedTariff(t.Context())
	require.NoError(t, err)

	require.Equal(t, &lidlconnect.BookedTariff{
		TariffID:   "128",
		Name:       "Data S",
		BasicFee:   299,
		Cancelable: true,
	}, tariff)
}
