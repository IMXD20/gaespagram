package telegram

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/IMXD20/gaespagram/schema"
)

// SendMessageOptions controls optional message properties.
type SendMessageOptions struct {
	Silent    bool
	NoWebpage bool
	ReplyTo   schema.TInputReplyTo
	Entities  []schema.TMessageEntity
}

// SendMessage sends text to an input peer. The returned updates are also
// delivered to the client's update stream. A DeliveryError means the outcome
// is unknown; blindly retrying can send the message twice.
func (c *Client) SendMessageContext(ctx context.Context, peer schema.TInputPeer, text string, options *SendMessageOptions) (schema.TUpdates, error) {
	if peer == nil || text == "" {
		return nil, errors.New("telegram: peer and message text are required")
	}
	var random [8]byte
	if _, err := rand.Read(random[:]); err != nil {
		return nil, err
	}
	req := &schema.FMessagesSendMessage{Peer: peer, Message: text, RandomId: int64(binary.LittleEndian.Uint64(random[:]))}
	if options != nil {
		req.Silent, req.NoWebpage = options.Silent, options.NoWebpage
		if options.ReplyTo != nil {
			req.ReplyTo = &options.ReplyTo
		}
		if options.Entities != nil {
			req.Entities = &options.Entities
		}
	}
	value, err := c.Invoke(ctx, req)
	if err != nil {
		return nil, err
	}
	updates, ok := value.(schema.TUpdates)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected send message result %T", value)
	}
	return updates, nil
}

func inputChannel(peer schema.TInputPeer) (schema.TInputChannel, bool) {
	switch p := peer.(type) {
	case *schema.CInputPeerChannel:
		if p != nil {
			return &schema.CInputChannel{ChannelId: p.ChannelId, AccessHash: p.AccessHash}, true
		}
	case *schema.CInputPeerChannelFromMessage:
		if p != nil {
			return &schema.CInputChannelFromMessage{Peer: p.Peer, MsgId: p.MsgId, ChannelId: p.ChannelId}, true
		}
	}
	return nil, false
}

// GetMessages retrieves messages by ID from a peer. Channel IDs require the
// channel-specific API; for other peers Telegram uses account-wide message IDs.
func (c *Client) GetMessagesContext(ctx context.Context, peer schema.TInputPeer, ids []int32) (schema.TMessagesMessages, error) {
	if peer == nil || len(ids) == 0 {
		return nil, errors.New("telegram: peer and message IDs are required")
	}
	inputs := make([]schema.TInputMessage, len(ids))
	for i, id := range ids {
		if id <= 0 {
			return nil, errors.New("telegram: message IDs must be positive")
		}
		inputs[i] = &schema.CInputMessageID{Id: id}
	}
	var request schema.Request = &schema.FMessagesGetMessages{Id: inputs}
	if channel, ok := inputChannel(peer); ok {
		request = &schema.FChannelsGetMessages{Channel: channel, Id: inputs}
	}
	value, err := c.Invoke(ctx, request)
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TMessagesMessages)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected messages result %T", value)
	}
	return result, nil
}

// GetChatHistory retrieves one history page. Pass the last message ID as
// offsetID to continue, and use the response's concrete type for pagination.
func (c *Client) GetChatHistory(ctx context.Context, peer schema.TInputPeer, offsetID, limit int32) (schema.TMessagesMessages, error) {
	if peer == nil || offsetID < 0 || limit <= 0 {
		return nil, errors.New("telegram: invalid history parameters")
	}
	value, err := c.Invoke(ctx, &schema.FMessagesGetHistory{Peer: peer, OffsetId: offsetID, Limit: limit})
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TMessagesMessages)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected history result %T", value)
	}
	return result, nil
}

// EditMessageTextContext replaces the text of an existing message.
func (c *Client) EditMessageTextContext(ctx context.Context, peer schema.TInputPeer, id int32, text string) (schema.TUpdates, error) {
	if peer == nil || id <= 0 || text == "" {
		return nil, errors.New("telegram: peer, positive message ID and text are required")
	}
	value, err := c.Invoke(ctx, &schema.FMessagesEditMessage{Peer: peer, Id: id, Message: &text})
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TUpdates)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected edit result %T", value)
	}
	return result, nil
}

// DeleteMessages deletes messages. Revoke controls deletion for both parties
// in ordinary chats; channel deletion is always applied to the channel.
func (c *Client) DeleteMessagesContext(ctx context.Context, peer schema.TInputPeer, ids []int32, revoke bool) (schema.TMessagesAffectedMessages, error) {
	if peer == nil || len(ids) == 0 {
		return nil, errors.New("telegram: peer and message IDs are required")
	}
	for _, id := range ids {
		if id <= 0 {
			return nil, errors.New("telegram: message IDs must be positive")
		}
	}
	var request schema.Request = &schema.FMessagesDeleteMessages{Id: ids, Revoke: revoke}
	if channel, ok := inputChannel(peer); ok {
		request = &schema.FChannelsDeleteMessages{Channel: channel, Id: ids}
	}
	value, err := c.Invoke(ctx, request)
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TMessagesAffectedMessages)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected delete result %T", value)
	}
	return result, nil
}

