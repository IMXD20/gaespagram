package telegram

import (
	"context"
	"crypto/md5" // Telegram requires MD5 for small uploaded files.
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/IMXD20/gaespagram/schema"
)

const filePartSize = 512 * 1024
const bigFileThreshold = 10 * 1024 * 1024

// TransferProgress reports confirmed transfer progress. Total is zero when
// the download size is not known in advance.
type TransferProgress struct {
	Transferred int64
	Total       int64
}

// TransferProgressCallback receives serialized progress updates. It should
// return quickly; upload callbacks run from transfer workers.
type TransferProgressCallback func(TransferProgress)

// UploadedFile is a reusable reference to a file stored temporarily by
// Telegram. Raw preserves the exact input-file constructor for MTProto calls.
type UploadedFile struct {
	Name string
	Size int64
	Raw  schema.TInputFile
}

// UploadFile streams a file of the declared size to Telegram. The returned
// reference can be reused with media requests. Its reference is temporary.
func (c *Client) UploadFile(ctx context.Context, source io.Reader, size int64, name string, callbacks ...TransferProgressCallback) (UploadedFile, error) {
	file, err := c.uploadFile(ctx, source, size, name, callbacks...)
	if err != nil {
		return UploadedFile{}, err
	}
	return UploadedFile{Name: name, Size: size, Raw: file}, nil
}

func (c *Client) uploadFile(ctx context.Context, source io.Reader, size int64, name string, callbacks ...TransferProgressCallback) (schema.TInputFile, error) {
	if len(callbacks) > 1 {
		return nil, errors.New("telegram: at most one transfer progress callback is allowed")
	}
	var progress TransferProgressCallback
	if len(callbacks) == 1 {
		progress = callbacks[0]
	}
	if source == nil || size <= 0 || name == "" {
		return nil, errors.New("telegram: file reader, positive size and name are required")
	}
	parts := (size-1)/filePartSize + 1
	if parts > math.MaxInt32 {
		return nil, errors.New("telegram: file has too many parts")
	}
	var random [8]byte
	if _, err := rand.Read(random[:]); err != nil {
		return nil, err
	}
	id := int64(binary.LittleEndian.Uint64(random[:]))
	big := size > bigFileThreshold
	digest := md5.New()
	workers := c.options.TransferWorkers
	if workers < 1 {
		workers = 1
	}
	jobs := make(chan uploadPart)
	buffers := make(chan []byte, workers+1)
	for i := 0; i < cap(buffers); i++ {
		buffers <- make([]byte, filePartSize)
	}
	var flood transferFloodWait
	var wg sync.WaitGroup
	var errMu sync.Mutex
	var uploadErr error
	var progressMu sync.Mutex
	var transferred int64
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobs {
				value, err := c.invokeTransfer(ctx, job.request, &flood)
				buffers <- job.buffer
				if err == nil {
					ok, valid := value.(bool)
					if !valid || !ok {
						err = fmt.Errorf("telegram: upload part %d was not accepted", job.part)
					}
				}
				if err != nil {
					errMu.Lock()
					if uploadErr == nil {
						uploadErr = err
						cancel()
					}
					errMu.Unlock()
				}
				if err == nil && progress != nil {
					progressMu.Lock()
					transferred += job.size
					progress(TransferProgress{Transferred: transferred, Total: size})
					progressMu.Unlock()
				}
			}
		}()
	}
	remaining := size
	for index := int64(0); index < parts; index++ {
		part := int32(index)
		n := int64(filePartSize)
		if remaining < n {
			n = remaining
		}
		var buffer []byte
		select {
		case buffer = <-buffers:
		case <-ctx.Done():
			close(jobs)
			wg.Wait()
			if uploadErr != nil {
				return nil, uploadErr
			}
			return nil, ctx.Err()
		}
		chunk := buffer[:int(n)]
		if _, err := io.ReadFull(source, chunk); err != nil {
			close(jobs)
			wg.Wait()
			return nil, fmt.Errorf("telegram: read upload part %d: %w", part, err)
		}
		var request schema.Request
		if big {
			request = &schema.FUploadSaveBigFilePart{FileId: id, FilePart: part, FileTotalParts: int32(parts), Bytes: chunk}
		} else {
			_, _ = digest.Write(chunk)
			request = &schema.FUploadSaveFilePart{FileId: id, FilePart: part, Bytes: chunk}
		}
		select {
		case jobs <- uploadPart{part: part, request: request, buffer: buffer, size: n}:
		case <-ctx.Done():
			close(jobs)
			wg.Wait()
			if uploadErr != nil {
				return nil, uploadErr
			}
			return nil, ctx.Err()
		}
		remaining -= n
	}
	close(jobs)
	wg.Wait()
	if uploadErr != nil {
		return nil, uploadErr
	}
	if big {
		return &schema.CInputFileBig{Id: id, Parts: int32(parts), Name: name}, nil
	}
	return &schema.CInputFile{Id: id, Parts: int32(parts), Name: name, Md5Checksum: hex.EncodeToString(digest.Sum(nil))}, nil
}

