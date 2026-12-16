package lidlconnect

import (
	"fmt"
	"net/http"

	"github.com/avakarev/go-util/httputil"
)

const graphqlPath = "/api/graphql"

// graphqlRequest is the body of a GraphQL-over-HTTP request.
// An empty OperationName is omitted, which the spec treats the same as null.
type graphqlRequest struct {
	OperationName string `json:"operationName,omitempty"`
	Query         string `json:"query"`
	// Variables is sent as a JSON-encoded string, which is what the LIDL Connect API expects.
	Variables string `json:"variables"`
}

// graphqlResponse is the envelope of a GraphQL response. T is the shape of the data field.
type graphqlResponse[T any] struct {
	Data T `json:"data"`
}

// query runs a GraphQL query and returns its data field.
//
// It is a function rather than a method because Go methods cannot have type parameters.
func query[T any](c *Client, operationName, q string) (*T, error) {
	req := graphqlRequest{OperationName: operationName, Query: q, Variables: "{}"}
	var resp graphqlResponse[T]
	if err := c.graphql(req, &resp); err != nil {
		return nil, err
	}
	return &resp.Data, nil
}

// graphql posts the payload and decodes the response into destPtr.
// On 401 it logs in and retries once.
func (c *Client) graphql(payload, destPtr any) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	status, err := c.post(graphqlPath, payload, destPtr)
	if err != nil {
		return err
	}
	if status == http.StatusUnauthorized {
		if err := c.login(); err != nil {
			return fmt.Errorf("login: %w", err)
		}
		if status, err = c.post(graphqlPath, payload, destPtr); err != nil {
			return err
		}
	}
	return httputil.ExpectStatus(http.StatusOK, status)
}
