package telegram

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/IMXD20/gaespagram/mtproto"
	"github.com/IMXD20/gaespagram/schema"
)

func nextEvent(t *testing.T, s *UpdateStream) UpdateEvent {
	t.Helper()
	select {
	case e, ok := <-s.Events():
		if !ok {
			t.Fatalf("stream closed: %v", s.Err())
		}
		e.Ack()
		return e
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for update")
		return UpdateEvent{}
	}
}
func TestDifferenceRetriesTransportFailureFromCheckpoint(t *testing.T) {
	for _, channel := range []bool{false, true} {
		t.Run(map[bool]string{false: "common", true: "channel"}[channel], func(t *testing.T) {
			f := newFake(2, false)
			attempts := 0
			f.invoke = func(r schema.Request) (any, error) {
				switch v := r.(type) {
				case *schema.FUpdatesGetDifference:
					if v.Pts != 10 || v.Qts != 3 {
						t.Errorf("common retry changed checkpoint: pts=%d qts=%d", v.Pts, v.Qts)
					}
					if !channel {
						attempts++
						if attempts == 1 {
							return nil, &mtproto.DeliveryError{Cause: io.EOF}
						}
					}
					return &schema.CUpdatesDifferenceEmpty{Date: 1}, nil
				case *schema.FUpdatesGetChannelDifference:
					attempts++
					if v.Pts != 20 {
						t.Errorf("channel retry changed checkpoint: pts=%d", v.Pts)
					}
					if attempts == 1 {
						return nil, &mtproto.DeliveryError{Cause: io.EOF}
					}
					return &schema.CUpdatesChannelDifferenceEmpty{Pts: 21, Final: true}, nil
				}
				return nil, errors.New("unexpected request")
			}
			c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
			c.mu.Lock()
			c.authorized = true
			c.mu.Unlock()
			initial := UpdateState{Pts: 10, Qts: 3, Date: 1}
			if channel {
				initial.Channels = map[int64]ChannelState{55: {Pts: 20, HasPts: true, AccessHash: 42, HasAccessHash: true, Pending: true}}
			}
			stream, err := c.startUpdateSync(context.Background(), &initial)
			if err != nil {
				t.Fatal(err)
			}
			defer stream.Close()
			event := nextEvent(t, stream)
			if channel {
				event = nextEvent(t, stream)
				if event.State.Channels[55].Pts != 21 {
					t.Fatalf("channel state %#v", event.State.Channels[55])
				}
			} else if event.State.Pts != 10 || event.State.Qts != 3 {
				t.Fatalf("common state %#v", event.State)
			}
			if attempts != 2 {
				t.Fatalf("attempts = %d", attempts)
			}
		})
	}
}

func TestRecoveryStopsOnRPCErrorOrCancellation(t *testing.T) {
	for _, cancelRetry := range []bool{false, true} {
		t.Run(map[bool]string{false: "rpc error", true: "cancel retry"}[cancelRetry], func(t *testing.T) {
			f := newFake(2, false)
			called := make(chan struct{}, 1)
			rpcErr := &schema.RPCError{Code: 400, Message: "PTS_INVALID"}
			f.invoke = func(schema.Request) (any, error) {
				called <- struct{}{}
				if cancelRetry {
					return nil, &mtproto.DeliveryError{Cause: io.EOF}
				}
				return nil, rpcErr
			}
			c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			u := &UpdateStream{client: c, ctx: ctx, authDone: c.authEpoch}
			finished := make(chan error, 1)
			go func() { _, err := u.invokeRecovery(&schema.FUpdatesGetDifference{}); finished <- err }()
			<-called
			if cancelRetry {
				cancel()
			}
			select {
			case err := <-finished:
				if cancelRetry && !errors.Is(err, context.Canceled) || !cancelRetry && !errors.Is(err, rpcErr) {
					t.Fatalf("unexpected error %v", err)
				}
			case <-time.After(time.Second):
				t.Fatal("recovery did not stop")
			}
		})
	}
}

