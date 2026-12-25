package telegram

import (
	"context"
	"errors"
	"math"

	"github.com/IMXD20/gaespagram/schema"
)

// SendLocationContext sends geographic coordinates.
func (c *Client) SendLocationContext(ctx context.Context, peer schema.TInputPeer, latitude, longitude float64, options *SendMessageOptions) (schema.TUpdates, error) {
	if math.IsNaN(latitude) || math.IsNaN(longitude) || math.IsInf(latitude, 0) || math.IsInf(longitude, 0) || latitude < -90 || latitude > 90 || longitude < -180 || longitude > 180 {
		return nil, errors.New("telegram: invalid coordinates")
	}
	return c.SendMedia(ctx, peer, &schema.CInputMediaGeoPoint{GeoPoint: &schema.CInputGeoPoint{Lat: latitude, Long: longitude}}, "", options)
}

// SendContactContext sends a phone contact as a message.
func (c *Client) SendContactContext(ctx context.Context, peer schema.TInputPeer, phone, firstName, lastName, vcard string, options *SendMessageOptions) (schema.TUpdates, error) {
	if phone == "" || firstName == "" {
		return nil, errors.New("telegram: phone and first name are required")
	}
	return c.SendMedia(ctx, peer, &schema.CInputMediaContact{PhoneNumber: phone, FirstName: firstName, LastName: lastName, Vcard: vcard}, "", options)
}

// SendDiceContext sends one of Telegram's supported animated dice emoji.
func (c *Client) SendDiceContext(ctx context.Context, peer schema.TInputPeer, emoji string, options *SendMessageOptions) (schema.TUpdates, error) {
	if emoji == "" {
		emoji = "🎲"
	}
	return c.SendMedia(ctx, peer, &schema.CInputMediaDice{Emoticon: emoji}, "", options)
}

// PollOptions controls voting behavior. CorrectAnswers contains zero-based
// answer indices for quiz polls; nil leaves the correct-answer field absent.
type PollOptions struct {
	PublicVoters, MultipleChoice, Quiz bool
	CorrectAnswers                     []int32
	ClosePeriod                        *int32
}

// SendPollContext sends a poll with plain-text question and answer choices.
func (c *Client) SendPollContext(ctx context.Context, peer schema.TInputPeer, question string, choices []string, poll PollOptions, options *SendMessageOptions) (schema.TUpdates, error) {
	if question == "" || len(choices) < 2 || len(choices) > 10 || (poll.ClosePeriod != nil && *poll.ClosePeriod <= 0) {
		return nil, errors.New("telegram: invalid poll")
	}
	answers := make([]schema.TPollAnswer, len(choices))
	for i, choice := range choices {
		if choice == "" {
			return nil, errors.New("telegram: poll choices must not be empty")
		}
		answers[i] = &schema.CPollAnswer{Text: &schema.CTextWithEntities{Text: choice}, Option: []byte{byte(i)}}
	}
	for _, index := range poll.CorrectAnswers {
		if index < 0 || int(index) >= len(choices) {
			return nil, errors.New("telegram: invalid correct answer index")
		}
	}
	media := &schema.CInputMediaPoll{Poll: &schema.CPoll{Question: &schema.CTextWithEntities{Text: question}, Answers: answers, PublicVoters: poll.PublicVoters, MultipleChoice: poll.MultipleChoice, Quiz: poll.Quiz, ClosePeriod: poll.ClosePeriod}}
	if poll.CorrectAnswers != nil {
		media.CorrectAnswers = &poll.CorrectAnswers
	}
	return c.SendMedia(ctx, peer, media, "", options)
}

// VotePollContext selects answer option bytes. An empty list retracts the vote.
func (c *Client) VotePollContext(ctx context.Context, peer schema.TInputPeer, messageID int32, options [][]byte) (schema.TUpdates, error) {
	if peer == nil || messageID <= 0 {
		return nil, errors.New("telegram: peer and positive message ID are required")
	}
	return c.invokeUpdates(ctx, &schema.FMessagesSendVote{Peer: peer, MsgId: messageID, Options: options})
}
