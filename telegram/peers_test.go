package telegram

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/IMXD20/gaespagram/mtproto"
	"github.com/IMXD20/gaespagram/schema"
)

func TestResolveUsername(t *testing.T) {
	hash := int64(12345)
	for _, tc := range []struct {
		name     string
		response *schema.CContactsResolvedPeer
		want     schema.TInputPeer
	}{
		{"user", &schema.CContactsResolvedPeer{Peer: &schema.CPeerUser{UserId: 1}, Users: []schema.TUser{&schema.CUser{Id: 1, AccessHash: &hash}}}, &schema.CInputPeerUser{UserId: 1, AccessHash: hash}},
		{"channel", &schema.CContactsResolvedPeer{Peer: &schema.CPeerChannel{ChannelId: 2}, Chats: []schema.TChat{&schema.CChannel{Id: 2, AccessHash: &hash}}}, &schema.CInputPeerChannel{ChannelId: 2, AccessHash: hash}},
		{"chat", &schema.CContactsResolvedPeer{Peer: &schema.CPeerChat{ChatId: 3}}, &schema.CInputPeerChat{ChatId: 3}},
		{"missing hash", &schema.CContactsResolvedPeer{Peer: &schema.CPeerUser{UserId: 1}, Users: []schema.TUser{&schema.CUser{Id: 1}}}, nil},
		{"minimal hash", &schema.CContactsResolvedPeer{Peer: &schema.CPeerUser{UserId: 1}, Users: []schema.TUser{&schema.CUser{Id: 1, Min: true, AccessHash: &hash}}}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake(2, false)
			f.invoke = func(r schema.Request) (any, error) {
				if req, ok := r.(*schema.FContactsResolveUsername); ok && req.Username == "example" {
					return tc.response, nil
				}
				return nil, errors.New("unexpected request")
			}
			c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
			got, err := c.ResolveUsernameContext(context.Background(), " @example ")
			if tc.want == nil {
				if err == nil {
					t.Fatal("expected missing hash error")
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %#v, %v", got, err)
			}
		})
	}
}

func TestResolvePeerCacheAndAccountEpoch(t *testing.T) {
	hash := int64(123)
	f := newFake(2, false)
	f.invoke = func(r schema.Request) (any, error) {
		if _, ok := r.(*schema.FContactsResolveUsername); ok {
			return &schema.CContactsResolvedPeer{Peer: &schema.CPeerChannel{ChannelId: 42}, Chats: []schema.TChat{&schema.CChannel{Id: 42, AccessHash: &hash}}}, nil
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	ctx := context.Background()
	if _, err := c.ResolvePeerContext(ctx, int64(-1000000000042)); !errors.Is(err, ErrPeerNotCached) {
		t.Fatalf("unknown peer: %v", err)
	}
	if _, err := c.ResolvePeerContext(ctx, "@example"); err != nil {
		t.Fatal(err)
	}
	peer, err := c.ResolvePeerContext(ctx, int64(-1000000000042))
	if err != nil || !reflect.DeepEqual(peer, &schema.CInputPeerChannel{ChannelId: 42, AccessHash: hash}) {
		t.Fatalf("cached peer: %#v %v", peer, err)
	}
	group, err := c.ResolvePeerContext(ctx, -9)
	if err != nil || !reflect.DeepEqual(group, &schema.CInputPeerChat{ChatId: 9}) {
		t.Fatalf("group: %#v %v", group, err)
	}
	c.mu.Lock()
	oldEpoch := c.authEpoch
	c.authEpoch = make(chan struct{})
	c.peerHashes = nil
	c.mu.Unlock()
	c.rememberPeer(oldEpoch, peerKey{id: 7}, 55)
	if _, err = c.ResolvePeerContext(ctx, int64(7)); !errors.Is(err, ErrPeerNotCached) {
		t.Fatal("previous account data entered cache")
	}
}
