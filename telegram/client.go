// Package telegram provides a reconnecting Telegram API client.
package telegram

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/IMXD20/gaespagram/mtproto"
	"github.com/IMXD20/gaespagram/schema"
)

// Options configures an API client. APIHash is required by account login.
type Options struct {
	APIID           int32
	APIHash         string
	DC              int
	Test            bool
	Auth            *mtproto.AuthState // When supplied, its Test setting selects the network.
	AuthFile        string
	Addresses       map[int]string
	DeviceModel     string
	SystemVersion   string
	AppVersion      string
	LangCode        string
	PingInterval    time.Duration
	PingTimeout     time.Duration
	RequestTimeout  time.Duration // Timeout for context-free high-level calls; zero selects 30 seconds.
	TransferWorkers int           // Concurrent file-part requests; zero selects 4, maximum 32.
}

type connection interface {
	Invoke(context.Context, schema.Request) (any, error)
	Auth() mtproto.AuthState
	Updates() <-chan schema.TUpdates
	Done() <-chan struct{}
	Err() error
	Close() error
}
type dialFunc func(context.Context, mtproto.Options) (connection, error)
type mediaConnection struct {
	session    connection
	authorized bool
}

// Client owns its main connection and reconnects it after transport failures.
// A request whose response was lost returns *mtproto.DeliveryError, allowing the
// caller to decide whether it is safe to repeat the operation.
type Client struct {
	options       Options
	dial          dialFunc
	ctx           context.Context
	cancel        context.CancelFunc
	mu            sync.Mutex
	connectLock   chan struct{}
	authLock      chan struct{}
	session       connection
	dc            int
	auth          *mtproto.AuthState
	authorized    bool
	syncActive    bool
	addresses     map[int]string
	media         map[int]mediaConnection
	peerHashes    map[peerKey]int64
	usernames     map[string]schema.TInputPeer
	updates       chan schema.TUpdates
	results       chan schema.TUpdates
	gaps          chan struct{}
	done          chan struct{}
	closed        bool
	loggingOut    bool
	authEpoch     chan struct{}
	closeDone     chan struct{}
	keepaliveDone chan struct{}
	closeErr      error
}