func TestNonAdvancingCommonDifferenceIsNotEmitted(t *testing.T) {
	f := newFake(2, false)
	f.invoke = func(r schema.Request) (any, error) {
		if _, ok := r.(*schema.FUpdatesGetDifference); ok {
			return &schema.CUpdatesDifferenceSlice{IntermediateState: &schema.CUpdatesState{Pts: 10, Qts: 3, Date: 1, Seq: 2}}, nil
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	c.mu.Lock()
	c.authorized = true
	c.mu.Unlock()
	initial := UpdateState{Pts: 10, Qts: 3, Date: 1, Seq: 2}
	stream, err := c.startUpdateSync(context.Background(), &initial)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	select {
	case event, ok := <-stream.Events():
		if ok {
			t.Fatalf("non-advancing page was emitted: %#v", event)
		}
	case <-time.After(time.Second):
		t.Fatal("stream did not stop")
	}
	if stream.Err() == nil {
		t.Fatal("missing non-advancing difference error")
	}
}

func TestInvalidChannelDifferenceIsNotEmitted(t *testing.T) {
	for _, tc := range []struct {
		name  string
		pts   int32
		final bool
	}{
		{name: "negative", pts: -1, final: true},
		{name: "regressed", pts: 19, final: true},
		{name: "non-final unchanged", pts: 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake(2, false)
			f.invoke = func(r schema.Request) (any, error) {
				switch r.(type) {
				case *schema.FUpdatesGetDifference:
					return &schema.CUpdatesDifferenceEmpty{Date: 1}, nil
				case *schema.FUpdatesGetChannelDifference:
					return &schema.CUpdatesChannelDifferenceEmpty{Pts: tc.pts, Final: tc.final}, nil
				}
				return nil, errors.New("unexpected request")
			}
			c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
			c.mu.Lock()
			c.authorized = true
			c.mu.Unlock()
			initial := UpdateState{Pts: 10, Date: 1, Channels: map[int64]ChannelState{55: {Pts: 20, HasPts: true, AccessHash: 42, HasAccessHash: true, Pending: true}}}
			stream, err := c.startUpdateSync(context.Background(), &initial)
			if err != nil {
				t.Fatal(err)
			}
			defer stream.Close()
			checkpoint := nextEvent(t, stream).State
			if checkpoint.Channels[55].Pts != 20 || !checkpoint.Channels[55].Pending {
				t.Fatalf("bad initial checkpoint: %#v", checkpoint.Channels[55])
			}
			select {
			case event, ok := <-stream.Events():
				if ok {
					t.Fatalf("invalid channel page was emitted: %#v", event)
				}
			case <-time.After(time.Second):
				t.Fatal("stream did not stop")
			}
			if stream.Err() == nil {
				t.Fatal("missing invalid channel difference error")
			}
		})
	}
}

func TestUpdateSyncCommonGapAndDuplicates(t *testing.T) {
	f := newFake(2, false)
	differenceCalls := 0
	f.invoke = func(r schema.Request) (any, error) {
		switch v := r.(type) {
		case *schema.FUpdatesGetState:
			return &schema.CUpdatesState{Pts: 10, Qts: 4, Date: 100, Seq: 1}, nil
		case *schema.FUpdatesGetDifference:
			differenceCalls++
			if v.Pts != 11 {
				t.Errorf("difference pts %d", v.Pts)
			}
			return &schema.CUpdatesDifference{State: &schema.CUpdatesState{Pts: 12, Qts: 4, Date: 101, Seq: 1}}, nil
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	c.mu.Lock()
	c.authorized = true
	c.mu.Unlock()
	stream, err := c.startUpdateSync(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	if state := nextEvent(t, stream).State; state.Pts != 10 || state.Seq != 1 {
		t.Fatalf("initial state %#v", state)
	}
	f.updates <- &schema.CUpdateShortMessage{Pts: 11, PtsCount: 1}
	if event := nextEvent(t, stream); event.State.Pts != 11 {
		t.Fatalf("update state %#v", event)
	}
	f.updates <- &schema.CUpdateShortMessage{Pts: 11, PtsCount: 1}
	f.updates <- &schema.CUpdateShortMessage{Pts: 13, PtsCount: 1}
	if event := nextEvent(t, stream); event.State.Pts != 12 {
		t.Fatalf("difference %#v", event)
	}
	if event := nextEvent(t, stream); event.State.Pts != 13 {
		t.Fatalf("recovered update %#v", event)
	}
	if differenceCalls != 1 {
		t.Fatalf("difference calls %d", differenceCalls)
	}
}
func TestUpdateSyncChannelGapAndMarker(t *testing.T) {
	f := newFake(2, false)
	channelCalls := 0
	f.invoke = func(r schema.Request) (any, error) {
		switch v := r.(type) {
		case *schema.FUpdatesGetDifference:
			return &schema.CUpdatesDifferenceEmpty{Date: 100, Seq: 1}, nil
		case *schema.FUpdatesGetChannelDifference:
			channelCalls++
			if v.Pts != 5 && v.Pts != 7 {
				t.Errorf("channel pts %d", v.Pts)
			}
			pts := int32(6)
			if channelCalls == 2 {
				pts = 7
			}
			return &schema.CUpdatesChannelDifferenceEmpty{Final: true, Pts: pts}, nil
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	c.mu.Lock()
	c.authorized = true
	c.mu.Unlock()
	initial := UpdateState{Pts: 10, Qts: 4, Date: 100, Seq: 1, Channels: map[int64]ChannelState{55: {Pts: 5, HasPts: true, AccessHash: 99, HasAccessHash: true}}}
	stream, err := c.startUpdateSync(context.Background(), &initial)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	nextEvent(t, stream) // startup common difference
	f.updates <- &schema.CUpdates{Updates: []schema.TUpdate{&schema.CUpdateDeleteChannelMessages{ChannelId: 55, Pts: 7, PtsCount: 1}}}
	if event := nextEvent(t, stream); !event.State.Channels[55].Pending {
		t.Fatalf("missing recovery checkpoint %#v", event)
	}
	if event := nextEvent(t, stream); event.ChannelID != 55 || event.State.Channels[55].Pts != 6 {
		t.Fatalf("channel difference %#v", event)
	}
	if event := nextEvent(t, stream); event.State.Channels[55].Pts != 7 {
		t.Fatalf("channel update %#v", event)
	}
	f.updates <- &schema.CUpdates{Updates: []schema.TUpdate{&schema.CUpdateChannelTooLong{ChannelId: 55}}}
	if event := nextEvent(t, stream); !event.State.Channels[55].Pending {
		t.Fatalf("missing marker checkpoint %#v", event)
	}
	if event := nextEvent(t, stream); event.ChannelID != 55 {
		t.Fatalf("marker difference %#v", event)
	}
	if event := nextEvent(t, stream); event.Err != nil {
		t.Fatalf("marker not consumed %#v", event)
	}
	if channelCalls != 2 {
		t.Fatalf("channel calls %d", channelCalls)
	}
}
func TestUpdateSyncMissingChannelState(t *testing.T) {
	f := newFake(2, false)
	f.invoke = func(r schema.Request) (any, error) {
		switch r.(type) {
		case *schema.FUpdatesGetState:
			return &schema.CUpdatesState{Pts: 1, Date: 1}, nil
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	c.mu.Lock()
	c.authorized = true
	c.mu.Unlock()
	stream, err := c.startUpdateSync(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	nextEvent(t, stream)
	f.updates <- &schema.CUpdates{Updates: []schema.TUpdate{&schema.CUpdateChannelTooLong{ChannelId: 77}}}
	event := nextEvent(t, stream)
	if !event.Gap || event.ChannelID != 77 || !errors.Is(event.Err, ErrChannelStateMissing) {
		t.Fatalf("missing channel %#v", event)
	}
}
func TestUpdateSyncSequenceGap(t *testing.T) {
	f := newFake(2, false)
	f.invoke = func(r schema.Request) (any, error) {
		switch r.(type) {
		case *schema.FUpdatesGetState:
			return &schema.CUpdatesState{Pts: 1, Date: 1, Seq: 4}, nil
		case *schema.FUpdatesGetDifference:
			return &schema.CUpdatesDifferenceEmpty{Date: 2, Seq: 5}, nil
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	c.mu.Lock()
	c.authorized = true
	c.mu.Unlock()
	stream, err := c.startUpdateSync(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	nextEvent(t, stream)
	f.updates <- &schema.CUpdates{Date: 3, Seq: 6}
	if event := nextEvent(t, stream); event.State.Seq != 5 {
		t.Fatalf("difference %#v", event)
	}
	if event := nextEvent(t, stream); event.State.Seq != 6 || event.State.Date != 3 {
		t.Fatalf("update %#v", event)
	}
}

func TestDifferencePaginationAndTooLong(t *testing.T) {
	f := newFake(2, false)
	calls := 0
	f.invoke = func(r schema.Request) (any, error) {
		switch r.(type) {
		case *schema.FUpdatesGetDifference:
			calls++
			if calls == 1 {
				return &schema.CUpdatesDifferenceSlice{IntermediateState: &schema.CUpdatesState{Pts: 2, Date: 20, Seq: 1}}, nil
			}
			if calls == 2 {
				return &schema.CUpdatesDifference{State: &schema.CUpdatesState{Pts: 3, Date: 30, Seq: 2}}, nil
			}
			if calls == 3 {
				return &schema.CUpdatesDifferenceTooLong{Pts: 4}, nil
			}
			return &schema.CUpdatesDifferenceEmpty{Date: 100, Seq: 4}, nil
		case *schema.FUpdatesGetState:
			return &schema.CUpdatesState{Pts: 10, Date: 100, Seq: 4}, nil
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	c.mu.Lock()
	c.authorized = true
	c.mu.Unlock()
	initial := UpdateState{Pts: 1, Date: 10, Seq: 1}
	stream, err := c.startUpdateSync(context.Background(), &initial)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	if event := nextEvent(t, stream); event.State.Pts != 2 {
		t.Fatalf("slice %#v", event)
	}
	if event := nextEvent(t, stream); event.State.Pts != 3 {
		t.Fatalf("final %#v", event)
	}
	f.updates <- &schema.CUpdatesTooLong{}
	if event := nextEvent(t, stream); !event.Gap || !errors.Is(event.Err, ErrUpdateGap) || event.State.Pts != 10 {
		t.Fatalf("too long %#v", event)
	}
	if event := nextEvent(t, stream); event.Err != nil || event.State.Pts != 10 {
		t.Fatalf("reset difference %#v", event)
	}
}
func TestWatchDrainsBeforeReconnect(t *testing.T) {
	first, second := newFake(2, false), newFake(2, false)
	var mu sync.Mutex
	calls := 0
	dial := func(context.Context, mtproto.Options) (connection, error) {
		mu.Lock()
		defer mu.Unlock()
		calls++
		if calls == 1 {
			return first, nil
		}
		return second, nil
	}
	c := fakeOpen(t, 2, dial)
	c.mu.Lock()
	c.authorized = true
	c.mu.Unlock()
	first.updates <- &schema.CUpdateShortMessage{Pts: 1, PtsCount: 1}
	first.Close()
	select {
	case value := <-c.Updates():
		if _, ok := value.(*schema.CUpdateShortMessage); !ok {
			t.Fatalf("first update %T", value)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("missing buffered update")
	}
	select {
	case value := <-c.Updates():
		if _, ok := value.(*schema.CUpdatesTooLong); !ok {
			t.Fatalf("reconnect marker %T", value)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("missing reconnect marker")
	}
}

func TestUpdateSyncUserSuppliedChannelCheckpoint(t *testing.T) {
	f := newFake(2, false)
	f.invoke = func(r schema.Request) (any, error) {
		switch v := r.(type) {
		case *schema.FUpdatesGetState:
			return &schema.CUpdatesState{Pts: 1, Date: 1}, nil
		case *schema.FUpdatesGetChannelDifference:
			if v.Pts != 5 {
				t.Errorf("wrong pts %d", v.Pts)
			}
			return &schema.CUpdatesChannelDifferenceEmpty{Final: true, Pts: 8}, nil
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	c.mu.Lock()
	c.authorized = true
	c.mu.Unlock()
	stream, err := c.startUpdateSync(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	nextEvent(t, stream)
	f.updates <- &schema.CUpdates{Updates: []schema.TUpdate{&schema.CUpdateChannelTooLong{ChannelId: 77}}}
	event := nextEvent(t, stream)
	if !errors.Is(event.Err, ErrChannelStateMissing) {
		t.Fatalf("missing state %#v", event)
	}
	if err = stream.RecoverChannel(context.Background(), 77, ChannelState{Pts: 5, HasPts: true, AccessHash: 99, HasAccessHash: true}); err != nil {
		t.Fatal(err)
	}
	if event = nextEvent(t, stream); !event.State.Channels[77].Pending {
		t.Fatalf("missing recovery checkpoint %#v", event)
	}
	event = nextEvent(t, stream)
	if event.ChannelID != 77 || event.State.Channels[77].Pts != 8 {
		t.Fatalf("recovery %#v", event)
	}
}

func TestDuplicateSequenceKeepsNewPtsUpdates(t *testing.T) {
	f := newFake(2, false)
	f.invoke = func(r schema.Request) (any, error) {
		switch r.(type) {
		case *schema.FUpdatesGetState:
			return &schema.CUpdatesState{Pts: 10, Date: 100, Seq: 5}, nil
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	c.mu.Lock()
	c.authorized = true
	c.mu.Unlock()
	stream, err := c.startUpdateSync(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	nextEvent(t, stream)
	f.updates <- &schema.CUpdates{Seq: 5, Date: 101, Updates: []schema.TUpdate{&schema.CUpdateDeleteMessages{Pts: 11, PtsCount: 1}, &schema.CUpdateUserName{}}}
	event := nextEvent(t, stream)
	result, ok := event.Value.(*schema.CUpdates)
	if !ok || len(result.Updates) != 1 || event.State.Pts != 11 || event.State.Seq != 5 || event.State.Date != 100 {
		t.Fatalf("independent points lost: %#v", event)
	}
}

func TestUpdateStatePersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "updates.json")
	state := UpdateState{Pts: 3, Qts: 4, Date: 100, Seq: 5, Channels: map[int64]ChannelState{77: {Pts: 9, HasPts: true, AccessHash: -42, HasAccessHash: true}}}
	if err := SaveUpdateState(path, state); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadUpdateState(path)
	if err != nil || !reflect.DeepEqual(loaded, state) {
		t.Fatalf("checkpoint %#v: %v", loaded, err)
	}
	state.Pts = 4
	if err = SaveUpdateState(path, state); err != nil {
		t.Fatal(err)
	}
	loaded, err = LoadUpdateState(path)
	if err != nil || loaded.Pts != 4 {
		t.Fatalf("replacement %#v: %v", loaded, err)
	}
	if err = os.WriteFile(path, []byte("not json"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = LoadUpdateState(path); err == nil {
		t.Fatal("accepted corrupt checkpoint")
	}
	if err = SaveUpdateState(path, UpdateState{Pts: -1}); err == nil {
		t.Fatal("accepted negative points")
	}
}

func TestSyncRecoversAfterReconnect(t *testing.T) {
	first, second := newFake(2, false), newFake(2, false)
	first.invoke = func(r schema.Request) (any, error) {
		switch r.(type) {
		case *schema.FUpdatesGetDifference:
			return &schema.CUpdatesDifferenceEmpty{Date: 10, Seq: 1}, nil
		}
		return nil, errors.New("unexpected first request")
	}
	second.invoke = func(r schema.Request) (any, error) {
		switch v := r.(type) {
		case *schema.FUpdatesGetDifference:
			if v.Pts != 5 {
				t.Errorf("resume pts %d", v.Pts)
			}
			return &schema.CUpdatesDifference{State: &schema.CUpdatesState{Pts: 7, Date: 11, Seq: 2}}, nil
		}
		return nil, errors.New("unexpected second request")
	}
	var mu sync.Mutex
	calls := 0
	dial := func(context.Context, mtproto.Options) (connection, error) {
		mu.Lock()
		defer mu.Unlock()
		calls++
		if calls == 1 {
			return first, nil
		}
		return second, nil
	}
	c := fakeOpen(t, 2, dial)
	c.mu.Lock()
	c.authorized = true
	c.mu.Unlock()
	initial := UpdateState{Pts: 5, Date: 10, Seq: 1}
	stream, err := c.startUpdateSync(context.Background(), &initial)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	nextEvent(t, stream)
	first.Close()
	event := nextEvent(t, stream)
	if event.State.Pts != 7 || event.State.Seq != 2 {
		t.Fatalf("reconnect recovery %#v", event)
	}
}

func TestUnsequencedEnvelopeUpdatesDate(t *testing.T) {
	f := newFake(2, false)
	f.invoke = func(r schema.Request) (any, error) {
		if _, ok := r.(*schema.FUpdatesGetState); ok {
			return &schema.CUpdatesState{Pts: 1, Date: 1}, nil
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	c.mu.Lock()
	c.authorized = true
	c.mu.Unlock()
	stream, err := c.startUpdateSync(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	nextEvent(t, stream)
	f.updates <- &schema.CUpdates{Date: 3, Seq: 0, Updates: []schema.TUpdate{&schema.CUpdateUserName{}}}
	if event := nextEvent(t, stream); event.State.Date != 3 {
		t.Fatalf("date did not advance: %#v", event.State)
	}
}

func TestChannelMarkerProvidesInitialPts(t *testing.T) {
	f := newFake(2, false)
	f.invoke = func(r schema.Request) (any, error) {
		switch v := r.(type) {
		case *schema.FUpdatesGetState:
			return &schema.CUpdatesState{Pts: 1, Date: 1}, nil
		case *schema.FUpdatesGetChannelDifference:
			if v.Pts != 12 {
				t.Errorf("initial pts %d", v.Pts)
			}
			return &schema.CUpdatesChannelDifferenceEmpty{Final: true, Pts: 12}, nil
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	c.mu.Lock()
	c.authorized = true
	c.mu.Unlock()
	stream, err := c.startUpdateSync(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	nextEvent(t, stream)
	pts := int32(12)
	hash := int64(77)
	f.updates <- &schema.CUpdates{Chats: []schema.TChat{&schema.CChannel{Id: 55, AccessHash: &hash}}, Updates: []schema.TUpdate{&schema.CUpdateChannelTooLong{ChannelId: 55, Pts: &pts}}}
	warning := nextEvent(t, stream)
	if !warning.Gap || warning.State.Channels[55].Pts != 12 {
		t.Fatalf("baseline %#v", warning)
	}
	diff := nextEvent(t, stream)
	if diff.ChannelID != 55 || diff.Err != nil {
		t.Fatalf("difference %#v", diff)
	}
	if marker := nextEvent(t, stream); marker.Err != nil {
		t.Fatalf("marker %#v", marker)
	}
}

func TestUpdateSyncQtsAndMixedCounters(t *testing.T) {
	f := newFake(2, false)
	f.invoke = func(r schema.Request) (any, error) {
		if _, ok := r.(*schema.FUpdatesGetState); ok {
			return &schema.CUpdatesState{Pts: 10, Qts: 4, Date: 100, Seq: 1}, nil
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	c.mu.Lock()
	c.authorized = true
	c.mu.Unlock()
	stream, err := c.startUpdateSync(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	nextEvent(t, stream)
	f.updates <- &schema.CUpdates{Date: 101, Seq: 2, Updates: []schema.TUpdate{&schema.CUpdateDeleteMessages{Pts: 11, PtsCount: 1}, &schema.CUpdateBotStopped{Qts: 5}, &schema.CUpdateUserName{}}}
	event := nextEvent(t, stream)
	if event.State.Pts != 11 || event.State.Qts != 5 || event.State.Seq != 2 {
		t.Fatalf("mixed counters %#v", event.State)
	}
}

func TestCommonDifferenceAdvancesChannelCounters(t *testing.T) {
	f := newFake(2, false)
	f.invoke = func(r schema.Request) (any, error) {
		switch v := r.(type) {
		case *schema.FUpdatesGetDifference:
			return &schema.CUpdatesDifference{OtherUpdates: []schema.TUpdate{&schema.CUpdateDeleteChannelMessages{ChannelId: 77, Pts: 7, PtsCount: 1}}, State: &schema.CUpdatesState{Pts: 12, Date: 11, Seq: 2}}, nil
		case *schema.FUpdatesGetChannelDifference:
			if v.Pts != 5 {
				t.Errorf("channel pts %d", v.Pts)
			}
			return &schema.CUpdatesChannelDifferenceEmpty{Pts: 6, Final: true}, nil
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	c.mu.Lock()
	c.authorized = true
	c.mu.Unlock()
	initial := UpdateState{Pts: 10, Date: 10, Seq: 1, Channels: map[int64]ChannelState{77: {Pts: 5, HasPts: true, AccessHash: 99, HasAccessHash: true}}}
	stream, err := c.startUpdateSync(context.Background(), &initial)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	if event := nextEvent(t, stream); !event.State.Channels[77].Pending {
		t.Fatalf("missing recovery checkpoint %#v", event)
	}
	channelEvent := nextEvent(t, stream)
	if channelEvent.ChannelID != 77 || channelEvent.State.Pts != 10 || channelEvent.State.Channels[77].Pts != 6 {
		t.Fatalf("channel recovery %#v", channelEvent)
	}
	event := nextEvent(t, stream)
	diff, ok := event.Value.(*schema.CUpdatesDifference)
	if !ok || len(diff.OtherUpdates) != 1 || event.State.Pts != 12 || event.State.Channels[77].Pts != 7 {
		t.Fatalf("common difference %#v", event)
	}
}

func TestPendingChannelRecoveryResumesFromCheckpoint(t *testing.T) {
	f := newFake(2, false)
	f.invoke = func(r schema.Request) (any, error) {
		switch v := r.(type) {
		case *schema.FUpdatesGetDifference:
			return &schema.CUpdatesDifferenceEmpty{Date: 10, Seq: 1}, nil
		case *schema.FUpdatesGetChannelDifference:
			if v.Pts != 5 {
				t.Errorf("pending pts %d", v.Pts)
			}
			return &schema.CUpdatesChannelDifferenceEmpty{Final: true, Pts: 8}, nil
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	c.mu.Lock()
	c.authorized = true
	c.mu.Unlock()
	initial := UpdateState{Pts: 2, Date: 10, Seq: 1, Channels: map[int64]ChannelState{77: {Pts: 5, HasPts: true, AccessHash: 99, HasAccessHash: true, Pending: true}}}
	path := filepath.Join(t.TempDir(), "checkpoint.json")
	if err := SaveUpdateState(path, initial); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadUpdateState(path)
	if err != nil {
		t.Fatal(err)
	}
	stream, err := c.startUpdateSync(context.Background(), &loaded)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	if event := nextEvent(t, stream); !event.State.Channels[77].Pending {
		t.Fatal("pending state was not retained")
	}
	event := nextEvent(t, stream)
	channel := event.State.Channels[77]
	if event.ChannelID != 77 || channel.Pts != 8 || channel.Pending {
		t.Fatalf("pending recovery %#v", event)
	}
}

func TestLogoutStopsUpdateStream(t *testing.T) {
	f := newFake(2, false)
	f.invoke = func(r schema.Request) (any, error) {
		switch r.(type) {
		case *schema.FUpdatesGetState:
			return &schema.CUpdatesState{Pts: 1, Date: 1}, nil
		case *schema.FAuthLogOut:
			return &schema.CAuthLoggedOut{}, nil
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	c.mu.Lock()
	c.authorized = true
	c.mu.Unlock()
	stream, err := c.startUpdateSync(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	nextEvent(t, stream)
	if _, err = c.logOut(context.Background()); err != nil {
		t.Fatal(err)
	}
	select {
	case <-stream.Done():
		if !errors.Is(stream.Err(), ErrLoggedOut) {
			t.Fatalf("stream error %v", stream.Err())
		}
	case <-time.After(time.Second):
		t.Fatal("stream survived logout")
	}
}

func TestDifferenceMarksChannelRecoveryPending(t *testing.T) {
	f := newFake(2, false)
	f.invoke = func(r schema.Request) (any, error) {
		switch r.(type) {
		case *schema.FUpdatesGetDifference:
			return &schema.CUpdatesDifference{OtherUpdates: []schema.TUpdate{&schema.CUpdateChannelTooLong{ChannelId: 77}}, State: &schema.CUpdatesState{Pts: 6, Date: 10, Seq: 2}}, nil
		case *schema.FUpdatesGetChannelDifference:
			return &schema.CUpdatesChannelDifferenceEmpty{Final: true, Pts: 8}, nil
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	c.mu.Lock()
	c.authorized = true
	c.mu.Unlock()
	initial := UpdateState{Pts: 5, Date: 10, Seq: 1, Channels: map[int64]ChannelState{77: {Pts: 5, HasPts: true, AccessHash: 99, HasAccessHash: true}}}
	stream, err := c.startUpdateSync(context.Background(), &initial)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	first := nextEvent(t, stream)
	if !first.State.Channels[77].Pending || first.State.Pts != 6 {
		t.Fatalf("pending checkpoint %#v", first)
	}
	second := nextEvent(t, stream)
	if second.ChannelID != 77 || second.State.Channels[77].Pending || second.State.Channels[77].Pts != 8 {
		t.Fatalf("channel result %#v", second)
	}
}

func TestDifferenceChannelMarkerInitializesPts(t *testing.T) {
	f := newFake(2, false)
	pts := int32(12)
	hash := int64(77)
	f.invoke = func(r schema.Request) (any, error) {
		switch v := r.(type) {
		case *schema.FUpdatesGetDifference:
			return &schema.CUpdatesDifference{Chats: []schema.TChat{&schema.CChannel{Id: 55, AccessHash: &hash}}, OtherUpdates: []schema.TUpdate{&schema.CUpdateChannelTooLong{ChannelId: 55, Pts: &pts}}, State: &schema.CUpdatesState{Pts: 2, Date: 10, Seq: 1}}, nil
		case *schema.FUpdatesGetChannelDifference:
			if v.Pts != 12 {
				t.Errorf("pts %d", v.Pts)
			}
			return &schema.CUpdatesChannelDifferenceEmpty{Final: true, Pts: 13}, nil
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	c.mu.Lock()
	c.authorized = true
	c.mu.Unlock()
	initial := UpdateState{Pts: 1, Date: 1}
	stream, err := c.startUpdateSync(context.Background(), &initial)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	warning := nextEvent(t, stream)
	if !warning.Gap || warning.State.Channels[55].Pts != 12 {
		t.Fatalf("baseline %#v", warning)
	}
	common := nextEvent(t, stream)
	if common.State.Pts != 2 || !common.State.Channels[55].Pending {
		t.Fatalf("common %#v", common)
	}
	channel := nextEvent(t, stream)
	if channel.ChannelID != 55 || channel.State.Channels[55].Pts != 13 || channel.State.Channels[55].Pending {
		t.Fatalf("channel %#v", channel)
	}
}

func TestRPCUpdatesEnterSynchronizedStream(t *testing.T) {
	f := newFake(2, false)
	f.invoke = func(r schema.Request) (any, error) {
		switch r.(type) {
		case *schema.FUpdatesGetState:
			return &schema.CUpdatesState{Pts: 10, Date: 1}, nil
		case *schema.FMessagesSendMessage:
			return &schema.CUpdateShortSentMessage{Pts: 11, PtsCount: 1}, nil
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	c.mu.Lock()
	c.authorized = true
	c.mu.Unlock()
	stream, err := c.startUpdateSync(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	nextEvent(t, stream)
	if _, err = c.Invoke(context.Background(), &schema.FMessagesSendMessage{}); err != nil {
		t.Fatal(err)
	}
	event := nextEvent(t, stream)
	if _, ok := event.Value.(*schema.CUpdateShortSentMessage); !ok || event.State.Pts != 11 {
		t.Fatalf("RPC update %#v", event)
	}
}

func TestZeroQtsIsDeliveredAndDoesNotResetState(t *testing.T) {
	f := newFake(2, false)
	f.invoke = func(r schema.Request) (any, error) {
		switch r.(type) {
		case *schema.FUpdatesGetDifference:
			return &schema.CUpdatesDifference{State: &schema.CUpdatesState{Pts: 1, Qts: 0, Date: 10, Seq: 1}}, nil
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	c.mu.Lock()
	c.authorized = true
	c.mu.Unlock()
	initial := UpdateState{Pts: 1, Qts: 4, Date: 10, Seq: 1}
	stream, err := c.startUpdateSync(context.Background(), &initial)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	if event := nextEvent(t, stream); event.State.Qts != 4 {
		t.Fatalf("qts was reset: %#v", event.State)
	}
	f.updates <- &schema.CUpdates{Updates: []schema.TUpdate{&schema.CUpdateBotStopped{Qts: 0}}}
	event := nextEvent(t, stream)
	if event.State.Qts != 4 || len(event.Value.(*schema.CUpdates).Updates) != 1 {
		t.Fatalf("zero-qts update lost: %#v", event)
	}
}

func TestDifferenceWaitsForEventAcknowledgement(t *testing.T) {
	f := newFake(2, false)
	called := make(chan int32, 4)
	f.invoke = func(r schema.Request) (any, error) {
		if v, ok := r.(*schema.FUpdatesGetDifference); ok {
			called <- v.Qts
			if v.Qts == 1 {
				return &schema.CUpdatesDifferenceSlice{IntermediateState: &schema.CUpdatesState{Pts: 2, Qts: 2, Date: 10, Seq: 1}}, nil
			}
			return &schema.CUpdatesDifferenceEmpty{Date: 10, Seq: 1}, nil
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	c.mu.Lock()
	c.authorized = true
	c.mu.Unlock()
	state := UpdateState{Pts: 1, Qts: 1, Date: 10, Seq: 1}
	stream, err := c.startUpdateSync(context.Background(), &state)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	if qts := <-called; qts != 1 {
		t.Fatalf("first qts %d", qts)
	}
	var first UpdateEvent
	select {
	case first = <-stream.Events():
	case <-time.After(time.Second):
		t.Fatal("missing first page")
	}
	select {
	case qts := <-called:
		t.Fatalf("advanced to qts %d before event acknowledgement", qts)
	case <-time.After(50 * time.Millisecond):
	}
	path := filepath.Join(t.TempDir(), "checkpoint.json")
	if err = SaveUpdateState(path, first.State); err != nil {
		t.Fatal(err)
	}
	first.Ack()
	first.Ack()
	select {
	case qts := <-called:
		if qts != 2 {
			t.Fatalf("next qts %d", qts)
		}
	case <-time.After(time.Second):
		t.Fatal("second page did not start")
	}
	nextEvent(t, stream)
}
