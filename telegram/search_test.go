package telegram

import (
	"context"
	"errors"
	"testing"

	"github.com/IMXD20/gaespagram/mtproto"
	"github.com/IMXD20/gaespagram/schema"
)

func TestSearchAndDiscussionMethods(t *testing.T) {
	f := newFake(2, false)
	f.invoke = func(r schema.Request) (any, error) {
		switch q := r.(type) {
		case *schema.FMessagesSearch:
			if q.Q != "term" || q.Limit != 10 {
				t.Error("bad search")
			}
			if _, ok := q.Filter.(*schema.CInputMessagesFilterEmpty); !ok {
				t.Error("bad default filter")
			}
			return &schema.CMessagesMessages{}, nil
		case *schema.FMessagesSearchGlobal:
			if _, ok := q.OffsetPeer.(*schema.CInputPeerEmpty); !ok {
				t.Error("bad global offset")
			}
			return &schema.CMessagesMessages{}, nil
		case *schema.FMessagesGetReplies:
			if q.MsgId != 7 || q.OffsetId != 9 {
				t.Error("bad replies query")
			}
			return &schema.CMessagesMessages{}, nil
		case *schema.FMessagesGetDiscussionMessage:
			return &schema.CMessagesDiscussionMessage{}, nil
		case *schema.FMessagesGetMessagesViews:
			if !q.Increment || len(q.Id) != 1 {
				t.Error("bad views query")
			}
			return &schema.CMessagesMessageViews{}, nil
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	ctx, peer := context.Background(), &schema.CInputPeerSelf{}
	if _, err := c.SearchMessagesContext(ctx, peer, MessageSearch{Query: "term", Limit: 10}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.SearchGlobalContext(ctx, GlobalSearchOptions{Limit: 10}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetDiscussionRepliesContext(ctx, peer, 7, 9, 10); err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetDiscussionMessageContext(ctx, peer, 7); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ViewMessagesContext(ctx, peer, []int32{7}, true); err != nil {
		t.Fatal(err)
	}
}
