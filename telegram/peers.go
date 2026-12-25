package telegram

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/IMXD20/gaespagram/schema"
)

type peerKey struct {
	channel bool
	id      int64
}

const channelIDPrefix int64 = 1000000000000
const maxCachedPeers = 1024

// ErrPeerNotCached means a numeric user or channel ID has no known access
// hash. Resolve its username first or supply an input peer with its hash.
var ErrPeerNotCached = errors.New("telegram: peer access hash is not cached")

func (c *Client) rememberPeer(epoch chan struct{}, key peerKey, hash int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.authEpoch != epoch || c.loggingOut || c.closed {
		return
	}
	if c.peerHashes == nil || len(c.peerHashes) >= maxCachedPeers {
		c.peerHashes = make(map[peerKey]int64)
	}
	c.peerHashes[key] = hash
}

func (c *Client) peerEpoch() chan struct{} {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.authEpoch
}

func (c *Client) rememberUsername(epoch chan struct{}, username string, peer schema.TInputPeer) {
	if peer == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.authEpoch != epoch || c.loggingOut || c.closed {
		return
	}
	if c.usernames == nil || len(c.usernames) >= maxCachedPeers {
		c.usernames = make(map[string]schema.TInputPeer)
	}
	c.usernames[username] = peer
}

func (c *Client) rememberUsers(epoch chan struct{}, users []schema.TUser) {
	for _, item := range users {
		if user, ok := item.(*schema.CUser); ok && user != nil && user.Id > 0 && !user.Self && !user.Min && user.AccessHash != nil {
			c.rememberPeer(epoch, peerKey{id: user.Id}, *user.AccessHash)
		}
	}
}

// ResolvePeer accepts a username, an input peer, or a known numeric peer ID.
// Numeric IDs use the Bot API convention: positive for users, negative for
// basic groups, and -1000000000000-channelID for channels and supergroups.
// User/channel hashes must first be learned from ResolveUsername in this client
// session. The bounded in-memory cache is cleared on logout.
func (c *Client) ResolvePeerContext(ctx context.Context, ref any) (schema.TInputPeer, error) {
	switch value := ref.(type) {
	case string:
		return c.ResolveUsernameContext(ctx, value)
	case schema.TInputPeer:
		if value == nil {
			return nil, errors.New("telegram: peer is required")
		}
		return value, nil
	case int:
		return c.resolveNumericPeer(int64(value))
	case int64:
		return c.resolveNumericPeer(value)
	case schema.TPeer:
		switch peer := value.(type) {
		case *schema.CPeerUser:
			if peer == nil {
				break
			}
			return c.resolveNumericPeer(peer.UserId)
		case *schema.CPeerChat:
			if peer == nil {
				break
			}
			return c.resolveNumericPeer(-peer.ChatId)
		case *schema.CPeerChannel:
			if peer == nil {
				break
			}
			return c.resolveNumericPeer(-(channelIDPrefix + peer.ChannelId))
		}
	case schema.TUser:
		switch user := value.(type) {
		case *schema.CUser:
			if user == nil {
				break
			}
			if user.Self {
				return &schema.CInputPeerSelf{}, nil
			}
			if user.AccessHash != nil {
				return &schema.CInputPeerUser{UserId: user.Id, AccessHash: *user.AccessHash}, nil
			}
		}
	case schema.TChat:
		switch chat := value.(type) {
		case *schema.CChat:
			if chat == nil {
				break
			}
			return &schema.CInputPeerChat{ChatId: chat.Id}, nil
		case *schema.CChannel:
			if chat != nil && chat.AccessHash != nil {
				return &schema.CInputPeerChannel{ChannelId: chat.Id, AccessHash: *chat.AccessHash}, nil
			}
		case *schema.CChannelForbidden:
			if chat != nil {
				return &schema.CInputPeerChannel{ChannelId: chat.Id, AccessHash: chat.AccessHash}, nil
			}
		}
	default:
		return nil, errors.New("telegram: unsupported peer reference")
	}
	return nil, errors.New("telegram: unsupported peer reference")
}

