package telegram

import (
	"context"
	"errors"
	"fmt"

	"github.com/IMXD20/gaespagram/schema"
)

// InviteOptions controls invite expiry, usage, approval and title.
type InviteOptions struct {
	ExpireDate    *int32
	UsageLimit    *int32
	RequestNeeded bool
	Title         *string
}

// CreateChatInviteLinkContext creates a link for a group or channel.
func (c *Client) CreateChatInviteLinkContext(ctx context.Context, peer schema.TInputPeer, options InviteOptions) (schema.TExportedChatInvite, error) {
	if peer == nil || (options.ExpireDate != nil && *options.ExpireDate < 0) || (options.UsageLimit != nil && *options.UsageLimit < 0) {
		return nil, errors.New("telegram: invalid invite options")
	}
	value, err := c.Invoke(ctx, &schema.FMessagesExportChatInvite{Peer: peer, ExpireDate: options.ExpireDate, UsageLimit: options.UsageLimit, RequestNeeded: options.RequestNeeded, Title: options.Title})
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TExportedChatInvite)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected invite result %T", value)
	}
	return result, nil
}

// InviteEditOptions uses pointers to distinguish unchanged from zero values.
type InviteEditOptions struct {
	ExpireDate, UsageLimit *int32
	RequestNeeded          *bool
	Title                  *string
	Revoke                 bool
}

// EditChatInviteLink updates or revokes an existing invite link.
func (c *Client) EditChatInviteLink(ctx context.Context, peer schema.TInputPeer, link string, options InviteEditOptions) (schema.TMessagesExportedChatInvite, error) {
	if peer == nil || link == "" || (options.ExpireDate != nil && *options.ExpireDate < 0) || (options.UsageLimit != nil && *options.UsageLimit < 0) {
		return nil, errors.New("telegram: invalid invite edit")
	}
	value, err := c.Invoke(ctx, &schema.FMessagesEditExportedChatInvite{Peer: peer, Link: link, Revoked: options.Revoke, ExpireDate: options.ExpireDate, UsageLimit: options.UsageLimit, RequestNeeded: options.RequestNeeded, Title: options.Title})
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TMessagesExportedChatInvite)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected invite edit result %T", value)
	}
	return result, nil
}

// GetChatInviteLinkContext retrieves an exported invite by its full link.
func (c *Client) GetChatInviteLinkContext(ctx context.Context, peer schema.TInputPeer, link string) (schema.TMessagesExportedChatInvite, error) {
	if peer == nil || link == "" {
		return nil, errors.New("telegram: peer and invite link are required")
	}
	value, err := c.Invoke(ctx, &schema.FMessagesGetExportedChatInvite{Peer: peer, Link: link})
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TMessagesExportedChatInvite)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected invite result %T", value)
	}
	return result, nil
}

// DeleteChatInviteLinkContext deletes a revoked invite link.
func (c *Client) DeleteChatInviteLinkContext(ctx context.Context, peer schema.TInputPeer, link string) error {
	if peer == nil || link == "" {
		return errors.New("telegram: peer and invite link are required")
	}
	return c.invokeAccepted(ctx, &schema.FMessagesDeleteExportedChatInvite{Peer: peer, Link: link})
}

// JoinChatByInviteContext joins a chat using the hash portion of a private invite URL.
func (c *Client) JoinChatByInviteContext(ctx context.Context, hash string) (schema.TUpdates, error) {
	if hash == "" {
		return nil, errors.New("telegram: invite hash is required")
	}
	return c.invokeUpdates(ctx, &schema.FMessagesImportChatInvite{Hash: hash})
}

// SetChatJoinRequestContext approves or declines one user's pending join request.
func (c *Client) SetChatJoinRequestContext(ctx context.Context, peer schema.TInputPeer, user schema.TInputUser, approve bool) (schema.TUpdates, error) {
	if peer == nil || user == nil {
		return nil, errors.New("telegram: peer and user are required")
	}
	return c.invokeUpdates(ctx, &schema.FMessagesHideChatJoinRequest{Peer: peer, UserId: user, Approved: approve})
}

// SetAllChatJoinRequests approves or declines pending requests, optionally
// restricting the operation to requests made through a particular invite.
func (c *Client) SetAllChatJoinRequestsContext(ctx context.Context, peer schema.TInputPeer, link *string, approve bool) (schema.TUpdates, error) {
	if peer == nil {
		return nil, errors.New("telegram: peer is required")
	}
	return c.invokeUpdates(ctx, &schema.FMessagesHideAllChatJoinRequests{Peer: peer, Link: link, Approved: approve})
}
