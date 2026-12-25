package telegram

import (
	"context"
	"errors"
	"testing"

	"github.com/IMXD20/gaespagram/mtproto"
	"github.com/IMXD20/gaespagram/schema"
)

func TestChatAdministration(t *testing.T) {
	f := newFake(2, false)
	f.invoke = func(r schema.Request) (any, error) {
		switch q := r.(type) {
		case *schema.FMessagesCreateChat:
			if q.Title != "group" || len(q.Users) != 1 {
				t.Error("bad group")
			}
			return &schema.CMessagesInvitedUsers{Updates: &schema.CUpdates{}}, nil
		case *schema.FChannelsCreateChannel:
			if q.Title == "channel" && !q.Broadcast || q.Title == "forum" && (!q.Megagroup || !q.Forum) {
				t.Error("bad channel flags")
			}
		case *schema.FMessagesEditChatTitle:
			if q.ChatId != 7 {
				t.Error("bad group ID")
			}
		case *schema.FChannelsEditTitle:
			if q.Title != "renamed" {
				t.Error("bad title")
			}
		case *schema.FMessagesEditChatAbout, *schema.FChannelsUpdateUsername:
			return true, nil
		case *schema.FMessagesEditChatDefaultBannedRights, *schema.FChannelsToggleSlowMode, *schema.FChannelsEditAdmin:
		default:
			return nil, errors.New("unexpected request")
		}
		return &schema.CUpdates{}, nil
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	ctx := context.Background()
	user := &schema.CInputUser{UserId: 1}
	group, channel := &schema.CInputPeerChat{ChatId: 7}, &schema.CInputPeerChannel{ChannelId: 8}
	if _, err := c.CreateGroupContext(ctx, "group", []schema.TInputUser{user}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreateChannelContext(ctx, "channel", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreateSupergroupContext(ctx, "forum", "", true); err != nil {
		t.Fatal(err)
	}
	if _, err := c.SetChatTitleContext(ctx, group, "renamed"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.SetChatTitleContext(ctx, channel, "renamed"); err != nil {
		t.Fatal(err)
	}
	if err := c.SetChatDescriptionContext(ctx, channel, "about"); err != nil {
		t.Fatal(err)
	}
	if err := c.SetChatUsernameContext(ctx, channel, "name"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.SetChatPermissionsContext(ctx, channel, &schema.CChatBannedRights{}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.SetSlowModeContext(ctx, channel, 10); err != nil {
		t.Fatal(err)
	}
	if _, err := c.PromoteChatMemberContext(ctx, channel, user, &schema.CChatAdminRights{}, nil); err != nil {
		t.Fatal(err)
	}
}
