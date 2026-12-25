package telegram

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"io"
	"sync"
	"testing"

	"github.com/IMXD20/gaespagram/mtproto"
	"github.com/IMXD20/gaespagram/schema"
)

func TestUploadFileParts(t *testing.T) {
	for _, size := range []int{filePartSize + 3, bigFileThreshold + 3} {
		data := bytes.Repeat([]byte{0x5a}, size)
		f := newFake(2, false)
		var received int
		var mu sync.Mutex
		f.invoke = func(r schema.Request) (any, error) {
			var part []byte
			var index int32
			switch q := r.(type) {
			case *schema.FUploadSaveFilePart:
				if size > bigFileThreshold {
					t.Error("wrong small file part")
				}
				part = q.Bytes
				index = q.FilePart
			case *schema.FUploadSaveBigFilePart:
				if size <= bigFileThreshold || int(q.FileTotalParts) != (size+filePartSize-1)/filePartSize {
					t.Error("wrong big file part")
				}
				part = q.Bytes
				index = q.FilePart
			default:
				return nil, errors.New("unexpected request")
			}
			offset := int(index) * filePartSize
			if offset < 0 || offset+len(part) > len(data) || !bytes.Equal(part, data[offset:offset+len(part)]) {
				t.Error("wrong content")
			}
			mu.Lock()
			received += len(part)
			mu.Unlock()
			return true, nil
		}
		c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
		file, err := c.UploadFile(context.Background(), bytes.NewReader(data), int64(size), "test.bin")
		if err != nil || received != size {
			t.Fatalf("upload: %T %v, received %d", file, err, received)
		}
		if size <= bigFileThreshold {
			v, ok := file.Raw.(*schema.CInputFile)
			if !ok {
				t.Fatalf("small file %T", file)
			}
			sum := md5.Sum(data)
			if v.Md5Checksum != hex.EncodeToString(sum[:]) {
				t.Fatal("wrong checksum")
			}
		} else if _, ok := file.Raw.(*schema.CInputFileBig); !ok {
			t.Fatalf("big file %T", file)
		}
	}
}

func TestUploadShortSourceAndDownload(t *testing.T) {
	f := newFake(2, false)
	f.invoke = func(r schema.Request) (any, error) {
		if wrapped, ok := r.(*downloadRequest); ok {
			r = wrapped.Request
		}
		if q, ok := r.(*schema.FUploadGetFile); ok {
			if q.Offset == 0 {
				return &schema.CUploadFile{Bytes: bytes.Repeat([]byte{1}, filePartSize)}, nil
			}
			if q.Offset == filePartSize {
				return &schema.CUploadFile{Bytes: []byte{2, 3}}, nil
			}
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	if _, err := c.UploadFile(context.Background(), bytes.NewReader([]byte{1}), 2, "x"); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("short upload: %v", err)
	}
	var dest bytes.Buffer
	n, err := c.DownloadFile(context.Background(), &dest, &schema.CInputFileLocation{})
	if err != nil || n != filePartSize+2 || dest.Len() != int(n) || !bytes.Equal(dest.Bytes()[filePartSize:], []byte{2, 3}) {
		t.Fatalf("download: %d, %v", n, err)
	}
}

func TestSendUploadedMedia(t *testing.T) {
	for _, photo := range []bool{true, false} {
		f := newFake(2, false)
		f.invoke = func(r schema.Request) (any, error) {
			switch q := r.(type) {
			case *schema.FUploadSaveFilePart:
				if !bytes.Equal(q.Bytes, []byte("data")) {
					t.Error("bad uploaded bytes")
				}
				return true, nil
			case *schema.FMessagesSendMedia:
				if q.Message != "caption" || !q.Silent {
					t.Error("bad media options")
				}
				if photo {
					if _, ok := q.Media.(*schema.CInputMediaUploadedPhoto); !ok {
						t.Errorf("media %T", q.Media)
					}
				} else {
					doc, ok := q.Media.(*schema.CInputMediaUploadedDocument)
					if !ok || !doc.ForceFile || doc.MimeType != "application/octet-stream" {
						t.Errorf("media %T", q.Media)
					}
				}
				return &schema.CUpdates{}, nil
			}
			return nil, errors.New("unexpected request")
		}
		c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
		peer := &schema.CInputPeerSelf{}
		var err error
		if photo {
			_, err = c.SendPhotoContext(context.Background(), peer, bytes.NewReader([]byte("data")), 4, "image.jpg", "caption", &SendMessageOptions{Silent: true})
		} else {
			_, err = c.SendDocumentContext(context.Background(), peer, bytes.NewReader([]byte("data")), 4, "file.bin", "application/octet-stream", "caption", &SendMessageOptions{Silent: true})
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestSendAudioVideoAndStickerMetadata(t *testing.T) {
	f := newFake(2, false)
	var kind string
	f.invoke = func(r schema.Request) (any, error) {
		switch q := r.(type) {
		case *schema.FUploadSaveFilePart:
			return true, nil
		case *schema.FMessagesSendMedia:
			if kind == "sticker" {
				if _, ok := q.Media.(*schema.CInputMediaDocument); !ok {
					t.Errorf("sticker media %T", q.Media)
				}
			} else {
				doc, ok := q.Media.(*schema.CInputMediaUploadedDocument)
				if !ok || len(doc.Attributes) != 2 {
					t.Fatalf("media %#v", q.Media)
				}
				switch a := doc.Attributes[0].(type) {
				case *schema.CDocumentAttributeVideo:
					if kind != "video" || a.Duration != 3 || a.W != 640 || !a.SupportsStreaming {
						t.Errorf("video %#v", a)
					}
				case *schema.CDocumentAttributeAudio:
					if a.Voice != (kind == "voice") || a.Duration != 4 {
						t.Errorf("audio %#v", a)
					}
				default:
					t.Errorf("attribute %T", a)
				}
			}
			return &schema.CUpdates{}, nil
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	peer := &schema.CInputPeerSelf{}
	kind = "video"
	if _, err := c.SendVideoContext(context.Background(), peer, bytes.NewReader([]byte("x")), 1, "v.mp4", "video/mp4", "", VideoOptions{Duration: 3, Width: 640, SupportsStreaming: true}, nil); err != nil {
		t.Fatal(err)
	}
	kind = "audio"
	if _, err := c.SendAudioContext(context.Background(), peer, bytes.NewReader([]byte("x")), 1, "a.mp3", "audio/mpeg", "", AudioOptions{Duration: 4}, nil); err != nil {
		t.Fatal(err)
	}
	kind = "voice"
	if _, err := c.SendVoiceContext(context.Background(), peer, bytes.NewReader([]byte("x")), 1, "a.ogg", "audio/ogg", "", AudioOptions{Duration: 4}, nil); err != nil {
		t.Fatal(err)
	}
	kind = "sticker"
	if _, err := c.sendStickerContext(context.Background(), peer, &schema.CInputDocument{Id: 1, AccessHash: 2}, nil); err != nil {
		t.Fatal(err)
	}
}
