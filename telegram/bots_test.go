package telegram

import (
	"context"
	"errors"
	"testing"

	"github.com/IMXD20/gaespagram/mtproto"
	"github.com/IMXD20/gaespagram/schema"
)

func TestBotInteractionMethods(t *testing.T) {
	f := newFake(2, false)
	f.invoke = func(r schema.Request) (any, error) {
		switch q := r.(type) {
		case *schema.FMessagesSetBotCallbackAnswer:
			if q.QueryId != 10 || !q.Alert || q.Message == nil || *q.Message != "ok" {
				t.Errorf("callback: %#v", q)
			}
			return true, nil
		case *schema.FBotsSetBotCommands:
			if _, ok := q.Scope.(*schema.CBotCommandScopeDefault); !ok || len(q.Commands) != 1 {
				t.Errorf("set: %#v", q)
			}
			return true, nil
		case *schema.FBotsGetBotCommands:
			return []schema.TBotCommand{&schema.CBotCommand{Command: "start", Description: "Start"}}, nil
		case *schema.FBotsResetBotCommands:
			return true, nil
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	ctx := context.Background()
	message := "ok"
	if err := c.AnswerCallbackQueryContext(ctx, 10, CallbackAnswer{Text: &message, Alert: true}); err != nil {
		t.Fatal(err)
	}
	commands := []schema.TBotCommand{&schema.CBotCommand{Command: "start", Description: "Start"}}
	if err := c.SetBotCommands(ctx, nil, "", commands); err != nil {
		t.Fatal(err)
	}
	if got, err := c.GetBotCommands(ctx, nil, ""); err != nil || len(got) != 1 {
		t.Fatalf("commands %v %v", got, err)
	}
	if err := c.DeleteBotCommands(ctx, nil, ""); err != nil {
		t.Fatal(err)
	}
}
