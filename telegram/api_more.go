package telegram

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/IMXD20/gaespagram/schema"
)

// DialogPageOptions selects a dialog page without exposing input-peer types.
type DialogPageOptions struct {
	Limit, OffsetDate, OffsetID int32
	OffsetPeer                  any
	FolderID                    *int32
	ExcludePinned               bool
}

// GetDialogs returns one page with the common page size when omitted.
func (a *Client) GetDialogs(options ...DialogPageOptions) (ListResult[Dialog], error) {
	if len(options) > 1 {
		return ListResult[Dialog]{}, errors.New("telegram: at most one dialog options value is allowed")
	}
	var page DialogPageOptions
	if len(options) == 1 {
		page = options[0]
	}
	if page.Limit == 0 {
		page.Limit = 50
	}
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return ListResult[Dialog]{}, err
	}
	defer cancel()
	var offset schema.TInputPeer
	if page.OffsetPeer != nil {
		offset, err = a.resolvePeerContext(ctx, unwrapTarget(page.OffsetPeer))
		if err != nil {
			return ListResult[Dialog]{}, err
		}
	}
	raw, err := a.getDialogsContext(ctx, DialogOptions{Limit: page.Limit, OffsetDate: page.OffsetDate, OffsetID: page.OffsetID, OffsetPeer: offset, FolderID: page.FolderID, ExcludePinned: page.ExcludePinned})
	if err != nil {
		return ListResult[Dialog]{}, err
	}
	return ListResult[Dialog]{Items: dialogRowsFromConvenience(raw), Raw: raw}, nil
}

// GetMe returns the current account.
func (a *Client) GetMe() (*User, error) {
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return nil, err
	}
	defer cancel()
	return userResultConvenience(a.getMeContext(ctx))
}

// GetContacts returns the account's current contact list.
func (a *Client) GetContacts(hash ...int64) (ListResult[User], error) {
	if len(hash) > 1 {
		return ListResult[User]{}, errors.New("telegram: at most one contacts hash is allowed")
	}
	var value int64
	if len(hash) == 1 {
		value = hash[0]
	}
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return ListResult[User]{}, err
	}
	defer cancel()
	raw, err := a.getContactsContext(ctx, value)
	if err != nil {
		return ListResult[User]{}, err
	}
	return ListResult[User]{Items: usersFromConvenience(raw), Raw: raw}, nil
}

// SendPoll sends a poll with the common defaults.
func (a *Client) SendPoll(to any, question string, choices []string, poll ...PollOptions) (MessageResult, error) {
	if len(poll) > 1 {
		return MessageResult{}, errors.New("telegram: at most one poll options value is allowed")
	}
	var settings PollOptions
	if len(poll) == 1 {
		settings = poll[0]
	}
	ctx, cancel, peer, err := a.targetContext(to)
	if err != nil {
		return MessageResult{}, err
	}
	defer cancel()
	return messageResultConvenience(a.sendPollContext(ctx, peer, question, choices, settings, nil))
}

// VotePoll votes with zero-based indices for polls created by this client.
// For other polls, use Client.VotePoll with Telegram's opaque option bytes.
func (a *Client) VotePoll(to any, messageID int32, indexes ...int) (*ActionResult, error) {
	ctx, cancel, peer, err := a.targetContext(to)
	if err != nil {
		return nil, err
	}
	defer cancel()
	options := make([][]byte, len(indexes))
	for i, index := range indexes {
		if index < 0 || index > 255 {
			return nil, errors.New("telegram: poll option index must be between 0 and 255")
		}
		options[i] = []byte{byte(index)}
	}
	return actionResultConvenience(a.votePollContext(ctx, peer, messageID, options))
}

// React sets an emoji reaction without constructing a TL reaction object.
func (a *Client) React(to any, messageID int32, emoji string) (*ActionResult, error) {
	if emoji == "" {
		return nil, errors.New("telegram: reaction emoji is required")
	}
	ctx, cancel, peer, err := a.targetContext(to)
	if err != nil {
		return nil, err
	}
	defer cancel()
	return actionResultConvenience(a.setReactionContext(ctx, peer, messageID, []schema.TReaction{&schema.CReactionEmoji{Emoticon: emoji}}, false))
}

// ClearReaction clears the current account's reaction.
func (a *Client) ClearReaction(to any, messageID int32) (*ActionResult, error) {
	ctx, cancel, peer, err := a.targetContext(to)
	if err != nil {
		return nil, err
	}
	defer cancel()
	return actionResultConvenience(a.deleteMessageReaction(ctx, peer, messageID))
}

// SetUsername changes the current account's username.
func (a *Client) SetUsername(username string) (*User, error) {
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return nil, err
	}
	defer cancel()
	return userResultConvenience(a.setUsernameContext(ctx, username))
}

// UpdateStatus sets whether the current account is online.
func (a *Client) UpdateStatus(online bool) error {
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return err
	}
	defer cancel()
	return a.updateStatusContext(ctx, online)
}

// SearchMessages searches a target's messages with default page size when omitted.
func (a *Client) SearchMessages(from any, query string, limit ...int32) (MessagePage, error) {
	if len(limit) > 1 {
		return MessagePage{}, errors.New("telegram: at most one search limit is allowed")
	}
	pageSize := int32(50)
	if len(limit) == 1 {
		pageSize = limit[0]
	}
	ctx, cancel, peer, err := a.targetContext(from)
	if err != nil {
		return MessagePage{}, err
	}
	defer cancel()
	return messagePageResultConvenience(a.searchMessagesContext(ctx, peer, MessageSearch{Query: query, Limit: pageSize}))
}

// SendVideo sends video bytes to a target. Bind a context for larger uploads.
func (a *Client) SendVideo(to any, source io.Reader, size int64, name, mimeType, caption string, video VideoOptions, options ...MessageOptions) (MessageResult, error) {
	ctx, cancel, peer, err := a.targetContext(to)
	if err != nil {
		return MessageResult{}, err
	}
	defer cancel()
	low, err := messageOptions(options)
	if err != nil {
		return MessageResult{}, err
	}
	return a.SendVideoContext(ctx, peer, source, size, name, mimeType, caption, video, low)
}