type uploadPart struct {
	part    int32
	request schema.Request
	buffer  []byte
	size    int64
}

// transferFloodWait coordinates retry delays across concurrent file parts.
type transferFloodWait struct {
	mu    sync.Mutex
	until time.Time
}

func (c *Client) invokeTransfer(ctx context.Context, request schema.Request, gate *transferFloodWait) (any, error) {
	for {
		gate.mu.Lock()
		delay := time.Until(gate.until)
		gate.mu.Unlock()
		if delay > 0 {
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil, ctx.Err()
			case <-timer.C:
			}
			continue
		}
		value, err := c.Invoke(ctx, request)
		var rpc *schema.RPCError
		if !errors.As(err, &rpc) || rpc.Code != 420 || !strings.HasPrefix(rpc.Message, "FLOOD_WAIT_") {
			return value, err
		}
		seconds, parseErr := strconv.ParseInt(strings.TrimPrefix(rpc.Message, "FLOOD_WAIT_"), 10, 64)
		if parseErr != nil || seconds < 0 || seconds > int64(math.MaxInt64/int64(time.Second)) {
			return nil, err
		}
		if seconds == 0 {
			seconds = 1
		}
		until := time.Now().Add(time.Duration(seconds) * time.Second)
		gate.mu.Lock()
		if until.After(gate.until) {
			gate.until = until
		}
		gate.mu.Unlock()
	}
}

// downloadRequest supplies private storage for an individual response.
type downloadRequest struct {
	schema.Request
	buffer []byte
}

func (r *downloadRequest) DownloadBuffer() []byte { return r.buffer }

// DownloadFile writes a Telegram file to destination, returning bytes written.
// It streams in bounded chunks and follows ordinary FILE_MIGRATE redirects.
func (c *Client) DownloadFile(ctx context.Context, destination io.Writer, location schema.TInputFileLocation, callbacks ...TransferProgressCallback) (int64, error) {
	if len(callbacks) > 1 {
		return 0, errors.New("telegram: at most one transfer progress callback is allowed")
	}
	var progress TransferProgressCallback
	if len(callbacks) == 1 {
		progress = callbacks[0]
	}
	if destination == nil || location == nil {
		return 0, errors.New("telegram: destination and file location are required")
	}
	workers := c.options.TransferWorkers
	if workers < 1 {
		workers = 1
	}
	buffers := make([][]byte, workers)
	for i := range buffers {
		buffers[i] = make([]byte, filePartSize)
	}
	var offset int64
	var flood transferFloodWait
	for {
		count := workers
		parts := make([][]byte, count)
		errs := make([]error, count)
		var wg sync.WaitGroup
		for i := 0; i < count; i++ {
			partOffset := offset + int64(i*filePartSize)
			wg.Add(1)
			go func(index int, requestOffset int64) {
				defer wg.Done()
				value, err := c.invokeTransfer(ctx, &downloadRequest{Request: &schema.FUploadGetFile{Location: location, Offset: requestOffset, Limit: filePartSize}, buffer: buffers[index]}, &flood)
				if err != nil {
					errs[index] = err
					return
				}
				part, ok := value.(*schema.CUploadFile)
				if !ok || part == nil {
					errs[index] = fmt.Errorf("telegram: unsupported download response %T", value)
					return
				}
				if len(part.Bytes) > filePartSize {
					errs[index] = errors.New("telegram: oversized download part")
					return
				}
				parts[index] = part.Bytes
			}(i, partOffset)
		}
		wg.Wait()
		for i, data := range parts {
			if errs[i] != nil {
				return offset, errs[i]
			}
			n, writeErr := destination.Write(data)
			if n < 0 || n > len(data) {
				return offset, errors.New("telegram: invalid writer result")
			}
			offset += int64(n)
			if progress != nil {
				progress(TransferProgress{Transferred: offset})
			}
			if writeErr != nil {
				return offset, writeErr
			}
			if n != len(data) {
				return offset, io.ErrShortWrite
			}
			if len(data) < filePartSize {
				return offset, nil
			}
		}
	}
}

