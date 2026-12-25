package telegram

import (
	"context"
	"errors"
	"testing"

	"github.com/IMXD20/gaespagram/mtproto"
	"github.com/IMXD20/gaespagram/schema"
)

func TestStoryMethods(t *testing.T) {
	f := newFake(2, false)
	f.invoke = func(r schema.Request) (any, error) {
		switch q := r.(type) {
		case *schema.FStoriesSendStory:
			if len(q.PrivacyRules) != 1 || q.Caption == nil || *q.Caption != "hello" {
				t.Error("invalid story")
			}
			return &schema.CUpdates{}, nil
		case *schema.FStoriesEditStory:
			if q.Id != 5 || q.Caption == nil || *q.Caption != "" {
				t.Error("invalid edit")
			}
			return &schema.CUpdates{}, nil
		case *schema.FStoriesDeleteStories:
			return []int32{5}, nil
		case *schema.FStoriesGetStoriesByID:
			return &schema.CStoriesStories{}, nil
		case *schema.FStoriesGetPeerStories:
			return &schema.CStoriesPeerStories{}, nil
		case *schema.FStoriesCanSendStory:
			return &schema.CStoriesCanSendStoryCount{}, nil
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	ctx, peer := context.Background(), &schema.CInputPeerSelf{}
	caption := "hello"
	if _, err := c.PostStoryContext(ctx, peer, &schema.CInputMediaEmpty{}, StoryOptions{Privacy: []schema.TInputPrivacyRule{&schema.CInputPrivacyValueAllowAll{}}, Caption: &caption}); err != nil {
		t.Fatal(err)
	}
	empty := ""
	if _, err := c.EditStoryContext(ctx, peer, 5, StoryEdit{Caption: &empty}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetStoriesContext(ctx, peer, []int32{5}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetChatActiveStoriesContext(ctx, peer); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CanPostStoryContext(ctx, peer); err != nil {
		t.Fatal(err)
	}
	if ids, err := c.DeleteStoriesContext(ctx, peer, []int32{5}); err != nil || len(ids) != 1 || ids[0] != 5 {
		t.Fatalf("delete: %v %v", ids, err)
	}
}
