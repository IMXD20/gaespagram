package telegram

import (
	"fmt"

	"github.com/IMXD20/gaespagram/schema"
)

// User is a small, stable view of a Telegram user.
type User struct {
	ID        int64
	Username  string
	FirstName string
	LastName  string
	IsBot     bool
	// Raw is the original Telegram user constructor, including fields not
	// flattened into the convenience fields above.
	Raw schema.TUser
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
	// Raw is the original Telegram chat or channel constructor.
	Raw schema.TChat
}

// ChatDetails contains the common full-chat fields used by applications.
type ChatDetails struct {
	Chat        Chat
	About       string
	MemberCount int32
	// Raw preserves the complete messages.chatFull response.
	Raw schema.TMessagesChatFull
}

func chatDetailsFromTL(value schema.TMessagesChatFull) ChatDetails {
	result, ok := value.(*schema.CMessagesChatFull)
	if !ok || result == nil {
		return ChatDetails{}
	}
	details := ChatDetails{Raw: value}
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
	// Raw preserves the input-peer object used by MTProto, when resolved.
	Raw schema.TInputPeer
}

// ChatMember is a readable summary of a channel or supergroup participant.
type ChatMember struct {
	User         User
	Role         string
	Status       string
	IsAdmin      bool
	IsRestricted bool
	IsBanned     bool
	// Raw is the original participant constructor.
	Raw schema.TChannelParticipant
	// Container preserves associated users and the complete participant page.
	Container any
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
	add := func(id int64, role, status string, admin, restricted, banned bool, raw schema.TChannelParticipant) {
		user, found := users[id]
		if found {
			out = append(out, ChatMember{User: user, Role: role, Status: status, IsAdmin: admin, IsRestricted: restricted, IsBanned: banned, Raw: raw, Container: value})
		}
	}
	for _, item := range page.Participants {
		switch member := item.(type) {
		case *schema.CChannelParticipant:
			if member != nil {
				add(member.UserId, "member", "member", false, false, false, member)
			}
		case *schema.CChannelParticipantSelf:
			if member != nil {
				add(member.UserId, "member", "member", false, false, false, member)
			}
		case *schema.CChannelParticipantCreator:
			if member != nil {
				add(member.UserId, "owner", "member", true, false, false, member)
			}
		case *schema.CChannelParticipantAdmin:
			if member != nil {
				add(member.UserId, "admin", "member", true, false, false, member)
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
				add(id, "member", status, false, !member.Left, member.Left, member)
			}
		case *schema.CChannelParticipantLeft:
			if member != nil {
				id := int64(0)
				if peer, ok := member.Peer.(*schema.CPeerUser); ok && peer != nil {
					id = peer.UserId
				}
				add(id, "member", "left", false, false, false, member)
			}
		}
	}
	return out
}

func peerFromTL(value schema.TInputPeer) Peer {
	switch peer := value.(type) {
	case *schema.CInputPeerUser:
		if peer != nil {
			return Peer{ID: peer.UserId, AccessHash: peer.AccessHash, Type: ChatPrivate, Raw: value}
		}
	case *schema.CInputPeerChat:
		if peer != nil {
			return Peer{ID: peer.ChatId, Type: ChatGroup, Raw: value}
		}
	case *schema.CInputPeerChannel:
		if peer != nil {
			return Peer{ID: peer.ChannelId, AccessHash: peer.AccessHash, Type: ChatChannel, Raw: value}
		}
	case *schema.CInputPeerUserFromMessage:
		if peer != nil {
			return Peer{ID: peer.UserId, Type: ChatPrivate, Raw: value}
		}
	case *schema.CInputPeerChannelFromMessage:
		if peer != nil {
			return Peer{ID: peer.ChannelId, Type: ChatChannel, Raw: value}
		}
	case *schema.CInputPeerSelf:
		return Peer{Type: ChatPrivate, Raw: value}
	}
	return Peer{}
}

// Message contains common fields that are useful to most applications.
type Message struct {
	ID int32
	// RemoteID retains Telegram IDs wider than int32 used by Web App replies.
	RemoteID int64
	Date     int32
	Text     string
	Outgoing bool
	Service  bool
	PeerID   int64
	FromID   int64
	EditedAt int32
	Views    int32
	Forwards int32
	GroupID  int64
	Pinned   bool
	Silent   bool
	HasMedia bool
	Entities []MessageEntity
	// Raw is the exact Telegram message or service-message constructor.
	Raw any
}

