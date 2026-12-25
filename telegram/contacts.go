package telegram

import (
	"context"
	"errors"
	"fmt"

	"github.com/IMXD20/gaespagram/schema"
)

// Contact describes a phone contact to import. ClientID identifies it in
// Telegram's response and must be unique within an import request.
type Contact struct {
	ClientID                   int64
	Phone, FirstName, LastName string
}

// GetContacts retrieves the account's contacts. A nonzero hash may return a
// not-modified response, in which case the caller retains its previous data.
func (c *Client) GetContactsContext(ctx context.Context, hash int64) (schema.TContactsContacts, error) {
	epoch := c.peerEpoch()
	value, err := c.Invoke(ctx, &schema.FContactsGetContacts{Hash: hash})
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TContactsContacts)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected contacts result %T", value)
	}
	if contacts, ok := result.(*schema.CContactsContacts); ok && contacts != nil {
		c.rememberUsers(epoch, contacts.Users)
	}
	return result, nil
}

// ImportContacts imports contacts and returns Telegram's matches and retry IDs.
func (c *Client) ImportContacts(ctx context.Context, contacts []Contact) (schema.TContactsImportedContacts, error) {
	if len(contacts) == 0 {
		return nil, errors.New("telegram: contacts are required")
	}
	input := make([]schema.TInputContact, len(contacts))
	ids := make(map[int64]struct{}, len(contacts))
	for i, contact := range contacts {
		if contact.Phone == "" || contact.FirstName == "" {
			return nil, errors.New("telegram: contact phone and first name are required")
		}
		if _, exists := ids[contact.ClientID]; exists {
			return nil, errors.New("telegram: duplicate contact client ID")
		}
		ids[contact.ClientID] = struct{}{}
		input[i] = &schema.CInputPhoneContact{ClientId: contact.ClientID, Phone: contact.Phone, FirstName: contact.FirstName, LastName: contact.LastName}
	}
	epoch := c.peerEpoch()
	value, err := c.Invoke(ctx, &schema.FContactsImportContacts{Contacts: input})
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TContactsImportedContacts)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected import result %T", value)
	}
	if imported, ok := result.(*schema.CContactsImportedContacts); ok && imported != nil {
		c.rememberUsers(epoch, imported.Users)
	}
	return result, nil
}

// AddContactContext adds an existing Telegram user to the account's contacts.
func (c *Client) AddContactContext(ctx context.Context, user schema.TInputUser, firstName, lastName, phone string, sharePhone bool) (schema.TUpdates, error) {
	if user == nil || firstName == "" {
		return nil, errors.New("telegram: user and first name are required")
	}
	return c.invokeUpdates(ctx, &schema.FContactsAddContact{Id: user, FirstName: firstName, LastName: lastName, Phone: phone, AddPhonePrivacyException: sharePhone})
}

// DeleteContactsContext removes the supplied users from the account's contacts.
func (c *Client) DeleteContactsContext(ctx context.Context, users []schema.TInputUser) (schema.TUpdates, error) {
	if len(users) == 0 {
		return nil, errors.New("telegram: users are required")
	}
	for _, user := range users {
		if user == nil {
			return nil, errors.New("telegram: nil user")
		}
	}
	return c.invokeUpdates(ctx, &schema.FContactsDeleteContacts{Id: users})
}