// SendAudio sends audio bytes to a target.
func (a *Client) SendAudio(to any, source io.Reader, size int64, name, mimeType, caption string, audio AudioOptions, options ...MessageOptions) (MessageResult, error) {
	ctx, cancel, peer, err := a.targetContext(to)
	if err != nil {
		return MessageResult{}, err
	}
	defer cancel()
	low, err := messageOptions(options)
	if err != nil {
		return MessageResult{}, err
	}
	return a.SendAudioContext(ctx, peer, source, size, name, mimeType, caption, audio, low)
}

// SendVoice sends voice-message bytes to a target.
func (a *Client) SendVoice(to any, source io.Reader, size int64, name, mimeType, caption string, audio AudioOptions, options ...MessageOptions) (MessageResult, error) {
	ctx, cancel, peer, err := a.targetContext(to)
	if err != nil {
		return MessageResult{}, err
	}
	defer cancel()
	low, err := messageOptions(options)
	if err != nil {
		return MessageResult{}, err
	}
	return a.SendVoiceContext(ctx, peer, source, size, name, mimeType, caption, audio, low)
}

// SendSticker sends a sticker document to a target.
func (a *Client) SendSticker(to any, sticker schema.TInputDocument, options ...MessageOptions) (MessageResult, error) {
	ctx, cancel, peer, err := a.targetContext(to)
	if err != nil {
		return MessageResult{}, err
	}
	defer cancel()
	low, err := messageOptions(options)
	if err != nil {
		return MessageResult{}, err
	}
	return messageResultConvenience(a.sendStickerContext(ctx, peer, sticker, low))
}

// GetChatMember retrieves one participant using simple target references.
func (a *Client) GetChatMember(chat, member any) (*ChatMember, error) {
	ctx, cancel, peer, err := a.targetContext(chat)
	if err != nil {
		return nil, err
	}
	defer cancel()
	participant, err := a.resolvePeerContext(ctx, unwrapTarget(member))
	if err != nil {
		return nil, err
	}
	return chatMemberResultConvenience(a.getChatMemberContext(ctx, peer, participant))
}

func (a *Client) resolveUser(ctx context.Context, ref any) (schema.TInputUser, error) {
	peer, err := a.resolvePeerContext(ctx, unwrapTarget(ref))
	if err != nil {
		return nil, err
	}
	switch user := peer.(type) {
	case *schema.CInputPeerUser:
		return &schema.CInputUser{UserId: user.UserId, AccessHash: user.AccessHash}, nil
	case *schema.CInputPeerSelf:
		return &schema.CInputUserSelf{}, nil
	default:
		return nil, errors.New("telegram: target is not a user")
	}
}

// GetUser retrieves a user by username, ID, self, or resolved input peer.
func (a *Client) GetUser(ref any) (*User, error) {
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return nil, err
	}
	defer cancel()
	user, err := a.resolveUser(ctx, ref)
	if err != nil {
		return nil, err
	}
	users, err := a.getUsers(ctx, []schema.TInputUser{user})
	if err != nil {
		return nil, err
	}
	if len(users) != 1 {
		return nil, errors.New("telegram: expected one user")
	}
	return userFromTL(users[0]), nil
}

// UserProfile contains common full-profile fields and the original Telegram
// result for callers that need additional details.
type UserProfile struct {
	User            *User
	About           string
	CommonChatCount int32
	Raw             schema.TUsersUserFull
}

// GetFullUser retrieves full profile information by a simple user target.
func (a *Client) GetFullUser(ref any) (UserProfile, error) {
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return UserProfile{}, err
	}
	defer cancel()
	user, err := a.resolveUser(ctx, ref)
	if err != nil {
		return UserProfile{}, err
	}
	raw, err := a.getFullUserContext(ctx, user)
	if err != nil {
		return UserProfile{}, err
	}
	profile := UserProfile{User: fullUserFromConvenience(raw), Raw: raw}
	if result, ok := raw.(*schema.CUsersUserFull); ok && result != nil {
		if full, ok := result.FullUser.(*schema.CUserFull); ok && full != nil {
			profile.CommonChatCount = full.CommonChatsCount
			if full.About != nil {
				profile.About = *full.About
			}
		}
	}
	return profile, nil
}

// AddMembersResult contains the users Telegram returned as invited and every
// original invite response (including already members and missing invitees).
type AddMembersResult struct {
	Invited []User
	Raw     []schema.TMessagesInvitedUsers
}

// AddChatMembers adds users named by usernames, IDs, or resolved peers.
func (a *Client) AddChatMembers(chat any, members ...any) (AddMembersResult, error) {
	ctx, cancel, peer, err := a.targetContext(chat)
	if err != nil {
		return AddMembersResult{}, err
	}
	defer cancel()
	users := make([]schema.TInputUser, len(members))
	for i, member := range members {
		users[i], err = a.resolveUser(ctx, member)
		if err != nil {
			return AddMembersResult{}, err
		}
	}
	raw, err := a.addChatMembersContext(ctx, peer, users)
	if err != nil {
		return AddMembersResult{}, err
	}
	result := AddMembersResult{Raw: raw}
	for _, response := range raw {
		invited, err := invitedUsersResultConvenience(response, nil)
		if err != nil {
			return AddMembersResult{}, err
		}
		result.Invited = append(result.Invited, invited...)
	}
	return result, nil
}

// BanChatMember bans a user named by username, ID, or resolved peer.
func (a *Client) BanChatMember(chat, member any, untilDate int32) (*ActionResult, error) {
	ctx, cancel, peer, err := a.targetContext(chat)
	if err != nil {
		return nil, err
	}
	defer cancel()
	user, err := a.resolvePeerContext(ctx, unwrapTarget(member))
	if err != nil {
		return nil, err
	}
	return actionResultConvenience(a.banChatMemberContext(ctx, peer, user, untilDate))
}

// UnbanChatMember lifts a ban from a user target.
func (a *Client) UnbanChatMember(chat, member any) (*ActionResult, error) {
	ctx, cancel, peer, err := a.targetContext(chat)
	if err != nil {
		return nil, err
	}
	defer cancel()
	user, err := a.resolvePeerContext(ctx, unwrapTarget(member))
	if err != nil {
		return nil, err
	}
	return actionResultConvenience(a.unbanChatMemberContext(ctx, peer, user))
}

