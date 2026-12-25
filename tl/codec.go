// Package tl implements primitive Telegram TL serialization.
package tl

import (
	"encoding/binary"
	"errors"
	"math"
)

var ErrInvalid = errors.New("invalid or truncated TL data")

func AppendInt(b []byte, v int32) []byte  { return binary.LittleEndian.AppendUint32(b, uint32(v)) }
func AppendLong(b []byte, v int64) []byte { return binary.LittleEndian.AppendUint64(b, uint64(v)) }
func AppendDouble(b []byte, v float64) []byte {
	return binary.LittleEndian.AppendUint64(b, math.Float64bits(v))
}

// AppendBytes encodes a TL bytes or string value, including four-byte padding.
func AppendBytes(b, value []byte) ([]byte, error) {
	n := len(value)
	if n > 0xffffff {
		return b, ErrInvalid
	}
	header := 1
	if n < 254 {
		b = append(b, byte(n))
	} else {
		header = 4
		b = append(b, 254, byte(n), byte(n>>8), byte(n>>16))
	}
	b = append(b, value...)
	for padding := (4 - (header+n)%4) % 4; padding > 0; padding-- {
		b = append(b, 0)
	}
	return b, nil
}

type Decoder struct {
	Data   []byte
	Offset int
	Err    error
	depth  int
}

func (d *Decoder) Take(n int) []byte {
	if d.Err != nil {
		return nil
	}
	if n < 0 || d.Offset < 0 || d.Offset > len(d.Data) || n > len(d.Data)-d.Offset {
		d.Err = ErrInvalid
		return nil
	}
	v := d.Data[d.Offset : d.Offset+n]
	d.Offset += n
	return v
}
func (d *Decoder) Int() int32 {
	b := d.Take(4)
	if b == nil {
		return 0
	}
	return int32(binary.LittleEndian.Uint32(b))
}
func (d *Decoder) Long() int64 {
	b := d.Take(8)
	if b == nil {
		return 0
	}
	return int64(binary.LittleEndian.Uint64(b))
}
func (d *Decoder) Double() float64 { return math.Float64frombits(uint64(d.Long())) }
func (d *Decoder) Bytes() []byte {
	h := d.Take(1)
	if h == nil {
		return nil
	}
	n, header := int(h[0]), 1
	if n == 254 {
		x := d.Take(3)
		if x == nil {
			return nil
		}
		n = int(x[0]) | int(x[1])<<8 | int(x[2])<<16
		header = 4
	} else if n == 255 {
		d.Err = ErrInvalid
		return nil
	}
	v := d.Take(n)
	d.Take((4 - (header+n)%4) % 4)
	return v
}

// AppendBool writes a boxed TL Bool constructor.
func AppendBool(b []byte, v bool) []byte {
	if v {
		return binary.LittleEndian.AppendUint32(b, 0x997275b5)
	}
	return binary.LittleEndian.AppendUint32(b, 0xbc799737)
}

// Bool reads a boxed TL Bool constructor.
func (d *Decoder) Bool() bool {
	id := uint32(d.Int())
	if d.Err != nil {
		return false
	}
	switch id {
	case 0x997275b5:
		return true
	case 0xbc799737:
		return false
	default:
		d.Err = ErrInvalid
		return false
	}
}

// VectorLen reads the boxed vector header and bounds its count using the
// minimum encoded element size. A zero minimum allows empty TL elements.
func (d *Decoder) VectorLen(minElementSize int) int {
	if uint32(d.Int()) != 0x1cb5c415 {
		d.Err = ErrInvalid
		return 0
	}
	count := d.Int()
	if d.Err != nil || count < 0 || minElementSize < 0 {
		d.Err = ErrInvalid
		return 0
	}
	if minElementSize > 0 && int64(count) > int64(len(d.Data)-d.Offset)/int64(minElementSize) {
		d.Err = ErrInvalid
		return 0
	}
	return int(count)
}

// AppendVectorLen writes a boxed vector header.
func AppendVectorLen(b []byte, count int) ([]byte, error) {
	if count < 0 || int64(count) > math.MaxInt32 {
		return b, ErrInvalid
	}
	b = binary.LittleEndian.AppendUint32(b, 0x1cb5c415)
	return AppendInt(b, int32(count)), nil
}