func (c *Client) resolveNumericPeer(id int64) (schema.TInputPeer, error) {
	if id == 0 || id == -channelIDPrefix {
		return nil, errors.New("telegram: invalid peer ID")
	}
	if id < 0 && id > -channelIDPrefix {
		return &schema.CInputPeerChat{ChatId: -id}, nil
	}
	key := peerKey{id: id}
	if id < -channelIDPrefix {
		key.channel, key.id = true, -(id + channelIDPrefix)
	}
	c.mu.Lock()
	hash, ok := c.peerHashes[key]
	c.mu.Unlock()
	if !ok {
		return nil, ErrPeerNotCached
	}
	if key.channel {
		return &schema.CInputPeerChannel{ChannelId: key.id, AccessHash: hash}, nil
	}
	return &schema.CInputPeerUser{UserId: key.id, AccessHash: hash}, nil
}

// ResolveUsernameContext resolves a public username to an input peer with the access
// hash returned by Telegram. The special names "me" and "self" resolve locally.
func (c *Client) ResolveUsernameContext(ctx context.Context, username string) (schema.TInputPeer, error) {
	username = strings.TrimSpace(username)
	username = strings.TrimPrefix(username, "@")
	if strings.EqualFold(username, "me") || strings.EqualFold(username, "self") {
		return &schema.CInputPeerSelf{}, nil
	}
	if username == "" {
		return nil, errors.New("telegram: username is required")
	}
	username = strings.ToLower(username)
	c.mu.Lock()
	epoch := c.authEpoch
	if cached := c.usernames[username]; cached != nil {
		c.mu.Unlock()
		return cached, nil
	}
	c.mu.Unlock()
	value, err := c.Invoke(ctx, &schema.FContactsResolveUsername{Username: username})
	if err != nil {
		return nil, err
	}
	resolved, ok := value.(*schema.CContactsResolvedPeer)
	if !ok || resolved == nil {
		return nil, fmt.Errorf("telegram: unexpected resolved peer %T", value)
	}
	switch peer := resolved.Peer.(type) {
	case *schema.CPeerUser:
		if peer == nil {
			break
		}
		for _, item := range resolved.Users {
			if user, ok := item.(*schema.CUser); ok && user != nil && user.Id == peer.UserId {
				if user.Self {
					return &schema.CInputPeerSelf{}, nil
				}
				if !user.Min && user.AccessHash != nil {
					c.rememberPeer(epoch, peerKey{id: user.Id}, *user.AccessHash)
					input := &schema.CInputPeerUser{UserId: user.Id, AccessHash: *user.AccessHash}
					c.rememberUsername(epoch, username, input)
					return input, nil
				}
			}
		}
	case *schema.CPeerChat:
		if peer == nil {
			break
		}
		input := &schema.CInputPeerChat{ChatId: peer.ChatId}
		c.rememberUsername(epoch, username, input)
		return input, nil
	case *schema.CPeerChannel:
		if peer == nil {
			break
		}
		for _, item := range resolved.Chats {
			switch channel := item.(type) {
			case *schema.CChannel:
				if channel != nil && channel.Id == peer.ChannelId && !channel.Min && channel.AccessHash != nil {
					c.rememberPeer(epoch, peerKey{channel: true, id: channel.Id}, *channel.AccessHash)
					input := &schema.CInputPeerChannel{ChannelId: channel.Id, AccessHash: *channel.AccessHash}
					c.rememberUsername(epoch, username, input)
					return input, nil
				}
			case *schema.CChannelForbidden:
				if channel != nil && channel.Id == peer.ChannelId {
					c.rememberPeer(epoch, peerKey{channel: true, id: channel.Id}, channel.AccessHash)
					input := &schema.CInputPeerChannel{ChannelId: channel.Id, AccessHash: channel.AccessHash}
					c.rememberUsername(epoch, username, input)
					return input, nil
				}
			}
		}
	}
	return nil, errors.New("telegram: resolved peer is missing a usable access hash")
}