// SetChatTitle changes a group's or channel's title.
func (a *Client) SetChatTitle(chat any, title string) (*ActionResult, error) {
	ctx, cancel, peer, err := a.targetContext(chat)
	if err != nil {
		return nil, err
	}
	defer cancel()
	return actionResultConvenience(a.setChatTitleContext(ctx, peer, title))
}

// SetChatDescription changes a group's or channel's description.
func (a *Client) SetChatDescription(chat any, about string) error {
	ctx, cancel, peer, err := a.targetContext(chat)
	if err != nil {
		return err
	}
	defer cancel()
	return a.setChatDescriptionContext(ctx, peer, about)
}

// SetChatUsername changes a channel or supergroup username.
func (a *Client) SetChatUsername(chat any, username string) error {
	ctx, cancel, peer, err := a.targetContext(chat)
	if err != nil {
		return err
	}
	defer cancel()
	return a.setChatUsernameContext(ctx, peer, username)
}

// DeleteChat deletes a group, supergroup, or channel.
func (a *Client) DeleteChat(chat any) error {
	ctx, cancel, peer, err := a.targetContext(chat)
	if err != nil {
		return err
	}
	defer cancel()
	return a.deleteChatContext(ctx, peer)
}

// CreateChatInviteLink creates an invite link with value options.
func (a *Client) CreateChatInviteLink(chat any, options ...InviteOptions) (InviteLink, error) {
	if len(options) > 1 {
		return InviteLink{}, errors.New("telegram: at most one invite options value is allowed")
	}
	var value InviteOptions
	if len(options) == 1 {
		value = options[0]
	}
	ctx, cancel, peer, err := a.targetContext(chat)
	if err != nil {
		return InviteLink{}, err
	}
	defer cancel()
	return inviteLinkResultConvenience(a.createChatInviteLinkContext(ctx, peer, value))
}

// SetChatJoinRequest approves or declines a request from a simple user target.
func (a *Client) SetChatJoinRequest(chat, member any, approve bool) (*ActionResult, error) {
	ctx, cancel, peer, err := a.targetContext(chat)
	if err != nil {
		return nil, err
	}
	defer cancel()
	user, err := a.resolveUser(ctx, member)
	if err != nil {
		return nil, err
	}
	return actionResultConvenience(a.setChatJoinRequestContext(ctx, peer, user, approve))
}

// GetChatActiveStories retrieves active stories for a target.
func (a *Client) GetChatActiveStories(from any) (ListResult[Story], error) {
	ctx, cancel, peer, err := a.targetContext(from)
	if err != nil {
		return ListResult[Story]{}, err
	}
	defer cancel()
	raw, err := a.getChatActiveStoriesContext(ctx, peer)
	if err != nil {
		return ListResult[Story]{}, err
	}
	items, err := storiesForPeerResultConvenience(raw, nil)
	if err != nil {
		return ListResult[Story]{}, err
	}
	return ListResult[Story]{Items: items, Raw: raw}, nil
}

// GetChatArchivedStories retrieves one page of archived stories.
func (a *Client) GetChatArchivedStories(from any, offsetID, limit int32) (ListResult[Story], error) {
	ctx, cancel, peer, err := a.targetContext(from)
	if err != nil {
		return ListResult[Story]{}, err
	}
	defer cancel()
	raw, err := a.getChatArchivedStoriesContext(ctx, peer, offsetID, limit)
	if err != nil {
		return ListResult[Story]{}, err
	}
	return ListResult[Story]{Items: storyListFromConvenience(raw), Raw: raw}, nil
}

// GetStories retrieves specific stories by ID.
func (a *Client) GetStories(from any, ids ...int32) (ListResult[Story], error) {
	ctx, cancel, peer, err := a.targetContext(from)
	if err != nil {
		return ListResult[Story]{}, err
	}
	defer cancel()
	raw, err := a.getStoriesContext(ctx, peer, ids)
	if err != nil {
		return ListResult[Story]{}, err
	}
	return ListResult[Story]{Items: storyListFromConvenience(raw), Raw: raw}, nil
}

// DeleteStories deletes selected stories.
func (a *Client) DeleteStories(from any, ids ...int32) ([]int32, error) {
	ctx, cancel, peer, err := a.targetContext(from)
	if err != nil {
		return nil, err
	}
	defer cancel()
	return a.deleteStoriesContext(ctx, peer, ids)
}

// StoryQuota reports the remaining stories available to post.
type StoryQuota struct {
	Remaining int32
	Raw       schema.TStoriesCanSendStoryCount
}

// CanPostStory checks whether Telegram allows a story for this target.
func (a *Client) CanPostStory(to any) (StoryQuota, error) {
	ctx, cancel, peer, err := a.targetContext(to)
	if err != nil {
		return StoryQuota{}, err
	}
	defer cancel()
	raw, err := a.canPostStoryContext(ctx, peer)
	if err != nil {
		return StoryQuota{}, err
	}
	quota := StoryQuota{Raw: raw}
	if result, ok := raw.(*schema.CStoriesCanSendStoryCount); ok && result != nil {
		quota.Remaining = result.CountRemains
	}
	return quota, nil
}

// PostStory publishes prepared media. Bind a context for large media uploads.
func (a *Client) PostStory(to any, media schema.TInputMedia, options StoryOptions) (*ActionResult, error) {
	ctx, cancel, peer, err := a.targetContext(to)
	if err != nil {
		return nil, err
	}
	defer cancel()
	return actionResultConvenience(a.postStoryContext(ctx, peer, media, options))
}

// PinMessage pins a message in a target.
func (a *Client) PinMessage(chat any, messageID int32, silent ...bool) (*ActionResult, error) {
	if len(silent) > 1 {
		return nil, errors.New("telegram: at most one pin option is allowed")
	}
	quiet := false
	if len(silent) == 1 {
		quiet = silent[0]
	}
	ctx, cancel, peer, err := a.targetContext(chat)
	if err != nil {
		return nil, err
	}
	defer cancel()
	return actionResultConvenience(a.pinMessageContext(ctx, peer, messageID, quiet))
}

// UnpinMessage unpins a message in a target.
func (a *Client) UnpinMessage(chat any, messageID int32) (*ActionResult, error) {
	ctx, cancel, peer, err := a.targetContext(chat)
	if err != nil {
		return nil, err
	}
	defer cancel()
	return actionResultConvenience(a.unpinMessageContext(ctx, peer, messageID))
}

