package telegram

import (
	"context"
	"errors"
	"fmt"

	"github.com/IMXD20/gaespagram/schema"
)

// MessageSearch configures one page of a chat or global search.
type MessageSearch struct {
	Query                             string
	Filter                            schema.TMessagesFilter
	MinDate, MaxDate, OffsetID, Limit int32
	From                              schema.TInputPeer
	TopicID                           *int32
}

func (c *Client) messagePage(ctx context.Context, request schema.Request) (schema.TMessagesMessages, error) {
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

// SearchMessagesContext retrieves one page of matching messages in a chat.
func (c *Client) searchMessagesContext(ctx context.Context, peer schema.TInputPeer, search MessageSearch) (schema.TMessagesMessages, error) {
	if peer == nil || search.Limit <= 0 || search.OffsetID < 0 || search.MinDate < 0 || search.MaxDate < 0 {
		return nil, errors.New("telegram: invalid message search")
	}
	filter := search.Filter
	if filter == nil {
		filter = &schema.CInputMessagesFilterEmpty{}
	}
	request := &schema.FMessagesSearch{Peer: peer, Q: search.Query, Filter: filter, MinDate: search.MinDate, MaxDate: search.MaxDate, OffsetId: search.OffsetID, Limit: search.Limit, TopMsgId: search.TopicID}
	if search.From != nil {
		request.FromId = &search.From
	}
	return c.messagePage(ctx, request)
}

// GlobalSearchOptions includes Telegram's cursor for the next global page.
type GlobalSearchOptions struct {
	Query                                         string
	Filter                                        schema.TMessagesFilter
	MinDate, MaxDate, OffsetRate, OffsetID, Limit int32
	OffsetPeer                                    schema.TInputPeer
	FolderID                                      *int32
}

// SearchGlobalContext retrieves one page of global message search results.
func (c *Client) searchGlobalContext(ctx context.Context, search GlobalSearchOptions) (schema.TMessagesMessages, error) {
	if search.Limit <= 0 || search.OffsetID < 0 || search.MinDate < 0 || search.MaxDate < 0 {
		return nil, errors.New("telegram: invalid global search")
	}
	filter, peer := search.Filter, search.OffsetPeer
	if filter == nil {
		filter = &schema.CInputMessagesFilterEmpty{}
	}
	if peer == nil {
		peer = &schema.CInputPeerEmpty{}
	}
	return c.messagePage(ctx, &schema.FMessagesSearchGlobal{Q: search.Query, Filter: filter, MinDate: search.MinDate, MaxDate: search.MaxDate, OffsetRate: search.OffsetRate, OffsetPeer: peer, OffsetId: search.OffsetID, Limit: search.Limit, FolderId: search.FolderID})
}

// GetDiscussionRepliesContext retrieves a page of replies for a message.
func (c *Client) getDiscussionRepliesContext(ctx context.Context, peer schema.TInputPeer, messageID, offsetID, limit int32) (schema.TMessagesMessages, error) {
	if peer == nil || messageID <= 0 || offsetID < 0 || limit <= 0 {
		return nil, errors.New("telegram: invalid discussion query")
	}
	return c.messagePage(ctx, &schema.FMessagesGetReplies{Peer: peer, MsgId: messageID, OffsetId: offsetID, Limit: limit})
}

// GetDiscussionMessageContext resolves the discussion message associated with a post.
func (c *Client) getDiscussionMessageContext(ctx context.Context, peer schema.TInputPeer, messageID int32) (schema.TMessagesDiscussionMessage, error) {
	if peer == nil || messageID <= 0 {
		return nil, errors.New("telegram: peer and positive message ID are required")
	}
	value, err := c.Invoke(ctx, &schema.FMessagesGetDiscussionMessage{Peer: peer, MsgId: messageID})
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TMessagesDiscussionMessage)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected discussion result %T", value)
	}
	return result, nil
}

// ViewMessagesContext gets view counts and optionally records the messages as viewed.
func (c *Client) viewMessagesContext(ctx context.Context, peer schema.TInputPeer, ids []int32, increment bool) (schema.TMessagesMessageViews, error) {
	if peer == nil || len(ids) == 0 {
		return nil, errors.New("telegram: peer and message IDs are required")
	}
	for _, id := range ids {
		if id <= 0 {
			return nil, errors.New("telegram: message IDs must be positive")
		}
	}
	value, err := c.Invoke(ctx, &schema.FMessagesGetMessagesViews{Peer: peer, Id: ids, Increment: increment})
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TMessagesMessageViews)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected views result %T", value)
	}
	return result, nil
}
