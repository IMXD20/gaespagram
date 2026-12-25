package mtproto

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	"github.com/IMXD20/gaespagram/schema"
	"github.com/IMXD20/gaespagram/tl"
)

var ErrClosed = errors.New("mtproto: session closed")

// ErrUpdateOverflow indicates the consumer could not keep up with incoming updates.
var ErrUpdateOverflow = errors.New("mtproto: update buffer full")

// DeliveryError means a request may have reached Telegram, but its result was
// not received. Retrying a mutating request can repeat its effects.
type DeliveryError struct{ Cause error }

func (e *DeliveryError) Error() string { return "mtproto: request outcome unknown: " + e.Cause.Error() }
func (e *DeliveryError) Unwrap() error { return e.Cause }

// Options selects a data center and optionally supplies a previously saved key.
type Options struct {
	DC      int
	Test    bool
	Address string
	Auth    *AuthState
}

var productionDCs = map[int]string{1: "149.154.175.50:443", 2: "149.154.167.51:443", 3: "149.154.175.100:443", 4: "149.154.167.91:443", 5: "149.154.171.5:443"}
var testDCs = map[int]string{1: "149.154.175.10:443", 2: "149.154.167.40:443", 3: "149.154.175.117:443"}

type response struct {
	value any
	err   error
}
type pendingCall struct {
	seq     int32
	request schema.Request
	reply   chan response
}
type badSaltError struct{}

func (badSaltError) Error() string { return "mtproto: server salt changed" }

// BadMessageError reports a server rejection of an outgoing message.
type BadMessageError struct {
	MessageID int64
	Code      int32
}

func (e *BadMessageError) Error() string {
	return fmt.Sprintf("mtproto: message %d rejected with code %d", e.MessageID, e.Code)
}

// Session owns a single MTProto connection and supports concurrent requests.
type Session struct {
	conn          *abridgedConn
	key           [256]byte
	sessionID     int64
	dc            int
	test          bool
	sendLock      chan struct{}
	sendBuffer    []byte // protected by sendLock
	uploadBuffers sync.Pool
	mu            sync.Mutex
	salt          int64
	clock         messageClock
	sequence      int32
	pending       map[int64]*pendingCall
	sent          map[int64]int32
	sentOrder     []int64
	received      map[int64]struct{}
	receivedOrder []int64
	closed        chan struct{}
	acks          chan int64
	updates       chan schema.TUpdates
	closeOnce     sync.Once
	closeErr      error
}

// Dial opens a TCP transport and creates an authorization key if necessary.
// AuthState can be saved by the caller and supplied again on a later connection.
func Dial(ctx context.Context, opt Options) (*Session, error) {
	if opt.DC == 0 {
		opt.DC = 2
	}
	if opt.DC < 1 || opt.DC > 1000 {
		return nil, errors.New("mtproto: invalid data center")
	}
	address := opt.Address
	if address == "" {
		if opt.Test {
			address = testDCs[opt.DC]
		} else {
			address = productionDCs[opt.DC]
		}
		if address == "" {
			return nil, errors.New("mtproto: unknown data center address")
		}
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, err
	}
	netConn := conn
	cancelFinished := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { netConn.Close(); close(cancelFinished) })
	defer func() {
		if conn != nil {
			conn.Close()
		}
		stop()
	}()
	if deadline, ok := ctx.Deadline(); ok {
		conn.SetDeadline(deadline)
	}
	transport, err := newAbridgedConn(conn)
	if err != nil {
		return nil, err
	}
	var auth AuthState
	clock := messageClock{}
	if opt.Auth == nil {
		auth, err = createAuth(ctx, transport, int32(opt.DC), opt.Test, &clock)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, err
		}
	} else {
		auth = *opt.Auth
		clock.offset = auth.TimeOffset
		if auth.DC != 0 && (auth.DC != opt.DC || auth.Test != opt.Test) {
			return nil, errors.New("mtproto: authorization key belongs to another data center")
		}
		var empty [256]byte
		if auth.Key == empty {
			return nil, errors.New("mtproto: empty authorization key")
		}
	}
	clock.last = 0
	var sidBytes [8]byte
	if _, err = io.ReadFull(rand.Reader, sidBytes[:]); err != nil {
		return nil, err
	}
	if !stop() {
		<-cancelFinished
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err = conn.SetDeadline(time.Time{}); err != nil {
		return nil, err
	}
	s := &Session{conn: transport, key: auth.Key, dc: opt.DC, test: opt.Test, sessionID: int64(binary.LittleEndian.Uint64(sidBytes[:])), salt: auth.Salt, clock: clock, pending: make(map[int64]*pendingCall), sent: make(map[int64]int32), received: make(map[int64]struct{}), closed: make(chan struct{}), sendLock: make(chan struct{}, 1), acks: make(chan int64, 1024), updates: make(chan schema.TUpdates, 128)}
	conn = nil
	go s.readLoop()
	go s.ackLoop()
	return s, nil
}

