package telegram

import (
	"context"
	"errors"
	"fmt"

	"github.com/IMXD20/gaespagram/schema"
)

// ProfileEdit distinguishes unchanged fields from fields set to empty.
type ProfileEdit struct{ FirstName, LastName, About *string }

// UpdateProfile updates the selected account profile fields.
func (c *Client) updateProfile(ctx context.Context, edit ProfileEdit) (schema.TUser, error) {
	if edit.FirstName == nil && edit.LastName == nil && edit.About == nil {
		return nil, errors.New("telegram: no profile fields supplied")
	}
	value, err := c.Invoke(ctx, &schema.FAccountUpdateProfile{FirstName: edit.FirstName, LastName: edit.LastName, About: edit.About})
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TUser)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected profile result %T", value)
	}
	return result, nil
}

// SetUsernameContext changes the account username; an empty value removes it.
func (c *Client) setUsernameContext(ctx context.Context, username string) (schema.TUser, error) {
	value, err := c.Invoke(ctx, &schema.FAccountUpdateUsername{Username: username})
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TUser)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected username result %T", value)
	}
	return result, nil
}

// UpdateStatusContext changes the account's online status.
func (c *Client) updateStatusContext(ctx context.Context, online bool) error {
	return c.invokeAccepted(ctx, &schema.FAccountUpdateStatus{Offline: !online})
}

// SetBirthdateContext sets a birthday, or removes it when birthday is nil.
func (c *Client) setBirthdateContext(ctx context.Context, birthday schema.TBirthday) error {
	request := &schema.FAccountUpdateBirthday{}
	if birthday != nil {
		request.Birthday = &birthday
	}
	return c.invokeAccepted(ctx, request)
}

// BlockUserContext blocks a peer from contacting the current account.
func (c *Client) blockUserContext(ctx context.Context, peer schema.TInputPeer) error {
	if peer == nil {
		return errors.New("telegram: peer is required")
	}
	return c.invokeAccepted(ctx, &schema.FContactsBlock{Id: peer})
}

// UnblockUserContext removes a peer from the account's block list.
func (c *Client) unblockUserContext(ctx context.Context, peer schema.TInputPeer) error {
	if peer == nil {
		return errors.New("telegram: peer is required")
	}
	return c.invokeAccepted(ctx, &schema.FContactsUnblock{Id: peer})
}
