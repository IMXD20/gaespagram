package telegram

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/IMXD20/gaespagram/schema"
)

// StoryOptions supplies privacy and optional caption metadata for a story.
type StoryOptions struct {
	Privacy            []schema.TInputPrivacyRule
	Caption            *string
	Entities           []schema.TMessageEntity
	Period             *int32
	Pinned, NoForwards bool
}

// PostStoryContext publishes prepared media to a user or channel story.
func (c *Client) postStoryContext(ctx context.Context, peer schema.TInputPeer, media schema.TInputMedia, options StoryOptions) (schema.TUpdates, error) {
	if peer == nil || media == nil || len(options.Privacy) == 0 || (options.Period != nil && *options.Period <= 0) {
		return nil, errors.New("telegram: invalid story parameters")
	}
	for _, rule := range options.Privacy {
		if rule == nil {
			return nil, errors.New("telegram: nil story privacy rule")
		}
	}
	var random [8]byte
	if _, err := rand.Read(random[:]); err != nil {
		return nil, err
	}
	request := &schema.FStoriesSendStory{Peer: peer, Media: media, PrivacyRules: options.Privacy, Caption: options.Caption, Period: options.Period, Pinned: options.Pinned, Noforwards: options.NoForwards, RandomId: int64(binary.LittleEndian.Uint64(random[:]))}
	if options.Entities != nil {
		request.Entities = &options.Entities
	}
	return c.invokeUpdates(ctx, request)
}

// StoryEdit uses optional fields to distinguish unchanged from empty values.
type StoryEdit struct {
	Media    schema.TInputMedia
	Caption  *string
	Entities *[]schema.TMessageEntity
	Privacy  *[]schema.TInputPrivacyRule
}

// EditStoryContext changes the supplied fields of an existing story.
func (c *Client) editStoryContext(ctx context.Context, peer schema.TInputPeer, id int32, edit StoryEdit) (schema.TUpdates, error) {
	if peer == nil || id <= 0 {
		return nil, errors.New("telegram: peer and positive story ID are required")
	}
	request := &schema.FStoriesEditStory{Peer: peer, Id: id, Caption: edit.Caption, Entities: edit.Entities, PrivacyRules: edit.Privacy}
	if edit.Media != nil {
		request.Media = &edit.Media
	}
	return c.invokeUpdates(ctx, request)
}

// DeleteStoriesContext deletes the supplied story IDs and returns Telegram's result IDs.
func (c *Client) deleteStoriesContext(ctx context.Context, peer schema.TInputPeer, ids []int32) ([]int32, error) {
	if peer == nil || len(ids) == 0 {
		return nil, errors.New("telegram: peer and story IDs are required")
	}
	for _, id := range ids {
		if id <= 0 {
			return nil, errors.New("telegram: story IDs must be positive")
		}
	}
	value, err := c.Invoke(ctx, &schema.FStoriesDeleteStories{Peer: peer, Id: ids})
	if err != nil {
		return nil, err
	}
	result, ok := value.([]int32)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected story deletion result %T", value)
	}
	return result, nil
}

// GetStoriesContext retrieves specific stories for a peer.
func (c *Client) getStoriesContext(ctx context.Context, peer schema.TInputPeer, ids []int32) (schema.TStoriesStories, error) {
	if peer == nil || len(ids) == 0 {
		return nil, errors.New("telegram: peer and story IDs are required")
	}
	for _, id := range ids {
		if id <= 0 {
			return nil, errors.New("telegram: story IDs must be positive")
		}
	}
	value, err := c.Invoke(ctx, &schema.FStoriesGetStoriesByID{Peer: peer, Id: ids})
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TStoriesStories)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected stories result %T", value)
	}
	return result, nil
}

// GetChatActiveStoriesContext retrieves a peer's active stories.
func (c *Client) getChatActiveStoriesContext(ctx context.Context, peer schema.TInputPeer) (schema.TStoriesPeerStories, error) {
	if peer == nil {
		return nil, errors.New("telegram: peer is required")
	}
	value, err := c.Invoke(ctx, &schema.FStoriesGetPeerStories{Peer: peer})
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TStoriesPeerStories)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected peer stories result %T", value)
	}
	return result, nil
}

// CanPostStoryContext asks Telegram for the peer's current story posting allowance.
func (c *Client) canPostStoryContext(ctx context.Context, peer schema.TInputPeer) (schema.TStoriesCanSendStoryCount, error) {
	if peer == nil {
		return nil, errors.New("telegram: peer is required")
	}
	value, err := c.Invoke(ctx, &schema.FStoriesCanSendStory{Peer: peer})
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TStoriesCanSendStoryCount)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected story allowance %T", value)
	}
	return result, nil
}