// Open establishes and initializes a Telegram API connection.
func Open(ctx context.Context, opts Options) (*Client, error) {
	return open(ctx, opts, func(ctx context.Context, o mtproto.Options) (connection, error) { return mtproto.Dial(ctx, o) })
}
func open(ctx context.Context, opts Options, dial dialFunc) (*Client, error) {
	if opts.APIID <= 0 {
		return nil, errors.New("telegram: API ID is required")
	}
	if opts.Auth != nil {
		opts.Test = opts.Auth.Test
	}
	if opts.DC == 0 {
		if opts.Auth != nil && opts.Auth.DC > 0 {
			opts.DC = opts.Auth.DC
		} else {
			opts.DC = 2
		}
	}
	if opts.DeviceModel == "" {
		opts.DeviceModel = "gaespagram"
	}
	if opts.SystemVersion == "" {
		opts.SystemVersion = runtime.GOOS
	}
	if opts.AppVersion == "" {
		opts.AppVersion = "0.1"
	}
	if opts.LangCode == "" {
		opts.LangCode = "en"
	}
	if opts.RequestTimeout == 0 {
		opts.RequestTimeout = 30 * time.Second
	}
	if opts.RequestTimeout < 0 {
		return nil, errors.New("telegram: request timeout must be positive")
	}
	if opts.TransferWorkers == 0 {
		opts.TransferWorkers = 4
	}
	if opts.TransferWorkers < 1 || opts.TransferWorkers > 32 {
		return nil, errors.New("telegram: transfer workers must be between 1 and 32")
	}
	if opts.PingInterval == 0 {
		opts.PingInterval = 30 * time.Second
	}
	if opts.PingTimeout == 0 {
		opts.PingTimeout = 10 * time.Second
	}
	if opts.PingInterval < 0 || opts.PingTimeout < 0 {
		return nil, errors.New("telegram: ping durations must be positive")
	}

	if opts.Auth == nil && opts.AuthFile != "" {
		state, err := mtproto.LoadAuthState(opts.AuthFile)
		if err == nil {
			opts.Auth = &state
			opts.DC = state.DC
			opts.Test = state.Test
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	lifetime, cancel := context.WithCancel(context.Background())
	c := &Client{options: opts, dial: dial, ctx: lifetime, cancel: cancel, dc: opts.DC, addresses: make(map[int]string), media: make(map[int]mediaConnection), peerHashes: make(map[peerKey]int64), usernames: make(map[string]schema.TInputPeer), authEpoch: make(chan struct{}), updates: make(chan schema.TUpdates, 128), results: make(chan schema.TUpdates, 128), gaps: make(chan struct{}, 1), done: make(chan struct{}), closeDone: make(chan struct{}), keepaliveDone: make(chan struct{}), connectLock: make(chan struct{}, 1), authLock: make(chan struct{}, 1)}
	for dc, address := range opts.Addresses {
		c.addresses[dc] = address
	}
	if opts.Auth != nil {
		copyState := *opts.Auth
		c.auth = &copyState
	}
	session, err := c.ensure(ctx)
	if err != nil {
		cancel()
		return nil, err
	}
	// A restored key may already be authorized. Probe before deciding how to
	// transfer authorization during a later data-center migration.
	if opts.Auth != nil {
		_, err = session.Invoke(ctx, &schema.FUpdatesGetState{})
		if err == nil {
			c.mu.Lock()
			c.authorized = true
			c.mu.Unlock()
		} else {
			var rpcErr *schema.RPCError
			if !errors.As(err, &rpcErr) || rpcErr.Message != "AUTH_KEY_UNREGISTERED" {
				session.Close()
				cancel()
				return nil, err
			}
		}
	}
	go c.watch(session)
	go c.keepalive()
	return c, nil
}

// Updates receives raw Telegram Updates objects. The channel closes on Close.
func (c *Client) Updates() <-chan schema.TUpdates { return c.updates }

// Done closes after the client and update watcher stop.
func (c *Client) Done() <-chan struct{} { return c.done }

// Auth returns the current data-center key and salt for caller-managed storage.
func (c *Client) Auth() mtproto.AuthState {
	c.mu.Lock()
	s := c.session
	state := c.auth
	c.mu.Unlock()
	if s != nil {
		return s.Auth()
	}
	if state != nil {
		return *state
	}
	return mtproto.AuthState{}
}

// DC reports the current primary data center.
func (c *Client) DC() int { c.mu.Lock(); defer c.mu.Unlock(); return c.dc }

// Authorized reports whether this client has authenticated an account.
func (c *Client) Authorized() bool { c.mu.Lock(); defer c.mu.Unlock(); return c.authorized }

func (c *Client) initialize(ctx context.Context, s connection, quiet bool) (*schema.CConfig, error) {
	var query schema.Request = &schema.FHelpGetConfig{}
	if quiet {
		query = &schema.FInvokeWithoutUpdates{Query: query}
	}
	req := &schema.FInvokeWithLayer{Layer: 237, Query: &schema.FInitConnection{ApiId: c.options.APIID, DeviceModel: c.options.DeviceModel, SystemVersion: c.options.SystemVersion, AppVersion: c.options.AppVersion, SystemLangCode: c.options.LangCode, LangCode: c.options.LangCode, Query: query}}
	value, err := s.Invoke(ctx, req)
	if err != nil {
		return nil, err
	}
	config, ok := value.(*schema.CConfig)
	if !ok {
		return nil, errors.New("telegram: invalid configuration response")
	}
	return config, nil
}
func (c *Client) rememberDCs(config *schema.CConfig) {
	for _, item := range config.DcOptions {
		dc, ok := item.(*schema.CDcOption)
		if !ok || dc.Ipv6 || dc.MediaOnly || dc.TcpoOnly || dc.Cdn || dc.Secret != nil || dc.Port < 1 || dc.Port > 65535 {
			continue
		}
		if net.ParseIP(dc.IpAddress) == nil {
			continue
		}
		if _, exists := c.addresses[int(dc.Id)]; !exists {
			c.addresses[int(dc.Id)] = net.JoinHostPort(dc.IpAddress, strconv.Itoa(int(dc.Port)))
		}
	}
}
func (c *Client) dialInitialized(ctx context.Context, dc int, auth *mtproto.AuthState, quiet bool) (connection, *schema.CConfig, error) {
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(c.ctx, cancel)
	defer func() { stop(); cancel() }()
	c.mu.Lock()
	address := c.addresses[dc]
	c.mu.Unlock()
	session, err := c.dial(ctx, mtproto.Options{DC: dc, Test: c.options.Test, Address: address, Auth: auth})
	if err != nil {
		return nil, nil, err
	}
	config, err := c.initialize(ctx, session, quiet)
	if err != nil {
		session.Close()
		return nil, nil, err
	}
	return session, config, nil
}
func alive(s connection) bool {
	if s == nil {
		return false
	}
	select {
	case <-s.Done():
		return false
	default:
		return true
	}
}
func (c *Client) ensure(ctx context.Context) (connection, error) {
	select {
	case c.connectLock <- struct{}{}:
		defer func() { <-c.connectLock }()
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-c.ctx.Done():
		return nil, mtproto.ErrClosed
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil, mtproto.ErrClosed
	}
	if c.loggingOut {
		c.mu.Unlock()
		return nil, errors.New("telegram: logout in progress")
	}
	old := c.session
	if alive(old) {
		c.mu.Unlock()
		return old, nil
	}
	dc := c.dc
	state := c.auth
	if old != nil {
		snapshot := old.Auth()
		state = &snapshot
		c.auth = state
	}
	c.mu.Unlock()
	next, config, err := c.dialInitialized(ctx, dc, state, false)
	if err != nil {
		return nil, err
	}
	newState := next.Auth()
	if c.options.AuthFile != "" {
		if err = mtproto.SaveAuthState(c.options.AuthFile, newState); err != nil {
			next.Close()
			return nil, err
		}
	}
	c.mu.Lock()
	if c.closed || c.loggingOut {
		c.mu.Unlock()
		next.Close()
		return nil, mtproto.ErrClosed
	}
	c.session = next
	c.auth = &newState
	c.rememberDCs(config)
	c.mu.Unlock()
	return next, nil
}
func (c *Client) watch(initial connection) {
	defer close(c.done)
	defer close(c.updates)
	current := initial
	hadConnection := true
	delay := 250 * time.Millisecond
	emit := func(update schema.TUpdates) bool {
		select {
		case c.updates <- update:
			return true
		case <-c.ctx.Done():
			return false
		}
	}
	for {
		if c.ctx.Err() != nil {
			return
		}
		if current == nil {
			if hadConnection {
				select {
				case <-c.ctx.Done():
					return
				case <-time.After(delay):
				}
			}
			ctx, cancel := context.WithTimeout(c.ctx, 30*time.Second)
			next, err := c.ensure(ctx)
			cancel()
			if err != nil {
				if delay < 10*time.Second {
					delay *= 2
				}
				continue
			}
			delay = 250 * time.Millisecond
			if hadConnection {
				c.mu.Lock()
				authorized := c.authorized
				c.mu.Unlock()
				if authorized && !emit(&schema.CUpdatesTooLong{}) {
					return
				}
			}
			current = next
			hadConnection = true
		}
		select {
		case <-c.ctx.Done():
			return
		case update, ok := <-current.Updates():
			if !ok {
				current = nil
				continue
			}
			if !emit(update) {
				return
			}
		case update := <-c.results:
			if !emit(update) {
				return
			}
		case <-c.gaps:
			if !emit(&schema.CUpdatesTooLong{}) {
				return
			}
		}
	}
}

func (c *Client) keepalive() {
	defer close(c.keepaliveDone)
	ticker := time.NewTicker(c.options.PingInterval)
	defer ticker.Stop()
	disconnect := 2*int64(c.options.PingInterval/time.Second) + int64(c.options.PingTimeout/time.Second)
	if disconnect < 60 {
		disconnect = 60
	}
	if disconnect > 86400 {
		disconnect = 86400
	}
	for {
		select {
		case <-c.ctx.Done():
			return
		case <-ticker.C:
			c.mu.Lock()
			session := c.session
			c.mu.Unlock()
			if !alive(session) {
				continue
			}
			var id [8]byte
			if _, err := rand.Read(id[:]); err != nil {
				session.Close()
				continue
			}
			ctx, cancel := context.WithTimeout(c.ctx, c.options.PingTimeout)
			_, err := session.Invoke(ctx, &schema.FPingDelayDisconnect{PingId: int64(binary.LittleEndian.Uint64(id[:])), DisconnectDelay: int32(disconnect)})
			cancel()
			if err != nil && c.ctx.Err() == nil {
				session.Close()
			}
		}
	}
}

// Invoke sends a request and handles explicit Telegram DC migration responses.
// Lost responses are returned as *mtproto.DeliveryError without replaying them.
func (c *Client) Invoke(ctx context.Context, request schema.Request) (any, error) {
	for attempt := 0; attempt < 4; attempt++ {
		session, err := c.ensure(ctx)
		if err != nil {
			return nil, err
		}
		value, err := session.Invoke(ctx, request)
		if err == nil {
			c.recordAuthorization(value)
			update, isUpdate := value.(schema.TUpdates)
			if invited, ok := value.(*schema.CMessagesInvitedUsers); ok && invited != nil && invited.Updates != nil {
				update, isUpdate = invited.Updates, true
			}
			if isUpdate {
				// Prefer delivering an already received result even if the caller's
				// context was cancelled just after the server replied.
				select {
				case c.results <- update:
				default:
					select {
					case c.results <- update:
					case <-c.ctx.Done():
					case <-ctx.Done():
						// Coalesce recovery signals while the consumer is behind.
						select {
						case c.gaps <- struct{}{}:
						default:
						}
					}
				}
			}
			return value, nil
		}
		dc, kind, ok := migration(err)
		if !ok {
			var unknown *mtproto.DeliveryError
			if errors.As(err, &unknown) {
				return nil, err
			}
			if errors.Is(err, mtproto.ErrClosed) && !alive(session) && ctx.Err() == nil {
				continue
			}
			return nil, err
		}
		if kind == "FILE" {
			return c.invokeFileDC(ctx, dc, request)
		}
		if err = c.migrate(ctx, session, dc); err != nil {
			return nil, err
		}
	}
	return nil, errors.New("telegram: migration retry limit exceeded")
}
func migration(err error) (int, string, bool) {
	var rpcErr *schema.RPCError
	if !errors.As(err, &rpcErr) || rpcErr.Code != 303 {
		return 0, "", false
	}
	parts := strings.Split(rpcErr.Message, "_")
	if len(parts) != 3 || parts[1] != "MIGRATE" {
		return 0, "", false
	}
	switch parts[0] {
	case "PHONE", "NETWORK", "USER", "FILE":
	default:
		return 0, "", false
	}
	dc, convErr := strconv.Atoi(parts[2])
	if convErr != nil || dc < 1 || dc > 1000 {
		return 0, "", false
	}
	return dc, parts[0], true
}
func (c *Client) recordAuthorization(value any) {
	switch v := value.(type) {
	case *schema.CAuthAuthorization:
		c.mu.Lock()
		c.authorized = true
		c.mu.Unlock()
	case *schema.CAuthSentCodeSuccess:
		if _, ok := v.Authorization.(*schema.CAuthAuthorization); ok {
			c.mu.Lock()
			c.authorized = true
			c.mu.Unlock()
		}
	}
}
func (c *Client) transfer(ctx context.Context, from, to connection, dc int, quiet bool) error {
	value, err := from.Invoke(ctx, &schema.FAuthExportAuthorization{DcId: int32(dc)})
	if err != nil {
		return err
	}
	exported, ok := value.(*schema.CAuthExportedAuthorization)
	if !ok {
		return errors.New("telegram: invalid exported authorization")
	}
	var request schema.Request = &schema.FAuthImportAuthorization{Id: exported.Id, Bytes: exported.Bytes}
	if quiet {
		request = &schema.FInvokeWithoutUpdates{Query: request}
	}
	value, err = to.Invoke(ctx, request)
	if err != nil {
		return err
	}
	if _, ok = value.(*schema.CAuthAuthorization); !ok {
		return errors.New("telegram: invalid imported authorization")
	}
	return nil
}
func (c *Client) migrate(ctx context.Context, from connection, dc int) error {
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(c.ctx, cancel)
	defer func() { stop(); cancel() }()
	select {
	case c.connectLock <- struct{}{}:
		defer func() { <-c.connectLock }()
	case <-ctx.Done():
		return ctx.Err()
	case <-c.ctx.Done():
		return mtproto.ErrClosed
	}
	c.mu.Lock()
	if c.closed || c.loggingOut {
		c.mu.Unlock()
		return mtproto.ErrClosed
	}
	if c.session != from {
		c.mu.Unlock()
		return nil
	}
	if c.dc == dc {
		c.mu.Unlock()
		return fmt.Errorf("telegram: repeated migration to DC %d", dc)
	}
	authorized := c.authorized
	c.mu.Unlock()
	next, config, err := c.dialInitialized(ctx, dc, nil, false)
	if err != nil {
		return err
	}
	if authorized {
		if err = c.transfer(ctx, from, next, dc, false); err != nil {
			next.Close()
			return err
		}
	}
	state := next.Auth()
	if c.options.AuthFile != "" {
		if err = mtproto.SaveAuthState(c.options.AuthFile, state); err != nil {
			next.Close()
			return err
		}
	}
	c.mu.Lock()
	if c.closed || c.loggingOut {
		c.mu.Unlock()
		next.Close()
		return mtproto.ErrClosed
	}
	c.dc = dc
	c.session = next
	c.auth = &state
	c.rememberDCs(config)
	c.mu.Unlock()
	return from.Close()
}
func (c *Client) mediaSession(ctx context.Context, dc int) (connection, error) {
	select {
	case c.connectLock <- struct{}{}:
		defer func() { <-c.connectLock }()
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-c.ctx.Done():
		return nil, mtproto.ErrClosed
	}
	c.mu.Lock()
	if c.closed || c.loggingOut {
		c.mu.Unlock()
		return nil, mtproto.ErrClosed
	}
	home := c.session
	authorized := c.authorized
	entry := c.media[dc]
	c.mu.Unlock()
	if !alive(home) {
		return nil, mtproto.ErrClosed
	}
	if alive(entry.session) {
		if authorized && !entry.authorized {
			if err := c.transfer(ctx, home, entry.session, dc, true); err != nil {
				return nil, err
			}
			entry.authorized = true
			c.mu.Lock()
			if c.closed || c.loggingOut {
				c.mu.Unlock()
				entry.session.Close()
				return nil, mtproto.ErrClosed
			}
			c.media[dc] = entry
			c.mu.Unlock()
		}
		return entry.session, nil
	}
	next, config, err := c.dialInitialized(ctx, dc, nil, true)
	if err != nil {
		return nil, err
	}
	if authorized {
		if err = c.transfer(ctx, home, next, dc, true); err != nil {
			next.Close()
			return nil, err
		}
	}
	c.mu.Lock()
	if c.closed || c.loggingOut {
		c.mu.Unlock()
		next.Close()
		return nil, mtproto.ErrClosed
	}
	c.media[dc] = mediaConnection{session: next, authorized: authorized}
	c.rememberDCs(config)
	c.mu.Unlock()
	return next, nil
}
func (c *Client) invokeFileDC(ctx context.Context, dc int, request schema.Request) (any, error) {
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(c.ctx, cancel)
	defer func() { stop(); cancel() }()
	for attempt := 0; attempt < 4; attempt++ {
		session, err := c.mediaSession(ctx, dc)
		if err != nil {
			if errors.Is(err, mtproto.ErrClosed) && c.ctx.Err() == nil {
				if _, retryErr := c.ensure(ctx); retryErr == nil {
					continue
				}
			}
			return nil, err
		}
		value, err := session.Invoke(ctx, &schema.FInvokeWithoutUpdates{Query: request})
		if err == nil {
			return value, nil
		}
		var unknown *mtproto.DeliveryError
		if errors.As(err, &unknown) {
			return nil, err
		}
		next, kind, migrate := migration(err)
		if migrate && kind == "FILE" && next != dc {
			dc = next
			continue
		}
		if errors.Is(err, mtproto.ErrClosed) && !alive(session) && ctx.Err() == nil {
			continue
		}
		return nil, err
	}
	return nil, errors.New("telegram: file migration retry limit exceeded")
}

// Close stops reconnection, closes the active session, and persists its key.
func (c *Client) Close() error {
	c.mu.Lock()
	if c.closed {
		done := c.closeDone
		c.mu.Unlock()
		<-done
		c.mu.Lock()
		err := c.closeErr
		c.mu.Unlock()
		return err
	}
	c.closed = true
	session := c.session
	media := c.media
	c.media = make(map[int]mediaConnection)
	c.cancel()
	c.mu.Unlock()
	if session != nil {
		session.Close()
	}
	for _, entry := range media {
		entry.session.Close()
	}
	c.connectLock <- struct{}{}
	c.mu.Lock()
	shouldSave := !c.loggingOut && c.session == session && session != nil
	c.mu.Unlock()
	var err error
	if shouldSave && c.options.AuthFile != "" {
		err = mtproto.SaveAuthState(c.options.AuthFile, session.Auth())
	}
	<-c.connectLock
	<-c.done
	<-c.keepaliveDone
	c.mu.Lock()
	c.closeErr = err
	close(c.closeDone)
	c.mu.Unlock()
	return err
}
