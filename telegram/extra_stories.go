package telegram

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/IMXD20/gaespagram/schema"
)

// GetChatArchivedStoriesContext retrieves one page of archived stories for a peer.
func (c *Client) GetChatArchivedStoriesContext(ctx context.Context, peer schema.TInputPeer, offsetID, limit int32) (schema.TStoriesStories, error) {
	if peer == nil || offsetID < 0 || limit <= 0 {
		return nil, errors.New("telegram: invalid archived stories query")
	}
	value, err := c.Invoke(ctx, &schema.FStoriesGetStoriesArchive{Peer: peer, OffsetId: offsetID, Limit: limit})
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TStoriesStories)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected archived stories result %T", value)
	}
	return result, nil
}

// ForwardStoryContext republishes prepared media with a reference to a source story.
func (c *Client) ForwardStoryContext(ctx context.Context, to, from schema.TInputPeer, storyID int32, media schema.TInputMedia, options StoryOptions) (schema.TUpdates, error) {
	if to == nil || from == nil || storyID <= 0 || media == nil || len(options.Privacy) == 0 {
		return nil, errors.New("telegram: destination, source, story ID, media and privacy rules are required")
	}
	if options.Period != nil && *options.Period <= 0 {
		return nil, errors.New("telegram: story period must be positive")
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
	request := &schema.FStoriesSendStory{Peer: to, Media: media, PrivacyRules: options.Privacy, Caption: options.Caption, Period: options.Period, Pinned: options.Pinned, Noforwards: options.NoForwards, RandomId: int64(binary.LittleEndian.Uint64(random[:])), FwdFromId: &from, FwdFromStory: &storyID}
	if options.Entities != nil {
		request.Entities = &options.Entities
	}
	return c.invokeUpdates(ctx, request)
}
