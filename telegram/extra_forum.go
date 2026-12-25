package telegram

import (
	"context"
	"errors"

	"github.com/IMXD20/gaespagram/schema"
)

// AddPollOption adds an answer to a poll message.
func (c *Client) AddPollOption(ctx context.Context, peer schema.TInputPeer, messageID int32, text string, media schema.TInputMedia) (schema.TUpdates, error) {
	if peer == nil || messageID <= 0 || text == "" {
		return nil, errors.New("telegram: peer, positive message ID and poll option text are required")
	}
	answer := &schema.CInputPollAnswer{Text: &schema.CTextWithEntities{Text: text}}
	if media != nil {
		answer.Media = &media
	}
	return c.invokeUpdates(ctx, &schema.FMessagesAddPollAnswer{Peer: peer, MsgId: messageID, Answer: answer})
}

// DeletePollOption removes an answer from a poll message by its opaque option bytes.
func (c *Client) DeletePollOption(ctx context.Context, peer schema.TInputPeer, messageID int32, option []byte) (schema.TUpdates, error) {
	if peer == nil || messageID <= 0 || len(option) == 0 {
		return nil, errors.New("telegram: peer, positive message ID and poll option are required")
	}
	return c.invokeUpdates(ctx, &schema.FMessagesDeletePollAnswer{Peer: peer, MsgId: messageID, Option: option})
}

// RetractVote removes the current account's vote from a poll.
func (c *Client) RetractVote(ctx context.Context, peer schema.TInputPeer, messageID int32) (schema.TUpdates, error) {
	return c.VotePollContext(ctx, peer, messageID, nil)
}

// DeleteMessageReaction clears the current account's reaction from a message.
func (c *Client) DeleteMessageReaction(ctx context.Context, peer schema.TInputPeer, messageID int32) (schema.TUpdates, error) {
	if peer == nil || messageID <= 0 {
		return nil, errors.New("telegram: peer and positive message ID are required")
	}
	return c.invokeUpdates(ctx, &schema.FMessagesSendReaction{Peer: peer, MsgId: messageID, Reaction: nil})
}

// DeleteParticipantReaction removes all reactions by a participant on one message.
func (c *Client) DeleteParticipantReaction(ctx context.Context, peer schema.TInputPeer, messageID int32, participant schema.TInputPeer) error {
	if peer == nil || participant == nil || messageID <= 0 {
		return errors.New("telegram: peer, participant and positive message ID are required")
	}
	return c.invokeAccepted(ctx, &schema.FMessagesDeleteParticipantReaction{Peer: peer, MsgId: messageID, Participant: participant})
}

// DeleteAllMessageReactions removes all reactions by a participant in a peer.
func (c *Client) DeleteAllMessageReactions(ctx context.Context, peer, participant schema.TInputPeer) error {
	if peer == nil || participant == nil {
		return errors.New("telegram: peer and participant are required")
	}
	return c.invokeAccepted(ctx, &schema.FMessagesDeleteParticipantReactions{Peer: peer, Participant: participant})
}
