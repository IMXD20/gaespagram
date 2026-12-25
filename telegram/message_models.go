package telegram

import "github.com/IMXD20/gaespagram/schema"

// User is a small, stable view of a Telegram user.
type User struct {
	ID        int64
	Username  string
	FirstName string
	LastName  string
	IsBot     bool
}

// ChatType identifies the common kinds of Telegram chats.
type ChatType string

const (
	ChatPrivate    ChatType = "private"
	ChatGroup      ChatType = "group"
	ChatSupergroup ChatType = "supergroup"
	ChatChannel    ChatType = "channel"
)

// Chat is a small, stable view of a Telegram chat.
type Chat struct {
	ID       int64
	Title    string
	Username string
	Type     ChatType
}

// ChatDetails contains the common full-chat fields used by applications.
type ChatDetails struct {
	Chat        Chat
	About       string
	MemberCount int32
}

func chatDetailsFromTL(value schema.TMessagesChatFull) ChatDetails {
	result, ok := value.(*schema.CMessagesChatFull)
	if !ok || result == nil {
		return ChatDetails{}
	}
	details := ChatDetails{}
	if full, ok := result.FullChat.(*schema.CChatFull); ok && full != nil {
		details.About = full.About
	}
	for _, item := range result.Chats {
		chat := chatFromTL(item)
		if chat == nil {
			continue
		}
		if int64(chat.ID) == fullChatID(result.FullChat) {
			details.Chat = *chat
			switch value := item.(type) {
			case *schema.CChat:
				if value != nil {
					details.MemberCount = value.ParticipantsCount
				}
			case *schema.CChannel:
				if value != nil && value.ParticipantsCount != nil {
					details.MemberCount = *value.ParticipantsCount
				}
			}
			break
		}
	}
	return details
}

func fullChatID(value schema.TChatFull) int64 {
	if full, ok := value.(*schema.CChatFull); ok && full != nil {
		return full.Id
	}
	return 0
}

// Peer is a resolved Telegram target. Use ID and Type for application logic;
// AccessHash is retained for passing the target back to high-level methods.
type Peer struct {
	ID         int64
	AccessHash int64
	Type       ChatType
	Username   string
}

// ChatMember is a readable summary of a channel or supergroup participant.
type ChatMember struct {
	User         User
	Role         string
	Status       string
	IsAdmin      bool
	IsRestricted bool
	IsBanned     bool
}

func chatMembersFromTL(value schema.TChannelsChannelParticipants) []ChatMember {
	page, ok := value.(*schema.CChannelsChannelParticipants)
	if !ok || page == nil {
		return nil
	}
	users := make(map[int64]User, len(page.Users))
	for _, item := range page.Users {
		if user := userFromTL(item); user != nil {
			users[user.ID] = *user
		}
	}
	out := make([]ChatMember, 0, len(page.Participants))
	add := func(id int64, role, status string, admin, restricted, banned bool) {
		user, found := users[id]
		if found {
			out = append(out, ChatMember{User: user, Role: role, Status: status, IsAdmin: admin, IsRestricted: restricted, IsBanned: banned})
		}
	}
	for _, item := range page.Participants {
		switch member := item.(type) {
		case *schema.CChannelParticipant:
			if member != nil {
				add(member.UserId, "member", "member", false, false, false)
			}
		case *schema.CChannelParticipantSelf:
			if member != nil {
				add(member.UserId, "member", "member", false, false, false)
			}
		case *schema.CChannelParticipantCreator:
			if member != nil {
				add(member.UserId, "owner", "member", true, false, false)
			}
		case *schema.CChannelParticipantAdmin:
			if member != nil {
				add(member.UserId, "admin", "member", true, false, false)
			}
		case *schema.CChannelParticipantBanned:
			if member != nil {
				id := int64(0)
				switch peer := member.Peer.(type) {
				case *schema.CPeerUser:
					if peer != nil {
						id = peer.UserId
					}
				}
				status := "restricted"
				if member.Left {
					status = "left"
				}
				add(id, "member", status, false, !member.Left, member.Left)
			}
		case *schema.CChannelParticipantLeft:
			if member != nil {
				id := int64(0)
				if peer, ok := member.Peer.(*schema.CPeerUser); ok && peer != nil {
					id = peer.UserId
				}
				add(id, "member", "left", false, false, false)
			}
		}
	}
	return out
}

