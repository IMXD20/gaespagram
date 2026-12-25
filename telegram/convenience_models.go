package telegram

import (
	"fmt"
	"github.com/IMXD20/gaespagram/schema"
)

// Dialog is a compact row from a dialog list.
type Dialog struct {
	Peer           *Chat
	User           *User
	TopMessageID   int32
	UnreadCount    int32
	UnreadMentions int32
	Pinned         bool
}

// InviteLink is the useful public subset of an exported Telegram invite.
type InviteLink struct {
	URL           string
	Title         string
	ExpireDate    int32
	UsageLimit    int32
	Usage         int32
	RequestNeeded bool
	Revoked       bool
}

// Story is a compact story view.
type Story struct {
	ID       int32
	Date     int32
	Caption  string
	Outgoing bool
}

// DiscussionMessage summarizes the messages returned for a linked discussion.
type DiscussionMessage struct {
	Items       []Message
	UnreadCount int32
}

// InlineQueryResult contains the common fields exposed by inline bot results.
type InlineQueryResult struct {
	QueryID    int64
	NextOffset string
	HasMore    bool
	Items      []InlineItem
}

// InlineItem is a small description of one inline result.
type InlineItem struct {
	ID          string
	Title       string
	Description string
}

// CallbackResponse is the simple answer returned for a callback button.
type CallbackResponse struct {
	Text  string
	Alert bool
	URL   string
}

// SentCode describes the next step of phone sign-in.
type SentCode struct {
	PhoneCodeHash string
	Type          string
	Timeout       int32
}

// AuthResult describes a successful sign-in or a required sign-up step.
type AuthResult struct {
	User           *User
	SignUpRequired bool
}

// Photo is a compact photo identifier and timestamp.
type Photo struct {
	ID   int64
	Date int32
}

// Session describes a logged-in Telegram authorization.
type Session struct {
	Hash          int64
	DeviceModel   string
	Platform      string
	SystemVersion string
	AppName       string
	Current       bool
	IP            string
	Country       string
	Region        string
	DateCreated   int32
	DateActive    int32
}

func dialogRowsFromConvenience(value schema.TMessagesDialogs) []Dialog {
	var rows []schema.TDialog
	var chats []schema.TChat
	var users []schema.TUser
	switch result := value.(type) {
	case *schema.CMessagesDialogs:
		if result != nil {
			rows, chats, users = result.Dialogs, result.Chats, result.Users
		}
	case *schema.CMessagesDialogsSlice:
		if result != nil {
			rows, chats, users = result.Dialogs, result.Chats, result.Users
		}
	}
	chatMap := make(map[int64]*Chat, len(chats))
	for _, item := range chats {
		if c := chatFromTL(item); c != nil {
			chatMap[c.ID] = c
		}
	}
	userMap := make(map[int64]*User, len(users))
	for _, item := range users {
		if u := userFromTL(item); u != nil {
			userMap[u.ID] = u
		}
	}
	out := make([]Dialog, 0, len(rows))
	for _, item := range rows {
		d, ok := item.(*schema.CDialog)
		if !ok || d == nil {
			continue
		}
		entry := Dialog{TopMessageID: d.TopMessage, UnreadCount: d.UnreadCount, UnreadMentions: d.UnreadMentionsCount, Pinned: d.Pinned}
		switch peer := d.Peer.(type) {
		case *schema.CPeerUser:
			entry.User = userMap[peer.UserId]
		case *schema.CPeerChat:
			entry.Peer = chatMap[peer.ChatId]
		case *schema.CPeerChannel:
			entry.Peer = chatMap[peer.ChannelId]
		}
		out = append(out, entry)
	}
	return out
}

func dialogResultConvenience(value schema.TMessagesDialogs, err error) ([]Dialog, error) {
	if err != nil {
		return nil, err
	}
	return dialogRowsFromConvenience(value), nil
}

func messagePageResultConvenience(value schema.TMessagesMessages, err error) (MessagePage, error) {
	if err != nil {
		return MessagePage{}, err
	}
	return messagePageFromTL(value), nil
}

