package telegram

import (
	"context"
	"errors"
	"testing"

	"github.com/IMXD20/gaespagram/mtproto"
	"github.com/IMXD20/gaespagram/schema"
)

func TestContactsAndPeerCache(t *testing.T) {
	hash := int64(42)
	f := newFake(2, false)
	f.invoke = func(r schema.Request) (any, error) {
		switch q := r.(type) {
		case *schema.FContactsGetContacts:
			return &schema.CContactsContacts{Users: []schema.TUser{&schema.CUser{Id: 5, AccessHash: &hash}}}, nil
		case *schema.FContactsImportContacts:
			if len(q.Contacts) != 1 || q.Contacts[0].(*schema.CInputPhoneContact).ClientId != 10 {
				t.Error("wrong imported contact")
			}
			return &schema.CContactsImportedContacts{}, nil
		case *schema.FContactsAddContact, *schema.FContactsDeleteContacts:
			return &schema.CUpdates{}, nil
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	ctx := context.Background()
	if _, err := c.GetContactsContext(ctx, 0); err != nil {
		t.Fatal(err)
	}
	peer, err := c.ResolvePeerContext(ctx, int64(5))
	if err != nil || peer.(*schema.CInputPeerUser).AccessHash != hash {
		t.Fatalf("cached contact: %v %v", peer, err)
	}
	if _, err := c.ImportContacts(ctx, []Contact{{ClientID: 10, Phone: "+123", FirstName: "A"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ImportContacts(ctx, []Contact{{Phone: "+1", FirstName: "A"}, {Phone: "+2", FirstName: "B"}}); err == nil {
		t.Fatal("duplicate IDs accepted")
	}
	user := &schema.CInputUser{UserId: 5, AccessHash: hash}
	if _, err := c.AddContactContext(ctx, user, "A", "", "", false); err != nil {
		t.Fatal(err)
	}
	if _, err := c.DeleteContactsContext(ctx, []schema.TInputUser{user}); err != nil {
		t.Fatal(err)
	}
}