// DeleteChatHistory clears messages through messageID; zero means all available history.
func (a *Client) DeleteChatHistory(chat any, messageID int32, revoke bool) (ActionResult, error) {
	ctx, cancel, peer, err := a.targetContext(chat)
	if err != nil {
		return ActionResult{}, err
	}
	defer cancel()
	return historyResultConvenience(a.deleteChatHistoryContext(ctx, peer, messageID, revoke, false))
}

// MarkChatUnread marks a target as unread or clears its unread marker.
func (a *Client) MarkChatUnread(chat any, unread bool) error {
	ctx, cancel, peer, err := a.targetContext(chat)
	if err != nil {
		return err
	}
	defer cancel()
	return a.markChatUnreadContext(ctx, peer, unread)
}

// PinChat pins or unpins a dialog.
func (a *Client) PinChat(chat any, pinned bool) error {
	ctx, cancel, peer, err := a.targetContext(chat)
	if err != nil {
		return err
	}
	defer cancel()
	return a.pinChatContext(ctx, peer, pinned)
}

// ArchiveChats moves targets into Telegram's archive folder.
func (a *Client) ArchiveChats(chats ...any) (*ActionResult, error) {
	return actionResultConvenience(a.editFolders(chats, true))
}

// UnarchiveChats moves targets out of Telegram's archive folder.
func (a *Client) UnarchiveChats(chats ...any) (*ActionResult, error) {
	return actionResultConvenience(a.editFolders(chats, false))
}

func (a *Client) editFolders(chats []any, archive bool) (schema.TUpdates, error) {
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return nil, err
	}
	defer cancel()
	peers := make([]schema.TInputPeer, len(chats))
	for i, chat := range chats {
		peers[i], err = a.resolvePeerContext(ctx, unwrapTarget(chat))
		if err != nil {
			return nil, err
		}
	}
	if archive {
		return a.archiveChatsContext(ctx, peers)
	}
	return a.unarchiveChatsContext(ctx, peers)
}

// GetChatInviteLink retrieves an existing exported invite link.
func (a *Client) GetChatInviteLink(chat any, link string) (InviteLink, error) {
	ctx, cancel, peer, err := a.targetContext(chat)
	if err != nil {
		return InviteLink{}, err
	}
	defer cancel()
	return exportedInviteResultConvenience(a.getChatInviteLinkContext(ctx, peer, link))
}

// DeleteChatInviteLink deletes a revoked invite link.
func (a *Client) DeleteChatInviteLink(chat any, link string) error {
	ctx, cancel, peer, err := a.targetContext(chat)
	if err != nil {
		return err
	}
	defer cancel()
	return a.deleteChatInviteLinkContext(ctx, peer, link)
}

// JoinChatByInvite joins using a hash or a full private invite URL.
func (a *Client) JoinChatByInvite(invite string) (*ActionResult, error) {
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return nil, err
	}
	defer cancel()
	return actionResultConvenience(a.joinChatByInviteContext(ctx, inviteHash(invite)))
}

func inviteHash(invite string) string {
	invite = strings.TrimSpace(invite)
	if index := strings.IndexAny(invite, "?#"); index >= 0 {
		invite = invite[:index]
	}
	if index := strings.LastIndex(invite, "+"); index >= 0 {
		return invite[index+1:]
	}
	if index := strings.LastIndex(invite, "/joinchat/"); index >= 0 {
		return invite[index+len("/joinchat/"):]
	}
	if index := strings.LastIndex(invite, "/+"); index >= 0 {
		return invite[index+2:]
	}
	return invite
}

// SetAllChatJoinRequests approves or declines all pending requests.
func (a *Client) SetAllChatJoinRequests(chat any, approve bool, inviteLink ...string) (*ActionResult, error) {
	if len(inviteLink) > 1 {
		return nil, errors.New("telegram: at most one invite link is allowed")
	}
	var link *string
	if len(inviteLink) == 1 && inviteLink[0] != "" {
		value := inviteLink[0]
		link = &value
	}
	ctx, cancel, peer, err := a.targetContext(chat)
	if err != nil {
		return nil, err
	}
	defer cancel()
	return actionResultConvenience(a.setAllChatJoinRequestsContext(ctx, peer, link, approve))
}

// BlockUser blocks a user target.
func (a *Client) BlockUser(user any) error {
	ctx, cancel, peer, err := a.targetContext(user)
	if err != nil {
		return err
	}
	defer cancel()
	return a.blockUserContext(ctx, peer)
}

// UnblockUser removes a user target from the block list.
func (a *Client) UnblockUser(user any) error {
	ctx, cancel, peer, err := a.targetContext(user)
	if err != nil {
		return err
	}
	defer cancel()
	return a.unblockUserContext(ctx, peer)
}

// GetDiscussionReplies fetches one page of discussion messages.
func (a *Client) GetDiscussionReplies(chat any, messageID int32, offsetID, limit int32) (MessagePage, error) {
	ctx, cancel, peer, err := a.targetContext(chat)
	if err != nil {
		return MessagePage{}, err
	}
	defer cancel()
	return messagePageResultConvenience(a.getDiscussionRepliesContext(ctx, peer, messageID, offsetID, limit))
}

// GetDiscussionMessage retrieves the linked discussion message for a post.
func (a *Client) GetDiscussionMessage(chat any, messageID int32) (DiscussionMessage, error) {
	ctx, cancel, peer, err := a.targetContext(chat)
	if err != nil {
		return DiscussionMessage{}, err
	}
	defer cancel()
	return discussionResultConvenience(a.getDiscussionMessageContext(ctx, peer, messageID))
}

// ViewMessages retrieves message view counts and can mark the messages viewed.
func (a *Client) ViewMessages(chat any, increment bool, ids ...int32) (ListResult[MessageView], error) {
	ctx, cancel, peer, err := a.targetContext(chat)
	if err != nil {
		return ListResult[MessageView]{}, err
	}
	defer cancel()
	raw, err := a.viewMessagesContext(ctx, peer, ids, increment)
	if err != nil {
		return ListResult[MessageView]{}, err
	}
	return ListResult[MessageView]{Items: messageViewsFromTL(raw), Raw: raw}, nil
}

