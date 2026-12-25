package mtproto

import (
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"testing"
	"time"

	"github.com/IMXD20/gaespagram/schema"
)

type benchmarkConn struct{ *bytes.Reader }

func (c *benchmarkConn) Write(p []byte) (int, error)      { return len(p), nil }
func (c *benchmarkConn) Close() error                     { return nil }
func (c *benchmarkConn) LocalAddr() net.Addr              { return nil }
func (c *benchmarkConn) RemoteAddr() net.Addr             { return nil }
func (c *benchmarkConn) SetDeadline(time.Time) error      { return nil }
func (c *benchmarkConn) SetReadDeadline(time.Time) error  { return nil }
func (c *benchmarkConn) SetWriteDeadline(time.Time) error { return nil }

type bufferedDownloadRequest struct {
	schema.Request
	buffer []byte
}

func (r *bufferedDownloadRequest) DownloadBuffer() []byte { return r.buffer }

func TestDownloadBufferUnwrap(t *testing.T) {
	r := &bufferedDownloadRequest{Request: &schema.FUploadGetFile{}, buffer: make([]byte, 16)}
	for _, request := range []schema.Request{r, &schema.FInvokeWithoutUpdates{Query: r}} {
		got, ok := downloadBuffer(request)
		if !ok || len(got) != 16 {
			t.Fatal("download buffer lost")
		}
	}
	if _, ok := downloadBuffer(&schema.FUploadGetFile{}); ok {
		t.Fatal("ordinary request must retain packet ownership")
	}
}

func BenchmarkDownloadPacket(b *testing.B) {
	req := &schema.FUploadGetFile{}
	body, err := schema.EncodeRPCResult(nil, req, 1, &schema.CUploadFile{Type: &schema.CStorageFileUnknown{}, Bytes: make([]byte, 512<<10)})
	if err != nil {
		b.Fatal(err)
	}
	// Abridged framing reads packets in multiples of four.
	frame := make([]byte, 4+len(body))
	frame[0] = 127
	n := len(body) / 4
	frame[1] = byte(n)
	frame[2] = byte(n >> 8)
	frame[3] = byte(n >> 16)
	copy(frame[4:], body)
	for _, reuse := range []bool{false, true} {
		name := "allocate"
		if reuse {
			name = "reuse"
		}
		b.Run(name, func(b *testing.B) {
			c := &benchmarkConn{bytes.NewReader(frame)}
			wire := &abridgedConn{conn: c}
			dest := make([]byte, 512<<10)
			var buf []byte
			b.SetBytes(512 << 10)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				c.Reader.Reset(frame)
				p, e := wire.readPacketInto(buf)
				if e != nil && e != io.EOF {
					b.Fatal(e)
				}
				if reuse {
					buf = p[:0]
				}
				if binary.LittleEndian.Uint32(p) != 0xf35c6d01 {
					b.Fatal("bad frame")
				}
				_, value, e := schema.DecodeRPCResult(req, p)
				if e != nil {
					b.Fatal(e)
				}
				copy(dest, value.(*schema.CUploadFile).Bytes)
			}
		})
	}
}

func TestDownloadResponseOwnsCopiedBytes(t *testing.T) {
	s, server := testSession()
	defer s.Close()
	defer server.conn.Close()
	for _, wrapped := range []bool{false, true} {
		target := make([]byte, 16)
		request := schema.Request(&bufferedDownloadRequest{Request: &schema.FUploadGetFile{}, buffer: target})
		if wrapped {
			request = &schema.FInvokeWithoutUpdates{Query: request}
		}
		id := int64(42)
		call := &pendingCall{request: request, reply: make(chan response, 1)}
		s.mu.Lock()
		s.pending[id] = call
		s.mu.Unlock()
		body, err := schema.EncodeRPCResult(nil, request, id, &schema.CUploadFile{Type: &schema.CStorageFileUnknown{}, Bytes: []byte("sample")})
		if err != nil {
			t.Fatal(err)
		}
		msgID := (time.Now().Unix() << 32) | 1
		if wrapped {
			msgID += 2
		}
		if err = s.process(encryptedMessage{msgID: msgID, seq: 0, body: body}, 0, 0); err != nil {
			t.Fatal(err)
		}
		result := <-call.reply
		part := result.value.(*schema.CUploadFile)
		clear(body)
		if string(part.Bytes) != "sample" || &part.Bytes[0] != &target[0] {
			t.Fatal("download bytes do not belong to target buffer")
		}
	}
}
