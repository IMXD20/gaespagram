package telegram

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/IMXD20/gaespagram/schema"
)

// GetChatPhotosContext returns one page of profile photos for a user.
func (c *Client) GetChatPhotosContext(ctx context.Context, user schema.TInputUser, offset int32, maxID int64, limit int32) (schema.TPhotosPhotos, error) {
	if user == nil || offset < 0 || maxID < 0 || limit <= 0 {
		return nil, errors.New("telegram: invalid profile photo query")
	}
	value, err := c.Invoke(ctx, &schema.FPhotosGetUserPhotos{UserId: user, Offset: offset, MaxId: maxID, Limit: limit})
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TPhotosPhotos)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected profile photos result %T", value)
	}
	return result, nil
}

// SetProfilePhoto uploads and sets the account's profile photo.
func (c *Client) SetProfilePhoto(ctx context.Context, source io.Reader, size int64, name string) (schema.TPhotosPhoto, error) {
	if source == nil || size < 0 {
		return nil, errors.New("telegram: photo source and valid size are required")
	}
	file, err := c.UploadFile(ctx, source, size, name)
	if err != nil {
		return nil, err
	}
	value, err := c.Invoke(ctx, &schema.FPhotosUploadProfilePhoto{File: &file})
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TPhotosPhoto)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected uploaded profile photo result %T", value)
	}
	return result, nil
}

// DeleteProfilePhotos removes the selected profile photos by input reference.
func (c *Client) DeleteProfilePhotos(ctx context.Context, photos []schema.TInputPhoto) ([]int64, error) {
	if len(photos) == 0 {
		return nil, errors.New("telegram: profile photos are required")
	}
	for _, photo := range photos {
		if photo == nil {
			return nil, errors.New("telegram: nil profile photo")
		}
	}
	value, err := c.Invoke(ctx, &schema.FPhotosDeletePhotos{Id: photos})
	if err != nil {
		return nil, err
	}
	result, ok := value.([]int64)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected deleted profile photos result %T", value)
	}
	return result, nil
}