// ChatAction names a common typing or upload status without TL constructors.
type ChatAction string

const (
	ActionTyping          ChatAction = "typing"
	ActionUploadingPhoto  ChatAction = "upload_photo"
	ActionUploadingVideo  ChatAction = "upload_video"
	ActionRecordingVoice  ChatAction = "record_voice"
	ActionUploadingVoice  ChatAction = "upload_voice"
	ActionUploadingFile   ChatAction = "upload_file"
	ActionChoosingContact ChatAction = "choose_contact"
	ActionChoosingSticker ChatAction = "choose_sticker"
)

// SendChatAction sends a simple chat action such as ActionTyping.
func (a *Client) SendChatAction(chat any, action ChatAction) error {
	var value schema.TSendMessageAction
	switch action {
	case ActionTyping:
		value = &schema.CSendMessageTypingAction{}
	case ActionUploadingPhoto:
		value = &schema.CSendMessageUploadPhotoAction{}
	case ActionUploadingVideo:
		value = &schema.CSendMessageUploadVideoAction{}
	case ActionRecordingVoice:
		value = &schema.CSendMessageRecordAudioAction{}
	case ActionUploadingVoice:
		value = &schema.CSendMessageUploadAudioAction{}
	case ActionUploadingFile:
		value = &schema.CSendMessageUploadDocumentAction{}
	case ActionChoosingContact:
		value = &schema.CSendMessageChooseContactAction{}
	case ActionChoosingSticker:
		value = &schema.CSendMessageChooseStickerAction{}
	default:
		return errors.New("telegram: unsupported chat action")
	}
	ctx, cancel, peer, err := a.targetContext(chat)
	if err != nil {
		return err
	}
	defer cancel()
	return a.sendChatActionContext(ctx, peer, value, nil)
}

// GetChatPhotos returns one page of profile photos for a user target.
func (a *Client) GetChatPhotos(user any, offset int32, maxID int64, limit int32) (ListResult[Photo], error) {
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return ListResult[Photo]{}, err
	}
	defer cancel()
	input, err := a.resolveUser(ctx, user)
	if err != nil {
		return ListResult[Photo]{}, err
	}
	raw, err := a.getChatPhotosContext(ctx, input, offset, maxID, limit)
	if err != nil {
		return ListResult[Photo]{}, err
	}
	return ListResult[Photo]{Items: photosFromConvenience(raw), Raw: raw}, nil
}

// SetProfilePhotoFile uploads and sets a profile photo from a local file.
func (a *Client) SetProfilePhotoFile(path string) (Photo, error) {
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return Photo{}, err
	}
	defer cancel()
	file, err := os.Open(path)
	if err != nil {
		return Photo{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return Photo{}, err
	}
	return photoResultConvenience(a.setProfilePhoto(ctx, file, info.Size(), filepath.Base(path)))
}

// GetInlineBotResults queries an inline bot by username or user ID.
func (a *Client) GetInlineBotResults(bot any, in any, query string, options InlineQueryOptions) (InlineQueryResult, error) {
	ctx, cancel, peer, err := a.targetContext(in)
	if err != nil {
		return InlineQueryResult{}, err
	}
	defer cancel()
	user, err := a.resolveUser(ctx, bot)
	if err != nil {
		return InlineQueryResult{}, err
	}
	return inlineResultConvenience(a.getInlineBotResultsContext(ctx, user, peer, query, options))
}

// SendInlineBotResult sends a selected inline result to a target.
func (a *Client) SendInlineBotResult(to any, queryID int64, resultID string, options ...MessageOptions) (MessageResult, error) {
	ctx, cancel, peer, err := a.targetContext(to)
	if err != nil {
		return MessageResult{}, err
	}
	defer cancel()
	low, err := messageOptions(options)
	if err != nil {
		return MessageResult{}, err
	}
	return messageResultConvenience(a.sendInlineBotResultContext(ctx, peer, queryID, resultID, low))
}

// RequestCallbackAnswer retrieves the answer for a message button.
func (a *Client) RequestCallbackAnswer(chat any, messageID int32, data []byte) (CallbackResponse, error) {
	ctx, cancel, peer, err := a.targetContext(chat)
	if err != nil {
		return CallbackResponse{}, err
	}
	defer cancel()
	return callbackResultConvenience(a.requestCallbackAnswerContext(ctx, peer, messageID, data, false))
}

// GetActiveSessions returns this account's active authorizations.
func (a *Client) GetActiveSessions() (ListResult[Session], error) {
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return ListResult[Session]{}, err
	}
	defer cancel()
	raw, err := a.getActiveSessionsContext(ctx)
	if err != nil {
		return ListResult[Session]{}, err
	}
	return ListResult[Session]{Items: sessionsFromConvenience(raw), Raw: raw}, nil
}

// TerminateSession revokes another authorization by its session hash.
func (a *Client) TerminateSession(hash int64) error {
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return err
	}
	defer cancel()
	return a.terminateSessionContext(ctx, hash)
}

// TerminateAllOtherSessions revokes every authorization except this one.
func (a *Client) TerminateAllOtherSessions() error {
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return err
	}
	defer cancel()
	return a.terminateAllOtherSessionsContext(ctx)
}

// GetPasswordHint returns the account's two-step verification hint.
func (a *Client) GetPasswordHint() (*string, error) {
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return nil, err
	}
	defer cancel()
	return a.getPasswordHintContext(ctx)
}

// SendCode starts phone sign-in with default code settings.
func (a *Client) SendCode(phone string) (SentCode, error) {
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return SentCode{}, err
	}
	defer cancel()
	return sentCodeResultConvenience(a.sendCodeContext(ctx, phone, nil))
}

// SignIn submits a phone login code.
func (a *Client) SignIn(phone, hash, code string) (AuthResult, error) {
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return AuthResult{}, err
	}
	defer cancel()
	return authResultConvenience(a.signInContext(ctx, phone, hash, code))
}

// SignInBot authorizes using a bot token.
func (a *Client) SignInBot(token string) (AuthResult, error) {
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return AuthResult{}, err
	}
	defer cancel()
	return authResultConvenience(a.signInBotContext(ctx, token))
}

// CheckPassword completes sign-in when two-step verification is enabled.
func (a *Client) CheckPassword(password string) (AuthResult, error) {
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return AuthResult{}, err
	}
	defer cancel()
	return authResultConvenience(a.checkPasswordContext(ctx, password))
}