// Auth returns a snapshot suitable for persistence by the caller.
func (s *Session) Auth() AuthState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return AuthState{DC: s.dc, Test: s.test, Key: s.key, Salt: s.salt, TimeOffset: s.clock.offset}
}

// Updates returns unsolicited updates in arrival order. The stream closes when
// the connection's read loop exits. A full buffer closes the session so the
// caller can recover the gap using Telegram's difference API.
func (s *Session) Updates() <-chan schema.TUpdates { return s.updates }

// Done is closed when the session terminates.
func (s *Session) Done() <-chan struct{} { return s.closed }

// Err returns the reason the session ended, or nil while it remains open.
func (s *Session) Err() error { s.mu.Lock(); defer s.mu.Unlock(); return s.closeErr }

// Close closes the connection and releases all waiting calls.
func (s *Session) Close() error { s.shutdown(ErrClosed); return nil }
func (s *Session) shutdown(err error) {
	s.closeOnce.Do(func() {
		s.conn.conn.Close()
		s.mu.Lock()
		s.closeErr = err
		for id, call := range s.pending {
			delete(s.pending, id)
			call.reply <- response{err: &DeliveryError{Cause: err}}
		}
		close(s.closed)
		s.mu.Unlock()
	})
}
func (s *Session) send(ctx context.Context, body []byte, content bool, call *pendingCall) (int64, error) {
	if len(body) == 0 || len(body)%4 != 0 || len(body) > maxPacketSize-128 {
		return 0, errInvalidMessage
	}
	select {
	case s.sendLock <- struct{}{}:
		defer func() { <-s.sendLock }()
	case <-ctx.Done():
		return 0, ctx.Err()
	case <-s.closed:
		return 0, ErrClosed
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	s.mu.Lock()
	select {
	case <-s.closed:
		err := s.closeErr
		s.mu.Unlock()
		if errors.Is(err, ErrClosed) {
			return 0, ErrClosed
		}
		return 0, fmt.Errorf("%w: %v", ErrClosed, err)
	default:
	}
	id := s.clock.next()
	if s.sequence >= 1<<30 {
		s.mu.Unlock()
		return 0, errors.New("mtproto: session sequence exhausted")
	}
	seq := s.sequence * 2
	if content {
		seq++
		s.sequence++
	}
	salt := s.salt
	if call != nil {
		call.seq = seq
		s.pending[id] = call
	}
	s.sent[id] = seq
	s.sentOrder = append(s.sentOrder, id)
	if len(s.sentOrder) > 1024 {
		delete(s.sent, s.sentOrder[0])
		s.sentOrder = s.sentOrder[1:]
	}
	s.mu.Unlock()
	packet, err := sealInto(s.sendBuffer, s.key, salt, s.sessionID, id, seq, body)
	if cap(packet) <= 1<<20 {
		s.sendBuffer = packet[:0]
	} else {
		s.sendBuffer = nil
	}
	if err == nil {
		deadline := time.Now().Add(30 * time.Second)
		if userDeadline, ok := ctx.Deadline(); ok && userDeadline.Before(deadline) {
			deadline = userDeadline
		}
		if err = s.conn.conn.SetWriteDeadline(deadline); err != nil {
			s.shutdown(err)
			return 0, err
		}
		writeCanceled := make(chan struct{})
		stop := context.AfterFunc(ctx, func() { s.conn.conn.SetWriteDeadline(time.Now()); close(writeCanceled) })
		err = s.conn.WritePacket(packet)
		if !stop() {
			<-writeCanceled
		}
		s.conn.conn.SetWriteDeadline(time.Time{})
	}
	if err != nil {
		s.mu.Lock()
		delete(s.pending, id)
		s.mu.Unlock()
		s.shutdown(err)
		if ctx.Err() != nil {
			return 0, &DeliveryError{Cause: ctx.Err()}
		}
		return 0, &DeliveryError{Cause: err}
	}
	return id, nil
}

// Invoke sends a method and returns its typed decoded result. Context cancellation
// stops waiting for the result; it does not cancel work already sent to Telegram.
func (s *Session) Invoke(ctx context.Context, request schema.Request) (any, error) {
	if tl.IsNilObject(request) {
		return nil, errors.New("mtproto: nil request")
	}
	var initial []byte
	var uploadSize int
	switch r := request.(type) {
	case *schema.FUploadSaveBigFilePart:
		uploadSize = len(r.Bytes)
	case *schema.FUploadSaveFilePart:
		uploadSize = len(r.Bytes)
	}
	if uploadSize > 0 && uploadSize <= 512<<10 {
		if pooled := s.uploadBuffers.Get(); pooled != nil {
			initial = pooled.([]byte)[:0]
		}
		if cap(initial) < uploadSize+64 {
			initial = make([]byte, 0, uploadSize+64)
		}
	}
	body, err := tl.Marshal(initial, request)
	if err != nil {
		return nil, err
	}
	if initial != nil {
		defer func() { s.uploadBuffers.Put(body[:0]) }()
	}
	for attempt := 0; attempt < 3; attempt++ {
		call := &pendingCall{request: request, reply: make(chan response, 1)}
		id, err := s.send(ctx, body, true, call)
		if err != nil {
			return nil, err
		}
		select {
		case r := <-call.reply:
			var saltErr badSaltError
			if errors.As(r.err, &saltErr) {
				continue
			}
			return r.value, r.err
		case <-ctx.Done():
			s.mu.Lock()
			delete(s.pending, id)
			s.mu.Unlock()
			return nil, &DeliveryError{Cause: ctx.Err()}
		}
	}
	return nil, errors.New("mtproto: server salt retry limit exceeded")
}
func (s *Session) deliver(id int64, value any, err error) {
	s.mu.Lock()
	call := s.pending[id]
	if call != nil {
		delete(s.pending, id)
	}
	s.mu.Unlock()
	if call != nil {
		call.reply <- response{value: value, err: err}
	}
}
func (s *Session) readLoop() {
	if s.updates != nil {
		defer close(s.updates)
	}
	var receiveBuffer []byte
	for {
		packet, err := s.conn.readPacketInto(receiveBuffer)
		if err != nil {
			s.shutdown(err)
			return
		}
		msg, err := openPacket(s.key, s.sessionID, packet)
		if err != nil {
			s.shutdown(err)
			return
		}
		// Only a marked direct file response is copied into caller-owned storage.
		// All other decoded values may retain slices of the packet.
		reusable := false
		if len(msg.body) >= 12 && binary.LittleEndian.Uint32(msg.body) == 0xf35c6d01 {
			requestID := int64(binary.LittleEndian.Uint64(msg.body[4:12]))
			s.mu.Lock()
			call := s.pending[requestID]
			if call != nil {
				_, reusable = downloadBuffer(call.request)
			}
			s.mu.Unlock()
		}
		if reusable {
			receiveBuffer = packet[:0]
		} else if cap(packet) >= 512<<10 && len(msg.body) <= 64<<10 {
			// Keep a large transfer buffer across small unrelated messages.
			// Decoded values may retain the body, so detach it first.
			msg.body = append([]byte(nil), msg.body...)
			receiveBuffer = packet[:0]
		} else {
			receiveBuffer = nil
		}
		if err = s.process(msg, 0, 0); err != nil {
			s.shutdown(err)
			return
		}
	}
}
func (s *Session) acceptID(id int64) bool {
	if id&1 != 1 {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.received[id]; exists {
		return false
	}
	if len(s.receivedOrder) >= 1024 {
		minimum := s.receivedOrder[0]
		for _, v := range s.receivedOrder {
			if uint64(v) < uint64(minimum) {
				minimum = v
			}
		}
		if uint64(id) < uint64(minimum) {
			return false
		}
	}
	s.received[id] = struct{}{}
	s.receivedOrder = append(s.receivedOrder, id)
	if len(s.receivedOrder) > 1024 {
		minimum, index := s.receivedOrder[0], 0
		for i, v := range s.receivedOrder {
			if uint64(v) < uint64(minimum) {
				minimum, index = v, i
			}
		}
		delete(s.received, minimum)
		s.receivedOrder = append(s.receivedOrder[:index], s.receivedOrder[index+1:]...)
	}
	return true
}

// downloadBuffer unwraps the optional no-updates envelope used on media DCs.
func downloadBuffer(request schema.Request) ([]byte, bool) {
	if wrapper, ok := request.(*schema.FInvokeWithoutUpdates); ok {
		request = wrapper.Query
	}
	if target, ok := request.(interface{ DownloadBuffer() []byte }); ok {
		return target.DownloadBuffer(), true
	}
	return nil, false
}

func (s *Session) process(msg encryptedMessage, outerID int64, depth int) (resultErr error) {
	if depth > 1 || msg.seq < 0 || msg.msgID&1 != 1 || (outerID != 0 && msg.msgID >= outerID) {
		return errors.New("mtproto: invalid message ID or sequence")
	}
	if len(msg.body) < 4 {
		return errInvalidMessage
	}
	id := binary.LittleEndian.Uint32(msg.body)
	s.mu.Lock()
	now := time.Now().Add(s.clock.offset).Unix()
	s.mu.Unlock()
	serverTime := int64(uint64(msg.msgID) >> 32)
	if serverTime < now-300 || serverTime > now+30 {
		// A correlated service notification can report a clock error.
		if id != 0xa7eff811 && id != 0xedab447b {
			return errors.New("mtproto: message ID outside time window")
		}
		value, err := schema.Unmarshal(msg.body)
		if err != nil {
			return err
		}
		var sentID int64
		var sentSeq int32
		switch v := value.(type) {
		case *schema.CBadMsgNotification:
			sentID, sentSeq = v.BadMsgId, v.BadMsgSeqno
		case *schema.CBadServerSalt:
			sentID, sentSeq = v.BadMsgId, v.BadMsgSeqno
		default:
			return errInvalidMessage
		}
		s.mu.Lock()
		seq, known := s.sent[sentID]
		s.mu.Unlock()
		if !known || seq != sentSeq {
			return errors.New("mtproto: uncorrelated time notification")
		}
	}
	if !s.acceptID(msg.msgID) {
		if msg.seq&1 == 1 {
			select {
			case s.acks <- msg.msgID:
			case <-s.closed:
				return ErrClosed
			}
		}
		return nil
	}
	// gzip_packed may wrap an update or a complete RPC result.
	for layers := 0; id == 0x3072cfa1; layers++ {
		if layers >= 16 {
			return errInvalidMessage
		}
		decoder := &tl.Decoder{Data: msg.body}
		decoder.Int()
		packed := decoder.Bytes()
		if decoder.Err != nil || decoder.Offset != len(decoder.Data) {
			return errInvalidMessage
		}
		reader, err := gzip.NewReader(bytes.NewReader(packed))
		if err != nil {
			return fmt.Errorf("mtproto: invalid packed message: %w", err)
		}
		uncompressed, readErr := io.ReadAll(io.LimitReader(reader, 64<<20+1))
		closeErr := reader.Close()
		if readErr != nil || closeErr != nil || len(uncompressed) > 64<<20 || len(uncompressed) < 4 {
			return errInvalidMessage
		}
		msg.body = uncompressed
		id = binary.LittleEndian.Uint32(msg.body)
	}
	if id == 0x73f1f8dc {
		d := &tl.Decoder{Data: msg.body}
		d.Int()
		count := d.Int()
		if d.Err != nil || count < 0 || count > 1024 {
			return errInvalidMessage
		}
		for i := int32(0); i < count; i++ {
			nested := encryptedMessage{msgID: d.Long(), seq: d.Int()}
			n := d.Int()
			if n <= 0 || n%4 != 0 {
				return errInvalidMessage
			}
			nested.body = d.Take(int(n))
			if d.Err != nil {
				return errInvalidMessage
			}
			if err := s.process(nested, msg.msgID, depth+1); err != nil {
				return err
			}
		}
		if d.Err != nil || d.Offset != len(d.Data) {
			return errInvalidMessage
		}
		return nil
	}
	if msg.seq&1 == 1 {
		defer func() {
			if resultErr != nil {
				return
			}
			select {
			case s.acks <- msg.msgID:
			case <-s.closed:
				resultErr = ErrClosed
			}
		}()
	}
	switch id {
	case 0xf35c6d01:
		requestID, err := schema.RPCResultID(msg.body)
		if err != nil {
			return err
		}
		s.mu.Lock()
		call := s.pending[requestID]
		s.mu.Unlock()
		if call == nil {
			return nil
		}
		_, value, err := schema.DecodeRPCResult(call.request, msg.body)
		var rpcErr *schema.RPCError
		if err != nil && !errors.As(err, &rpcErr) {
			return err
		}
		if target, ok := downloadBuffer(call.request); ok && err == nil {
			if part, ok := value.(*schema.CUploadFile); ok && part != nil && len(part.Bytes) <= len(target) {
				n := copy(target, part.Bytes)
				part.Bytes = target[:n]
			}
		}
		s.deliver(requestID, value, err)
		return nil
	case 0x347773c5:
		value, err := schema.Unmarshal(msg.body)
		if err != nil {
			return err
		}
		pong := value.(*schema.CPong)
		s.mu.Lock()
		call := s.pending[pong.MsgId]
		s.mu.Unlock()
		if call == nil {
			return nil
		}
		switch req := call.request.(type) {
		case *schema.FPing:
			if req.PingId != pong.PingId {
				return errInvalidMessage
			}
		case *schema.FPingDelayDisconnect:
			if req.PingId != pong.PingId {
				return errInvalidMessage
			}
		default:
			return errInvalidMessage
		}
		s.deliver(pong.MsgId, pong, nil)
		return nil
	case 0xedab447b:
		value, err := schema.Unmarshal(msg.body)
		if err != nil {
			return err
		}
		bad := value.(*schema.CBadServerSalt)
		s.mu.Lock()
		sentSeq, known := s.sent[bad.BadMsgId]
		known = known && sentSeq == bad.BadMsgSeqno && bad.ErrorCode == 48
		if known {
			s.salt = bad.NewServerSalt
		}
		s.mu.Unlock()
		if known {
			s.deliver(bad.BadMsgId, nil, badSaltError{})
		}
		return nil
	case 0xa7eff811:
		value, err := schema.Unmarshal(msg.body)
		if err != nil {
			return err
		}
		bad := value.(*schema.CBadMsgNotification)
		s.mu.Lock()
		sentSeq, known := s.sent[bad.BadMsgId]
		s.mu.Unlock()
		if known && sentSeq == bad.BadMsgSeqno {
			s.deliver(bad.BadMsgId, nil, &BadMessageError{MessageID: bad.BadMsgId, Code: bad.ErrorCode})
		}
		return nil
	case 0x9ec20908:
		value, err := schema.Unmarshal(msg.body)
		if err != nil {
			return err
		}
		started := value.(*schema.CNewSessionCreated)
		s.mu.Lock()
		_, known := s.sent[started.FirstMsgId]
		if known {
			s.salt = started.ServerSalt
		}
		s.mu.Unlock()
		if known {
			select {
			case s.updates <- &schema.CUpdatesTooLong{}:
			case <-s.closed:
				return ErrClosed
			default:
				return ErrUpdateOverflow
			}
		}
		return nil
	default:
		value, err := schema.Unmarshal(msg.body)
		if err != nil {
			return err
		}
		update, ok := value.(schema.TUpdates)
		if !ok {
			return nil
		}
		select {
		case s.updates <- update:
			return nil
		case <-s.closed:
			return ErrClosed
		default:
			return ErrUpdateOverflow
		}
	}
}

// ackLoop keeps writes off the reader so a blocked send cannot stop responses.
func (s *Session) ackLoop() {
	for {
		select {
		case id := <-s.acks:
			ack, err := tl.Marshal(nil, &schema.CMsgsAck{MsgIds: []int64{id}})
			if err == nil {
				_, err = s.send(context.Background(), ack, false, nil)
			}
			if err != nil {
				s.shutdown(err)
				return
			}
		case <-s.closed:
			return
		}
	}
}
