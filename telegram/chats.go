package telegram

import (
	"context"
	"errors"
	"fmt"

	"github.com/IMXD20/gaespagram/schema"
)

// GetUsers retrieves the supplied users in Telegram's response format.
func (c *Client) getUsers(ctx context.Context, users []schema.TInputUser) ([]schema.TUser, error) {
	if len(users) == 0 {
		return nil, errors.New("telegram: at least one user is required")
	}
	for _, user := range users {
		if user == nil {
			return nil, errors.New("telegram: nil user")
		}
	}
	epoch := c.peerEpoch()
	value, err := c.Invoke(ctx, &schema.FUsersGetUsers{Id: users})
	if err != nil {
		return nil, err
	}
	result, ok := value.([]schema.TUser)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected users result %T", value)
	}
	c.rememberUsers(epoch, result)
	return result, nil
}

// GetMeContext returns the currently authorized user or bot.
func (c *Client) getMeContext(ctx context.Context) (*schema.CUser, error) {
	users, err := c.getUsers(ctx, []schema.TInputUser{&schema.CInputUserSelf{}})
	if err != nil {
		return nil, err
	}
	if len(users) != 1 {
		return nil, fmt.Errorf("telegram: expected one self user, got %d", len(users))
	}
	user, ok := users[0].(*schema.CUser)
	if !ok || user == nil {
		return nil, fmt.Errorf("telegram: unexpected self user %T", users[0])
	}
	return user, nil
}

// DialogOptions selects one page of dialogs. OffsetPeer defaults to the empty
// peer for the first page; subsequent offsets come from the previous response.
type DialogOptions struct {
	Limit                int32
	OffsetDate, OffsetID int32
	OffsetPeer           schema.TInputPeer
	FolderID             *int32
	ExcludePinned        bool
}

// GetDialogs fetches one page; Telegram's response includes the peer objects
// needed to construct the next page's offsets.
func (c *Client) getDialogsContext(ctx context.Context, options DialogOptions) (schema.TMessagesDialogs, error) {
	if options.Limit <= 0 || options.OffsetID < 0 || options.OffsetDate < 0 {
		return nil, errors.New("telegram: invalid dialog pagination")
	}
	peer := options.OffsetPeer
	if peer == nil {
		peer = &schema.CInputPeerEmpty{}
	}
	request := &schema.FMessagesGetDialogs{Limit: options.Limit, OffsetDate: options.OffsetDate, OffsetId: options.OffsetID, OffsetPeer: peer, FolderId: options.FolderID, ExcludePinned: options.ExcludePinned}
	epoch := c.peerEpoch()
	value, err := c.Invoke(ctx, request)
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TMessagesDialogs)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected dialogs result %T", value)
	}
	switch page := result.(type) {
	case *schema.CMessagesDialogs:
		c.rememberUsers(epoch, page.Users)
		c.rememberPeerChats(epoch, page.Chats)
	case *schema.CMessagesDialogsSlice:
		c.rememberUsers(epoch, page.Users)
		c.rememberPeerChats(epoch, page.Chats)
	}
	return result, nil
}

// GetChatsContext retrieves basic groups by ID, returning Telegram's chats response.
func (c *Client) getChatsContext(ctx context.Context, ids []int64) (schema.TMessagesChats, error) {
	if len(ids) == 0 {
		return nil, errors.New("telegram: chat IDs are required")
	}
	for _, id := range ids {
		if id <= 0 {
			return nil, errors.New("telegram: chat IDs must be positive")
		}
	}
	epoch := c.peerEpoch()
	value, err := c.Invoke(ctx, &schema.FMessagesGetChats{Id: ids})
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TMessagesChats)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected chats result %T", value)
	}
	if chats, ok := result.(*schema.CMessagesChats); ok {
		c.rememberPeerChats(epoch, chats.Chats)
	} else if chats, ok := result.(*schema.CMessagesChatsSlice); ok {
		c.rememberPeerChats(epoch, chats.Chats)
	}
	return result, nil
}

// GetChannelsContext retrieves channels or supergroups using input channel references.
func (c *Client) getChannelsContext(ctx context.Context, channels []schema.TInputChannel) (schema.TMessagesChats, error) {
	if len(channels) == 0 {
		return nil, errors.New("telegram: channels are required")
	}
	for _, channel := range channels {
		if channel == nil {
			return nil, errors.New("telegram: nil channel")
		}
	}
	epoch := c.peerEpoch()
	value, err := c.Invoke(ctx, &schema.FChannelsGetChannels{Id: channels})
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TMessagesChats)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected channels result %T", value)
	}
	if chats, ok := result.(*schema.CMessagesChats); ok {
		c.rememberPeerChats(epoch, chats.Chats)
	} else if chats, ok := result.(*schema.CMessagesChatsSlice); ok {
		c.rememberPeerChats(epoch, chats.Chats)
	}
	return result, nil
}

func (c *Client) rememberPeerChats(epoch chan struct{}, chats []schema.TChat) {
	for _, item := range chats {
		switch chat := item.(type) {
		case *schema.CChannel:
			if chat != nil && chat.AccessHash != nil && !chat.Min {
				c.rememberPeer(epoch, peerKey{channel: true, id: chat.Id}, *chat.AccessHash)
			}
		case *schema.CChannelForbidden:
			if chat != nil {
				c.rememberPeer(epoch, peerKey{channel: true, id: chat.Id}, chat.AccessHash)
			}
		}
	}
}

// JoinChatContext joins a public channel or supergroup given its input peer.
func (c *Client) joinChatContext(ctx context.Context, peer schema.TInputPeer) (schema.TUpdates, error) {
	channel, ok := inputChannel(peer)
	if !ok {
		return nil, errors.New("telegram: joining requires a channel peer")
	}
	value, err := c.Invoke(ctx, &schema.FChannelsJoinChannel{Channel: channel})
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TUpdates)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected join result %T", value)
	}
	return result, nil
}

// LeaveChatContext leaves a basic group, supergroup or channel.
func (c *Client) leaveChatContext(ctx context.Context, peer schema.TInputPeer) (schema.TUpdates, error) {
	var request schema.Request
	if channel, ok := inputChannel(peer); ok {
		request = &schema.FChannelsLeaveChannel{Channel: channel}
	} else if group, ok := peer.(*schema.CInputPeerChat); ok && group != nil && group.ChatId > 0 {
		request = &schema.FMessagesDeleteChatUser{ChatId: group.ChatId, UserId: &schema.CInputUserSelf{}}
	} else {
		return nil, errors.New("telegram: leaving requires a group or channel peer")
	}
	value, err := c.Invoke(ctx, request)
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TUpdates)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected leave result %T", value)
	}
	return result, nil
}
