package lidlconnect

import "fmt"

// Customer represents customer attributes
type Customer struct {
	// Balance is in cents
	Balance int64 `json:"balance"`
}

// BalanceInfo represents customer's status
type BalanceInfo struct {
	CurrentCustomer Customer `json:"currentCustomer"`
}

const balanceInfoQuery = `query
	balanceInfo {
		currentCustomer {
			balance
		}
	}`

// GetBalanceInfo returns current state of the customer's balance
func (c *Client) GetBalanceInfo() (*BalanceInfo, error) {
	data, err := query[BalanceInfo](c, "balanceInfo", balanceInfoQuery)
	if err != nil {
		return nil, fmt.Errorf("get balance info: %w", err)
	}
	return data, nil
}