// ChatRestrictions expresses banned actions in plain Go terms. The zero value
// leaves every action allowed, matching Telegram's banned-rights semantics.
type ChatRestrictions struct {
	ViewMessages, SendMessages                                                     bool
	SendMedia, SendStickers, SendGIFs, SendGames, SendInline                       bool
	EmbedLinks, SendPolls                                                          bool
	ChangeInfo, InviteUsers, PinMessages, ManageTopics                             bool
	SendPhotos, SendVideos, SendRoundVideos, SendAudios, SendVoices, SendDocuments bool
	SendPlain, EditRank, SendReactions, ManageLinkedPeers                          bool
	UntilDate                                                                      int32
}

func (p ChatRestrictions) bannedRights() *schema.CChatBannedRights {
	return &schema.CChatBannedRights{
		ViewMessages: p.ViewMessages, SendMessages: p.SendMessages,
		SendMedia: p.SendMedia, SendStickers: p.SendStickers, SendGifs: p.SendGIFs,
		SendGames: p.SendGames, SendInline: p.SendInline, EmbedLinks: p.EmbedLinks,
		SendPolls: p.SendPolls, ChangeInfo: p.ChangeInfo, InviteUsers: p.InviteUsers,
		PinMessages: p.PinMessages, ManageTopics: p.ManageTopics,
		SendPhotos: p.SendPhotos, SendVideos: p.SendVideos, SendRoundvideos: p.SendRoundVideos,
		SendAudios: p.SendAudios, SendVoices: p.SendVoices, SendDocs: p.SendDocuments,
		SendPlain: p.SendPlain, EditRank: p.EditRank, SendReactions: p.SendReactions,
		ManageLinkedPeers: p.ManageLinkedPeers, UntilDate: p.UntilDate,
	}
}

// SetChatPermissions sets default restrictions for a chat.
func (a *Client) SetChatPermissions(chat any, restrictions ChatRestrictions) (*ActionResult, error) {
	ctx, cancel, peer, err := a.targetContext(chat)
	if err != nil {
		return nil, err
	}
	defer cancel()
	return actionResultConvenience(a.setChatPermissionsContext(ctx, peer, restrictions.bannedRights()))
}

// RestrictChatMember applies restrictions to one member.
func (a *Client) RestrictChatMember(chat, member any, restrictions ChatRestrictions) (*ActionResult, error) {
	ctx, cancel, peer, err := a.targetContext(chat)
	if err != nil {
		return nil, err
	}
	defer cancel()
	participant, err := a.resolvePeerContext(ctx, unwrapTarget(member))
	if err != nil {
		return nil, err
	}
	return actionResultConvenience(a.restrictChatMemberContext(ctx, peer, participant, restrictions.bannedRights()))
}

// SearchGlobal starts a global message search with a common page size.
func (a *Client) SearchGlobal(query string, limit ...int32) (MessagePage, error) {
	if len(limit) > 1 {
		return MessagePage{}, errors.New("telegram: at most one search limit is allowed")
	}
	pageSize := int32(50)
	if len(limit) == 1 {
		pageSize = limit[0]
	}
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return MessagePage{}, err
	}
	defer cancel()
	return messagePageResultConvenience(a.searchGlobalContext(ctx, GlobalSearchOptions{Query: query, Limit: pageSize}))
}

// GetCommonChats lists shared groups and channels for a user target.
func (a *Client) GetCommonChats(user any, limit ...int32) (ListResult[Chat], error) {
	if len(limit) > 1 {
		return ListResult[Chat]{}, errors.New("telegram: at most one common-chat limit is allowed")
	}
	pageSize := int32(100)
	if len(limit) == 1 {
		pageSize = limit[0]
	}
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return ListResult[Chat]{}, err
	}
	defer cancel()
	input, err := a.resolveUser(ctx, user)
	if err != nil {
		return ListResult[Chat]{}, err
	}
	value, err := a.Invoke(ctx, &schema.FMessagesGetCommonChats{UserId: input, Limit: pageSize})
	if err != nil {
		return ListResult[Chat]{}, err
	}
	result, ok := value.(schema.TMessagesChats)
	if !ok {
		return ListResult[Chat]{}, fmt.Errorf("telegram: unexpected common chats result %T", value)
	}
	return ListResult[Chat]{Items: chatsFromConvenience(result), Raw: result}, nil
}

// AddContact adds an existing Telegram user to the contact list.
func (a *Client) AddContact(user any, firstName, lastName, phone string, sharePhone bool) (*ActionResult, error) {
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return nil, err
	}
	defer cancel()
	input, err := a.resolveUser(ctx, user)
	if err != nil {
		return nil, err
	}
	return actionResultConvenience(a.addContactContext(ctx, input, firstName, lastName, phone, sharePhone))
}

// DeleteContacts removes selected user targets from the contact list.
func (a *Client) DeleteContacts(users ...any) (*ActionResult, error) {
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return nil, err
	}
	defer cancel()
	inputs := make([]schema.TInputUser, len(users))
	for i, user := range users {
		inputs[i], err = a.resolveUser(ctx, user)
		if err != nil {
			return nil, err
		}
	}
	return actionResultConvenience(a.deleteContactsContext(ctx, inputs))
}

// SetProfile updates all three account profile text fields.
func (a *Client) SetProfile(firstName, lastName, about string) (*User, error) {
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return nil, err
	}
	defer cancel()
	return userResultConvenience(a.updateProfile(ctx, ProfileEdit{FirstName: &firstName, LastName: &lastName, About: &about}))
}

// SetBirthdate sets a birthday. Omit year for a birthday without a year.
func (a *Client) SetBirthdate(day, month int32, year ...int32) error {
	if len(year) > 1 {
		return errors.New("telegram: at most one birth year is allowed")
	}
	birthday := &schema.CBirthday{Day: day, Month: month}
	if len(year) == 1 {
		value := year[0]
		birthday.Year = &value
	}
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return err
	}
	defer cancel()
	return a.setBirthdateContext(ctx, birthday)
}

// ClearBirthdate removes the current account's birthday.
func (a *Client) ClearBirthdate() error {
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return err
	}
	defer cancel()
	return a.setBirthdateContext(ctx, nil)
}

