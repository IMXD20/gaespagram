package telegram

import (
	"context"
	"errors"
	"fmt"

	"github.com/IMXD20/gaespagram/schema"
)

// GetChatContext returns full information for a basic group, channel, or supergroup.
func (c *Client) getChatContext(ctx context.Context, peer schema.TInputPeer) (schema.TMessagesChatFull, error) {
	if channel, ok := inputChannel(peer); ok {
		value, err := c.Invoke(ctx, &schema.FChannelsGetFullChannel{Channel: channel})
		if err != nil {
			return nil, err
		}
		result, ok := value.(schema.TMessagesChatFull)
		if !ok {
			return nil, fmt.Errorf("telegram: unexpected full channel result %T", value)
		}
		return result, nil
	}
	group, ok := peer.(*schema.CInputPeerChat)
	if !ok || group == nil || group.ChatId <= 0 {
		return nil, errors.New("telegram: full chat requires a group or channel peer")
	}
	value, err := c.Invoke(ctx, &schema.FMessagesGetFullChat{ChatId: group.ChatId})
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TMessagesChatFull)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected full chat result %T", value)
	}
	return result, nil
}

// GetChatMemberCountContext returns the member count for a group or channel.
func (c *Client) getChatMemberCountContext(ctx context.Context, peer schema.TInputPeer) (int32, error) {
	if channel, ok := inputChannel(peer); ok {
		value, err := c.Invoke(ctx, &schema.FChannelsGetParticipants{Channel: channel, Filter: &schema.CChannelParticipantsRecent{}, Limit: 1})
		if err != nil {
			return 0, err
		}
		result, ok := value.(*schema.CChannelsChannelParticipants)
		if !ok || result == nil {
			return 0, fmt.Errorf("telegram: unexpected channel member count result %T", value)
		}
		return result.Count, nil
	}
	group, ok := peer.(*schema.CInputPeerChat)
	if !ok || group == nil || group.ChatId <= 0 {
		return 0, errors.New("telegram: member count requires a group or channel peer")
	}
	value, err := c.Invoke(ctx, &schema.FMessagesGetChats{Id: []int64{group.ChatId}})
	if err != nil {
		return 0, err
	}
	chats, ok := value.(schema.TMessagesChats)
	if !ok {
		return 0, fmt.Errorf("telegram: unexpected chat count result %T", value)
	}
	if result, ok := chats.(*schema.CMessagesChats); ok {
		for _, item := range result.Chats {
			if chat, ok := item.(*schema.CChat); ok && chat.Id == group.ChatId {
				return chat.ParticipantsCount, nil
			}
		}
	}
	return 0, errors.New("telegram: requested group not found in response")
}

// DeleteChatContext removes a basic group or deletes a channel/supergroup.
func (c *Client) deleteChatContext(ctx context.Context, peer schema.TInputPeer) error {
	var request schema.Request
	if channel, ok := inputChannel(peer); ok {
		request = &schema.FChannelsDeleteChannel{Channel: channel}
	} else if group, ok := peer.(*schema.CInputPeerChat); ok && group != nil && group.ChatId > 0 {
		request = &schema.FMessagesDeleteChat{ChatId: group.ChatId}
	} else {
		return errors.New("telegram: deleting requires a group or channel peer")
	}
	_, err := c.Invoke(ctx, request)
	return err
}

// DeleteChatHistoryContext deletes or clears a peer's history through maxID.
func (c *Client) deleteChatHistoryContext(ctx context.Context, peer schema.TInputPeer, maxID int32, revoke, justClear bool) (schema.TMessagesAffectedHistory, error) {
	if peer == nil || maxID < 0 {
		return nil, errors.New("telegram: invalid history deletion")
	}
	value, err := c.Invoke(ctx, &schema.FMessagesDeleteHistory{Peer: peer, MaxId: maxID, Revoke: revoke, JustClear: justClear})
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TMessagesAffectedHistory)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected history deletion result %T", value)
	}
	return result, nil
}

// MarkChatUnreadContext marks a dialog unread or clears its unread mark.
func (c *Client) markChatUnreadContext(ctx context.Context, peer schema.TInputPeer, unread bool) error {
	if peer == nil {
		return errors.New("telegram: peer is required")
	}
	return c.invokeAccepted(ctx, &schema.FMessagesMarkDialogUnread{Peer: &schema.CInputDialogPeer{Peer: peer}, Unread: unread})
}

// PinChatContext pins or unpins a dialog.
func (c *Client) pinChatContext(ctx context.Context, peer schema.TInputPeer, pinned bool) error {
	if peer == nil {
		return errors.New("telegram: peer is required")
	}
	return c.invokeAccepted(ctx, &schema.FMessagesToggleDialogPin{Peer: &schema.CInputDialogPeer{Peer: peer}, Pinned: pinned})
}

// ArchiveChatsContext moves dialogs to Telegram's archive folder.
func (c *Client) archiveChatsContext(ctx context.Context, peers []schema.TInputPeer) (schema.TUpdates, error) {
	return c.setChatFolder(ctx, peers, 1)
}

// UnarchiveChatsContext moves dialogs out of Telegram's archive folder.
func (c *Client) unarchiveChatsContext(ctx context.Context, peers []schema.TInputPeer) (schema.TUpdates, error) {
	return c.setChatFolder(ctx, peers, 0)
}

func (c *Client) setChatFolder(ctx context.Context, peers []schema.TInputPeer, folderID int32) (schema.TUpdates, error) {
	if len(peers) == 0 {
		return nil, errors.New("telegram: peers are required")
	}
	folderPeers := make([]schema.TInputFolderPeer, len(peers))
	for i, peer := range peers {
		if peer == nil {
			return nil, errors.New("telegram: nil peer")
		}
		folderPeers[i] = &schema.CInputFolderPeer{Peer: peer, FolderId: folderID}
	}
	return c.invokeUpdates(ctx, &schema.FFoldersEditPeerFolders{FolderPeers: folderPeers})
}

// GetPeerDialogs returns the dialog records for the supplied peers.
func (c *Client) getPeerDialogs(ctx context.Context, peers []schema.TInputPeer) (schema.TMessagesPeerDialogs, error) {
	if len(peers) == 0 {
		return nil, errors.New("telegram: peers are required")
	}
	input := make([]schema.TInputDialogPeer, len(peers))
	for i, peer := range peers {
		if peer == nil {
			return nil, errors.New("telegram: nil peer")
		}
		input[i] = &schema.CInputDialogPeer{Peer: peer}
	}
	value, err := c.Invoke(ctx, &schema.FMessagesGetPeerDialogs{Peers: input})
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TMessagesPeerDialogs)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected peer dialogs result %T", value)
	}
	return result, nil
}