func fullUserFromConvenience(value schema.TUsersUserFull) *User {
	if result, ok := value.(*schema.CUsersUserFull); ok && result != nil {
		for _, item := range result.Users {
			if user := userFromTL(item); user != nil {
				return user
			}
		}
	}
	return nil
}

func inviteResultFromConvenience(value schema.TMessagesExportedChatInvite) InviteLink {
	switch result := value.(type) {
	case *schema.CMessagesExportedChatInvite:
		if result != nil {
			return inviteLinkFromConvenience(result.Invite)
		}
	case *schema.CMessagesExportedChatInviteReplaced:
		if result != nil {
			return inviteLinkFromConvenience(result.NewInvite)
		}
	}
	return InviteLink{}
}

func storyListFromConvenience(value schema.TStoriesStories) []Story {
	result, ok := value.(*schema.CStoriesStories)
	if !ok || result == nil {
		return nil
	}
	out := make([]Story, 0, len(result.Stories))
	for _, item := range result.Stories {
		if story, ok := item.(*schema.CStoryItem); ok && story != nil {
			entry := Story{ID: story.Id, Date: story.Date, Outgoing: story.Out}
			if story.Caption != nil {
				entry.Caption = *story.Caption
			}
			out = append(out, entry)
		}
	}
	return out
}

func storyResultConvenience(value schema.TStoriesStories, err error) ([]Story, error) {
	if err != nil {
		return nil, err
	}
	return storyListFromConvenience(value), nil
}

func inlineResultFromConvenience(value *schema.CMessagesBotResults) InlineQueryResult {
	out := InlineQueryResult{}
	if value == nil {
		return out
	}
	out.QueryID = value.QueryId
	if value.NextOffset != nil {
		out.NextOffset = *value.NextOffset
		out.HasMore = out.NextOffset != ""
	}
	for _, item := range value.Results {
		switch result := item.(type) {
		case *schema.CBotInlineResult:
			if result != nil {
				row := InlineItem{ID: result.Id}
				if result.Title != nil {
					row.Title = *result.Title
				}
				if result.Description != nil {
					row.Description = *result.Description
				}
				out.Items = append(out.Items, row)
			}
		case *schema.CBotInlineMediaResult:
			if result != nil {
				row := InlineItem{ID: result.Id}
				if result.Title != nil {
					row.Title = *result.Title
				}
				if result.Description != nil {
					row.Description = *result.Description
				}
				out.Items = append(out.Items, row)
			}
		}
	}
	return out
}

func inlineResultConvenience(value *schema.CMessagesBotResults, err error) (InlineQueryResult, error) {
	if err != nil {
		return InlineQueryResult{}, err
	}
	return inlineResultFromConvenience(value), nil
}

func sessionsFromConvenience(value schema.TAccountAuthorizations) []Session {
	result, ok := value.(*schema.CAccountAuthorizations)
	if !ok || result == nil {
		return nil
	}
	out := make([]Session, 0, len(result.Authorizations))
	for _, item := range result.Authorizations {
		a, ok := item.(*schema.CAuthorization)
		if !ok || a == nil {
			continue
		}
		out = append(out, Session{Hash: a.Hash, DeviceModel: a.DeviceModel, Platform: a.Platform, SystemVersion: a.SystemVersion, AppName: a.AppName, Current: a.Current, IP: a.Ip, Country: a.Country, Region: a.Region, DateCreated: a.DateCreated, DateActive: a.DateActive})
	}
	return out
}

func sessionResultConvenience(value schema.TAccountAuthorizations, err error) ([]Session, error) {
	if err != nil {
		return nil, err
	}
	return sessionsFromConvenience(value), nil
}

func photosFromConvenience(value schema.TPhotosPhotos) []Photo {
	var photos []schema.TPhoto
	switch result := value.(type) {
	case *schema.CPhotosPhotos:
		if result != nil {
			photos = result.Photos
		}
	case *schema.CPhotosPhotosSlice:
		if result != nil {
			photos = result.Photos
		}
	}
	out := make([]Photo, 0, len(photos))
	for _, item := range photos {
		if p, ok := item.(*schema.CPhoto); ok && p != nil {
			out = append(out, Photo{ID: p.Id, Date: p.Date})
		}
	}
	return out
}

