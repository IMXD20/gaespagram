package telegram

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/IMXD20/gaespagram/mtproto"
	"github.com/IMXD20/gaespagram/schema"
)

type fakeConn struct {
	mu      sync.Mutex
	state   mtproto.AuthState
	calls   []schema.Request
	invoke  func(schema.Request) (any, error)
	done    chan struct{}
	updates chan schema.TUpdates
	once    sync.Once
}

func (f *fakeConn) Invoke(ctx context.Context, r schema.Request) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case <-f.done:
		return nil, mtproto.ErrClosed
	default:
	}
	f.mu.Lock()
	f.calls = append(f.calls, r)
	handler := f.invoke
	f.mu.Unlock()
	if _, ok := r.(*schema.FInvokeWithLayer); ok {
		return &schema.CConfig{}, nil
	}
	if handler == nil {
		return nil, errors.New("unexpected request")
	}
	return handler(r)
}
func (f *fakeConn) Auth() mtproto.AuthState         { return f.state }
func (f *fakeConn) Updates() <-chan schema.TUpdates { return f.updates }
func (f *fakeConn) Done() <-chan struct{}           { return f.done }
func (f *fakeConn) Err() error {
	select {
	case <-f.done:
		return io.EOF
	default:
		return nil
	}
}
func (f *fakeConn) Close() error { f.once.Do(func() { close(f.done); close(f.updates) }); return nil }
func newFake(dc int, test bool) *fakeConn {
	f := &fakeConn{done: make(chan struct{}), updates: make(chan schema.TUpdates, 8)}
	f.state.DC = dc
	f.state.Test = test
	f.state.Key[0] = byte(dc)
	return f
}
func fakeOpen(t *testing.T, dc int, dial dialFunc) *Client {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	c, err := open(ctx, Options{APIID: 123, APIHash: "hash", DC: dc}, dial)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func TestRestoredAuthSelectsNetwork(t *testing.T) {
	for _, testNetwork := range []bool{false, true} {
		t.Run(map[bool]string{false: "production", true: "test"}[testNetwork], func(t *testing.T) {
			f := newFake(2, testNetwork)
			f.invoke = func(r schema.Request) (any, error) {
				if _, ok := r.(*schema.FUpdatesGetState); ok {
					return &schema.CUpdatesState{}, nil
				}
				return nil, errors.New("unexpected request")
			}
			state := f.Auth()
			c, err := open(context.Background(), Options{APIID: 123, Test: !testNetwork, Auth: &state}, func(_ context.Context, o mtproto.Options) (connection, error) {
				if o.Test != testNetwork || o.DC != state.DC {
					t.Errorf("dialed DC %d test=%v; want DC %d test=%v", o.DC, o.Test, state.DC, testNetwork)
				}
				return f, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			if !c.Authorized() {
				t.Fatal("restored authorization was not recognized")
			}
		})
	}
}

func TestCanceledContextAfterRPCUpdate(t *testing.T) {
	for _, full := range []bool{false, true} {
		t.Run(map[bool]string{false: "queue available", true: "queue full"}[full], func(t *testing.T) {
			f := newFake(2, false)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			update := &schema.CUpdateShortSentMessage{Pts: 11, PtsCount: 1}
			f.invoke = func(schema.Request) (any, error) {
				cancel()
				return update, nil
			}
			c := &Client{ctx: context.Background(), session: f, connectLock: make(chan struct{}, 1), results: make(chan schema.TUpdates, 1), gaps: make(chan struct{}, 1)}
			if full {
				c.results <- &schema.CUpdatesTooLong{}
			}
			result, err := c.Invoke(ctx, &schema.FMessagesSendMessage{})
			if err != nil || result != update {
				t.Fatalf("result = %v, error = %v", result, err)
			}
			if full {
				select {
				case <-c.gaps:
				default:
					t.Fatal("full result queue did not signal a gap")
				}
			} else {
				select {
				case got := <-c.results:
					if got != update {
						t.Fatalf("queued %T instead of RPC update", got)
					}
				default:
					t.Fatal("RPC update was not queued")
				}
			}
			f.Close()
		})
	}
}

func TestGapSignalReachesUpdateConsumer(t *testing.T) {
	f := newFake(2, false)
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	c.gaps <- struct{}{}
	select {
	case update := <-c.Updates():
		if _, ok := update.(*schema.CUpdatesTooLong); !ok {
			t.Fatalf("expected recovery marker, got %T", update)
		}
	case <-time.After(time.Second):
		t.Fatal("recovery marker was not delivered")
	}
}

func TestPhoneMigrationAndLogin(t *testing.T) {
	one, two := newFake(1, false), newFake(2, false)
	two.invoke = func(r schema.Request) (any, error) {
		if _, ok := r.(*schema.FAuthSendCode); ok {
			return nil, &schema.RPCError{Code: 303, Message: "PHONE_MIGRATE_1"}
		}
		return nil, errors.New("unexpected request to DC 2")
	}
	one.invoke = func(r schema.Request) (any, error) {
		switch v := r.(type) {
		case *schema.FAuthSendCode:
			if v.PhoneNumber != "+15551234567" {
				t.Errorf("phone %q", v.PhoneNumber)
			}
			return &schema.CAuthSentCode{PhoneCodeHash: "hash"}, nil
		case *schema.FAuthSignIn:
			if v.PhoneCode == nil || *v.PhoneCode != "12345" {
				t.Error("missing code")
			}
			return &schema.CAuthAuthorization{}, nil
		}
		return nil, errors.New("unexpected request to DC 1")
	}
	dial := func(_ context.Context, o mtproto.Options) (connection, error) {
		if o.DC == 1 {
			return one, nil
		}
		if o.DC == 2 {
			return two, nil
		}
		return nil, errors.New("unknown DC")
	}
	c := fakeOpen(t, 2, dial)
	sent, err := c.SendCodeContext(context.Background(), " +15551234567 ", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := sent.(*schema.CAuthSentCode); !ok || c.DC() != 1 {
		t.Fatalf("migration failed %#v DC %d", sent, c.DC())
	}
	if _, err = c.SignInContext(context.Background(), "+15551234567", "hash", "12345"); err != nil {
		t.Fatal(err)
	}
	if !c.Authorized() {
		t.Fatal("authorization not recorded")
	}
}
func TestReconnectAndUnknownDelivery(t *testing.T) {
	var mu sync.Mutex
	var connections []*fakeConn
	var restored bool
	dial := func(_ context.Context, o mtproto.Options) (connection, error) {
		mu.Lock()
		defer mu.Unlock()
		f := newFake(o.DC, false)
		if o.Auth != nil {
			restored = true
			f.state = *o.Auth
		}
		f.invoke = func(r schema.Request) (any, error) { return &schema.CPong{PingId: 9}, nil }
		connections = append(connections, f)
		return f, nil
	}
	c := fakeOpen(t, 2, dial)
	mu.Lock()
	first := connections[0]
	mu.Unlock()
	first.Close()
	deadline := time.Now().Add(3 * time.Second)
	for {
		mu.Lock()
		n := len(connections)
		ok := restored
		mu.Unlock()
		if n >= 2 && ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("client did not reconnect with existing key")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := c.Invoke(context.Background(), &schema.FPing{PingId: 9}); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	current := connections[len(connections)-1]
	before := len(connections)
	mu.Unlock()
	current.mu.Lock()
	current.invoke = func(schema.Request) (any, error) { return nil, &mtproto.DeliveryError{Cause: io.EOF} }
	current.mu.Unlock()
	_, err := c.Invoke(context.Background(), &schema.FPing{PingId: 9})
	var unknown *mtproto.DeliveryError
	if !errors.As(err, &unknown) {
		t.Fatalf("delivery error: %v", err)
	}
	mu.Lock()
	after := len(connections)
	mu.Unlock()
	if before != after {
		t.Fatal("unknown request was retried")
	}
}
func TestAuthorizedMigrationTransfersAndFileKeepsMain(t *testing.T) {
	for _, kind := range []string{"USER", "FILE"} {
		t.Run(kind, func(t *testing.T) {
			home, target := newFake(2, false), newFake(1, false)
			transferred := false
			var targetDials atomic.Int32
			var transfers atomic.Int32
			home.invoke = func(r schema.Request) (any, error) {
				switch r.(type) {
				case *schema.FAuthImportBotAuthorization:
					return &schema.CAuthAuthorization{}, nil
				case *schema.FAuthExportAuthorization:
					return &schema.CAuthExportedAuthorization{Id: 7, Bytes: []byte{1, 2}}, nil
				case *schema.FUpdatesGetState:
					return nil, &schema.RPCError{Code: 303, Message: kind + "_MIGRATE_1"}
				}
				return nil, errors.New("unexpected home request")
			}
			target.invoke = func(r schema.Request) (any, error) {
				if wrapped, ok := r.(*schema.FInvokeWithoutUpdates); ok {
					r = wrapped.Query
				}
				switch r.(type) {
				case *schema.FAuthImportAuthorization:
					transfers.Add(1)
					transferred = true
					return &schema.CAuthAuthorization{}, nil
				case *schema.FUpdatesGetState:
					return &schema.CUpdatesState{Pts: 42}, nil
				}
				return nil, errors.New("unexpected target request")
			}
			dial := func(_ context.Context, o mtproto.Options) (connection, error) {
				if o.DC == 1 {
					targetDials.Add(1)
					return target, nil
				}
				return home, nil
			}
			c := fakeOpen(t, 2, dial)
			if _, err := c.SignInBotContext(context.Background(), "test-token"); err != nil {
				t.Fatal(err)
			}
			value, err := c.Invoke(context.Background(), &schema.FUpdatesGetState{})
			if err != nil {
				t.Fatal(err)
			}
			if value.(*schema.CUpdatesState).Pts != 42 || !transferred {
				t.Fatal("authorization transfer failed")
			}
			want := 1
			if kind == "FILE" {
				want = 2
			}
			if c.DC() != want {
				t.Fatalf("DC=%d want %d", c.DC(), want)
			}
			if kind == "FILE" {
				if _, err = c.Invoke(context.Background(), &schema.FUpdatesGetState{}); err != nil {
					t.Fatal(err)
				}
				if targetDials.Load() != 1 || transfers.Load() != 1 {
					t.Fatalf("file session was not reused: dials=%d transfers=%d", targetDials.Load(), transfers.Load())
				}
			}
		})
	}
}
func TestMalformedMigration(t *testing.T) {
	for _, v := range []string{"PHONE_MIGRATE_0", "FILE_MIGRATE_-1", "OTHER_MIGRATE_2", "USER_MIGRATE_2_EXTRA"} {
		if _, _, ok := migration(&schema.RPCError{Code: 303, Message: v}); ok {
			t.Fatalf("accepted %s", v)
		}
	}
}

func TestBotLoginAndPasswordRequired(t *testing.T) {
	f := newFake(2, false)
	f.invoke = func(r schema.Request) (any, error) {
		switch r.(type) {
		case *schema.FAuthSignIn:
			return nil, &schema.RPCError{Code: 401, Message: "SESSION_PASSWORD_NEEDED"}
		case *schema.FAuthImportBotAuthorization:
			return &schema.CAuthAuthorization{}, nil
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	_, err := c.SignInContext(context.Background(), "+15551234567", "hash", "12345")
	var rpc *schema.RPCError
	if !errors.As(err, &rpc) || rpc.Message != "SESSION_PASSWORD_NEEDED" {
		t.Fatalf("password error: %v", err)
	}
	if c.Authorized() {
		t.Fatal("password challenge marked authorized")
	}
	if _, err = c.SignInBotContext(context.Background(), "bot-token"); err != nil {
		t.Fatal(err)
	}
	if !c.Authorized() {
		t.Fatal("bot login not marked authorized")
	}
}

func TestLogoutRemovesSavedKey(t *testing.T) {
	f := newFake(2, false)
	f.invoke = func(r schema.Request) (any, error) {
		switch r.(type) {
		case *schema.FAuthImportBotAuthorization:
			return &schema.CAuthAuthorization{}, nil
		case *schema.FAuthLogOut:
			return &schema.CAuthLoggedOut{}, nil
		}
		return nil, errors.New("unexpected request")
	}
	path := filepath.Join(t.TempDir(), "auth.bin")
	c, err := open(context.Background(), Options{APIID: 123, APIHash: "hash", DC: 2, AuthFile: path}, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.SignInBotContext(context.Background(), "token"); err != nil {
		t.Fatal(err)
	}
	if _, err = c.LogOut(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err = c.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old key remains: %v", err)
	}
}

func TestKeepaliveFailureReconnects(t *testing.T) {
	first, second := newFake(2, false), newFake(2, false)
	var count atomic.Int32
	var dialCount atomic.Int32
	first.invoke = func(r schema.Request) (any, error) {
		if _, ok := r.(*schema.FPingDelayDisconnect); ok {
			count.Add(1)
			return nil, io.EOF
		}
		return nil, errors.New("unexpected request")
	}
	second.invoke = func(r schema.Request) (any, error) {
		if ping, ok := r.(*schema.FPingDelayDisconnect); ok {
			return &schema.CPong{PingId: ping.PingId}, nil
		}
		return nil, errors.New("unexpected request")
	}
	dial := func(context.Context, mtproto.Options) (connection, error) {
		if dialCount.Add(1) == 1 {
			return first, nil
		}
		return second, nil
	}
	c, err := open(context.Background(), Options{APIID: 123, DC: 2, PingInterval: 10 * time.Millisecond, PingTimeout: time.Second}, dial)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	deadline := time.After(3 * time.Second)
	for dialCount.Load() < 2 {
		select {
		case <-deadline:
			t.Fatal("keepalive did not trigger reconnect")
		default:
			time.Sleep(10 * time.Millisecond)
		}
	}
	if count.Load() == 0 {
		t.Fatal("keepalive was not sent")
	}
}

func TestRPCErrorIsNotReplayedAfterDisconnect(t *testing.T) {
	first := newFake(2, false)
	var calls atomic.Int32
	first.invoke = func(schema.Request) (any, error) {
		calls.Add(1)
		first.Close()
		return nil, &schema.RPCError{Code: 500, Message: "INTERNAL"}
	}
	second := newFake(2, false)
	second.invoke = func(schema.Request) (any, error) { calls.Add(1); return &schema.CPong{}, nil }
	var dials atomic.Int32
	dial := func(context.Context, mtproto.Options) (connection, error) {
		if dials.Add(1) == 1 {
			return first, nil
		}
		return second, nil
	}
	c := fakeOpen(t, 2, dial)
	_, err := c.Invoke(context.Background(), &schema.FPing{PingId: 1})
	var rpc *schema.RPCError
	if !errors.As(err, &rpc) || rpc.Code != 500 {
		t.Fatalf("RPC error was lost: %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("request replayed %d times", calls.Load())
	}
}

func TestLoginVariants(t *testing.T) {
	f := newFake(2, false)
	f.invoke = func(r schema.Request) (any, error) {
		switch v := r.(type) {
		case *schema.FAuthSendCode:
			if v.ApiId != 123 || v.ApiHash != "hash" {
				t.Error("missing API credentials")
			}
			return &schema.CAuthSentCode{PhoneCodeHash: "first"}, nil
		case *schema.FAuthResendCode:
			if v.PhoneCodeHash != "first" {
				t.Error("wrong code hash")
			}
			return &schema.CAuthSentCode{PhoneCodeHash: "second"}, nil
		case *schema.FAuthSignIn:
			if v.EmailVerification == nil {
				t.Error("missing email verification")
			}
			return &schema.CAuthAuthorizationSignUpRequired{}, nil
		case *schema.FAuthSignUp:
			if v.FirstName != "Test" {
				t.Error("wrong signup name")
			}
			return &schema.CAuthAuthorization{}, nil
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	if _, err := c.SendCodeContext(context.Background(), "+15551234567", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ResendCode(context.Background(), "+15551234567", "first", nil); err != nil {
		t.Fatal(err)
	}
	result, err := c.SignInWithEmail(context.Background(), "+15551234567", "second", &schema.CEmailVerificationCode{Code: "12345"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := result.(*schema.CAuthAuthorizationSignUpRequired); !ok || c.Authorized() {
		t.Fatal("signup requirement was not preserved")
	}
	if _, err = c.SignUp(context.Background(), "+15551234567", "second", "Test", "User"); err != nil {
		t.Fatal(err)
	}
	if !c.Authorized() {
		t.Fatal("signup did not authorize")
	}
}
func TestSendCodeCanReturnExistingAuthorization(t *testing.T) {
	f := newFake(2, false)
	f.invoke = func(r schema.Request) (any, error) {
		if _, ok := r.(*schema.FAuthSendCode); ok {
			return &schema.CAuthSentCodeSuccess{Authorization: &schema.CAuthAuthorization{}}, nil
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	result, err := c.SendCodeContext(context.Background(), "+15551234567", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := result.(*schema.CAuthSentCodeSuccess); !ok || !c.Authorized() {
		t.Fatal("existing authorization was not recorded")
	}
}