// InviteSettings uses ordinary durations and values for creating an invite.
type InviteSettings struct {
	ExpiresIn       time.Duration
	Uses            int32
	RequireApproval bool
	Title           string
}

// CreateInviteLink creates an invite without exposing optional TL pointers.
func (a *Client) CreateInviteLink(chat any, settings ...InviteSettings) (InviteLink, error) {
	if len(settings) > 1 {
		return InviteLink{}, errors.New("telegram: at most one invite settings value is allowed")
	}
	var input InviteOptions
	if len(settings) == 1 {
		value := settings[0]
		if value.ExpiresIn < 0 || value.Uses < 0 {
			return InviteLink{}, errors.New("telegram: invite expiry and uses cannot be negative")
		}
		if value.ExpiresIn > 0 {
			seconds := int64(time.Now().Unix()) + int64(value.ExpiresIn/time.Second)
			if seconds > math.MaxInt32 {
				return InviteLink{}, errors.New("telegram: invite expiry is outside Telegram's supported range")
			}
			date := int32(seconds)
			input.ExpireDate = &date
		}
		if value.Uses > 0 {
			uses := value.Uses
			input.UsageLimit = &uses
		}
		if value.Title != "" {
			title := value.Title
			input.Title = &title
		}
		input.RequestNeeded = value.RequireApproval
	}
	ctx, cancel, peer, err := a.targetContext(chat)
	if err != nil {
		return InviteLink{}, err
	}
	defer cancel()
	return inviteLinkResultConvenience(a.createChatInviteLinkContext(ctx, peer, input))
}

// InlineSearchOptions contains only common inline-query pagination and location.
type InlineSearchOptions struct {
	Offset   string
	Location *GeoLocation
}

// GeoLocation is a latitude/longitude pair.
type GeoLocation struct{ Latitude, Longitude float64 }

// InlineResults searches an inline bot without requiring TL geo-point values.
func (a *Client) InlineResults(bot, chat any, query string, options ...InlineSearchOptions) (InlineQueryResult, error) {
	if len(options) > 1 {
		return InlineQueryResult{}, errors.New("telegram: at most one inline search options value is allowed")
	}
	var simple InlineSearchOptions
	if len(options) == 1 {
		simple = options[0]
	}
	var low InlineQueryOptions
	low.Offset = simple.Offset
	if simple.Location != nil {
		point := schema.TInputGeoPoint(&schema.CInputGeoPoint{Lat: simple.Location.Latitude, Long: simple.Location.Longitude})
		low.GeoPoint = point
	}
	return a.GetInlineBotResults(bot, chat, query, low)
}

// SendWebAppCustomRequest invokes a bot Web App method with a JSON string.
func (a *Client) SendWebAppCustomRequest(bot any, method, jsonParams string) (string, error) {
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return "", err
	}
	defer cancel()
	user, err := a.resolveUser(ctx, bot)
	if err != nil {
		return "", err
	}
	value, err := a.sendWebAppCustomRequestContext(ctx, user, method, &schema.CDataJSON{Data: jsonParams})
	if err != nil {
		return "", err
	}
	if data, ok := value.(*schema.CDataJSON); ok && data != nil {
		return data.Data, nil
	}
	return "", errors.New("telegram: unexpected Web App JSON result")
}

// AnswerCallbackQuery responds to a callback without pointer-heavy options.
func (a *Client) AnswerCallbackQuery(queryID int64, text string, alert bool) error {
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return err
	}
	defer cancel()
	var answer CallbackAnswer
	if text != "" {
		answer.Text = &text
	}
	answer.Alert = alert
	return a.answerCallbackQueryContext(ctx, queryID, answer)
}

// AnswerInlineQuery publishes inline results without pointer-heavy optional values.
func (a *Client) AnswerInlineQuery(queryID int64, results []schema.TInputBotInlineResult, cacheSeconds ...int32) error {
	if len(cacheSeconds) > 1 {
		return errors.New("telegram: at most one inline cache duration is allowed")
	}
	cache := int32(0)
	if len(cacheSeconds) == 1 {
		cache = cacheSeconds[0]
	}
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return err
	}
	defer cancel()
	return a.answerInlineQueryContext(ctx, queryID, results, cache, false, false, nil, nil)
}

// AnswerGuestQuery returns one inline result to a guest-chat query.
func (a *Client) AnswerGuestQuery(queryID int64, result schema.TInputBotInlineResult) (InlineMessageID, error) {
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return InlineMessageID{}, err
	}
	defer cancel()
	return inputInlineIDResultConvenience(a.answerGuestQueryContext(ctx, queryID, result))
}

// AnswerWebAppQuery sends an inline result for a Web App query.
func (a *Client) AnswerWebAppQuery(queryID string, result schema.TInputBotInlineResult) (MessageResult, error) {
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return MessageResult{}, err
	}
	defer cancel()
	raw, err := a.answerWebAppQueryContext(ctx, queryID, result)
	if err != nil {
		return MessageResult{}, err
	}
	resultMessage := MessageResult{Raw: raw}
	if sent, ok := raw.(*schema.CWebViewMessageSent); ok && sent != nil && sent.MsgId != nil {
		resultMessage.HasMessage = true
		switch id := (*sent.MsgId).(type) {
		case *schema.CInputBotInlineMessageID:
			if id != nil {
				resultMessage.Message.RemoteID = id.Id
				messageID := int32(id.Id)
				if int64(messageID) == id.Id {
					resultMessage.Message.ID = messageID
				}
			}
		case *schema.CInputBotInlineMessageID64:
			if id != nil {
				resultMessage.Message.ID = id.Id
				resultMessage.Message.RemoteID = int64(id.Id)
			}
		}
	}
	return resultMessage, nil
}

// EditStory updates a story using a simple peer target.
func (a *Client) EditStory(chat any, id int32, edit StoryEdit) (*ActionResult, error) {
	ctx, cancel, peer, err := a.targetContext(chat)
	if err != nil {
		return nil, err
	}
	defer cancel()
	return actionResultConvenience(a.editStoryContext(ctx, peer, id, edit))
}