func photoResultConvenience(value schema.TPhotosPhoto, err error) (Photo, error) {
	if err != nil {
		return Photo{}, err
	}
	if result, ok := value.(*schema.CPhotosPhoto); ok && result != nil {
		if photo, ok := result.Photo.(*schema.CPhoto); ok && photo != nil {
			return Photo{ID: photo.Id, Date: photo.Date}, nil
		}
	}
	return Photo{}, nil
}

func callbackResultConvenience(value *schema.CMessagesBotCallbackAnswer, err error) (CallbackResponse, error) {
	if err != nil {
		return CallbackResponse{}, err
	}
	out := CallbackResponse{}
	if value != nil {
		out.Alert = value.Alert
		if value.Message != nil {
			out.Text = *value.Message
		}
		if value.Url != nil {
			out.URL = *value.Url
		}
	}
	return out, nil
}

func inputInlineIDResultConvenience(value schema.TInputBotInlineMessageID, err error) (string, error) {
	if err != nil {
		return "", err
	}
	switch id := value.(type) {
	case *schema.CInputBotInlineMessageID:
		if id != nil {
			return fmt.Sprintf("%d:%d:%d", id.DcId, id.Id, id.AccessHash), nil
		}
	case *schema.CInputBotInlineMessageID64:
		if id != nil {
			return fmt.Sprintf("%d:%d:%d:%d", id.DcId, id.OwnerId, id.Id, id.AccessHash), nil
		}
	}
	return "", nil
}

func webAppMessageResultConvenience(value schema.TWebViewMessageSent, err error) (MessageResult, error) {
	if err != nil {
		return MessageResult{}, err
	}
	result, ok := value.(*schema.CWebViewMessageSent)
	if !ok || result == nil || result.MsgId == nil {
		return MessageResult{}, nil
	}
	return MessageResult{HasMessage: true}, nil
}

func chatMemberFromConvenience(value schema.TChannelsChannelParticipant) *ChatMember {
	result, ok := value.(*schema.CChannelsChannelParticipant)
	if !ok || result == nil {
		return nil
	}
	out := &ChatMember{Status: "member"}
	for _, item := range result.Users {
		if u := userFromTL(item); u != nil {
			out.User = *u
			break
		}
	}
	switch result.Participant.(type) {
	case *schema.CChannelParticipantCreator:
		out.Role, out.Status, out.IsAdmin = "owner", "creator", true
	case *schema.CChannelParticipantAdmin:
		out.Role, out.Status, out.IsAdmin = "admin", "admin", true
	default:
		out.Role = "member"
	}
	return out
}

// actionResultConvenience reduces update vectors to the few useful values a
// convenience caller typically needs: created message IDs and update count.
func actionResultConvenience(updates schema.TUpdates, err error) (*ActionResult, error) {
	if err != nil {
		return nil, err
	}
	result := &ActionResult{}
	var items []schema.TUpdate
	switch value := updates.(type) {
	case *schema.CUpdates:
		if value != nil {
			items = value.Updates
		}
	case *schema.CUpdatesCombined:
		if value != nil {
			items = value.Updates
		}
	}
	result.Affected = int32(len(items))
	for _, item := range items {
		switch update := item.(type) {
		case *schema.CUpdateMessageID:
			if update != nil {
				result.MessageIDs = append(result.MessageIDs, update.Id)
			}
		case *schema.CUpdateNewMessage:
			if message, ok := update.Message.(*schema.CMessage); ok && message != nil {
				result.MessageIDs = append(result.MessageIDs, message.Id)
			}
		case *schema.CUpdateNewChannelMessage:
			if message, ok := update.Message.(*schema.CMessage); ok && message != nil {
				result.MessageIDs = append(result.MessageIDs, message.Id)
			}
		}
	}
	return result, nil
}

