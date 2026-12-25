package schema

import (
	"bytes"
	"compress/gzip"
	"encoding/hex"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/IMXD20/gaespagram/tl"
)

func fromHex(t *testing.T, value string) []byte {
	t.Helper()
	b, err := hex.DecodeString(value)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func roundTrip(t *testing.T, input tl.Object) tl.Object {
	t.Helper()
	data, err := tl.Marshal(nil, input)
	if err != nil {
		t.Fatal(err)
	}
	d := &tl.Decoder{Data: data}
	output := DecodeObject(d)
	if d.Err != nil || d.Offset != len(data) {
		t.Fatalf("decode at %d/%d: %v", d.Offset, len(data), d.Err)
	}
	if !reflect.DeepEqual(input, output) {
		t.Fatalf("round trip: got %#v want %#v", output, input)
	}
	for n := 0; n < len(data); n++ {
		truncated := &tl.Decoder{Data: data[:n]}
		DecodeObject(truncated)
		if truncated.Err == nil {
			t.Fatalf("truncated to %d accepted", n)
		}
	}
	return output
}
func TestRequestWireAndNestedTypes(t *testing.T) {
	req := &FMessagesGetMessagesViews{Peer: &CInputPeerUser{UserId: 1, AccessHash: 2}, Id: []int32{3, 4}, Increment: true}
	data, err := tl.Marshal(nil, req)
	if err != nil {
		t.Fatal(err)
	}
	want := fromHex(t, "e1d384574ca5e8dd0100000000000000020000000000000015c4b51c020000000300000004000000b5757299")
	if !bytes.Equal(data, want) {
		t.Fatalf("wire: %x, want %x", data, want)
	}
	roundTrip(t, req)
	// A valid constructor of the wrong abstract type must be rejected.
	bad := append([]byte(nil), data...)
	copy(bad[4:8], fromHex(t, "7ff22ff5"))
	d := &tl.Decoder{Data: bad}
	DecodeObject(d)
	if d.Err == nil {
		t.Fatal("accepted wrong nested type")
	}
}
func TestOptionalAndSharedFlags(t *testing.T) {
	seconds := int32(0)
	var video TInputDocument = &CInputDocumentEmpty{}
	stickers := []TInputDocument{}
	value := &CInputMediaUploadedPhoto{Spoiler: true, LivePhoto: true, File: &CInputFile{Id: 7, Parts: 1, Name: "a", Md5Checksum: "b"}, Stickers: &stickers, TtlSeconds: &seconds, Video: &video}
	data, err := tl.Marshal(nil, value)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data[4:8], []byte{15, 0, 0, 0}) {
		t.Fatalf("flags: %x", data[4:8])
	}
	roundTrip(t, value)
	value.LivePhoto = false
	if _, err := tl.Marshal(nil, value); err == nil {
		t.Fatal("accepted inconsistent shared flag")
	}
	value.LivePhoto = true
	value.File = nil
	if _, err := tl.Marshal(nil, value); err == nil {
		t.Fatal("accepted nil required object")
	}
}
func TestBareVectorsAndBareConstructors(t *testing.T) {
	value := &CAccessPointRule{DcId: 2, Ips: []TIpPort{&CIpPort{Ipv4: 1, Port: 443}}}
	data, err := tl.Marshal(nil, value)
	if err != nil {
		t.Fatal(err)
	}
	want := fromHex(t, "5fb6794600000000020000000100000073ad33d401000000bb010000")
	if !bytes.Equal(data, want) {
		t.Fatalf("bare vector: %x, want %x", data, want)
	}
	roundTrip(t, value)
	salts := &CFutureSalts{ReqMsgId: 2, Now: 3, Salts: []*CFutureSalt{{ValidSince: 4, ValidUntil: 5, Salt: 6}}}
	data, err = tl.Marshal(nil, salts)
	if err != nil {
		t.Fatal(err)
	}
	want = fromHex(t, "950850ae0200000000000000030000000100000004000000050000000600000000000000")
	if !bytes.Equal(data, want) {
		t.Fatalf("bare element: %x, want %x", data, want)
	}
	roundTrip(t, salts)
}
func TestRPCResults(t *testing.T) {
	req := &FContactsGetContactIDs{}
	values := []int32{10, -1}
	wire, err := EncodeRPCResult(nil, req, 99, values)
	if err != nil {
		t.Fatal(err)
	}
	want := fromHex(t, "016d5cf3630000000000000015c4b51c020000000a000000ffffffff")
	if !bytes.Equal(wire, want) {
		t.Fatalf("result: %x, want %x", wire, want)
	}
	id, result, err := DecodeRPCResult(req, wire)
	if err != nil || id != 99 || !reflect.DeepEqual(result, values) {
		t.Fatalf("decode id %d result %#v error %v", id, result, err)
	}
	wrapped := &FInvokeWithLayer{Layer: 237, Query: req}
	id, result, err = DecodeRPCResult(wrapped, wire)
	if err != nil || id != 99 || !reflect.DeepEqual(result, values) {
		t.Fatalf("wrapped result %#v error %v", result, err)
	}
	if _, err = EncodeRPCResult(nil, req, 99, []int64{1}); err == nil {
		t.Fatal("accepted incorrect result type")
	}
	errorWire, err := EncodeRPCResult(nil, req, 99, &RPCError{Code: 400, Message: "BAD"})
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = DecodeRPCResult(req, errorWire)
	var rpcErr *RPCError
	if !errors.As(err, &rpcErr) || rpcErr.Code != 400 || rpcErr.Message != "BAD" {
		t.Fatalf("RPC error: %v", err)
	}
	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	if _, err = writer.Write(wire[12:]); err != nil {
		t.Fatal(err)
	}
	if err = writer.Close(); err != nil {
		t.Fatal(err)
	}
	packed := tl.AppendInt(nil, int32(0x3072cfa1))
	packed, err = tl.AppendBytes(packed, compressed.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	gzipWire := append(append([]byte(nil), wire[:12]...), packed...)
	_, result, err = DecodeRPCResult(req, gzipWire)
	if err != nil || !reflect.DeepEqual(result, values) {
		t.Fatalf("compressed result %#v error %v", result, err)
	}
	if _, _, err = DecodeRPCResult(req, append(wire, 0)); err == nil {
		t.Fatal("accepted trailing bytes")
	}
	if _, _, err = DecodeRPCResult((*FContactsGetContactIDs)(nil), wire); err == nil {
		t.Fatal("accepted nil request")
	}
}
func TestUnknownConstructorAndNesting(t *testing.T) {
	d := &tl.Decoder{Data: []byte{1, 2, 3, 4}}
	DecodeObject(d)
	if d.Err == nil {
		t.Fatal("unknown constructor accepted")
	}
	var v Request = &FContactsGetContactIDs{}
	for i := 0; i < 300; i++ {
		v = &FInvokeWithLayer{Layer: 237, Query: v}
	}
	if _, err := tl.Marshal(nil, v); err == nil {
		t.Fatal("excessive encoding nesting accepted")
	}
	var data []byte
	for i := 0; i < 300; i++ {
		data = tl.AppendInt(data, int32(-627372787)) // invokeWithLayer#da9b0d0d
		data = tl.AppendInt(data, 237)
	}
	data = tl.AppendInt(data, int32(0x00000000))
	d = &tl.Decoder{Data: data}
	DecodeObject(d)
	if d.Err == nil || !strings.Contains(d.Err.Error(), "nesting too deep") {
		t.Fatalf("excessive nesting error: %v", d.Err)
	}
}

func TestRPCObjectAndBoolResults(t *testing.T) {
	cases := []struct {
		request Request
		result  any
	}{
		{&FPing{}, &CPong{MsgId: 3, PingId: 4}},
		{&FMessagesEditChatAdmin{}, true},
		{&FGetFutureSalts{}, &CFutureSalts{ReqMsgId: 2, Now: 3, Salts: []*CFutureSalt{{ValidSince: 4, ValidUntil: 5, Salt: 6}}}},
	}
	for _, tc := range cases {
		data, err := EncodeRPCResult(nil, tc.request, 123, tc.result)
		if err != nil {
			t.Fatal(err)
		}
		id, result, err := DecodeRPCResult(tc.request, data)
		if err != nil || id != 123 || !reflect.DeepEqual(result, tc.result) {
			t.Fatalf("result %#v, error %v", result, err)
		}
	}
}

func BenchmarkRequestCodec(b *testing.B) {
	req := &FMessagesGetMessagesViews{Peer: &CInputPeerUser{UserId: 1, AccessHash: 2}, Id: []int32{3, 4, 5}, Increment: true}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		data, err := tl.Marshal(nil, req)
		if err != nil {
			b.Fatal(err)
		}
		d := &tl.Decoder{Data: data}
		DecodeObject(d)
		if d.Err != nil {
			b.Fatal(d.Err)
		}
	}
}

func FuzzUnmarshal(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte{0, 0, 0, 0})
	f.Add([]byte{0x4c, 0xa5, 0xe8, 0xdd, 1, 0, 0, 0, 0, 0, 0, 0, 2, 0, 0, 0, 0, 0, 0, 0})
	f.Fuzz(func(t *testing.T, data []byte) { _, _ = Unmarshal(data) })
}
