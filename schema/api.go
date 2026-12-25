package schema

import (
	"fmt"
	"github.com/IMXD20/gaespagram/tl"
)

// Unmarshal decodes one boxed constructor or request and rejects trailing data.
// Byte fields reference data, so callers must keep data unchanged while using them.
func Unmarshal(data []byte) (tl.Object, error) {
	d := &tl.Decoder{Data: data}
	value := DecodeObject(d)
	if d.Err != nil {
		return nil, d.Err
	}
	if d.Offset != len(data) {
		return nil, fmt.Errorf("%w: trailing data", tl.ErrInvalid)
	}
	return value, nil
}

// RPCResultID reads the request message ID from an rpc_result envelope.
func RPCResultID(data []byte) (int64, error) {
	d := &tl.Decoder{Data: data}
	if uint32(d.Int()) != 0xf35c6d01 {
		return 0, fmt.Errorf("%w: expected rpc_result", tl.ErrInvalid)
	}
	id := d.Long()
	return id, d.Err
}