func chatsFromConvenience(value schema.TMessagesChats) []Chat {
	var chats []schema.TChat
	switch result := value.(type) {
	case *schema.CMessagesChats:
		if result != nil {
			chats = result.Chats
		}
	case *schema.CMessagesChatsSlice:
		if result != nil {
			chats = result.Chats
		}
	}
	out := make([]Chat, 0, len(chats))
	for _, item := range chats {
		if chat := chatFromTL(item); chat != nil {
			out = append(out, *chat)
		}
	}
	return out
}

func usersFromConvenience(value schema.TContactsContacts) []User {
	var users []schema.TUser
	if result, ok := value.(*schema.CContactsContacts); ok && result != nil {
		users = result.Users
	}
	out := make([]User, 0, len(users))
	for _, item := range users {
		if user := userFromTL(item); user != nil {
			out = append(out, *user)
		}
	}
	return out
}

func userResultConvenience(value schema.TUser, err error) (*User, error) {
	if err != nil {
		return nil, err
	}
	return userFromTL(value), nil
}

func chatListResultConvenience(value schema.TMessagesChats, err error) ([]Chat, error) {
	if err != nil {
		return nil, err
	}
	return chatsFromConvenience(value), nil
}

func inviteLinkFromConvenience(value schema.TExportedChatInvite) InviteLink {
	var out InviteLink
	switch invite := value.(type) {
	case *schema.CChatInviteExported:
		if invite != nil {
			out.URL, out.RequestNeeded, out.Revoked = invite.Link, invite.RequestNeeded, invite.Revoked
			if invite.ExpireDate != nil {
				out.ExpireDate = *invite.ExpireDate
			}
			if invite.UsageLimit != nil {
				out.UsageLimit = *invite.UsageLimit
			}
			if invite.Usage != nil {
				out.Usage = *invite.Usage
			}
			if invite.Title != nil {
				out.Title = *invite.Title
			}
		}
	case *schema.CChatInvitePublicJoinRequests:
		if invite != nil {
			out.RequestNeeded = true
		}
	}
	return out
}

func inviteLinkResultConvenience(value schema.TExportedChatInvite, err error) (InviteLink, error) {
	if err != nil {
		return InviteLink{}, err
	}
	return inviteLinkFromConvenience(value), nil
}

func sentCodeFromConvenience(value schema.TAuthSentCode) SentCode {
	var out SentCode
	if code, ok := value.(*schema.CAuthSentCode); ok && code != nil {
		out.PhoneCodeHash = code.PhoneCodeHash
		if code.Timeout != nil {
			out.Timeout = *code.Timeout
		}
		switch code.Type.(type) {
		case *schema.CAuthSentCodeTypeApp:
			out.Type = "app"
		case *schema.CAuthSentCodeTypeSms:
			out.Type = "sms"
		case *schema.CAuthSentCodeTypeCall:
			out.Type = "call"
		case *schema.CAuthSentCodeTypeFlashCall:
			out.Type = "flash_call"
		case *schema.CAuthSentCodeTypeMissedCall:
			out.Type = "missed_call"
		case *schema.CAuthSentCodeTypeEmailCode:
			out.Type = "email"
		default:
			out.Type = "other"
		}
	}
	return out
}

func sentCodeResultConvenience(value schema.TAuthSentCode, err error) (SentCode, error) {
	if err != nil {
		return SentCode{}, err
	}
	return sentCodeFromConvenience(value), nil
}

func authResultFromConvenience(value schema.TAuthAuthorization) AuthResult {
	switch result := value.(type) {
	case *schema.CAuthAuthorization:
		if result != nil {
			return AuthResult{User: userFromTL(result.User)}
		}
	case *schema.CAuthAuthorizationSignUpRequired:
		return AuthResult{SignUpRequired: true}
	}
	return AuthResult{}
}

func authResultConvenience(value schema.TAuthAuthorization, err error) (AuthResult, error) {
	if err != nil {
		return AuthResult{}, err
	}
	return authResultFromConvenience(value), nil
}

