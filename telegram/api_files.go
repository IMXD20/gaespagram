package telegram

import (
	"context"
	"errors"
	"mime"
	"os"
	"path/filepath"
	"strings"

	"github.com/IMXD20/gaespagram/schema"
)

// SendPhotoFile uploads a local file as a photo without requiring the caller
// to provide a context, byte count, or upload name.
func (c *Client) SendPhotoFile(to any, path, caption string, options ...MessageOptions) (MessageResult, error) {
	ctx, cancel, err := c.requestContext()
	if err != nil {
		return MessageResult{}, err
	}
	defer cancel()
	updates, err := c.SendPhotoFileContext(ctx, to, path, caption, options...)
	if err != nil {
		return MessageResult{}, err
	}
	return messageResultFromUpdates(updates), nil
}

// SendPhotoFileContext sends a local photo with caller-controlled cancellation.
func (c *Client) SendPhotoFileContext(ctx context.Context, to any, path, caption string, options ...MessageOptions) (schema.TUpdates, error) {
	peer, err := c.ResolvePeerContext(ctx, unwrapTarget(to))
	if err != nil {
		return nil, err
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("telegram: photo path must be a regular file")
	}
	low, err := messageOptions(options)
	if err != nil {
		return nil, err
	}
	return c.SendPhotoContext(ctx, peer, file, info.Size(), filepath.Base(path), caption, low)
}

// SendDocumentFile uploads a local document and infers MIME type from extension.
func (c *Client) SendDocumentFile(to any, path, caption string, options ...MessageOptions) (MessageResult, error) {
	ctx, cancel, err := c.requestContext()
	if err != nil {
		return MessageResult{}, err
	}
	defer cancel()
	updates, err := c.SendDocumentFileContext(ctx, to, path, caption, options...)
	if err != nil {
		return MessageResult{}, err
	}
	return messageResultFromUpdates(updates), nil
}

// SendDocumentFileContext sends a local document with caller-controlled cancellation.
func (c *Client) SendDocumentFileContext(ctx context.Context, to any, path, caption string, options ...MessageOptions) (schema.TUpdates, error) {
	peer, err := c.ResolvePeerContext(ctx, unwrapTarget(to))
	if err != nil {
		return nil, err
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("telegram: document path must be a regular file")
	}
	mimeType := mime.TypeByExtension(strings.ToLower(filepath.Ext(path)))
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	low, err := messageOptions(options)
	if err != nil {
		return nil, err
	}
	return c.SendDocumentContext(ctx, peer, file, info.Size(), filepath.Base(path), mimeType, caption, low)
}
