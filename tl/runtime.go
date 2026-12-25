package tl

import (
	"fmt"
	"math"
)

// Object is a boxed TL value or request.
type Object interface {
	ConstructorID() uint32
	EncodeTL(*Encoder)
}

// Encoder accumulates a TL value and retains the first error.
type Encoder struct {
	Data  []byte
	Err   error
	depth int
}

func (e *Encoder) Fail(err error) {
	if e.Err == nil {
		e.Err = err
	}
}
func (e *Encoder) Int(v int32) {
	if e.Err == nil {
		e.Data = AppendInt(e.Data, v)
	}
}
func (e *Encoder) Uint(v uint32) { e.Int(int32(v)) }
func (e *Encoder) Long(v int64) {
	if e.Err == nil {
		e.Data = AppendLong(e.Data, v)
	}
}
func (e *Encoder) Double(v float64) {
	if e.Err == nil {
		e.Data = AppendDouble(e.Data, v)
	}
}
func (e *Encoder) Bool(v bool) {
	if e.Err == nil {
		e.Data = AppendBool(e.Data, v)
	}
}
func (e *Encoder) Bytes(v []byte) {
	if e.Err == nil {
		e.Data, e.Err = AppendBytes(e.Data, v)
	}
}
func (e *Encoder) String(v string) { e.Bytes([]byte(v)) }
func (e *Encoder) Raw(v []byte) {
	if e.Err == nil {
		e.Data = append(e.Data, v...)
	}
}
func (e *Encoder) VectorLen(n int, boxed bool) {
	if e.Err != nil {
		return
	}
	if n < 0 || int64(n) > math.MaxInt32 {
		e.Fail(ErrInvalid)
		return
	}
	if boxed {
		e.Uint(0x1cb5c415)
	}
	e.Int(int32(n))
}
func (e *Encoder) Object(v Object) {
	if e.Err != nil {
		return
	}
	if v == nil {
		e.Fail(fmt.Errorf("%w: nil object", ErrInvalid))
		return
	}
	v.EncodeTL(e)
}

// Marshal appends the boxed value to dst.
func Marshal(dst []byte, v Object) ([]byte, error) {
	e := Encoder{Data: dst}
	e.Object(v)
	return e.Data, e.Err
}

// As validates a decoded object's expected TL sum type.
func As[T any](d *Decoder, v Object) T {
	var zero T
	if d.Err != nil {
		return zero
	}
	result, ok := v.(T)
	if !ok {
		d.Err = fmt.Errorf("%w: unexpected constructor %T", ErrInvalid, v)
		return zero
	}
	return result
}

// Count reads a vector count, optionally checking the boxed constructor.
// minSize bounds allocations by the remaining input length.
func (d *Decoder) Count(boxed bool, minSize int) int {
	if boxed {
		return d.VectorLen(minSize)
	}
	count := d.Int()
	if d.Err != nil || count < 0 || minSize <= 0 || int64(count) > int64(len(d.Data)-d.Offset)/int64(minSize) {
		d.Err = ErrInvalid
		return 0
	}
	return int(count)
}

const maxDepth = 256

// Enter and Leave bound recursive constructor decoding.
func (d *Decoder) Enter() bool {
	if d.Err != nil {
		return false
	}
	if d.depth >= maxDepth {
		d.Err = fmt.Errorf("%w: nesting too deep", ErrInvalid)
		return false
	}
	d.depth++
	return true
}
func (d *Decoder) Leave() { d.depth-- }

// Enter and Leave bound recursive encoding, including cyclic object graphs.
func (e *Encoder) Enter() bool {
	if e.Err != nil {
		return false
	}
	if e.depth >= maxDepth {
		e.Fail(fmt.Errorf("%w: nesting too deep", ErrInvalid))
		return false
	}
	e.depth++
	return true
}
func (e *Encoder) Leave() { e.depth-- }
