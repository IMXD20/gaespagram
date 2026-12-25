package telegram

import (
	"context"
	"errors"
	"testing"

	"github.com/IMXD20/gaespagram/mtproto"
	"github.com/IMXD20/gaespagram/schema"
)

func TestSessionMethods(t *testing.T) {
	hint := "hint"
	f := newFake(2, false)
	f.invoke = func(r schema.Request) (any, error) {
		switch q := r.(type) {
		case *schema.FAccountGetAuthorizations:
			return &schema.CAccountAuthorizations{}, nil
		case *schema.FAccountResetAuthorization:
			if q.Hash != 42 {
				t.Error("wrong session")
			}
			return true, nil
		case *schema.FAuthResetAuthorizations, *schema.FHelpAcceptTermsOfService:
			return true, nil
		case *schema.FAccountGetPassword:
			return &schema.CAccountPassword{Hint: &hint}, nil
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	ctx := context.Background()
	if _, err := c.getActiveSessionsContext(ctx); err != nil {
		t.Fatal(err)
	}
	if err := c.terminateSessionContext(ctx, 42); err != nil {
		t.Fatal(err)
	}
	if err := c.terminateAllOtherSessionsContext(ctx); err != nil {
		t.Fatal(err)
	}
	if got, err := c.getPasswordHintContext(ctx); err != nil || got == nil || *got != hint {
		t.Fatalf("hint: %v %v", got, err)
	}
	if err := c.acceptTermsOfService(ctx, &schema.CDataJSON{Data: "{}"}); err != nil {
		t.Fatal(err)
	}
}
