package telegram

import (
	"context"
	"errors"
	"fmt"

	"github.com/IMXD20/gaespagram/schema"
)

// CreateGroupContext creates a basic group and returns invite results and updates.
func (c *Client) CreateGroupContext(ctx context.Context, title string, users []schema.TInputUser) (schema.TMessagesInvitedUsers, error) {
	if title == "" || len(users) == 0 {
		return nil, errors.New("telegram: title and users are required")
	}
	for _, user := range users {
		if user == nil {
			return nil, errors.New("telegram: nil user")
		}
	}
	value, err := c.Invoke(ctx, &schema.FMessagesCreateChat{Title: title, Users: users})
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TMessagesInvitedUsers)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected group result %T", value)
	}
	return result, nil
}

// CreateChannelContext creates a broadcast channel.
func (c *Client) CreateChannelContext(ctx context.Context, title, about string) (schema.TUpdates, error) {
	if title == "" {
		return nil, errors.New("telegram: title is required")
	}
	return c.invokeUpdates(ctx, &schema.FChannelsCreateChannel{Title: title, About: about, Broadcast: true})
}

// CreateSupergroupContext creates a supergroup, optionally with forum topics enabled.
func (c *Client) CreateSupergroupContext(ctx context.Context, title, about string, forum bool) (schema.TUpdates, error) {
	if title == "" {
		return nil, errors.New("telegram: title is required")
	}
	return c.invokeUpdates(ctx, &schema.FChannelsCreateChannel{Title: title, About: about, Megagroup: true, Forum: forum})
}

// SetChatTitleContext changes a basic group, supergroup or channel title.
func (c *Client) SetChatTitleContext(ctx context.Context, peer schema.TInputPeer, title string) (schema.TUpdates, error) {
	if title == "" {
		return nil, errors.New("telegram: title is required")
	}
	if channel, ok := inputChannel(peer); ok {
		return c.invokeUpdates(ctx, &schema.FChannelsEditTitle{Channel: channel, Title: title})
	}
	if group, ok := peer.(*schema.CInputPeerChat); ok && group != nil && group.ChatId > 0 {
		return c.invokeUpdates(ctx, &schema.FMessagesEditChatTitle{ChatId: group.ChatId, Title: title})
	}
	return nil, errors.New("telegram: group or channel peer is required")
}

// SetChatDescriptionContext updates a group's or channel's description.
func (c *Client) SetChatDescriptionContext(ctx context.Context, peer schema.TInputPeer, about string) error {
	if peer == nil {
		return errors.New("telegram: peer is required")
	}
	return c.invokeAccepted(ctx, &schema.FMessagesEditChatAbout{Peer: peer, About: about})
}

// SetChatUsernameContext changes a channel or supergroup username; empty removes it.
func (c *Client) SetChatUsernameContext(ctx context.Context, peer schema.TInputPeer, username string) error {
	channel, ok := inputChannel(peer)
	if !ok {
		return errors.New("telegram: channel peer is required")
	}
	return c.invokeAccepted(ctx, &schema.FChannelsUpdateUsername{Channel: channel, Username: username})
}

// SetChatPermissionsContext sets default banned rights for a group or channel.
func (c *Client) SetChatPermissionsContext(ctx context.Context, peer schema.TInputPeer, rights schema.TChatBannedRights) (schema.TUpdates, error) {
	if peer == nil || rights == nil {
		return nil, errors.New("telegram: peer and rights are required")
	}
	return c.invokeUpdates(ctx, &schema.FMessagesEditChatDefaultBannedRights{Peer: peer, BannedRights: rights})
}

// SetSlowModeContext changes the delay between messages in a supergroup.
func (c *Client) SetSlowModeContext(ctx context.Context, peer schema.TInputPeer, seconds int32) (schema.TUpdates, error) {
	channel, ok := inputChannel(peer)
	if !ok || seconds < 0 {
		return nil, errors.New("telegram: invalid slow mode")
	}
	return c.invokeUpdates(ctx, &schema.FChannelsToggleSlowMode{Channel: channel, Seconds: seconds})
}

// PromoteChatMemberContext sets channel administrator rights and optional rank.
func (c *Client) PromoteChatMemberContext(ctx context.Context, peer schema.TInputPeer, user schema.TInputUser, rights schema.TChatAdminRights, rank *string) (schema.TUpdates, error) {
	channel, ok := inputChannel(peer)
	if !ok || user == nil || rights == nil {
		return nil, errors.New("telegram: channel, user and admin rights are required")
	}
	return c.invokeUpdates(ctx, &schema.FChannelsEditAdmin{Channel: channel, UserId: user, AdminRights: rights, Rank: rank})
}
