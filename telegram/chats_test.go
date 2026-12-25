package telegram

import (
	"context"
	"errors"
	"testing"

	"github.com/IMXD20/gaespagram/mtproto"
	"github.com/IMXD20/gaespagram/schema"
)

func TestUserDialogAndChatMethods(t *testing.T) {
	f := newFake(2, false)
	f.invoke = func(r schema.Request) (any, error) {
		switch q := r.(type) {
		case *schema.FUsersGetUsers:
			if len(q.Id) != 1 {
				t.Error("wrong user count")
			}
			if _, ok := q.Id[0].(*schema.CInputUserSelf); !ok {
				t.Error("expected self")
			}
			return []schema.TUser{&schema.CUser{Id: 1, Self: true}}, nil
		case *schema.FMessagesGetDialogs:
			if q.Limit != 20 {
				t.Error("wrong dialog limit")
			}
			if _, ok := q.OffsetPeer.(*schema.CInputPeerEmpty); !ok {
				t.Error("expected empty initial offset")
			}
			return &schema.CMessagesDialogs{}, nil
		case *schema.FMessagesGetChats:
			if len(q.Id) != 1 || q.Id[0] != 4 {
				t.Error("wrong chat IDs")
			}
			return &schema.CMessagesChats{}, nil
		case *schema.FChannelsGetChannels:
			if len(q.Id) != 1 {
				t.Error("wrong channel count")
			}
			return &schema.CMessagesChats{}, nil
		case *schema.FChannelsJoinChannel, *schema.FChannelsLeaveChannel:
			return &schema.CUpdates{}, nil
		case *schema.FMessagesDeleteChatUser:
			if q.ChatId != 4 {
				t.Error("wrong group")
			}
			if _, ok := q.UserId.(*schema.CInputUserSelf); !ok {
				t.Error("expected self")
			}
			return &schema.CUpdates{}, nil
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	ctx := context.Background()
	if user, err := c.getMeContext(ctx); err != nil || user.Id != 1 {
		t.Fatalf("self: %v %v", user, err)
	}
	if _, err := c.getDialogsContext(ctx, DialogOptions{Limit: 20}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.getChatsContext(ctx, []int64{4}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.getChannelsContext(ctx, []schema.TInputChannel{&schema.CInputChannel{ChannelId: 5}}); err != nil {
		t.Fatal(err)
	}
	channel := &schema.CInputPeerChannel{ChannelId: 5}
	if _, err := c.joinChatContext(ctx, channel); err != nil {
		t.Fatal(err)
	}
	if _, err := c.leaveChatContext(ctx, channel); err != nil {
		t.Fatal(err)
	}
	if _, err := c.leaveChatContext(ctx, &schema.CInputPeerChat{ChatId: 4}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.joinChatContext(ctx, &schema.CInputPeerSelf{}); err == nil {
		t.Fatal("accepted non-channel join")
	}
}
