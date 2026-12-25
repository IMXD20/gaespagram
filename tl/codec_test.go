package tl

import (
	"bytes"
	"testing"
)

func TestBytesRoundTrip(t *testing.T) {
	for _, n := range []int{0, 1, 253, 254, 255, 1024} {
		input := bytes.Repeat([]byte{42}, n)
		encoded, err := AppendBytes(nil, input)
		if err != nil {
			t.Fatal(err)
		}
		d := Decoder{Data: encoded}
		if got := d.Bytes(); d.Err != nil || !bytes.Equal(got, input) || d.Offset != len(encoded) {
			t.Fatalf("length %d: error %v", n, d.Err)
		}
		d = Decoder{Data: encoded[:len(encoded)-1]}
		d.Bytes()
		if d.Err == nil {
			t.Fatalf("length %d: accepted truncated input", n)
		}
	}
}

func TestBoolAndVector(t *testing.T) {
	for _, value := range []bool{false, true} {
		d := Decoder{Data: AppendBool(nil, value)}
		if got := d.Bool(); got != value || d.Err != nil {
			t.Fatalf("bool %v: %v", value, d.Err)
		}
	}
	d := Decoder{Data: []byte{0, 0, 0, 0}}
	d.Bool()
	if d.Err == nil {
		t.Fatal("invalid bool accepted")
	}
	encoded, err := AppendVectorLen(nil, 2)
	if err != nil {
		t.Fatal(err)
	}
	encoded = AppendInt(AppendInt(encoded, 1), 2)
	d = Decoder{Data: encoded}
	if n := d.VectorLen(4); n != 2 || d.Int() != 1 || d.Int() != 2 || d.Err != nil {
		t.Fatal("invalid vector round trip")
	}
	d = Decoder{Data: encoded[:8]}
	d.VectorLen(4)
	if d.Err == nil {
		t.Fatal("truncated vector accepted")
	}
}
