package telegram

import (
	"context"
	"errors"
	"fmt"

	"github.com/IMXD20/gaespagram/schema"
)

// CallbackAnswer describes a bot's response to a callback query.
type CallbackAnswer struct {
	Text, URL *string
	Alert     bool
	CacheTime int32
}

func (c *Client) invokeAccepted(ctx context.Context, request schema.Request) error {
	value, err := c.Invoke(ctx, request)
	if err != nil {
		return err
	}
	if accepted, ok := value.(bool); !ok || !accepted {
		return fmt.Errorf("telegram: request was not accepted (%T)", value)
	}
	return nil
}

// AnswerCallbackQueryContext responds to a callback received by a bot.
func (c *Client) AnswerCallbackQueryContext(ctx context.Context, queryID int64, answer CallbackAnswer) error {
	if queryID == 0 || answer.CacheTime < 0 {
		return errors.New("telegram: invalid callback answer")
	}
	return c.invokeAccepted(ctx, &schema.FMessagesSetBotCallbackAnswer{QueryId: queryID, Message: answer.Text, Url: answer.URL, Alert: answer.Alert, CacheTime: answer.CacheTime})
}

func commandScope(scope schema.TBotCommandScope) schema.TBotCommandScope {
	if scope == nil {
		return &schema.CBotCommandScopeDefault{}
	}
	return scope
}

// SetBotCommands replaces commands for a bot scope and language.
func (c *Client) SetBotCommands(ctx context.Context, scope schema.TBotCommandScope, language string, commands []schema.TBotCommand) error {
	for _, command := range commands {
		if command == nil {
			return errors.New("telegram: nil bot command")
		}
	}
	return c.invokeAccepted(ctx, &schema.FBotsSetBotCommands{Scope: commandScope(scope), LangCode: language, Commands: commands})
}

// GetBotCommands retrieves commands for a bot scope and language.
func (c *Client) GetBotCommands(ctx context.Context, scope schema.TBotCommandScope, language string) ([]schema.TBotCommand, error) {
	value, err := c.Invoke(ctx, &schema.FBotsGetBotCommands{Scope: commandScope(scope), LangCode: language})
	if err != nil {
		return nil, err
	}
	commands, ok := value.([]schema.TBotCommand)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected bot commands result %T", value)
	}
	return commands, nil
}

// DeleteBotCommands resets commands for a bot scope and language.
func (c *Client) DeleteBotCommands(ctx context.Context, scope schema.TBotCommandScope, language string) error {
	return c.invokeAccepted(ctx, &schema.FBotsResetBotCommands{Scope: commandScope(scope), LangCode: language})
}
