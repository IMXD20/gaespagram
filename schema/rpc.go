package schema

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"fmt"
	"io"

	"github.com/IMXD20/gaespagram/tl"
)

const maxPackedResponse = 64 << 20

// RPCError is an error returned by Telegram for a specific RPC request.
type RPCError struct {
	Code    int32
	Message string
}

func (e *RPCError) Error() string { return fmt.Sprintf("telegram RPC error %d: %s", e.Code, e.Message) }

// DecodeRPCResult decodes an rpc_result envelope using the original request's
// result type. It handles rpc_error and gzip_packed response bodies. The input
// must contain exactly one envelope.
func DecodeRPCResult(request Request, data []byte) (int64, any, error) {
	if tl.IsNilObject(request) {
		return 0, nil, tl.ErrInvalid
	}
	d := &tl.Decoder{Data: data}
	if uint32(d.Int()) != 0xf35c6d01 {
		return 0, nil, fmt.Errorf("%w: expected rpc_result", tl.ErrInvalid)
	}
	id := d.Long()
	if d.Err != nil {
		return 0, nil, d.Err
	}
	result, err := decodeRPCBody(request, d, 0)
	if err != nil {
		return id, nil, err
	}
	if d.Offset != len(d.Data) {
		return id, nil, fmt.Errorf("%w: trailing RPC result data", tl.ErrInvalid)
	}
	return id, result, nil
}

func decodeRPCBody(request Request, d *tl.Decoder, depth int) (any, error) {
	if depth >= 16 {
		return nil, fmt.Errorf("%w: packed response nesting too deep", tl.ErrInvalid)
	}
	if len(d.Data)-d.Offset < 4 {
		return nil, tl.ErrInvalid
	}
	switch binary.LittleEndian.Uint32(d.Data[d.Offset:]) {
	case 0x2144ca19:
		d.Int()
		code := d.Int()
		message := string(d.Bytes())
		if d.Err != nil {
			return nil, d.Err
		}
		if d.Offset != len(d.Data) {
			return nil, fmt.Errorf("%w: trailing RPC error data", tl.ErrInvalid)
		}
		return nil, &RPCError{Code: code, Message: message}
	case 0x3072cfa1:
		d.Int()
		packed := d.Bytes()
		if d.Err != nil {
			return nil, d.Err
		}
		reader, err := gzip.NewReader(bytes.NewReader(packed))
		if err != nil {
			return nil, fmt.Errorf("invalid gzip_packed: %w", err)
		}
		unpacked, readErr := io.ReadAll(io.LimitReader(reader, maxPackedResponse+1))
		closeErr := reader.Close()
		if readErr != nil {
			return nil, fmt.Errorf("invalid gzip_packed: %w", readErr)
		}
		if closeErr != nil {
			return nil, fmt.Errorf("invalid gzip_packed: %w", closeErr)
		}
		if len(unpacked) > maxPackedResponse {
			return nil, fmt.Errorf("%w: packed response too large", tl.ErrInvalid)
		}
		inner := &tl.Decoder{Data: unpacked}
		result, err := decodeRPCBody(request, inner, depth+1)
		if err != nil {
			return nil, err
		}
		if inner.Offset != len(inner.Data) {
			return nil, fmt.Errorf("%w: trailing unpacked data", tl.ErrInvalid)
		}
		return result, nil
	default:
		return request.DecodeResponse(d)
	}
}

// EncodeRPCResult serializes an rpc_result envelope using the request's
// declared result type. An *RPCError value encodes an RPC error response.
func EncodeRPCResult(dst []byte, request Request, id int64, result any) ([]byte, error) {
	if tl.IsNilObject(request) {
		return dst, tl.ErrInvalid
	}
	e := &tl.Encoder{Data: dst}
	e.Uint(0xf35c6d01)
	e.Long(id)
	if rpcErr, ok := result.(*RPCError); ok {
		if rpcErr == nil {
			return e.Data, tl.ErrInvalid
		}
		e.Uint(0x2144ca19)
		e.Int(rpcErr.Code)
		e.String(rpcErr.Message)
	} else {
		request.EncodeResponse(e, result)
	}
	return e.Data, e.Err
}
