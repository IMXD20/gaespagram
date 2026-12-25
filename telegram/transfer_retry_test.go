package telegram

import (
	"bytes"
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/IMXD20/gaespagram/mtproto"
	"github.com/IMXD20/gaespagram/schema"
)

func TestTransferFloodWaitRetriesAndCancellation(t *testing.T) {
	f := newFake(2, false)
	var attempts atomic.Int32
	f.invoke = func(r schema.Request) (any, error) {
		if wrapped, ok := r.(*downloadRequest); ok {
			r = wrapped.Request
		}
		if _, ok := r.(*schema.FUploadGetFile); ok {
			if attempts.Add(1) == 1 {
				return nil, &schema.RPCError{Code: 420, Message: "FLOOD_WAIT_1"}
			}
			return &schema.CUploadFile{Bytes: []byte("ok")}, nil
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	c.options.TransferWorkers = 1
	var out bytes.Buffer
	n, err := c.DownloadFile(context.Background(), &out, &schema.CInputFileLocation{})
	if err != nil || n != 2 || out.String() != "ok" || attempts.Load() != 2 {
		t.Fatalf("download: n=%d error=%v attempts=%d", n, err, attempts.Load())
	}
	f.invoke = func(schema.Request) (any, error) { return nil, &schema.RPCError{Code: 420, Message: "FLOOD_WAIT_10"} }
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err = c.UploadFile(ctx, bytes.NewReader([]byte("a")), 1, "x")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("cancellation: %v", err)
	}
}