// ForwardStory republishes prepared media with a source-story reference.
func (a *Client) ForwardStory(to, from any, storyID int32, media schema.TInputMedia, options StoryOptions) (*ActionResult, error) {
	ctx, cancel, destination, err := a.targetContext(to)
	if err != nil {
		return nil, err
	}
	defer cancel()
	source, err := a.resolvePeerContext(ctx, unwrapTarget(from))
	if err != nil {
		return nil, err
	}
	return actionResultConvenience(a.forwardStoryContext(ctx, destination, source, storyID, media, options))
}

// GetChats retrieves basic groups by Bot API numeric IDs.
func (a *Client) GetChats(ids ...int64) (ListResult[Chat], error) {
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return ListResult[Chat]{}, err
	}
	defer cancel()
	raw, err := a.getChatsContext(ctx, ids)
	if err != nil {
		return ListResult[Chat]{}, err
	}
	return ListResult[Chat]{Items: chatsFromConvenience(raw), Raw: raw}, nil
}

// GetChannels retrieves channel targets by username, ID, or input peer.
func (a *Client) GetChannels(channels ...any) (ListResult[Chat], error) {
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return ListResult[Chat]{}, err
	}
	defer cancel()
	inputs := make([]schema.TInputChannel, len(channels))
	for i, target := range channels {
		peer, resolveErr := a.resolvePeerContext(ctx, unwrapTarget(target))
		if resolveErr != nil {
			return ListResult[Chat]{}, resolveErr
		}
		channel, ok := inputChannel(peer)
		if !ok {
			return ListResult[Chat]{}, errors.New("telegram: target is not a channel")
		}
		inputs[i] = channel
	}
	raw, err := a.getChannelsContext(ctx, inputs)
	if err != nil {
		return ListResult[Chat]{}, err
	}
	return ListResult[Chat]{Items: chatsFromConvenience(raw), Raw: raw}, nil
}

// GroupCreationResult returns the created group, invited users, and the full
// Telegram response (including missing invitees and update metadata).
type GroupCreationResult struct {
	Chat    *Chat
	Invited []User
	Raw     schema.TMessagesInvitedUsers
}

// CreateGroup creates a basic group from user targets.
func (a *Client) CreateGroup(title string, members ...any) (GroupCreationResult, error) {
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return GroupCreationResult{}, err
	}
	defer cancel()
	users := make([]schema.TInputUser, len(members))
	for i, member := range members {
		users[i], err = a.resolveUser(ctx, member)
		if err != nil {
			return GroupCreationResult{}, err
		}
	}
	raw, err := a.createGroupContext(ctx, title, users)
	if err != nil {
		return GroupCreationResult{}, err
	}
	result := GroupCreationResult{Raw: raw}
	result.Invited, err = invitedUsersResultConvenience(raw, nil)
	if err != nil {
		return GroupCreationResult{}, err
	}
	if invited, ok := raw.(*schema.CMessagesInvitedUsers); ok && invited != nil {
		var chats []schema.TChat
		switch updates := invited.Updates.(type) {
		case *schema.CUpdates:
			if updates != nil {
				chats = updates.Chats
			}
		case *schema.CUpdatesCombined:
			if updates != nil {
				chats = updates.Chats
			}
		}
		for _, item := range chats {
			if chat := chatFromTL(item); chat != nil && chat.Type == ChatGroup {
				result.Chat = chat
				break
			}
		}
	}
	return result, nil
}

// CreateChannel creates a broadcast channel.
func (a *Client) CreateChannel(title, about string) (*ActionResult, error) {
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return nil, err
	}
	defer cancel()
	return actionResultConvenience(a.createChannelContext(ctx, title, about))
}

// CreateSupergroup creates a supergroup, optionally with forum support.
func (a *Client) CreateSupergroup(title, about string, forum bool) (*ActionResult, error) {
	ctx, cancel, err := a.requestContext()
	if err != nil {
		return nil, err
	}
	defer cancel()
	return actionResultConvenience(a.createSupergroupContext(ctx, title, about, forum))
}

// SetSlowMode sets the minimum seconds between messages in a group.
func (a *Client) SetSlowMode(chat any, seconds int32) (*ActionResult, error) {
	ctx, cancel, peer, err := a.targetContext(chat)
	if err != nil {
		return nil, err
	}
	defer cancel()
	return actionResultConvenience(a.setSlowModeContext(ctx, peer, seconds))
}

// AdminPermissions describes the permissions granted to a chat administrator.
type AdminPermissions struct {
	ChangeInfo, PostMessages, EditMessages, DeleteMessages        bool
	BanUsers, InviteUsers, PinMessages, AddAdmins, Anonymous      bool
	ManageCall, Other, ManageTopics                               bool
	PostStories, EditStories, DeleteStories, ManageDirectMessages bool
	ManageRanks, ManageLinkedPeers, ManageWelcomeMessages         bool
}

func (p AdminPermissions) input() *schema.CChatAdminRights {
	return &schema.CChatAdminRights{ChangeInfo: p.ChangeInfo, PostMessages: p.PostMessages, EditMessages: p.EditMessages, DeleteMessages: p.DeleteMessages, BanUsers: p.BanUsers, InviteUsers: p.InviteUsers, PinMessages: p.PinMessages, AddAdmins: p.AddAdmins, Anonymous: p.Anonymous, ManageCall: p.ManageCall, Other: p.Other, ManageTopics: p.ManageTopics, PostStories: p.PostStories, EditStories: p.EditStories, DeleteStories: p.DeleteStories, ManageDirectMessages: p.ManageDirectMessages, ManageRanks: p.ManageRanks, ManageLinkedPeers: p.ManageLinkedPeers, ManageWelcomeMessages: p.ManageWelcomeMessages}
}

// PromoteChatMember promotes a user target with plain permission flags.
func (a *Client) PromoteChatMember(chat, member any, permissions AdminPermissions, rank ...string) (*ActionResult, error) {
	if len(rank) > 1 {
		return nil, errors.New("telegram: at most one administrator rank is allowed")
	}
	var value *string
	if len(rank) == 1 {
		value = &rank[0]
	}
	ctx, cancel, peer, err := a.targetContext(chat)
	if err != nil {
		return nil, err
	}
	defer cancel()
	user, err := a.resolveUser(ctx, member)
	if err != nil {
		return nil, err
	}
	return actionResultConvenience(a.promoteChatMemberContext(ctx, peer, user, permissions.input(), value))
}
