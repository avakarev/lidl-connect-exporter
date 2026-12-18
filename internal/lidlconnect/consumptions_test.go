package lidlconnect_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/avakarev/lidl-connect-exporter/internal/lidlconnect"
)

func TestGetConsumptions(t *testing.T) {
	consumptions, err := newMockedClient(t, "consumptions.json").GetConsumptions(t.Context())
	require.NoError(t, err)

	require.Equal(t, []lidlconnect.ConsumptionsForUnit{{
		Consumed:       1.05,
		Unit:           "GB",
		FormattedUnit:  "GB",
		Type:           "DATA",
		Description:    "1.05 GB von insgesamt 7.73 GB verbraucht",
		ExpirationDate: "2022-09-29T12:51:12+02:00",
		Left:           6.68,
		Max:            7.73,
		TariffOrOptions: []lidlconnect.TariffOrOption{{
			ID:   "CCS_92037",
			Name: "7 GB Geschenk",
			Type: "Tariffoption",
			Consumptions: []lidlconnect.ConsumptionsForUnit{{
				Consumed:       0.32,
				Unit:           "GB",
				FormattedUnit:  "GB",
				Type:           "DATA",
				Description:    "0.32 GB von insgesamt 7 GB verbraucht",
				ExpirationDate: "2022-09-29T12:51:12+02:00",
				Left:           6.68,
				Max:            7,
			}},
		}, {
			ID:   "128",
			Name: "Data S",
			Type: "Tariff",
			Consumptions: []lidlconnect.ConsumptionsForUnit{{
				Consumed:       750,
				Unit:           "MB",
				FormattedUnit:  "MB",
				Type:           "DATA",
				Description:    "750 MB von insgesamt 750 MB verbraucht",
				ExpirationDate: "2022-09-20T00:00:00+02:00",
				Max:            750,
			}},
		}},
	}}, consumptions)
}

func TestConsumptionsForUnitExpiresIn(t *testing.T) {
	consumptions, err := newMockedClient(t, "consumptions.json").GetConsumptions(t.Context())
	require.NoError(t, err)
	require.Len(t, consumptions, 1)

	before, err := time.Parse(time.RFC3339, "2022-09-15T01:22:21+02:00")
	require.NoError(t, err)
	require.Equal(t, 1250931*time.Second, consumptions[0].ExpiresIn(before))

	after, err := time.Parse(time.RFC3339, "2022-09-29T12:51:13+02:00")
	require.NoError(t, err)
	require.Equal(t, time.Duration(0), consumptions[0].ExpiresIn(after))
}

func TestConsumptionsForUnitExpiresAt(t *testing.T) {
	want, err := time.Parse(time.RFC3339, "2022-09-29T12:51:12+02:00")
	require.NoError(t, err)

	expiresAt, ok := lidlconnect.ConsumptionsForUnit{ExpirationDate: "2022-09-29T12:51:12+02:00"}.ExpiresAt()
	require.True(t, ok)
	require.True(t, want.Equal(expiresAt), "got %s", expiresAt)

	expiresAt, ok = lidlconnect.ConsumptionsForUnit{ExpirationDate: "not a date"}.ExpiresAt()
	require.False(t, ok)
	require.True(t, expiresAt.IsZero())
}
