package telegram

import (
	"context"
	"errors"
	"testing"

	"github.com/IMXD20/gaespagram/mtproto"
	"github.com/IMXD20/gaespagram/schema"
)

func TestSendMediaGroupPreparesUploads(t *testing.T) {
	f := newFake(2, false)
	uploads := 0
	f.invoke = func(r schema.Request) (any, error) {
		switch q := r.(type) {
		case *schema.FMessagesUploadMedia:
			uploads++
			var photo schema.TPhoto = &schema.CPhoto{Id: 12, AccessHash: 34, FileReference: []byte{1}}
			return &schema.CMessageMediaPhoto{Photo: &photo}, nil
		case *schema.FMessagesSendMultiMedia:
			if len(q.MultiMedia) != 2 || !q.Silent {
				t.Error("bad album")
			}
			first := q.MultiMedia[0].(*schema.CInputSingleMedia)
			photo, ok := first.Media.(*schema.CInputMediaPhoto)
			if !ok || !photo.Spoiler || photo.Id.(*schema.CInputPhoto).Id != 12 || first.Message != "caption" {
				t.Error("bad converted photo")
			}
			return &schema.CUpdates{}, nil
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	items := []AlbumItem{{Media: &schema.CInputMediaUploadedPhoto{File: &schema.CInputFile{}, Spoiler: true}, Caption: "caption"}, {Media: &schema.CInputMediaPhoto{Id: &schema.CInputPhoto{Id: 13}}}}
	if _, err := c.SendMediaGroupContext(context.Background(), &schema.CInputPeerSelf{}, items, &SendMessageOptions{Silent: true}); err != nil {
		t.Fatal(err)
	}
	if uploads != 1 {
		t.Fatalf("uploads %d", uploads)
	}
}
