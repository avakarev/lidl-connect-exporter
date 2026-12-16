package lidlconnect

import "fmt"

// BookedTariff represents tariff attributes
type BookedTariff struct {
	TariffID string `json:"tariffId"`
	Name     string `json:"name"`
	// BasicFee is in cents
	BasicFee   int64 `json:"basicFee"`
	Cancelable bool  `json:"cancelable"`
}

// tariffsData is the data field of the bookedTariff query response
type tariffsData struct {
	Tariffs struct {
		BookedTariff BookedTariff `json:"bookedTariff"`
	} `json:"tariffs"`
}

const bookedTariffQuery = `query
	bookedTariff {
		tariffs {
			bookedTariff {
				tariffId
				name
				basicFee
				cancelable
			}
		}
	}`

// GetBookedTariff returns booked tariff
func (c *Client) GetBookedTariff() (*BookedTariff, error) {
	// Sent without an operation name, unlike the other queries; kept as is to not change what the API receives.
	data, err := query[tariffsData](c, "", bookedTariffQuery)
	if err != nil {
		return nil, fmt.Errorf("get booked tariff: %w", err)
	}
	return &data.Tariffs.BookedTariff, nil
}
