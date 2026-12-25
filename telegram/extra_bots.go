package telegram

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/IMXD20/gaespagram/schema"
)

// InlineQueryOptions controls geographic context and pagination for an inline
// bot query.
type InlineQueryOptions struct {
	GeoPoint schema.TInputGeoPoint
	Offset   string
}

// GetInlineBotResultsContext asks an inline bot for results usable in peer.
func (c *Client) getInlineBotResultsContext(ctx context.Context, bot schema.TInputUser, peer schema.TInputPeer, query string, options InlineQueryOptions) (*schema.CMessagesBotResults, error) {
	if bot == nil || peer == nil {
		return nil, errors.New("telegram: bot and peer are required")
	}
	var geo *schema.TInputGeoPoint
	if options.GeoPoint != nil {
		geo = &options.GeoPoint
	}
	v, err := c.Invoke(ctx, &schema.FMessagesGetInlineBotResults{Bot: bot, Peer: peer, GeoPoint: geo, Query: query, Offset: options.Offset})
	if err != nil {
		return nil, err
	}
	r, ok := v.(*schema.CMessagesBotResults)
	if !ok || r == nil {
		return nil, fmt.Errorf("telegram: unexpected inline results %T", v)
	}
	return r, nil
}

// SendInlineBotResultContext sends a selected result returned by GetInlineBotResults.
func (c *Client) sendInlineBotResultContext(ctx context.Context, peer schema.TInputPeer, queryID int64, resultID string, options *SendMessageOptions) (schema.TUpdates, error) {
	if peer == nil || queryID == 0 || resultID == "" {
		return nil, errors.New("telegram: peer, query ID and result ID are required")
	}
	var randomID [8]byte
	if _, err := rand.Read(randomID[:]); err != nil {
		return nil, err
	}
	req := &schema.FMessagesSendInlineBotResult{Peer: peer, RandomId: int64(binary.LittleEndian.Uint64(randomID[:])), QueryId: queryID, Id: resultID}
	if options != nil {
		req.Silent, req.ClearDraft = options.Silent, true
		if options.ReplyTo != nil {
			req.ReplyTo = &options.ReplyTo
		}
	}
	return c.invokeUpdates(ctx, req)
}

// AnswerInlineQueryContext publishes inline results to the current bot query.
func (c *Client) answerInlineQueryContext(ctx context.Context, queryID int64, results []schema.TInputBotInlineResult, cacheSeconds int32, private, gallery bool, nextOffset *string, switchPM *schema.TInlineBotSwitchPM) error {
	if queryID == 0 || cacheSeconds < 0 {
		return errors.New("telegram: invalid inline query answer")
	}
	for _, result := range results {
		if result == nil {
			return errors.New("telegram: nil inline result")
		}
	}
	return c.invokeAccepted(ctx, &schema.FMessagesSetInlineBotResults{QueryId: queryID, Results: results, CacheTime: cacheSeconds, Private: private, Gallery: gallery, NextOffset: nextOffset, SwitchPm: switchPM})
}

// AnswerGuestQueryContext returns an inline result to a guest-chat query.
func (c *Client) answerGuestQueryContext(ctx context.Context, queryID int64, result schema.TInputBotInlineResult) (schema.TInputBotInlineMessageID, error) {
	if queryID == 0 || result == nil {
		return nil, errors.New("telegram: query ID and result are required")
	}
	v, err := c.Invoke(ctx, &schema.FMessagesSetBotGuestChatResult{QueryId: queryID, Result: result})
	if err != nil {
		return nil, err
	}
	r, ok := v.(schema.TInputBotInlineMessageID)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected guest query result %T", v)
	}
	return r, nil
}

// AnswerWebAppQueryContext sends the selected result for a Web App query.
func (c *Client) answerWebAppQueryContext(ctx context.Context, queryID string, result schema.TInputBotInlineResult) (schema.TWebViewMessageSent, error) {
	if queryID == "" || result == nil {
		return nil, errors.New("telegram: query ID and result are required")
	}
	v, err := c.Invoke(ctx, &schema.FMessagesSendWebViewResultMessage{BotQueryId: queryID, Result: result})
	if err != nil {
		return nil, err
	}
	r, ok := v.(schema.TWebViewMessageSent)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected Web App query result %T", v)
	}
	return r, nil
}

// SendWebAppCustomRequestContext invokes a custom method exposed by a bot Web App.
func (c *Client) sendWebAppCustomRequestContext(ctx context.Context, bot schema.TInputUser, method string, params schema.TDataJSON) (schema.TDataJSON, error) {
	if bot == nil || method == "" || params == nil {
		return nil, errors.New("telegram: bot, method and JSON params are required")
	}
	v, err := c.Invoke(ctx, &schema.FBotsInvokeWebViewCustomMethod{Bot: bot, CustomMethod: method, Params: params})
	if err != nil {
		return nil, err
	}
	r, ok := v.(schema.TDataJSON)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected Web App method result %T", v)
	}
	return r, nil
}

