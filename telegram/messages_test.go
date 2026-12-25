package telegram

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/IMXD20/gaespagram/mtproto"
	"github.com/IMXD20/gaespagram/schema"
)

func TestSendMessage(t *testing.T) {
	f := newFake(2, false)
	peer := &schema.CInputPeerSelf{}
	want := &schema.CUpdateShortSentMessage{Pts: 2, PtsCount: 1}
	f.invoke = func(r schema.Request) (any, error) {
		request, ok := r.(*schema.FMessagesSendMessage)
		if !ok || request.Peer != peer || request.Message != "hello" || !request.Silent {
			t.Errorf("unexpected request: %#v", r)
		}
		return want, nil
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	got, err := c.SendMessageContext(context.Background(), peer, "hello", &SendMessageOptions{Silent: true})
	if err != nil || got != want {
		t.Fatalf("got %v, %v", got, err)
	}
	if _, err := c.SendMessageContext(context.Background(), nil, "hello", nil); err == nil {
		t.Fatal("missing peer accepted")
	}
	select {
	case update := <-c.Updates():
		if update != want {
			t.Fatalf("unexpected update %T", update)
		}
	case <-time.After(time.Second):
		t.Fatal("update was not delivered")
	}
}

func TestMessageMethodsRouteChannelAndOrdinaryPeers(t *testing.T) {
	for _, channel := range []bool{false, true} {
		t.Run(map[bool]string{false: "user", true: "channel"}[channel], func(t *testing.T) {
			f := newFake(2, false)
			f.invoke = func(r schema.Request) (any, error) {
				switch q := r.(type) {
				case *schema.FMessagesGetMessages:
					if channel || len(q.Id) != 1 {
						t.Errorf("ordinary get: %#v", q)
					}
					return &schema.CMessagesMessages{}, nil
				case *schema.FChannelsGetMessages:
					if !channel {
						t.Error("wrong channel get")
					}
					return &schema.CMessagesMessages{}, nil
				case *schema.FMessagesDeleteMessages:
					if channel || !q.Revoke {
						t.Errorf("ordinary delete: %#v", q)
					}
					return &schema.CMessagesAffectedMessages{}, nil
				case *schema.FChannelsDeleteMessages:
					if !channel {
						t.Error("wrong channel delete")
					}
					return &schema.CMessagesAffectedMessages{}, nil
				case *schema.FMessagesReadHistory:
					if channel {
						t.Error("wrong ordinary read")
					}
					return &schema.CMessagesAffectedMessages{}, nil
				case *schema.FChannelsReadHistory:
					if !channel {
						t.Error("wrong channel read")
					}
					return true, nil
				case *schema.FMessagesGetHistory:
					if q.Limit != 25 || q.OffsetId != 4 {
						t.Errorf("history: %#v", q)
					}
					return &schema.CMessagesMessages{}, nil
				case *schema.FMessagesEditMessage:
					if q.Message == nil || *q.Message != "edited" {
						t.Errorf("edit: %#v", q)
					}
					return &schema.CUpdates{}, nil
				}
				return nil, errors.New("unexpected request")
			}
			c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
			var peer schema.TInputPeer = &schema.CInputPeerUser{UserId: 1, AccessHash: 2}
			if channel {
				peer = &schema.CInputPeerChannel{ChannelId: 1, AccessHash: 2}
			}
			if _, err := c.GetMessagesContext(context.Background(), peer, []int32{4}); err != nil {
				t.Fatal(err)
			}
			if _, err := c.DeleteMessagesContext(context.Background(), peer, []int32{4}, true); err != nil {
				t.Fatal(err)
			}
			if err := c.ReadChatHistory(context.Background(), peer, 4); err != nil {
				t.Fatal(err)
			}
			if _, err := c.GetChatHistory(context.Background(), peer, 4, 25); err != nil {
				t.Fatal(err)
			}
			if _, err := c.EditMessageTextContext(context.Background(), peer, 4, "edited"); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestForwardReactionsActionsAndPins(t *testing.T) {
	f := newFake(2, false)
	f.invoke = func(r schema.Request) (any, error) {
		switch q := r.(type) {
		case *schema.FMessagesForwardMessages:
			if len(q.Id) != 2 || len(q.RandomId) != 2 || !q.DropAuthor {
				t.Errorf("forward %#v", q)
			}
		case *schema.FMessagesSendReaction:
			if q.Reaction == nil || len(*q.Reaction) != 0 {
				t.Errorf("reaction %#v", q)
			}
		case *schema.FMessagesSetTyping:
			if _, ok := q.Action.(*schema.CSendMessageTypingAction); !ok {
				t.Error("wrong action")
			}
			return true, nil
		case *schema.FMessagesUpdatePinnedMessage:
			if q.Id != 4 {
				t.Error("wrong pin ID")
			}
		default:
			return nil, errors.New("unexpected request")
		}
		return &schema.CUpdates{}, nil
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	ctx := context.Background()
	peer := &schema.CInputPeerSelf{}
	if _, err := c.ForwardMessagesContext(ctx, peer, peer, []int32{4, 5}, &ForwardOptions{DropAuthor: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.SetReactionContext(ctx, peer, 4, nil, false); err != nil {
		t.Fatal(err)
	}
	if err := c.SendChatActionContext(ctx, peer, &schema.CSendMessageTypingAction{}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := c.PinMessageContext(ctx, peer, 4, true); err != nil {
		t.Fatal(err)
	}
	if _, err := c.UnpinMessageContext(ctx, peer, 4); err != nil {
		t.Fatal(err)
	}
}