// MessageEntity describes a formatted span in a message's UTF-16 text.
type MessageEntity struct {
	Type   string
	Offset int32
	Length int32
	Value  string
}

// MessagePage is one page of messages. NextOffsetID can be passed to the next
// page request; HasMore is set when Telegram provides a total count.
type MessagePage struct {
	Items        []Message
	Total        int32
	HasMore      bool
	NextOffsetID int32
	// Raw preserves the original response, including linked users/chats and
	// variant-specific pagination fields.
	Raw schema.TMessagesMessages
}

// MessageResult describes a successful message mutation and includes the
// resulting message when Telegram returned it in the update response.
type MessageResult struct {
	Message    Message
	HasMessage bool
	// Raw is the exact method response from Telegram. It can be an updates
	// object, a web-app message response, or another method-specific result.
	Raw any
}

// ActionResult is a compact summary of a successful mutation.
type ActionResult struct {
	Applied    bool
	MessageIDs []int32
	// UpdateCount is the number of updates returned for this operation.
	UpdateCount int32
	// Pts and PtsCount are the Telegram update-state values returned by
	// delete/history methods. They are not counts of deleted messages.
	Pts      int32
	PtsCount int32
	// Affected is deprecated; use UpdateCount for update vectors or PtsCount
	// for delete/history responses.
	Affected int32
	// Raw preserves the exact Telegram response regardless of constructor.
	Raw any
	// RawUpdates preserves update constructors for actions that return updates.
	RawUpdates schema.TUpdates
	// RawAffected preserves the full affected-messages response for deletes.
	RawAffected schema.TMessagesAffectedMessages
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
		out := &User{ID: int64(user.Id), IsBot: user.Bot, Raw: value}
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
		return &Chat{ID: int64(chat.Id), Title: chat.Title, Type: ChatGroup, Raw: value}
	case *schema.CChannel:
		if chat == nil {
			return nil
		}
		kind := ChatChannel
		if chat.Megagroup {
			kind = ChatSupergroup
		}
		out := &Chat{ID: int64(chat.Id), Title: chat.Title, Type: kind, Raw: value}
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
		out := Message{ID: message.Id, Date: message.Date, Text: message.Message, Outgoing: message.Out, Pinned: message.Pinned, Silent: message.Silent, HasMedia: message.Media != nil, Raw: value}
		if message.EditDate != nil {
			out.EditedAt = *message.EditDate
		}
		if message.Views != nil {
			out.Views = *message.Views
		}
		if message.Forwards != nil {
			out.Forwards = *message.Forwards
		}
		if message.GroupedId != nil {
			out.GroupID = *message.GroupedId
		}
		if peer, ok := message.PeerId.(*schema.CPeerUser); ok && peer != nil {
			out.PeerID = peer.UserId
		}
		if peer, ok := message.PeerId.(*schema.CPeerChat); ok && peer != nil {
			out.PeerID = peer.ChatId
		}
		if peer, ok := message.PeerId.(*schema.CPeerChannel); ok && peer != nil {
			out.PeerID = peer.ChannelId
		}
		if message.FromId != nil {
			if peer, ok := (*message.FromId).(*schema.CPeerUser); ok && peer != nil {
				out.FromID = peer.UserId
			}
		}
		if message.Entities != nil {
			out.Entities = messageEntitiesFromTL(*message.Entities)
		}
		return out, true
	case *schema.CMessageService:
		if message == nil {
			return Message{}, false
		}
		return Message{ID: message.Id, Date: message.Date, Outgoing: message.Out, Service: true, Raw: value}, true
	default:
		return Message{}, false
	}
}

