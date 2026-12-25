package telegram

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/IMXD20/gaespagram/schema"
)

func (c *Client) lockAuth(ctx context.Context) (func(), error) {
	select {
	case c.authLock <- struct{}{}:
		return func() { <-c.authLock }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-c.ctx.Done():
		return nil, errors.New("telegram: client closed")
	}
}

func (c *Client) loginCredentials() error {
	if c.options.APIHash == "" {
		return errors.New("telegram: API hash is required for login")
	}
	return nil
}

// SendCode starts a phone login and returns Telegram's delivery details. A
// successful response can also contain an existing authorization.
func (c *Client) SendCodeContext(ctx context.Context, phone string, settings *schema.CCodeSettings) (schema.TAuthSentCode, error) {
	release, lockErr := c.lockAuth(ctx)
	if lockErr != nil {
		return nil, lockErr
	}
	defer release()
	if err := c.loginCredentials(); err != nil {
		return nil, err
	}
	if settings == nil {
		settings = &schema.CCodeSettings{}
	}
	result, err := c.Invoke(ctx, &schema.FAuthSendCode{PhoneNumber: strings.TrimSpace(phone), ApiId: c.options.APIID, ApiHash: c.options.APIHash, Settings: settings})
	if err != nil {
		return nil, err
	}
	value, ok := result.(schema.TAuthSentCode)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected sendCode result %T", result)
	}
	return value, nil
}

// ResendCode requests the next available phone-code delivery method.
func (c *Client) ResendCode(ctx context.Context, phone, hash string, reason *string) (schema.TAuthSentCode, error) {
	release, lockErr := c.lockAuth(ctx)
	if lockErr != nil {
		return nil, lockErr
	}
	defer release()
	result, err := c.Invoke(ctx, &schema.FAuthResendCode{PhoneNumber: strings.TrimSpace(phone), PhoneCodeHash: hash, Reason: reason})
	if err != nil {
		return nil, err
	}
	value, ok := result.(schema.TAuthSentCode)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected resendCode result %T", result)
	}
	return value, nil
}

// SignIn submits a phone code. SESSION_PASSWORD_NEEDED indicates that
// CheckPassword must be called to complete the login.
func (c *Client) SignInContext(ctx context.Context, phone, hash, code string) (schema.TAuthAuthorization, error) {
	release, lockErr := c.lockAuth(ctx)
	if lockErr != nil {
		return nil, lockErr
	}
	defer release()
	return c.signIn(ctx, &schema.FAuthSignIn{PhoneNumber: strings.TrimSpace(phone), PhoneCodeHash: hash, PhoneCode: &code})
}

// SignInWithEmail submits Telegram's email verification for a phone login.
func (c *Client) SignInWithEmail(ctx context.Context, phone, hash string, verification schema.TEmailVerification) (schema.TAuthAuthorization, error) {
	release, lockErr := c.lockAuth(ctx)
	if lockErr != nil {
		return nil, lockErr
	}
	defer release()
	if verification == nil {
		return nil, errors.New("telegram: email verification is required")
	}
	return c.signIn(ctx, &schema.FAuthSignIn{PhoneNumber: strings.TrimSpace(phone), PhoneCodeHash: hash, EmailVerification: &verification})
}
func (c *Client) signIn(ctx context.Context, request schema.Request) (schema.TAuthAuthorization, error) {
	result, err := c.Invoke(ctx, request)
	if err != nil {
		return nil, err
	}
	value, ok := result.(schema.TAuthAuthorization)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected authorization result %T", result)
	}
	return value, nil
}

// SignUp completes registration when sign-in returns authorizationSignUpRequired.
func (c *Client) SignUp(ctx context.Context, phone, hash, firstName, lastName string) (schema.TAuthAuthorization, error) {
	release, lockErr := c.lockAuth(ctx)
	if lockErr != nil {
		return nil, lockErr
	}
	defer release()
	return c.signIn(ctx, &schema.FAuthSignUp{PhoneNumber: strings.TrimSpace(phone), PhoneCodeHash: hash, FirstName: firstName, LastName: lastName})
}

// SignInBotContext authorizes a bot using its BotFather token.
func (c *Client) SignInBotContext(ctx context.Context, token string) (schema.TAuthAuthorization, error) {
	release, lockErr := c.lockAuth(ctx)
	if lockErr != nil {
		return nil, lockErr
	}
	defer release()
	if err := c.loginCredentials(); err != nil {
		return nil, err
	}
	return c.signIn(ctx, &schema.FAuthImportBotAuthorization{ApiId: c.options.APIID, ApiHash: c.options.APIHash, BotAuthToken: token})
}

// CheckPasswordContext completes login when Telegram requires a two-step password.
func (c *Client) CheckPasswordContext(ctx context.Context, password string) (schema.TAuthAuthorization, error) {
	release, lockErr := c.lockAuth(ctx)
	if lockErr != nil {
		return nil, lockErr
	}
	defer release()
	for attempt := 0; attempt < 2; attempt++ {
		value, err := c.Invoke(ctx, &schema.FAccountGetPassword{})
		if err != nil {
			return nil, err
		}
		params, ok := value.(*schema.CAccountPassword)
		if !ok {
			return nil, fmt.Errorf("telegram: unexpected password result %T", value)
		}
		proof, err := passwordProof(params, password, nil)
		if err != nil {
			return nil, err
		}
		result, err := c.signIn(ctx, &schema.FAuthCheckPassword{Password: proof})
		var rpcErr *schema.RPCError
		if errors.As(err, &rpcErr) && rpcErr.Message == "SRP_ID_INVALID" {
			continue
		}
		return result, err
	}
	return nil, errors.New("telegram: password verification expired")
}

// LogOut removes the current authorization on Telegram.
func (c *Client) LogOut(ctx context.Context) (schema.TAuthLoggedOut, error) {
	release, lockErr := c.lockAuth(ctx)
	if lockErr != nil {
		return nil, lockErr
	}
	defer release()
	value, err := c.Invoke(ctx, &schema.FAuthLogOut{})
	if err != nil {
		return nil, err
	}
	result, ok := value.(schema.TAuthLoggedOut)
	if !ok {
		return nil, fmt.Errorf("telegram: unexpected logout result %T", value)
	}
	c.mu.Lock()
	c.loggingOut = true
	close(c.authEpoch)
	c.authEpoch = make(chan struct{})
	c.authorized = false
	c.peerHashes = nil
	c.usernames = nil
	old := c.session
	media := c.media
	c.media = make(map[int]mediaConnection)
	c.session = nil
	c.auth = nil
	c.mu.Unlock()
	if old != nil {
		old.Close()
	}
	for _, entry := range media {
		entry.session.Close()
	}
	c.connectLock <- struct{}{}
	if c.options.AuthFile != "" {
		err = os.Remove(c.options.AuthFile)
		if errors.Is(err, os.ErrNotExist) {
			err = nil
		}
	}
	c.mu.Lock()
	c.loggingOut = false
	c.mu.Unlock()
	<-c.connectLock
	return result, err
}
