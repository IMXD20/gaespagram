package telegram

import (
	"context"
	"errors"
	"fmt"

	"github.com/IMXD20/gaespagram/schema"
)

// GetActiveSessionsContext returns Telegram's current account authorization list.
func (c *Client) getActiveSessionsContext(ctx context.Context) (schema.TAccountAuthorizations, error) {
	value, err := c.Invoke(ctx, &schema.FAccountGetAuthorizations{})
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TAccountAuthorizations)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected sessions result %T", value)
	}
	return result, nil
}

// TerminateSessionContext revokes another authorization by its Telegram hash.
func (c *Client) terminateSessionContext(ctx context.Context, hash int64) error {
	if hash == 0 {
		return errors.New("telegram: session hash is required")
	}
	return c.invokeAccepted(ctx, &schema.FAccountResetAuthorization{Hash: hash})
}

// TerminateAllOtherSessionsContext revokes every other account authorization.
func (c *Client) terminateAllOtherSessionsContext(ctx context.Context) error {
	return c.invokeAccepted(ctx, &schema.FAuthResetAuthorizations{})
}

// GetPasswordHint retrieves the account's two-step verification hint.
// A nil hint means Telegram did not supply one.
func (c *Client) getPasswordHintContext(ctx context.Context) (*string, error) {
	value, err := c.Invoke(ctx, &schema.FAccountGetPassword{})
	if err != nil {
		return nil, err
	}
	password, ok := value.(*schema.CAccountPassword)
	if !ok || password == nil {
		return nil, fmt.Errorf("telegram: unexpected password result %T", value)
	}
	return password.Hint, nil
}

// AcceptTermsOfService accepts the exact terms identifier returned by Telegram.
func (c *Client) acceptTermsOfService(ctx context.Context, id schema.TDataJSON) error {
	if id == nil {
		return errors.New("telegram: terms identifier is required")
	}
	return c.invokeAccepted(ctx, &schema.FHelpAcceptTermsOfService{Id: id})
}