func usersResultConvenience(value schema.TContactsContacts, err error) ([]User, error) {
	if err != nil {
		return nil, err
	}
	return usersFromConvenience(value), nil
}
func fullUserResultConvenience(value schema.TUsersUserFull, err error) (*User, error) {
	if err != nil {
		return nil, err
	}
	return fullUserFromConvenience(value), nil
}
func chatMemberResultConvenience(value schema.TChannelsChannelParticipant, err error) (*ChatMember, error) {
	if err != nil {
		return nil, err
	}
	return chatMemberFromConvenience(value), nil
}
func invitedUsersResultConvenience(value schema.TMessagesInvitedUsers, err error) ([]User, error) {
	if err != nil {
		return nil, err
	}
	out := []User{}
	result, ok := value.(*schema.CMessagesInvitedUsers)
	if !ok || result == nil {
		return out, nil
	}
	var users []schema.TUser
	switch updates := result.Updates.(type) {
	case *schema.CUpdates:
		if updates != nil {
			users = updates.Users
		}
	case *schema.CUpdatesCombined:
		if updates != nil {
			users = updates.Users
		}
	}
	for _, item := range users {
		if user := userFromTL(item); user != nil {
			out = append(out, *user)
		}
	}
	return out, nil
}

func invitedResultsConvenience(value []schema.TMessagesInvitedUsers, err error) ([]ActionResult, error) {
	if err != nil {
		return nil, err
	}
	out := make([]ActionResult, 0, len(value))
	for _, item := range value {
		if item == nil {
			continue
		}
		out = append(out, ActionResult{Affected: 1})
	}
	return out, nil
}
func storyCountResultConvenience(value schema.TStoriesCanSendStoryCount, err error) (int32, error) {
	if err != nil {
		return 0, err
	}
	if result, ok := value.(*schema.CStoriesCanSendStoryCount); ok && result != nil {
		return result.CountRemains, nil
	}
	return 0, nil
}
func historyResultConvenience(value schema.TMessagesAffectedHistory, err error) (ActionResult, error) {
	if err != nil {
		return ActionResult{}, err
	}
	if result, ok := value.(*schema.CMessagesAffectedHistory); ok && result != nil {
		return ActionResult{Affected: result.PtsCount}, nil
	}
	return ActionResult{}, nil
}
func messageViewsResultConvenience(value schema.TMessagesMessageViews, err error) ([]MessageView, error) {
	if err != nil {
		return nil, err
	}
	return messageViewsFromTL(value), nil
}
func photosResultConvenience(value schema.TPhotosPhotos, err error) ([]Photo, error) {
	if err != nil {
		return nil, err
	}
	return photosFromConvenience(value), nil
}
func exportedInviteResultConvenience(value schema.TMessagesExportedChatInvite, err error) (InviteLink, error) {
	if err != nil {
		return InviteLink{}, err
	}
	return inviteResultFromConvenience(value), nil
}
func storiesForPeerResultConvenience(value schema.TStoriesPeerStories, err error) ([]Story, error) {
	if err != nil {
		return nil, err
	}
	result, ok := value.(*schema.CStoriesPeerStories)
	if !ok || result == nil {
		return nil, nil
	}
	var items []schema.TStoryItem
	if stories, ok := result.Stories.(*schema.CPeerStories); ok && stories != nil {
		items = stories.Stories
	}
	out := make([]Story, 0, len(items))
	for _, item := range items {
		if story, ok := item.(*schema.CStoryItem); ok && story != nil {
			entry := Story{ID: story.Id, Date: story.Date, Outgoing: story.Out}
			if story.Caption != nil {
				entry.Caption = *story.Caption
			}
			out = append(out, entry)
		}
	}
	return out, nil
}
func discussionResultConvenience(value schema.TMessagesDiscussionMessage, err error) (DiscussionMessage, error) {
	if err != nil {
		return DiscussionMessage{}, err
	}
	result, ok := value.(*schema.CMessagesDiscussionMessage)
	if !ok || result == nil {
		return DiscussionMessage{}, nil
	}
	out := DiscussionMessage{Items: make([]Message, 0, len(result.Messages)), UnreadCount: result.UnreadCount}
	for _, item := range result.Messages {
		if message, ok := messageFromTL(item); ok {
			out.Items = append(out.Items, message)
		}
	}
	return out, nil
}
