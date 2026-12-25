package mtproto

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/IMXD20/gaespagram/schema"
	"github.com/IMXD20/gaespagram/tl"
)

func TestIGEVector(t *testing.T) {
	key, iv, plain := make([]byte, 32), make([]byte, 32), make([]byte, 64)
	for i := range key {
		key[i] = byte(i)
		iv[i] = byte(i + 32)
	}
	for i := range plain {
		plain[i] = byte(i + 64)
	}
	want, _ := hex.DecodeString("b6b23cb46d2f43de2c67fc9a3a9e35104fad6ed15177969c1cebc616bcfa482cb220e4d159bedfd570df191a805e9d9d13b6d62f0ea1e40541bd31ebe72f51c6")
	encrypted, err := ige(plain, key, iv, true)
	if err != nil || !bytes.Equal(encrypted, want) {
		t.Fatalf("IGE encrypt %x: %v", encrypted, err)
	}
	decoded, err := ige(encrypted, key, iv, false)
	if err != nil || !bytes.Equal(decoded, plain) {
		t.Fatalf("IGE decrypt %x: %v", decoded, err)
	}
	inPlace := append([]byte(nil), plain...)
	if err := igeInto(inPlace, inPlace, key, iv, true); err != nil || !bytes.Equal(inPlace, want) {
		t.Fatalf("in-place IGE encrypt %x: %v", inPlace, err)
	}
	if err := igeInto(inPlace, inPlace, key, iv, false); err != nil || !bytes.Equal(inPlace, plain) {
		t.Fatalf("in-place IGE decrypt %x: %v", inPlace, err)
	}
	if _, err = ige(plain[:3], key, iv, true); err == nil {
		t.Fatal("accepted unaligned plaintext")
	}
}
func TestRSAPaddingRoundTrip(t *testing.T) {
	private, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("tl payload")
	encrypted, err := rsaPad(data, private.N)
	if err != nil {
		t.Fatal(err)
	}
	block := new(big.Int).Exp(new(big.Int).SetBytes(encrypted), private.D, private.N).FillBytes(make([]byte, 256))
	digest := sha256.Sum256(block[32:])
	key := make([]byte, 32)
	for i := range key {
		key[i] = block[i] ^ digest[i]
	}
	inner, err := ige(block[32:], key, make([]byte, 32), false)
	if err != nil {
		t.Fatal(err)
	}
	padded := make([]byte, 192)
	for i := range padded {
		padded[i] = inner[191-i]
	}
	hash := sha256.New()
	hash.Write(key)
	hash.Write(padded)
	if !bytes.Equal(inner[192:], hash.Sum(nil)) || !bytes.Equal(padded[:len(data)], data) {
		t.Fatal("RSA_PAD output did not verify")
	}
}
func TestAbridgedFraming(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	done := make(chan error, 1)
	go func() {
		var marker [1]byte
		if _, err := io.ReadFull(server, marker[:]); err != nil {
			done <- err
			return
		}
		if marker[0] != 0xef {
			done <- errors.New("wrong marker")
			return
		}
		wire := &abridgedConn{conn: server}
		for _, n := range []int{4, 508, 4096} {
			p, err := wire.ReadPacket()
			if err != nil {
				done <- err
				return
			}
			if len(p) != n {
				done <- errors.New("wrong length")
				return
			}
		}
		done <- nil
	}()
	wire, err := newAbridgedConn(client)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{4, 508, 4096} {
		if err = wire.WritePacket(make([]byte, n)); err != nil {
			t.Fatal(err)
		}
	}
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	if err = wire.WritePacket([]byte{1, 2, 3}); err == nil {
		t.Fatal("accepted unaligned packet")
	}
}
func serverPacket(t *testing.T, key [256]byte, sessionID, msgID int64, seq int32, body []byte) []byte {
	t.Helper()
	padding := 12 + (16-(32+len(body)+12)%16)%16
	plain := make([]byte, 32+len(body)+padding)
	binary.LittleEndian.PutUint64(plain[8:], uint64(sessionID))
	binary.LittleEndian.PutUint64(plain[16:], uint64(msgID))
	binary.LittleEndian.PutUint32(plain[24:], uint32(seq))
	binary.LittleEndian.PutUint32(plain[28:], uint32(len(body)))
	copy(plain[32:], body)
	hash := sha256.New()
	hash.Write(key[96:128])
	hash.Write(plain)
	msgKey := hash.Sum(nil)[8:24]
	aesKey, iv := deriveAES(key, msgKey, 8)
	encrypted, err := ige(plain, aesKey[:], iv[:], true)
	if err != nil {
		t.Fatal(err)
	}
	id := authKeyID(key)
	packet := append(append([]byte{}, id[:]...), msgKey...)
	return append(packet, encrypted...)
}
func readClientPacket(key [256]byte, packet []byte) (int64, int32, int64, []byte, error) {
	if len(packet) < 40 {
		return 0, 0, 0, nil, errInvalidMessage
	}
	aesKey, iv := deriveAES(key, packet[8:24], 0)
	plain, err := ige(packet[24:], aesKey[:], iv[:], false)
	if err != nil {
		return 0, 0, 0, nil, err
	}
	hash := sha256.New()
	hash.Write(key[88:120])
	hash.Write(plain)
	if !bytes.Equal(hash.Sum(nil)[8:24], packet[8:24]) {
		return 0, 0, 0, nil, errInvalidMessage
	}
	n := int(binary.LittleEndian.Uint32(plain[28:]))
	if n > len(plain)-32 {
		return 0, 0, 0, nil, errInvalidMessage
	}
	return int64(binary.LittleEndian.Uint64(plain[16:])), int32(binary.LittleEndian.Uint32(plain[24:])), int64(binary.LittleEndian.Uint64(plain)), plain[32 : 32+n], nil
}
func TestEncryptedPacketAuthentication(t *testing.T) {
	var key [256]byte
	for i := range key {
		key[i] = byte(i)
	}
	body, _ := tl.Marshal(nil, &schema.CPong{MsgId: 4, PingId: 5})
	id := (time.Now().Unix() << 32) | 1
	packet := serverPacket(t, key, 7, id, 1, body)
	msg, err := openPacket(key, 7, packet)
	if err != nil || msg.msgID != id || !bytes.Equal(msg.body, body) {
		t.Fatalf("open: %v", err)
	}
	modified := append([]byte(nil), packet...)
	modified[len(modified)-1] ^= 1
	if _, err = openPacket(key, 7, modified); err == nil {
		t.Fatal("accepted modified ciphertext")
	}
	if _, err = openPacket(key, 8, packet); err == nil {
		t.Fatal("accepted wrong session")
	}
}
func testSession() (*Session, *abridgedConn) {
	client, server := net.Pipe()
	var key [256]byte
	for i := range key {
		key[i] = byte(i)
	}
	s := &Session{conn: &abridgedConn{conn: client}, key: key, sessionID: 123, salt: 1, pending: make(map[int64]*pendingCall), sent: make(map[int64]int32), received: make(map[int64]struct{}), closed: make(chan struct{}), sendLock: make(chan struct{}, 1), acks: make(chan int64, 1024), updates: make(chan schema.TUpdates, 128)}
	go s.readLoop()
	go s.ackLoop()
	return s, &abridgedConn{conn: server}
}
func TestConcurrentCallsAndSaltRetry(t *testing.T) {
	s, server := testSession()
	defer s.Close()
	defer server.conn.Close()
	const count = 12
	done := make(chan error, 1)
	go func() {
		clock := messageClock{}
		first := true
		for handled := 0; handled < count; {
			packet, err := server.ReadPacket()
			if err != nil {
				done <- err
				return
			}
			id, seq, salt, body, err := readClientPacket(s.key, packet)
			if err != nil {
				done <- err
				return
			}
			value, err := schema.Unmarshal(body)
			if err != nil {
				done <- err
				return
			}
			ping, ok := value.(*schema.FPing)
			if !ok {
				continue
			}
			var response tl.Object
			if first {
				first = false
				response = &schema.CBadServerSalt{BadMsgId: id, BadMsgSeqno: seq, ErrorCode: 48, NewServerSalt: 42}
			} else {
				if salt != 42 {
					done <- errors.New("retry used stale salt")
					return
				}
				response = &schema.CPong{MsgId: id, PingId: ping.PingId}
				handled++
			}
			wire, err := tl.Marshal(nil, response)
			if err != nil {
				done <- err
				return
			}
			packet = serverPacket(t, s.key, s.sessionID, clock.next()+1, 1, wire)
			if err = server.WritePacket(packet); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	failures := make(chan error, count)
	// Complete the salt correction before sending the rest concurrently.
	if _, err := s.Invoke(ctx, &schema.FPing{PingId: 0}); err != nil {
		t.Fatal(err)
	}
	for i := 1; i < count; i++ {
		wg.Add(1)
		go func(id int64) {
			defer wg.Done()
			v, err := s.Invoke(ctx, &schema.FPing{PingId: id})
			if err != nil {
				failures <- err
				return
			}
			if v.(*schema.CPong).PingId != id {
				failures <- errors.New("wrong ping response")
			}
		}(int64(i))
	}
	wg.Wait()
	close(failures)
	for err := range failures {
		t.Error(err)
	}
	if err := <-done; err != nil {
		t.Error(err)
	}
	if s.Auth().Salt != 42 {
		t.Fatal("server salt not updated")
	}
}
func TestClockAndProofOfWork(t *testing.T) {
	p, q, err := factorPQ(context.Background(), []byte{0x01, 0x43})
	if err != nil || p != 17 || q != 19 {
		t.Fatalf("factor %d %d: %v", p, q, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := factorPQ(ctx, []byte{0x01, 0x43}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
	var c messageClock
	previous := c.next()
	for i := 0; i < 100; i++ {
		id := c.next()
		if id&3 != 0 || uint64(id) <= uint64(previous) {
			t.Fatal("message ID did not increase")
		}
		previous = id
	}
}

func TestContextWhileWriteBlocked(t *testing.T) {
	s, server := testSession()
	defer s.Close()
	defer server.conn.Close()
	firstCtx, firstCancel := context.WithCancel(context.Background())
	firstDone := make(chan error, 1)
	go func() { _, err := s.Invoke(firstCtx, &schema.FPing{PingId: 1}); firstDone <- err }()
	deadline := time.After(2 * time.Second)
	for len(s.sendLock) == 0 {
		select {
		case <-deadline:
			t.Fatal("first write did not start")
		default:
			time.Sleep(time.Millisecond)
		}
	}
	secondCtx, secondCancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer secondCancel()
	_, err := s.Invoke(secondCtx, &schema.FPing{PingId: 2})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("second call: %v", err)
	}
	firstCancel()
	select {
	case err = <-firstDone:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("first call: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("blocked writer did not stop")
	}
}

func TestServerMessageIDs(t *testing.T) {
	s, server := testSession()
	defer s.Close()
	defer server.conn.Close()
	body, _ := tl.Marshal(nil, &schema.CPong{MsgId: 2, PingId: 3})
	current := (time.Now().Unix() << 32) | 1
	msg := encryptedMessage{msgID: current, body: body}
	if err := s.process(msg, 0, 0); err != nil {
		t.Fatal(err)
	}
	if err := s.process(msg, 0, 0); err != nil {
		t.Fatalf("duplicate should be ignored: %v", err)
	}
	msg.msgID = ((time.Now().Unix() - 400) << 32) | 1
	if err := s.process(msg, 0, 0); err == nil {
		t.Fatal("accepted old server message")
	}
	msg.msgID = current + 4
	msg.seq = -1
	if err := s.process(msg, 0, 0); err == nil {
		t.Fatal("accepted negative sequence number")
	}
}

func TestCanceledWaitKeepsSession(t *testing.T) {
	s, server := testSession()
	defer s.Close()
	defer server.conn.Close()
	firstRead := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		if _, err := server.ReadPacket(); err != nil {
			done <- err
			return
		}
		close(firstRead)
		packet, err := server.ReadPacket()
		if err != nil {
			done <- err
			return
		}
		id, _, _, body, err := readClientPacket(s.key, packet)
		if err != nil {
			done <- err
			return
		}
		value, err := schema.Unmarshal(body)
		if err != nil {
			done <- err
			return
		}
		ping := value.(*schema.FPing)
		wire, _ := tl.Marshal(nil, &schema.CPong{MsgId: id, PingId: ping.PingId})
		clock := messageClock{}
		done <- server.WritePacket(serverPacket(t, s.key, s.sessionID, clock.next()+1, 0, wire))
	}()
	ctx, cancel := context.WithCancel(context.Background())
	firstDone := make(chan error, 1)
	go func() { _, err := s.Invoke(ctx, &schema.FPing{PingId: 1}); firstDone <- err }()
	<-firstRead
	cancel()
	if err := <-firstDone; !errors.Is(err, context.Canceled) {
		t.Fatalf("first call: %v", err)
	}
	nextCtx, nextCancel := context.WithTimeout(context.Background(), time.Second)
	defer nextCancel()
	result, err := s.Invoke(nextCtx, &schema.FPing{PingId: 2})
	if err != nil || result.(*schema.CPong).PingId != 2 {
		t.Fatalf("next call %#v: %v", result, err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestMessageContainer(t *testing.T) {
	s := &Session{pending: make(map[int64]*pendingCall), received: make(map[int64]struct{}), sent: make(map[int64]int32), closed: make(chan struct{}), acks: make(chan int64, 2)}
	first := &pendingCall{request: &schema.FPing{PingId: 1}, reply: make(chan response, 1)}
	second := &pendingCall{request: &schema.FPing{PingId: 2}, reply: make(chan response, 1)}
	s.pending[4] = first
	s.pending[8] = second
	base := time.Now().Unix() << 32
	inner1, inner2, outer := base|1, base|5, base|9
	body := tl.AppendInt(nil, 0x73f1f8dc)
	body = tl.AppendInt(body, 2)
	for _, x := range []struct{ messageID, requestID, pingID int64 }{{inner1, 4, 1}, {inner2, 8, 2}} {
		part, _ := tl.Marshal(nil, &schema.CPong{MsgId: x.requestID, PingId: x.pingID})
		body = tl.AppendLong(body, x.messageID)
		body = tl.AppendInt(body, 1)
		body = tl.AppendInt(body, int32(len(part)))
		body = append(body, part...)
	}
	if err := s.process(encryptedMessage{msgID: outer, body: body}, 0, 0); err != nil {
		t.Fatal(err)
	}
	if (<-first.reply).value.(*schema.CPong).PingId != 1 || (<-second.reply).value.(*schema.CPong).PingId != 2 {
		t.Fatal("wrong replies")
	}
	if a, b := <-s.acks, <-s.acks; a != inner1 || b != inner2 {
		t.Fatalf("wrong acks %d %d", a, b)
	}
}

func TestAuthStatePersistence(t *testing.T) {
	var state AuthState
	state.DC = 2
	state.Test = true
	state.Key[0] = 1
	state.Salt = -7
	state.TimeOffset = -5 * time.Second
	path := filepath.Join(t.TempDir(), "state.bin")
	if err := SaveAuthState(path, state); err != nil {
		t.Fatal(err)
	}
	got, err := LoadAuthState(path)
	if err != nil || got != state {
		t.Fatalf("load: %#v %v", got, err)
	}
	state.Salt = 42
	if err = SaveAuthState(path, state); err != nil {
		t.Fatal(err)
	}
	got, err = LoadAuthState(path)
	if err != nil || got != state {
		t.Fatalf("replacement: %#v %v", got, err)
	}
	if err = os.WriteFile(path, []byte("truncated"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = LoadAuthState(path); err == nil {
		t.Fatal("accepted truncated state")
	}
	if err = SaveAuthState(path, AuthState{}); err == nil {
		t.Fatal("accepted empty key")
	}
}

func TestServerKeyFingerprints(t *testing.T) {
	for fingerprint, encoded := range serverKeys {
		modulus, ok := new(big.Int).SetString(encoded, 16)
		if !ok {
			t.Fatal("invalid modulus")
		}
		data, err := tl.AppendBytes(nil, modulus.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		data, err = tl.AppendBytes(data, []byte{1, 0, 1})
		if err != nil {
			t.Fatal(err)
		}
		hash := sha1.Sum(data)
		if binary.LittleEndian.Uint64(hash[12:]) != fingerprint {
			t.Fatalf("fingerprint mismatch: %x", fingerprint)
		}
	}
}

func BenchmarkSeal(b *testing.B) {
	var key [256]byte
	body := make([]byte, 64)
	b.ReportAllocs()
	b.SetBytes(int64(len(body)))
	for i := 0; i < b.N; i++ {
		if _, err := seal(key, 1, 2, int64(i)*4, 1, body); err != nil {
			b.Fatal(err)
		}
	}
}

func TestSessionUpdatesAndOverflow(t *testing.T) {
	s := &Session{received: make(map[int64]struct{}), sent: make(map[int64]int32), closed: make(chan struct{}), acks: make(chan int64, 2), updates: make(chan schema.TUpdates, 1)}
	body, err := tl.Marshal(nil, &schema.CUpdatesTooLong{})
	if err != nil {
		t.Fatal(err)
	}
	id := (time.Now().Unix() << 32) | 1
	if err = s.process(encryptedMessage{msgID: id, seq: 1, body: body}, 0, 0); err != nil {
		t.Fatal(err)
	}
	if _, ok := (<-s.updates).(*schema.CUpdatesTooLong); !ok {
		t.Fatal("wrong update")
	}
	if ack := <-s.acks; ack != id {
		t.Fatalf("ack %d", ack)
	}
	if err = s.process(encryptedMessage{msgID: id + 4, seq: 1, body: body}, 0, 0); err != nil {
		t.Fatal(err)
	}
	if err = s.process(encryptedMessage{msgID: id + 8, seq: 1, body: body}, 0, 0); !errors.Is(err, ErrUpdateOverflow) {
		t.Fatalf("overflow: %v", err)
	}
	if ack := <-s.acks; ack != id+4 {
		t.Fatalf("ack %d", ack)
	}
	select {
	case ack := <-s.acks:
		t.Fatalf("acknowledged dropped update %d", ack)
	default:
	}
}

func TestPackedUpdate(t *testing.T) {
	s := &Session{received: make(map[int64]struct{}), sent: make(map[int64]int32), closed: make(chan struct{}), acks: make(chan int64, 2), updates: make(chan schema.TUpdates, 1)}
	body, err := tl.Marshal(nil, &schema.CUpdatesTooLong{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	writer := gzip.NewWriter(&buf)
	if _, err = writer.Write(body); err != nil {
		t.Fatal(err)
	}
	if err = writer.Close(); err != nil {
		t.Fatal(err)
	}
	packet := tl.AppendInt(nil, 0x3072cfa1)
	packet, err = tl.AppendBytes(packet, buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if err = s.process(encryptedMessage{msgID: (time.Now().Unix() << 32) | 1, body: packet}, 0, 0); err != nil {
		t.Fatal(err)
	}
	if _, ok := (<-s.updates).(*schema.CUpdatesTooLong); !ok {
		t.Fatal("wrong packed update")
	}
}

func TestLostResponseIsDeliveryUnknown(t *testing.T) {
	s, server := testSession()
	defer s.Close()
	go func() { _, _ = server.ReadPacket(); server.conn.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, err := s.Invoke(ctx, &schema.FPing{PingId: 7})
	var unknown *DeliveryError
	if !errors.As(err, &unknown) {
		t.Fatalf("expected unknown delivery, got %v", err)
	}
}
