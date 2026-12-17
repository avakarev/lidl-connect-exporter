package lidlconnect

import (
	"context"
	"fmt"
)

// Customer is the account holder of the SIM.
type Customer struct {
	// Balance is the prepaid credit in cents.
	Balance int64 `json:"balance"`
}

// BalanceInfo is the result of the balanceInfo query.
type BalanceInfo struct {
	CurrentCustomer Customer `json:"currentCustomer"`
}

const balanceInfoQuery = `query
	balanceInfo {
		currentCustomer {
			balance
		}
	}`

// GetBalanceInfo returns the customer's current balance.
func (c *Client) GetBalanceInfo(ctx context.Context) (*BalanceInfo, error) {
	data, err := query[BalanceInfo](ctx, c, "balanceInfo", balanceInfoQuery)
	if err != nil {
		return nil, fmt.Errorf("get balance info: %w", err)
	}
	return data, nil
}
