package telegram

import (
	"context"
	"errors"
	"testing"

	"github.com/IMXD20/gaespagram/mtproto"
	"github.com/IMXD20/gaespagram/schema"
)

func TestInviteMethods(t *testing.T) {
	f := newFake(2, false)
	f.invoke = func(r schema.Request) (any, error) {
		switch q := r.(type) {
		case *schema.FMessagesExportChatInvite:
			if !q.RequestNeeded || q.Title == nil || *q.Title != "test" {
				t.Error("wrong invite options")
			}
			return &schema.CChatInviteExported{}, nil
		case *schema.FMessagesEditExportedChatInvite:
			if q.RequestNeeded == nil || *q.RequestNeeded || !q.Revoked {
				t.Error("wrong edit options")
			}
			return &schema.CMessagesExportedChatInvite{}, nil
		case *schema.FMessagesGetExportedChatInvite:
			return &schema.CMessagesExportedChatInvite{}, nil
		case *schema.FMessagesDeleteExportedChatInvite:
			return true, nil
		case *schema.FMessagesImportChatInvite:
			if q.Hash != "abc" {
				t.Error("wrong invite hash")
			}
			return &schema.CUpdates{}, nil
		case *schema.FMessagesHideChatJoinRequest:
			if !q.Approved {
				t.Error("not approved")
			}
			return &schema.CUpdates{}, nil
		case *schema.FMessagesHideAllChatJoinRequests:
			if q.Approved {
				t.Error("not declined")
			}
			return &schema.CUpdates{}, nil
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	ctx := context.Background()
	peer := &schema.CInputPeerChat{ChatId: 1}
	title, no := "test", false
	if _, err := c.createChatInviteLinkContext(ctx, peer, InviteOptions{Title: &title, RequestNeeded: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.editChatInviteLink(ctx, peer, "link", InviteEditOptions{RequestNeeded: &no, Revoke: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.getChatInviteLinkContext(ctx, peer, "link"); err != nil {
		t.Fatal(err)
	}
	if err := c.deleteChatInviteLinkContext(ctx, peer, "link"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.joinChatByInviteContext(ctx, "abc"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.setChatJoinRequestContext(ctx, peer, &schema.CInputUser{UserId: 2}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := c.setAllChatJoinRequestsContext(ctx, peer, nil, false); err != nil {
		t.Fatal(err)
	}
}
