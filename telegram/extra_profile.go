package telegram

import (
	"context"
	"errors"
	"fmt"

	"github.com/IMXD20/gaespagram/schema"
)

// GetFullUserContext retrieves full user information, including shared profile fields.
func (c *Client) getFullUserContext(ctx context.Context, user schema.TInputUser) (schema.TUsersUserFull, error) {
	if user == nil {
		return nil, errors.New("telegram: user is required")
	}
	value, err := c.Invoke(ctx, &schema.FUsersGetFullUser{Id: user})
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TUsersUserFull)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected full user result %T", value)
	}
	return result, nil
}

// GetDefaultEmojiStatuses returns account emoji status presets.
func (c *Client) getDefaultEmojiStatuses(ctx context.Context, hash int64) (schema.TAccountEmojiStatuses, error) {
	value, err := c.Invoke(ctx, &schema.FAccountGetDefaultEmojiStatuses{Hash: hash})
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TAccountEmojiStatuses)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected emoji status result %T", value)
	}
	return result, nil
}

// SetEmojiStatus sets an emoji status. Use schema.CEmojiStatusEmpty{} to clear it.
func (c *Client) setEmojiStatus(ctx context.Context, status schema.TEmojiStatus) error {
	if status == nil {
		return errors.New("telegram: emoji status is required")
	}
	return c.invokeAccepted(ctx, &schema.FAccountUpdateEmojiStatus{EmojiStatus: status})
}

// DeleteAccount requests account deletion with an optional reason and password proof.
func (c *Client) deleteAccount(ctx context.Context, reason string, password schema.TInputCheckPasswordSRP) error {
	var proof *schema.TInputCheckPasswordSRP
	if password != nil {
		proof = &password
	}
	return c.invokeAccepted(ctx, &schema.FAccountDeleteAccount{Reason: reason, Password: proof})
}

// GetMessageEffects returns Telegram's available message effects.
func (c *Client) getMessageEffects(ctx context.Context, hash int32) (schema.TMessagesAvailableEffects, error) {
	value, err := c.Invoke(ctx, &schema.FMessagesGetAvailableEffects{Hash: hash})
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TMessagesAvailableEffects)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected effects result %T", value)
	}
	return result, nil
}

// GetStickers fetches one sticker pack by its short name.
func (c *Client) getStickers(ctx context.Context, emoji string, hash int64) (schema.TMessagesStickers, error) {
	if emoji == "" {
		return nil, errors.New("telegram: sticker emoji is required")
	}
	value, err := c.Invoke(ctx, &schema.FMessagesGetStickers{Emoticon: emoji, Hash: hash})
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TMessagesStickers)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected stickers result %T", value)
	}
	return result, nil
}
