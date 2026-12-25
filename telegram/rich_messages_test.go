package telegram

import (
	"context"
	"errors"
	"testing"

	"github.com/IMXD20/gaespagram/mtproto"
	"github.com/IMXD20/gaespagram/schema"
)

func TestRichMessages(t *testing.T) {
	f := newFake(2, false)
	step := 0
	f.invoke = func(r schema.Request) (any, error) {
		step++
		switch q := r.(type) {
		case *schema.FMessagesSendMedia:
			switch media := q.Media.(type) {
			case *schema.CInputMediaGeoPoint:
				if media.GeoPoint.(*schema.CInputGeoPoint).Lat != 12 {
					t.Error("wrong location")
				}
			case *schema.CInputMediaContact:
				if media.PhoneNumber != "+123" {
					t.Error("wrong phone")
				}
			case *schema.CInputMediaDice:
				if media.Emoticon != "🎲" {
					t.Error("wrong dice")
				}
			case *schema.CInputMediaPoll:
				poll := media.Poll.(*schema.CPoll)
				if len(poll.Answers) != 2 || !poll.Quiz || media.CorrectAnswers == nil || (*media.CorrectAnswers)[0] != 1 {
					t.Error("wrong poll")
				}
			default:
				t.Errorf("unexpected media %T", media)
			}
		case *schema.FMessagesSendVote:
			if q.MsgId != 5 || len(q.Options) != 0 {
				t.Error("wrong vote")
			}
		default:
			return nil, errors.New("unexpected request")
		}
		return &schema.CUpdates{}, nil
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	ctx, peer := context.Background(), &schema.CInputPeerSelf{}
	if _, err := c.SendLocationContext(ctx, peer, 12, 34, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := c.SendContactContext(ctx, peer, "+123", "A", "", "", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := c.SendDiceContext(ctx, peer, "", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := c.SendPollContext(ctx, peer, "Q", []string{"A", "B"}, PollOptions{Quiz: true, CorrectAnswers: []int32{1}}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := c.VotePollContext(ctx, peer, 5, nil); err != nil {
		t.Fatal(err)
	}
	if step != 5 {
		t.Fatalf("requests %d", step)
	}
}
