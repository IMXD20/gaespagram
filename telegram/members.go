package telegram

import (
	"context"
	"errors"
	"fmt"

	"github.com/IMXD20/gaespagram/schema"
)

// GetChatMembersContext returns one page of channel or supergroup members.
func (c *Client) getChatMembersContext(ctx context.Context, peer schema.TInputPeer, filter schema.TChannelParticipantsFilter, offset, limit int32) (schema.TChannelsChannelParticipants, error) {
	channel, ok := inputChannel(peer)
	if !ok || offset < 0 || limit <= 0 {
		return nil, errors.New("telegram: invalid channel member query")
	}
	if filter == nil {
		filter = &schema.CChannelParticipantsRecent{}
	}
	value, err := c.Invoke(ctx, &schema.FChannelsGetParticipants{Channel: channel, Filter: filter, Offset: offset, Limit: limit})
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TChannelsChannelParticipants)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected members result %T", value)
	}
	return result, nil
}

// GetChatMemberContext retrieves a participant of a channel or supergroup.
func (c *Client) getChatMemberContext(ctx context.Context, peer, participant schema.TInputPeer) (schema.TChannelsChannelParticipant, error) {
	channel, ok := inputChannel(peer)
	if !ok || participant == nil {
		return nil, errors.New("telegram: channel and participant are required")
	}
	value, err := c.Invoke(ctx, &schema.FChannelsGetParticipant{Channel: channel, Participant: participant})
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TChannelsChannelParticipant)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected member result %T", value)
	}
	return result, nil
}

// AddChatMembers invites users. Basic groups use one request per user; if a
// later request fails, already completed results are returned with the error.
func (c *Client) addChatMembersContext(ctx context.Context, peer schema.TInputPeer, users []schema.TInputUser) ([]schema.TMessagesInvitedUsers, error) {
	if len(users) == 0 {
		return nil, errors.New("telegram: users are required")
	}
	for _, user := range users {
		if user == nil {
			return nil, errors.New("telegram: nil user")
		}
	}
	requests := make([]schema.Request, 0, len(users))
	if channel, ok := inputChannel(peer); ok {
		requests = append(requests, &schema.FChannelsInviteToChannel{Channel: channel, Users: users})
	} else if group, ok := peer.(*schema.CInputPeerChat); ok && group != nil && group.ChatId > 0 {
		for _, user := range users {
			requests = append(requests, &schema.FMessagesAddChatUser{ChatId: group.ChatId, UserId: user})
		}
	} else {
		return nil, errors.New("telegram: group or channel peer is required")
	}
	results := make([]schema.TMessagesInvitedUsers, 0, len(requests))
	for _, request := range requests {
		value, err := c.Invoke(ctx, request)
		if err != nil {
			return results, err
		}
		result, ok := value.(schema.TMessagesInvitedUsers)
		if !ok {
			return results, fmt.Errorf("telegram: unexpected invite result %T", value)
		}
		results = append(results, result)
	}
	return results, nil
}

// RestrictChatMember applies Telegram's banned rights to a channel member.
// A zero-valued rights object removes existing restrictions.
func (c *Client) restrictChatMemberContext(ctx context.Context, peer, participant schema.TInputPeer, rights *schema.CChatBannedRights) (schema.TUpdates, error) {
	channel, ok := inputChannel(peer)
	if !ok || participant == nil || rights == nil {
		return nil, errors.New("telegram: channel, participant and rights are required")
	}
	return c.invokeUpdates(ctx, &schema.FChannelsEditBanned{Channel: channel, Participant: participant, BannedRights: rights})
}

// BanChatMember bans a channel participant until the given Unix time; zero
// requests Telegram's permanent ban semantics.
func (c *Client) banChatMemberContext(ctx context.Context, peer, participant schema.TInputPeer, untilDate int32) (schema.TUpdates, error) {
	if untilDate < 0 {
		return nil, errors.New("telegram: invalid ban expiry")
	}
	return c.restrictChatMemberContext(ctx, peer, participant, &schema.CChatBannedRights{ViewMessages: true, UntilDate: untilDate})
}

// UnbanChatMemberContext removes channel restrictions from a participant.
func (c *Client) unbanChatMemberContext(ctx context.Context, peer, participant schema.TInputPeer) (schema.TUpdates, error) {
	return c.restrictChatMemberContext(ctx, peer, participant, &schema.CChatBannedRights{})
}