// SendMedia sends already prepared Telegram media with an optional caption.
func (c *Client) sendMedia(ctx context.Context, peer schema.TInputPeer, media schema.TInputMedia, caption string, options *SendMessageOptions) (schema.TUpdates, error) {
	if peer == nil || media == nil {
		return nil, errors.New("telegram: peer and media are required")
	}
	var random [8]byte
	if _, err := rand.Read(random[:]); err != nil {
		return nil, err
	}
	request := &schema.FMessagesSendMedia{Peer: peer, Media: media, Message: caption, RandomId: int64(binary.LittleEndian.Uint64(random[:]))}
	if options != nil {
		request.Silent = options.Silent
		if options.ReplyTo != nil {
			request.ReplyTo = &options.ReplyTo
		}
		if options.Entities != nil {
			request.Entities = &options.Entities
		}
	}
	value, err := c.Invoke(ctx, request)
	if err != nil {
		return nil, err
	}
	updates, ok := value.(schema.TUpdates)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected send media result %T", value)
	}
	return updates, nil
}

// SendPhotoContext uploads and sends a photo. The source must contain size bytes.
func (c *Client) SendPhotoContext(ctx context.Context, peer schema.TInputPeer, source io.Reader, size int64, name, caption string, options *SendMessageOptions) (MessageResult, error) {
	if peer == nil {
		return MessageResult{}, errors.New("telegram: peer is required")
	}
	file, err := c.uploadFile(ctx, source, size, name)
	if err != nil {
		return MessageResult{}, err
	}
	updates, err := c.sendMedia(ctx, peer, &schema.CInputMediaUploadedPhoto{File: file}, caption, options)
	if err != nil {
		return MessageResult{}, err
	}
	return messageResultFromUpdates(updates), nil
}

// SendDocumentContext uploads and sends a file with the supplied MIME type.
func (c *Client) SendDocumentContext(ctx context.Context, peer schema.TInputPeer, source io.Reader, size int64, name, mimeType, caption string, options *SendMessageOptions) (MessageResult, error) {
	if peer == nil || mimeType == "" {
		return MessageResult{}, errors.New("telegram: peer and MIME type are required")
	}
	file, err := c.uploadFile(ctx, source, size, name)
	if err != nil {
		return MessageResult{}, err
	}
	media := &schema.CInputMediaUploadedDocument{File: file, MimeType: mimeType, ForceFile: true, Attributes: []schema.TDocumentAttribute{&schema.CDocumentAttributeFilename{FileName: name}}}
	updates, err := c.sendMedia(ctx, peer, media, caption, options)
	if err != nil {
		return MessageResult{}, err
	}
	return messageResultFromUpdates(updates), nil
}

// VideoOptions describes metadata supplied by the caller; the library does
// not inspect, convert or transcode media.
type VideoOptions struct {
	Duration          float64
	Width, Height     int32
	SupportsStreaming bool
	RoundMessage      bool
}

