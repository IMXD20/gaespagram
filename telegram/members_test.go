package telegram

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/IMXD20/gaespagram/mtproto"
	"github.com/IMXD20/gaespagram/schema"
)

func TestChannelMembershipAndInvitedUpdates(t *testing.T) {
	f := newFake(2, false)
	updates := &schema.CUpdates{}
	f.invoke = func(r schema.Request) (any, error) {
		switch q := r.(type) {
		case *schema.FChannelsGetParticipants:
			if _, ok := q.Filter.(*schema.CChannelParticipantsRecent); !ok || q.Limit != 20 {
				t.Error("bad participants query")
			}
			return &schema.CChannelsChannelParticipants{}, nil
		case *schema.FChannelsGetParticipant:
			return &schema.CChannelsChannelParticipant{}, nil
		case *schema.FChannelsInviteToChannel:
			if len(q.Users) != 1 {
				t.Error("bad invite")
			}
			return &schema.CMessagesInvitedUsers{Updates: updates}, nil
		case *schema.FChannelsEditBanned:
			rights := q.BannedRights.(*schema.CChatBannedRights)
			if !rights.ViewMessages || rights.UntilDate != 123 {
				t.Error("bad ban")
			}
			return &schema.CUpdates{}, nil
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	ctx := context.Background()
	channel := &schema.CInputPeerChannel{ChannelId: 1}
	user := &schema.CInputPeerUser{UserId: 2}
	if _, err := c.getChatMembersContext(ctx, channel, nil, 0, 20); err != nil {
		t.Fatal(err)
	}
	if _, err := c.getChatMemberContext(ctx, channel, user); err != nil {
		t.Fatal(err)
	}
	results, err := c.addChatMembersContext(ctx, channel, []schema.TInputUser{&schema.CInputUser{UserId: 2}})
	if err != nil || len(results) != 1 {
		t.Fatalf("invite %v %v", results, err)
	}
	select {
	case got := <-c.Updates():
		if got != updates {
			t.Fatalf("wrong updates %T", got)
		}
	case <-time.After(time.Second):
		t.Fatal("embedded invite updates not delivered")
	}
	if _, err = c.banChatMemberContext(ctx, channel, user, 123); err != nil {
		t.Fatal(err)
	}
}

func TestAddBasicGroupMembersReturnsPartialSuccess(t *testing.T) {
	f := newFake(2, false)
	calls := 0
	f.invoke = func(r schema.Request) (any, error) {
		if _, ok := r.(*schema.FMessagesAddChatUser); !ok {
			return nil, errors.New("unexpected request")
		}
		calls++
		if calls == 2 {
			return nil, errors.New("failed")
		}
		return &schema.CMessagesInvitedUsers{Updates: &schema.CUpdates{}}, nil
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	results, err := c.addChatMembersContext(context.Background(), &schema.CInputPeerChat{ChatId: 4}, []schema.TInputUser{&schema.CInputUser{UserId: 1}, &schema.CInputUser{UserId: 2}})
	if err == nil || len(results) != 1 || calls != 2 {
		t.Fatalf("results %v error %v calls %d", results, err, calls)
	}
}