func peerFromTL(value schema.TInputPeer) Peer {
	switch peer := value.(type) {
	case *schema.CInputPeerUser:
		if peer != nil {
			return Peer{ID: peer.UserId, AccessHash: peer.AccessHash, Type: ChatPrivate}
		}
	case *schema.CInputPeerChat:
		if peer != nil {
			return Peer{ID: peer.ChatId, Type: ChatGroup}
		}
	case *schema.CInputPeerChannel:
		if peer != nil {
			return Peer{ID: peer.ChannelId, AccessHash: peer.AccessHash, Type: ChatChannel}
		}
	case *schema.CInputPeerUserFromMessage:
		if peer != nil {
			return Peer{ID: peer.UserId, Type: ChatPrivate}
		}
	case *schema.CInputPeerChannelFromMessage:
		if peer != nil {
			return Peer{ID: peer.ChannelId, Type: ChatChannel}
		}
	case *schema.CInputPeerSelf:
		return Peer{Type: ChatPrivate}
	}
	return Peer{}
}

// Message contains common fields that are useful to most applications.
type Message struct {
	ID       int32
	Date     int32
	Text     string
	Outgoing bool
	Service  bool
}

// MessagePage is one page of messages. NextOffsetID can be passed to the next
// page request; HasMore is set when Telegram provides a total count.
type MessagePage struct {
	Items        []Message
	Total        int32
	HasMore      bool
	NextOffsetID int32
}

// MessageResult describes a successful message mutation and includes the
// resulting message when Telegram returned it in the update response.
type MessageResult struct {
	Message    Message
	HasMessage bool
}

// ActionResult is a compact summary of a successful mutation.
type ActionResult struct {
	MessageIDs []int32
	Affected   int32
}

func userFromTL(value schema.TUser) *User {
	if value == nil {
		return nil
	}
	switch user := value.(type) {
	case *schema.CUser:
		if user == nil {
			return nil
		}
		out := &User{ID: int64(user.Id), IsBot: user.Bot}
		if user.Username != nil {
			out.Username = *user.Username
		}
		if user.FirstName != nil {
			out.FirstName = *user.FirstName
		}
		if user.LastName != nil {
			out.LastName = *user.LastName
		}
		return out
	default:
		return nil
	}
}

func chatFromTL(value schema.TChat) *Chat {
	if value == nil {
		return nil
	}
	switch chat := value.(type) {
	case *schema.CChat:
		if chat == nil {
			return nil
		}
		return &Chat{ID: int64(chat.Id), Title: chat.Title, Type: ChatGroup}
	case *schema.CChannel:
		if chat == nil {
			return nil
		}
		kind := ChatChannel
		if chat.Megagroup {
			kind = ChatSupergroup
		}
		out := &Chat{ID: int64(chat.Id), Title: chat.Title, Type: kind}
		if chat.Username != nil {
			out.Username = *chat.Username
		}
		return out
	default:
		return nil
	}
}

func messageFromTL(value schema.TMessage) (Message, bool) {
	if value == nil {
		return Message{}, false
	}
	switch message := value.(type) {
	case *schema.CMessage:
		if message == nil {
			return Message{}, false
		}
		return Message{ID: message.Id, Date: message.Date, Text: message.Message, Outgoing: message.Out}, true
	case *schema.CMessageService:
		if message == nil {
			return Message{}, false
		}
		return Message{ID: message.Id, Date: message.Date, Outgoing: message.Out, Service: true}, true
	default:
		return Message{}, false
	}
}

