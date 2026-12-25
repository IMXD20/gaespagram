package telegram

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/IMXD20/gaespagram/schema"
)

// Target is a peer reference accepted by the high-level Client methods. Use Username, PeerID or InputPeer
// for readable code, or pass a string, integer ID, or schema.TInputPeer directly.
type Target struct{ value any }

// Username creates a target from a public Telegram username, with or without @.
func Username(value string) Target { return Target{value: value} }

// PeerID creates a target from a Bot API style numeric ID.
func PeerID(value int64) Target { return Target{value: value} }

// InputPeer wraps an already-resolved TL peer for advanced callers.
func InputPeer(value schema.TInputPeer) Target { return Target{value: value} }

// MessageOptions contains common message options without requiring TL types.
type MessageOptions struct {
	Silent             bool
	DisableLinkPreview bool
	ReplyToID          int32
}

// HistoryOptions selects a message history page. OffsetID zero starts at latest.
type HistoryOptions struct {
	OffsetID int32
	Limit    int32
}

// ResolveUsername resolves a username using the client's default request timeout.
func (a *Client) ResolveUsername(username string) (schema.TInputPeer, error) {
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return nil, err
	}
	defer cancel()
	return a.ResolveUsernameContext(ctx, username)
}

func (a *Client) requestContext() (context.Context, context.CancelFunc, error) {
	if a == nil {
		return nil, nil, errors.New("telegram: nil client")
	}
	timeout := a.options.RequestTimeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	return ctx, cancel, nil
}

func unwrapTarget(ref any) any {
	if target, ok := ref.(Target); ok {
		return target.value
	}
	return ref
}

func (a *Client) targetContext(ref any) (context.Context, context.CancelFunc, schema.TInputPeer, error) {
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return nil, nil, nil, err
	}
	peer, err := a.ResolvePeerContext(ctx, unwrapTarget(ref))
	if err != nil {
		cancel()
		return nil, nil, nil, err
	}
	return ctx, cancel, peer, nil
}

func messageOptions(options []MessageOptions) (*SendMessageOptions, error) {
	if len(options) > 1 {
		return nil, errors.New("telegram: at most one message options value is allowed")
	}
	if len(options) == 0 {
		return nil, nil
	}
	value := options[0]
	if value.ReplyToID < 0 {
		return nil, errors.New("telegram: reply message ID cannot be negative")
	}
	out := &SendMessageOptions{Silent: value.Silent, NoWebpage: value.DisableLinkPreview}
	if value.ReplyToID > 0 {
		out.ReplyTo = &schema.CInputReplyToMessage{ReplyToMsgId: value.ReplyToID}
	}
	return out, nil
}

// ResolvePeer resolves a target without exposing TL peer constructors.
func (a *Client) ResolvePeer(ref any) (schema.TInputPeer, error) {
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return nil, err
	}
	defer cancel()
	return a.ResolvePeerContext(ctx, unwrapTarget(ref))
}

// SendMessage sends text to a username, numeric ID, or resolved input peer.
func (a *Client) SendMessage(to any, text string, options ...MessageOptions) (schema.TUpdates, error) {
	ctx, cancel, peer, err := a.targetContext(to)
	if err != nil {
		return nil, err
	}
	defer cancel()
	low, err := messageOptions(options)
	if err != nil {
		return nil, err
	}
	return a.SendMessageContext(ctx, peer, text, low)
}

// SendText sends text when the caller does not need Telegram's raw update result.
func (a *Client) SendText(to any, text string, options ...MessageOptions) error {
	_, err := a.SendMessage(to, text, options...)
	return err
}

// EditMessageText edits a message using a simple target reference.
func (a *Client) EditMessageText(to any, id int32, text string) (schema.TUpdates, error) {
	ctx, cancel, peer, err := a.targetContext(to)
	if err != nil {
		return nil, err
	}
	defer cancel()
	return a.EditMessageTextContext(ctx, peer, id, text)
}

// EditText edits a message when the caller does not need the raw update result.
func (a *Client) EditText(to any, id int32, text string) error {
	_, err := a.EditMessageText(to, id, text)
	return err
}

// GetMessages fetches messages by ID from a target.
func (a *Client) GetMessages(from any, ids ...int32) (schema.TMessagesMessages, error) {
	ctx, cancel, peer, err := a.targetContext(from)
	if err != nil {
		return nil, err
	}
	defer cancel()
	return a.GetMessagesContext(ctx, peer, ids)
}

// GetHistory fetches one message history page.
func (a *Client) GetHistory(from any, options HistoryOptions) (schema.TMessagesMessages, error) {
	ctx, cancel, peer, err := a.targetContext(from)
	if err != nil {
		return nil, err
	}
	defer cancel()
	if options.Limit == 0 {
		options.Limit = 50
	}
	return a.GetChatHistory(ctx, peer, options.OffsetID, options.Limit)
}

// DeleteMessages deletes messages from a target.
func (a *Client) DeleteMessages(from any, revoke bool, ids ...int32) (schema.TMessagesAffectedMessages, error) {
	ctx, cancel, peer, err := a.targetContext(from)
	if err != nil {
		return nil, err
	}
	defer cancel()
	return a.DeleteMessagesContext(ctx, peer, ids, revoke)
}

// DeleteMessage deletes one message from a target.
func (a *Client) DeleteMessage(from any, id int32, revoke bool) error {
	_, err := a.DeleteMessages(from, revoke, id)
	return err
}

