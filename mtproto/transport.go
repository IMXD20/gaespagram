// Package mtproto implements an MTProto 2.0 connection and session.
package mtproto

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
)

const maxPacketSize = 16 << 20

// TransportError is an error code sent by Telegram's transport layer.
type TransportError int32

func (e TransportError) Error() string { return fmt.Sprintf("mtproto transport error %d", e) }

// abridgedConn frames packets over an already connected TCP stream.
type abridgedConn struct {
	conn    net.Conn
	writeMu sync.Mutex
}

func newAbridgedConn(conn net.Conn) (*abridgedConn, error) {
	if err := writeAll(conn, []byte{0xef}); err != nil {
		return nil, err
	}
	return &abridgedConn{conn: conn}, nil
}
func writeAll(w io.Writer, p []byte) error {
	for len(p) > 0 {
		n, err := w.Write(p)
		if err != nil {
			return err
		}
		if n <= 0 {
			return io.ErrShortWrite
		}
		p = p[n:]
	}
	return nil
}
func (c *abridgedConn) WritePacket(packet []byte) error {
	if len(packet) == 0 || len(packet)%4 != 0 || len(packet) > maxPacketSize {
		return errors.New("mtproto: invalid packet length")
	}
	n := len(packet) / 4
	var h [4]byte
	size := 1
	if n < 127 {
		h[0] = byte(n)
	} else {
		h[0] = 127
		h[1] = byte(n)
		h[2] = byte(n >> 8)
		h[3] = byte(n >> 16)
		size = 4
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if err := writeAll(c.conn, h[:size]); err != nil {
		return err
	}
	return writeAll(c.conn, packet)
}
func (c *abridgedConn) ReadPacket() ([]byte, error) {
	return c.readPacketInto(nil)
}

func (c *abridgedConn) readPacketInto(buffer []byte) ([]byte, error) {
	var h [4]byte
	if _, err := io.ReadFull(c.conn, h[:1]); err != nil {
		return nil, err
	}
	if h[0]&0x80 != 0 {
		return nil, errors.New("mtproto: unexpected quick acknowledgment")
	}
	n := int(h[0])
	if n == 127 {
		if _, err := io.ReadFull(c.conn, h[1:4]); err != nil {
			return nil, err
		}
		n = int(h[1]) | int(h[2])<<8 | int(h[3])<<16
	}
	if n == 0 || n > maxPacketSize/4 {
		return nil, errors.New("mtproto: invalid packet length")
	}
	if cap(buffer) < n*4 {
		buffer = make([]byte, n*4)
	}
	packet := buffer[:n*4]
	if _, err := io.ReadFull(c.conn, packet); err != nil {
		return nil, err
	}
	if len(packet) == 4 {
		code := int32(binary.LittleEndian.Uint32(packet))
		if code < 0 {
			return nil, TransportError(code)
		}
	}
	return packet, nil
}
