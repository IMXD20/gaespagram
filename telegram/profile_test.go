package telegram

import (
	"context"
	"errors"
	"testing"

	"github.com/IMXD20/gaespagram/mtproto"
	"github.com/IMXD20/gaespagram/schema"
)

func TestProfileMethods(t *testing.T) {
	f := newFake(2, false)
	f.invoke = func(r schema.Request) (any, error) {
		switch q := r.(type) {
		case *schema.FAccountUpdateProfile:
			if q.About == nil || *q.About != "" || q.FirstName != nil {
				t.Error("wrong profile fields")
			}
			return &schema.CUser{}, nil
		case *schema.FAccountUpdateUsername:
			if q.Username != "" {
				t.Error("username not cleared")
			}
			return &schema.CUser{}, nil
		case *schema.FAccountUpdateStatus:
			if !q.Offline {
				t.Error("status not offline")
			}
			return true, nil
		case *schema.FAccountUpdateBirthday:
			if q.Birthday != nil {
				t.Error("birthday not cleared")
			}
			return true, nil
		case *schema.FContactsBlock, *schema.FContactsUnblock:
			return true, nil
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	ctx := context.Background()
	empty := ""
	if _, err := c.updateProfile(ctx, ProfileEdit{About: &empty}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.setUsernameContext(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if err := c.updateStatusContext(ctx, false); err != nil {
		t.Fatal(err)
	}
	if err := c.setBirthdateContext(ctx, nil); err != nil {
		t.Fatal(err)
	}
	peer := &schema.CInputPeerUser{UserId: 5}
	if err := c.blockUserContext(ctx, peer); err != nil {
		t.Fatal(err)
	}
	if err := c.unblockUserContext(ctx, peer); err != nil {
		t.Fatal(err)
	}
}
