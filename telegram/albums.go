package telegram

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/IMXD20/gaespagram/schema"
)

// AlbumItem is one photo or document and its caption.
type AlbumItem struct {
	Media    schema.TInputMedia
	Caption  string
	Entities []schema.TMessageEntity
}

// albumMedia converts newly uploaded photos and documents into references,
// as required by messages.sendMultiMedia. Existing references pass through.
func (c *Client) albumMedia(ctx context.Context, peer schema.TInputPeer, media schema.TInputMedia) (schema.TInputMedia, error) {
	switch item := media.(type) {
	case *schema.CInputMediaPhoto:
		if item == nil {
			return nil, errors.New("telegram: nil album photo")
		}
		return media, nil
	case *schema.CInputMediaDocument:
		if item == nil {
			return nil, errors.New("telegram: nil album document")
		}
		return media, nil
	case *schema.CInputMediaUploadedPhoto:
		if item == nil || item.LivePhoto {
			return nil, errors.New("telegram: live photos are not supported in albums")
		}
	case *schema.CInputMediaUploadedDocument:
		if item == nil {
			return nil, errors.New("telegram: nil album document")
		}
	default:
		return nil, fmt.Errorf("telegram: unsupported album media %T", media)
	}
	value, err := c.Invoke(ctx, &schema.FMessagesUploadMedia{Peer: peer, Media: media})
	if err != nil {
		return nil, err
	}
	switch uploaded := value.(type) {
	case *schema.CMessageMediaPhoto:
		if uploaded != nil && uploaded.Photo != nil {
			if photo, ok := (*uploaded.Photo).(*schema.CPhoto); ok && photo != nil {
				source, ok := media.(*schema.CInputMediaUploadedPhoto)
				if !ok {
					break
				}
				return &schema.CInputMediaPhoto{Id: &schema.CInputPhoto{Id: photo.Id, AccessHash: photo.AccessHash, FileReference: photo.FileReference}, Spoiler: source.Spoiler, TtlSeconds: source.TtlSeconds}, nil
			}
		}
	case *schema.CMessageMediaDocument:
		if uploaded != nil && uploaded.Document != nil {
			if doc, ok := (*uploaded.Document).(*schema.CDocument); ok && doc != nil {
				source, ok := media.(*schema.CInputMediaUploadedDocument)
				if !ok {
					break
				}
				return &schema.CInputMediaDocument{Id: &schema.CInputDocument{Id: doc.Id, AccessHash: doc.AccessHash, FileReference: doc.FileReference}, Spoiler: source.Spoiler, TtlSeconds: source.TtlSeconds, VideoCover: source.VideoCover, VideoTimestamp: source.VideoTimestamp}, nil
			}
		}
	}
	return nil, fmt.Errorf("telegram: unexpected uploaded album media %T", value)
}

// SendMediaGroup sends an album of 2 to 10 photos or documents. Each item may
// contain an existing reference or a previously uploaded input file.
func (c *Client) SendMediaGroupContext(ctx context.Context, peer schema.TInputPeer, items []AlbumItem, options *SendMessageOptions) (ListResult[Message], error) {
	if peer == nil || len(items) < 2 || len(items) > 10 {
		return ListResult[Message]{}, errors.New("telegram: album needs a peer and 2 to 10 items")
	}
	prepared := make([]schema.TInputSingleMedia, 0, len(items))
	for _, item := range items {
		media, err := c.albumMedia(ctx, peer, item.Media)
		if err != nil {
			return ListResult[Message]{}, err
		}
		var random [8]byte
		if _, err := rand.Read(random[:]); err != nil {
			return ListResult[Message]{}, err
		}
		single := &schema.CInputSingleMedia{Media: media, Message: item.Caption, RandomId: int64(binary.LittleEndian.Uint64(random[:]))}
		if item.Entities != nil {
			single.Entities = &item.Entities
		}
		prepared = append(prepared, single)
	}
	request := &schema.FMessagesSendMultiMedia{Peer: peer, MultiMedia: prepared}
	if options != nil {
		request.Silent = options.Silent
		if options.ReplyTo != nil {
			request.ReplyTo = &options.ReplyTo
		}
	}
	updates, err := c.invokeUpdates(ctx, request)
	if err != nil {
		return ListResult[Message]{}, err
	}
	return ListResult[Message]{Items: messagesFromUpdates(updates), Raw: updates}, nil
}