// ForwardMessages forwards messages between simple target references.
func (a *Client) ForwardMessages(from, to any, ids ...int32) (schema.TUpdates, error) {
	ctx, cancel, source, err := a.targetContext(from)
	if err != nil {
		return nil, err
	}
	defer cancel()
	destination, err := a.ResolvePeerContext(ctx, unwrapTarget(to))
	if err != nil {
		return nil, err
	}
	return a.ForwardMessagesContext(ctx, source, destination, ids, nil)
}

// ReadHistory marks a target's history as read through messageID.
func (a *Client) ReadHistory(from any, messageID int32) error {
	ctx, cancel, peer, err := a.targetContext(from)
	if err != nil {
		return err
	}
	defer cancel()
	return a.ReadChatHistory(ctx, peer, messageID)
}

// SendLocation sends a point to a target.
func (a *Client) SendLocation(to any, latitude, longitude float64, options ...MessageOptions) (schema.TUpdates, error) {
	ctx, cancel, peer, err := a.targetContext(to)
	if err != nil {
		return nil, err
	}
	defer cancel()
	low, err := messageOptions(options)
	if err != nil {
		return nil, err
	}
	return a.SendLocationContext(ctx, peer, latitude, longitude, low)
}

// SendContact sends a contact card to a target.
func (a *Client) SendContact(to any, phone, firstName, lastName string, options ...MessageOptions) (schema.TUpdates, error) {
	ctx, cancel, peer, err := a.targetContext(to)
	if err != nil {
		return nil, err
	}
	defer cancel()
	low, err := messageOptions(options)
	if err != nil {
		return nil, err
	}
	return a.SendContactContext(ctx, peer, phone, firstName, lastName, "", low)
}

// SendDice sends a dice animation, defaulting to the standard dice emoji.
func (a *Client) SendDice(to any, emoji ...string) (schema.TUpdates, error) {
	ctx, cancel, peer, err := a.targetContext(to)
	if err != nil {
		return nil, err
	}
	defer cancel()
	face := "🎲"
	if len(emoji) > 1 {
		return nil, errors.New("telegram: at most one dice emoji is allowed")
	}
	if len(emoji) == 1 {
		face = emoji[0]
	}
	return a.SendDiceContext(ctx, peer, face, nil)
}

// JoinChat joins a public channel or supergroup target.
func (a *Client) JoinChat(to any) (schema.TUpdates, error) {
	ctx, cancel, peer, err := a.targetContext(to)
	if err != nil {
		return nil, err
	}
	defer cancel()
	return a.JoinChatContext(ctx, peer)
}

// LeaveChat leaves a group, supergroup, or channel target.
func (a *Client) LeaveChat(from any) (schema.TUpdates, error) {
	ctx, cancel, peer, err := a.targetContext(from)
	if err != nil {
		return nil, err
	}
	defer cancel()
	return a.LeaveChatContext(ctx, peer)
}

// GetChat retrieves full information for a target.
func (a *Client) GetChat(from any) (schema.TMessagesChatFull, error) {
	ctx, cancel, peer, err := a.targetContext(from)
	if err != nil {
		return nil, err
	}
	defer cancel()
	return a.GetChatContext(ctx, peer)
}

// GetChatMemberCount returns a target's member count.
func (a *Client) GetChatMemberCount(from any) (int32, error) {
	ctx, cancel, peer, err := a.targetContext(from)
	if err != nil {
		return 0, err
	}
	defer cancel()
	return a.GetChatMemberCountContext(ctx, peer)
}

// SendPhoto sends photo bytes to a target. Size and name describe the reader.
func (a *Client) SendPhoto(to any, source io.Reader, size int64, name, caption string, options ...MessageOptions) (schema.TUpdates, error) {
	ctx, cancel, peer, err := a.targetContext(to)
	if err != nil {
		return nil, err
	}
	defer cancel()
	low, err := messageOptions(options)
	if err != nil {
		return nil, err
	}
	return a.SendPhotoContext(ctx, peer, source, size, name, caption, low)
}

// SendDocument sends a document to a target.
func (a *Client) SendDocument(to any, source io.Reader, size int64, name, mimeType, caption string, options ...MessageOptions) (schema.TUpdates, error) {
	ctx, cancel, peer, err := a.targetContext(to)
	if err != nil {
		return nil, err
	}
	defer cancel()
	low, err := messageOptions(options)
	if err != nil {
		return nil, err
	}
	return a.SendDocumentContext(ctx, peer, source, size, name, mimeType, caption, low)
}

// SendMediaGroup sends a media album to a target.
func (a *Client) SendMediaGroup(to any, items []AlbumItem, options ...MessageOptions) (schema.TUpdates, error) {
	ctx, cancel, peer, err := a.targetContext(to)
	if err != nil {
		return nil, err
	}
	defer cancel()
	low, err := messageOptions(options)
	if err != nil {
		return nil, err
	}
	return a.SendMediaGroupContext(ctx, peer, items, low)
}

// SetReaction sets or clears the current account's message reaction.
func (a *Client) SetReaction(to any, id int32, reactions ...schema.TReaction) (schema.TUpdates, error) {
	ctx, cancel, peer, err := a.targetContext(to)
	if err != nil {
		return nil, err
	}
	defer cancel()
	return a.SetReactionContext(ctx, peer, id, reactions, false)
}

// GetChatMembers returns one page of members without a schema filter requirement.
func (a *Client) GetChatMembers(from any, offset, limit int32) (schema.TChannelsChannelParticipants, error) {
	ctx, cancel, peer, err := a.targetContext(from)
	if err != nil {
		return nil, err
	}
	defer cancel()
	return a.GetChatMembersContext(ctx, peer, &schema.CChannelParticipantsRecent{}, offset, limit)
}