// RequestCallbackAnswerContext retrieves the answer for a button on a message.
func (c *Client) requestCallbackAnswerContext(ctx context.Context, peer schema.TInputPeer, messageID int32, data []byte, game bool) (*schema.CMessagesBotCallbackAnswer, error) {
	if peer == nil || messageID <= 0 {
		return nil, errors.New("telegram: peer and positive message ID are required")
	}
	var payload *[]byte
	if data != nil {
		payload = &data
	}
	v, err := c.Invoke(ctx, &schema.FMessagesGetBotCallbackAnswer{Peer: peer, MsgId: messageID, Data: payload, Game: game})
	if err != nil {
		return nil, err
	}
	r, ok := v.(*schema.CMessagesBotCallbackAnswer)
	if !ok || r == nil {
		return nil, fmt.Errorf("telegram: unexpected callback answer %T", v)
	}
	return r, nil
}

// BotInfoEdit holds optional fields to change in a bot's localized profile.
type BotInfoEdit struct{ Name, About, Description *string }

// SetBotInfo updates name, short description and description for a language.
// A nil bot edits the current bot's information.
func (c *Client) setBotInfo(ctx context.Context, bot schema.TInputUser, language string, edit BotInfoEdit) error {
	if edit.Name == nil && edit.About == nil && edit.Description == nil {
		return errors.New("telegram: no bot information supplied")
	}
	var input *schema.TInputUser
	if bot != nil {
		input = &bot
	}
	return c.invokeAccepted(ctx, &schema.FBotsSetBotInfo{Bot: input, LangCode: language, Name: edit.Name, About: edit.About, Description: edit.Description})
}

// GetBotInfo retrieves localized bot information; nil bot means the current bot.
func (c *Client) getBotInfo(ctx context.Context, bot schema.TInputUser, language string) (schema.TBotsBotInfo, error) {
	var input *schema.TInputUser
	if bot != nil {
		input = &bot
	}
	v, err := c.Invoke(ctx, &schema.FBotsGetBotInfo{Bot: input, LangCode: language})
	if err != nil {
		return nil, err
	}
	r, ok := v.(schema.TBotsBotInfo)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected bot info %T", v)
	}
	return r, nil
}

// SetBotName updates a bot's localized display name.
func (c *Client) setBotName(ctx context.Context, language, name string) error {
	return c.setBotInfo(ctx, nil, language, BotInfoEdit{Name: &name})
}

// SetBotInfoDescription updates a bot's localized description.
func (c *Client) setBotInfoDescription(ctx context.Context, language, description string) error {
	return c.setBotInfo(ctx, nil, language, BotInfoEdit{Description: &description})
}

// SetBotInfoShortDescription updates a bot's localized short description.
func (c *Client) setBotInfoShortDescription(ctx context.Context, language, description string) error {
	return c.setBotInfo(ctx, nil, language, BotInfoEdit{About: &description})
}

// SetBotMenuButton configures the current bot's menu button for a user.
func (c *Client) setBotMenuButton(ctx context.Context, user schema.TInputUser, button schema.TBotMenuButton) error {
	if user == nil || button == nil {
		return errors.New("telegram: user and menu button are required")
	}
	return c.invokeAccepted(ctx, &schema.FBotsSetBotMenuButton{UserId: user, Button: button})
}

// GetBotMenuButton retrieves the current bot's menu button for a user.
func (c *Client) getBotMenuButton(ctx context.Context, user schema.TInputUser) (schema.TBotMenuButton, error) {
	if user == nil {
		return nil, errors.New("telegram: user is required")
	}
	v, err := c.Invoke(ctx, &schema.FBotsGetBotMenuButton{UserId: user})
	if err != nil {
		return nil, err
	}
	r, ok := v.(schema.TBotMenuButton)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected menu button %T", v)
	}
	return r, nil
}

// SetBotDefaultPrivileges applies default admin rights for groups and channels.
func (c *Client) setBotDefaultPrivileges(ctx context.Context, group, broadcast schema.TChatAdminRights) error {
	if group == nil || broadcast == nil {
		return errors.New("telegram: group and broadcast admin rights are required")
	}
	if err := c.invokeAccepted(ctx, &schema.FBotsSetBotGroupDefaultAdminRights{AdminRights: group}); err != nil {
		return err
	}
	return c.invokeAccepted(ctx, &schema.FBotsSetBotBroadcastDefaultAdminRights{AdminRights: broadcast})
}