// AudioOptions contains optional metadata for audio or voice notes.
type AudioOptions struct {
	Duration         int32
	Title, Performer *string
	Waveform         []byte
}

func (c *Client) sendAttributedFile(ctx context.Context, peer schema.TInputPeer, source io.Reader, size int64, name, mimeType, caption string, attributes []schema.TDocumentAttribute, options *SendMessageOptions) (schema.TUpdates, error) {
	if peer == nil || mimeType == "" {
		return nil, errors.New("telegram: peer and MIME type are required")
	}
	file, err := c.uploadFile(ctx, source, size, name)
	if err != nil {
		return nil, err
	}
	attributes = append(attributes, &schema.CDocumentAttributeFilename{FileName: name})
	return c.sendMedia(ctx, peer, &schema.CInputMediaUploadedDocument{File: file, MimeType: mimeType, Attributes: attributes}, caption, options)
}

// SendVideoContext uploads and sends a video with caller-provided metadata.
func (c *Client) SendVideoContext(ctx context.Context, peer schema.TInputPeer, source io.Reader, size int64, name, mimeType, caption string, video VideoOptions, options *SendMessageOptions) (MessageResult, error) {
	if video.Duration < 0 || math.IsNaN(video.Duration) || math.IsInf(video.Duration, 0) || video.Width < 0 || video.Height < 0 {
		return MessageResult{}, errors.New("telegram: invalid video metadata")
	}
	attribute := &schema.CDocumentAttributeVideo{Duration: video.Duration, W: video.Width, H: video.Height, SupportsStreaming: video.SupportsStreaming, RoundMessage: video.RoundMessage}
	updates, err := c.sendAttributedFile(ctx, peer, source, size, name, mimeType, caption, []schema.TDocumentAttribute{attribute}, options)
	if err != nil {
		return MessageResult{}, err
	}
	return messageResultFromUpdates(updates), nil
}

func (c *Client) sendAudio(ctx context.Context, peer schema.TInputPeer, source io.Reader, size int64, name, mimeType, caption string, audio AudioOptions, voice bool, options *SendMessageOptions) (schema.TUpdates, error) {
	if audio.Duration < 0 {
		return nil, errors.New("telegram: invalid audio duration")
	}
	attribute := &schema.CDocumentAttributeAudio{Voice: voice, Duration: audio.Duration, Title: audio.Title, Performer: audio.Performer}
	if audio.Waveform != nil {
		attribute.Waveform = &audio.Waveform
	}
	return c.sendAttributedFile(ctx, peer, source, size, name, mimeType, caption, []schema.TDocumentAttribute{attribute}, options)
}

// SendAudioContext uploads and sends an audio file with caller-provided metadata.
func (c *Client) SendAudioContext(ctx context.Context, peer schema.TInputPeer, source io.Reader, size int64, name, mimeType, caption string, audio AudioOptions, options *SendMessageOptions) (MessageResult, error) {
	updates, err := c.sendAudio(ctx, peer, source, size, name, mimeType, caption, audio, false, options)
	if err != nil {
		return MessageResult{}, err
	}
	return messageResultFromUpdates(updates), nil
}

// SendVoiceContext uploads an already encoded voice note; it does not transcode audio.
func (c *Client) SendVoiceContext(ctx context.Context, peer schema.TInputPeer, source io.Reader, size int64, name, mimeType, caption string, audio AudioOptions, options *SendMessageOptions) (MessageResult, error) {
	updates, err := c.sendAudio(ctx, peer, source, size, name, mimeType, caption, audio, true, options)
	if err != nil {
		return MessageResult{}, err
	}
	return messageResultFromUpdates(updates), nil
}

// SendStickerContext sends an existing Telegram sticker document.
func (c *Client) sendStickerContext(ctx context.Context, peer schema.TInputPeer, sticker schema.TInputDocument, options *SendMessageOptions) (schema.TUpdates, error) {
	if sticker == nil {
		return nil, errors.New("telegram: sticker is required")
	}
	return c.sendMedia(ctx, peer, &schema.CInputMediaDocument{Id: sticker}, "", options)
}