func messageEntitiesFromTL(values []schema.TMessageEntity) []MessageEntity {
	out := make([]MessageEntity, 0, len(values))
	for _, value := range values {
		var item MessageEntity
		switch entity := value.(type) {
		case *schema.CMessageEntityBold:
			if entity != nil {
				item = MessageEntity{Type: "bold", Offset: entity.Offset, Length: entity.Length}
			}
		case *schema.CMessageEntityItalic:
			if entity != nil {
				item = MessageEntity{Type: "italic", Offset: entity.Offset, Length: entity.Length}
			}
		case *schema.CMessageEntityUnderline:
			if entity != nil {
				item = MessageEntity{Type: "underline", Offset: entity.Offset, Length: entity.Length}
			}
		case *schema.CMessageEntityStrike:
			if entity != nil {
				item = MessageEntity{Type: "strike", Offset: entity.Offset, Length: entity.Length}
			}
		case *schema.CMessageEntityCode:
			if entity != nil {
				item = MessageEntity{Type: "code", Offset: entity.Offset, Length: entity.Length}
			}
		case *schema.CMessageEntityPre:
			if entity != nil {
				item = MessageEntity{Type: "pre", Offset: entity.Offset, Length: entity.Length, Value: entity.Language}
			}
		case *schema.CMessageEntityTextUrl:
			if entity != nil {
				item = MessageEntity{Type: "text_url", Offset: entity.Offset, Length: entity.Length, Value: entity.Url}
			}
		case *schema.CMessageEntityMentionName:
			if entity != nil {
				item = MessageEntity{Type: "mention_name", Offset: entity.Offset, Length: entity.Length, Value: fmt.Sprint(entity.UserId)}
			}
		case *schema.CMessageEntityUrl:
			if entity != nil {
				item = MessageEntity{Type: "url", Offset: entity.Offset, Length: entity.Length}
			}
		case *schema.CMessageEntityEmail:
			if entity != nil {
				item = MessageEntity{Type: "email", Offset: entity.Offset, Length: entity.Length}
			}
		case *schema.CMessageEntityPhone:
			if entity != nil {
				item = MessageEntity{Type: "phone", Offset: entity.Offset, Length: entity.Length}
			}
		case *schema.CMessageEntityHashtag:
			if entity != nil {
				item = MessageEntity{Type: "hashtag", Offset: entity.Offset, Length: entity.Length}
			}
		case *schema.CMessageEntityBotCommand:
			if entity != nil {
				item = MessageEntity{Type: "bot_command", Offset: entity.Offset, Length: entity.Length}
			}
		default:
			continue
		}
		out = append(out, item)
	}
	return out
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
	out := MessagePage{Items: make([]Message, 0, len(messages)), Total: total, Raw: value}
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
	out := MessageResult{Raw: value}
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
	case *schema.CUpdateShortSentMessage:
		if result != nil {
			return MessageResult{Message: shortSentMessageFromTL(result), HasMessage: true, Raw: value}
		}
	}
	for _, update := range updates {
		switch item := update.(type) {
		case *schema.CUpdateNewMessage:
			if message, ok := messageFromTL(item.Message); ok {
				out.Message, out.HasMessage = message, true
				return out
			}
		case *schema.CUpdateNewChannelMessage:
			if message, ok := messageFromTL(item.Message); ok {
				out.Message, out.HasMessage = message, true
				return out
			}
		case *schema.CUpdateEditMessage:
			if message, ok := messageFromTL(item.Message); ok {
				out.Message, out.HasMessage = message, true
				return out
			}
		case *schema.CUpdateEditChannelMessage:
			if message, ok := messageFromTL(item.Message); ok {
				out.Message, out.HasMessage = message, true
				return out
			}
		}
	}
	return out
}

func shortSentMessageFromTL(value *schema.CUpdateShortSentMessage) Message {
	out := Message{ID: value.Id, Date: value.Date, Outgoing: value.Out, HasMedia: value.Media != nil, Raw: value}
	if value.Entities != nil {
		out.Entities = messageEntitiesFromTL(*value.Entities)
	}
	return out
}

func messagesFromUpdates(value schema.TUpdates) []Message {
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
	case *schema.CUpdateShortSentMessage:
		if result != nil {
			return []Message{shortSentMessageFromTL(result)}
		}
	}
	out := make([]Message, 0, len(updates))
	for _, update := range updates {
		var raw schema.TMessage
		switch item := update.(type) {
		case *schema.CUpdateNewMessage:
			if item != nil {
				raw = item.Message
			}
		case *schema.CUpdateNewChannelMessage:
			if item != nil {
				raw = item.Message
			}
		case *schema.CUpdateEditMessage:
			if item != nil {
				raw = item.Message
			}
		case *schema.CUpdateEditChannelMessage:
			if item != nil {
				raw = item.Message
			}
		}
		if message, ok := messageFromTL(raw); ok {
			out = append(out, message)
		}
	}
	return out
}

func actionResultFromUpdates(value schema.TUpdates) ActionResult {
	out := ActionResult{Applied: true, RawUpdates: value, Raw: value}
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
		out.UpdateCount++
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
		return ActionResult{Applied: true, Affected: result.PtsCount, Pts: result.Pts, PtsCount: result.PtsCount, RawAffected: value, Raw: value}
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
		entry := MessageView{Raw: item}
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
	// Raw preserves the original per-message views constructor.
	Raw schema.TMessageViews
}