// ReadChatHistory marks messages through maxID as read; zero means the latest.
func (c *Client) ReadChatHistory(ctx context.Context, peer schema.TInputPeer, maxID int32) error {
	if peer == nil || maxID < 0 {
		return errors.New("telegram: invalid read-history parameters")
	}
	var request schema.Request = &schema.FMessagesReadHistory{Peer: peer, MaxId: maxID}
	if channel, ok := inputChannel(peer); ok {
		request = &schema.FChannelsReadHistory{Channel: channel, MaxId: maxID}
	}
	_, err := c.Invoke(ctx, request)
	return err
}

func (c *Client) invokeUpdates(ctx context.Context, request schema.Request) (schema.TUpdates, error) {
	value, err := c.Invoke(ctx, request)
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TUpdates)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected updates result %T", value)
	}
	return result, nil
}

// ForwardOptions controls forwarding behavior.
type ForwardOptions struct {
	Silent, DropAuthor, DropMediaCaptions bool
	ReplyTo                               schema.TInputReplyTo
}

// ForwardMessages forwards messages in the order supplied. As with other
// mutating RPCs, a DeliveryError leaves the outcome unknown.
func (c *Client) ForwardMessagesContext(ctx context.Context, from, to schema.TInputPeer, ids []int32, options *ForwardOptions) (schema.TUpdates, error) {
	if from == nil || to == nil || len(ids) == 0 {
		return nil, errors.New("telegram: source, destination and message IDs are required")
	}
	randomIDs := make([]int64, len(ids))
	for i, id := range ids {
		if id <= 0 {
			return nil, errors.New("telegram: message IDs must be positive")
		}
		var random [8]byte
		if _, err := rand.Read(random[:]); err != nil {
			return nil, err
		}
		randomIDs[i] = int64(binary.LittleEndian.Uint64(random[:]))
	}
	request := &schema.FMessagesForwardMessages{FromPeer: from, ToPeer: to, Id: ids, RandomId: randomIDs}
	if options != nil {
		request.Silent, request.DropAuthor, request.DropMediaCaptions = options.Silent, options.DropAuthor, options.DropMediaCaptions
		if options.ReplyTo != nil {
			request.ReplyTo = &options.ReplyTo
		}
	}
	return c.invokeUpdates(ctx, request)
}

// SetReaction replaces the account's reactions on a message. An empty slice
// removes reactions; reaction values may represent emoji or custom emoji.
func (c *Client) SetReactionContext(ctx context.Context, peer schema.TInputPeer, id int32, reactions []schema.TReaction, big bool) (schema.TUpdates, error) {
	if peer == nil || id <= 0 {
		return nil, errors.New("telegram: peer and positive message ID are required")
	}
	if reactions == nil {
		reactions = []schema.TReaction{}
	}
	for _, reaction := range reactions {
		if reaction == nil {
			return nil, errors.New("telegram: nil reaction")
		}
	}
	return c.invokeUpdates(ctx, &schema.FMessagesSendReaction{Peer: peer, MsgId: id, Reaction: &reactions, Big: big})
}

// SendChatActionContext sends a typing, upload, cancel or other Telegram action.
func (c *Client) SendChatActionContext(ctx context.Context, peer schema.TInputPeer, action schema.TSendMessageAction, topicID *int32) error {
	if peer == nil || action == nil || (topicID != nil && *topicID <= 0) {
		return errors.New("telegram: invalid chat action")
	}
	value, err := c.Invoke(ctx, &schema.FMessagesSetTyping{Peer: peer, Action: action, TopMsgId: topicID})
	if err != nil {
		return err
	}
	if accepted, ok := value.(bool); !ok || !accepted {
		return fmt.Errorf("telegram: chat action was not accepted")
	}
	return nil
}

// PinMessageContext pins a message. Silent suppresses pin notifications when allowed.
func (c *Client) PinMessageContext(ctx context.Context, peer schema.TInputPeer, id int32, silent bool) (schema.TUpdates, error) {
	if peer == nil || id <= 0 {
		return nil, errors.New("telegram: peer and positive message ID are required")
	}
	return c.invokeUpdates(ctx, &schema.FMessagesUpdatePinnedMessage{Peer: peer, Id: id, Silent: silent})
}

// UnpinMessageContext unpins the specified message.
func (c *Client) UnpinMessageContext(ctx context.Context, peer schema.TInputPeer, id int32) (schema.TUpdates, error) {
	if peer == nil || id <= 0 {
		return nil, errors.New("telegram: peer and positive message ID are required")
	}
	return c.invokeUpdates(ctx, &schema.FMessagesUpdatePinnedMessage{Peer: peer, Id: id, Unpin: true})
}
