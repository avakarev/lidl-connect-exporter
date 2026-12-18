package lidlconnect

import (
	"context"
	"fmt"
	"time"
)

// TariffOrOption is a tariff or a booked option that contributes to a consumption.
type TariffOrOption struct {
	ID           string                `json:"id"`
	Name         string                `json:"name"`
	Type         string                `json:"type"`
	Consumptions []ConsumptionsForUnit `json:"consumptions"`
}

// ConsumptionsForUnit is the usage of one consumption type (e.g. DATA) in one unit (e.g. GB).
type ConsumptionsForUnit struct {
	Consumed        float64          `json:"consumed"`
	Unit            string           `json:"unit"`
	FormattedUnit   string           `json:"formattedUnit"`
	Type            string           `json:"type"`
	Description     string           `json:"description"`
	ExpirationDate  string           `json:"expirationDate"`
	Left            float64          `json:"left"`
	Max             float64          `json:"max"`
	TariffOrOptions []TariffOrOption `json:"tariffOrOptions"`
}

// ExpiresAt returns the time the consumption expires, or false if the expiration date cannot be parsed.
func (c ConsumptionsForUnit) ExpiresAt() (time.Time, bool) {
	// RFC 3339 timestamps carry their own offset, so no location is needed.
	expiresAt, err := time.Parse(time.RFC3339, c.ExpirationDate)
	if err != nil {
		return time.Time{}, false
	}
	return expiresAt, true
}

// ExpiresIn returns the time left at t until the consumption expires.
// It is zero once expired, or if the expiration date cannot be parsed.
func (c ConsumptionsForUnit) ExpiresIn(t time.Time) time.Duration {
	expiresAt, ok := c.ExpiresAt()
	if !ok || expiresAt.Before(t) {
		return 0
	}
	return expiresAt.Sub(t)
}

// consumptionsData is the data field of the consumptions query response.
type consumptionsData struct {
	Consumptions struct {
		ConsumptionsForUnit []ConsumptionsForUnit `json:"consumptionsForUnit"`
	} `json:"consumptions"`
}

const consumptionsQuery = `query
	consumptions {
		consumptions {
			consumptionsForUnit {
				consumed
				unit
				formattedUnit
				type
				description
				expirationDate
				left
				max
				tariffOrOptions {
					name
					id
					type
					consumptions {
						consumed
						unit
						formattedUnit
						type
						description
						expirationDate
						left
						max
					}
				}
			}
		}
	}`

// GetConsumptions returns the current consumptions, one entry per type and unit.
func (c *Client) GetConsumptions(ctx context.Context) ([]ConsumptionsForUnit, error) {
	data, err := query[consumptionsData](ctx, c, "consumptions", consumptionsQuery)
	if err != nil {
		return nil, fmt.Errorf("get consumptions: %w", err)
	}
	return data.Consumptions.ConsumptionsForUnit, nil
}