func messagePageFromTL(value schema.TMessagesMessages) MessagePage {
	var messages []schema.TMessage
	var total int32
	var hasTotal bool
	switch page := value.(type) {
	case *schema.CMessagesMessages:
		if page == nil {
			return MessagePage{}
		}
		messages = page.Messages
	case *schema.CMessagesMessagesSlice:
		if page == nil {
			return MessagePage{}
		}
		messages, total, hasTotal = page.Messages, page.Count, true
	case *schema.CMessagesChannelMessages:
		if page == nil {
			return MessagePage{}
		}
		messages, total, hasTotal = page.Messages, page.Count, true
	default:
		return MessagePage{}
	}
	out := MessagePage{Items: make([]Message, 0, len(messages)), Total: total}
	for _, item := range messages {
		if message, ok := messageFromTL(item); ok {
			out.Items = append(out.Items, message)
		}
	}
	if len(out.Items) > 0 {
		out.NextOffsetID = out.Items[len(out.Items)-1].ID
	}
	out.HasMore = hasTotal && int32(len(out.Items)) < total
	return out
}

func messageResultFromUpdates(value schema.TUpdates) MessageResult {
	var updates []schema.TUpdate
	switch result := value.(type) {
	case *schema.CUpdates:
		if result != nil {
			updates = result.Updates
		}
	case *schema.CUpdatesCombined:
		if result != nil {
			updates = result.Updates
		}
	case *schema.CUpdateShort:
		if result != nil && result.Update != nil {
			updates = []schema.TUpdate{result.Update}
		}
	}
	for _, update := range updates {
		switch item := update.(type) {
		case *schema.CUpdateNewMessage:
			if message, ok := messageFromTL(item.Message); ok {
				return MessageResult{Message: message, HasMessage: true}
			}
		case *schema.CUpdateNewChannelMessage:
			if message, ok := messageFromTL(item.Message); ok {
				return MessageResult{Message: message, HasMessage: true}
			}
		case *schema.CUpdateEditMessage:
			if message, ok := messageFromTL(item.Message); ok {
				return MessageResult{Message: message, HasMessage: true}
			}
		case *schema.CUpdateEditChannelMessage:
			if message, ok := messageFromTL(item.Message); ok {
				return MessageResult{Message: message, HasMessage: true}
			}
		}
	}
	return MessageResult{}
}

func actionResultFromUpdates(value schema.TUpdates) ActionResult {
	out := ActionResult{}
	var updates []schema.TUpdate
	switch result := value.(type) {
	case *schema.CUpdates:
		if result != nil {
			updates = result.Updates
		}
	case *schema.CUpdatesCombined:
		if result != nil {
			updates = result.Updates
		}
	case *schema.CUpdateShort:
		if result != nil && result.Update != nil {
			updates = []schema.TUpdate{result.Update}
		}
	}
	for _, update := range updates {
		if item, ok := update.(*schema.CUpdateMessageID); ok && item != nil {
			out.MessageIDs = append(out.MessageIDs, item.Id)
		}
	}
	return out
}

func actionResultFromTL(value schema.TUpdates) *ActionResult {
	result := actionResultFromUpdates(value)
	return &result
}

func actionResultFromAffected(value schema.TMessagesAffectedMessages) ActionResult {
	if result, ok := value.(*schema.CMessagesAffectedMessages); ok && result != nil {
		return ActionResult{Affected: result.PtsCount}
	}
	return ActionResult{}
}

func messageViewsFromTL(value schema.TMessagesMessageViews) []MessageView {
	result, ok := value.(*schema.CMessagesMessageViews)
	if !ok || result == nil {
		return nil
	}
	out := make([]MessageView, 0, len(result.Views))
	for _, item := range result.Views {
		view, ok := item.(*schema.CMessageViews)
		if !ok || view == nil {
			continue
		}
		entry := MessageView{}
		if view.Views != nil {
			entry.Views = *view.Views
		}
		if view.Forwards != nil {
			entry.Forwards = *view.Forwards
		}
		out = append(out, entry)
	}
	return out
}

// MessageView contains view and forward counts for one requested message.
type MessageView struct {
	Views    int32
	Forwards int32
}
