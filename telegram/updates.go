package telegram

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"reflect"
	"sort"
	"sync"
	"time"

	"github.com/IMXD20/gaespagram/mtproto"
	"github.com/IMXD20/gaespagram/schema"
)

// ChannelState is the saved update position and access hash for a channel.
type ChannelState struct {
	Pts           int32
	HasPts        bool
	AccessHash    int64
	HasAccessHash bool
	Pending       bool
}

// UpdateState is a checkpoint. Save a checkpoint only after processing its event.
type UpdateState struct {
	Pts, Qts, Date, Seq int32
	Channels            map[int64]ChannelState
}

// UpdateEvent holds a live update, a recovered difference, or a gap notice.
// Value is a schema.TUpdates, schema.TUpdatesDifference, or
// schema.TUpdatesChannelDifference. State is the checkpoint after Value.
type UpdateEvent struct {
	Value     any
	State     UpdateState
	ChannelID int64
	Gap       bool
	Err       error
	ack       *updateAck
}
type updateAck struct {
	once sync.Once
	done chan struct{}
}

// Ack confirms that the application has processed and saved this event's state.
// The synchronizer waits for this confirmation before advancing its checkpoint.
func (e UpdateEvent) Ack() {
	if e.ack != nil {
		e.ack.once.Do(func() { close(e.ack.done) })
	}
}

var ErrUpdateGap = errors.New("telegram: update gap could not be recovered")
var ErrLoggedOut = errors.New("telegram: account logged out")
var ErrChannelStateMissing = errors.New("telegram: channel update state or access hash is missing")

// UpdateStream serializes updates and recovers common and channel gaps.
type UpdateStream struct {
	client   *Client
	ctx      context.Context
	cancel   context.CancelFunc
	events   chan UpdateEvent
	done     chan struct{}
	mu       sync.Mutex
	err      error
	state    UpdateState
	channels chan channelRecovery
	authDone <-chan struct{}
}
type channelRecovery struct {
	id    int64
	state ChannelState
}

func cloneState(s UpdateState) UpdateState {
	out := s
	out.Channels = make(map[int64]ChannelState, len(s.Channels))
	for id, v := range s.Channels {
		out.Channels[id] = v
	}
	return out
}

// Events yields updates and difference pages in order until the stream stops.
func (u *UpdateStream) Events() <-chan UpdateEvent { return u.events }

// Done closes when the stream stops.
func (u *UpdateStream) Done() <-chan struct{} { return u.done }

// Err reports the terminal error, if any.
func (u *UpdateStream) Err() error { u.mu.Lock(); defer u.mu.Unlock(); return u.err }

// Close stops the stream. A checkpoint from the last processed event can be
// passed to StartUpdateSync to resume.
func (u *UpdateStream) Close() { u.cancel(); <-u.done }

// RecoverChannel supplies a previously saved channel checkpoint and schedules
// a channel-difference request. Results arrive on Events.
func (u *UpdateStream) RecoverChannel(ctx context.Context, id int64, state ChannelState) error {
	if id <= 0 || !state.HasPts || !state.HasAccessHash || state.Pts < 0 {
		return errors.New("telegram: invalid channel checkpoint")
	}
	select {
	case u.channels <- channelRecovery{id: id, state: state}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-u.done:
		return errors.New("telegram: update stream closed")
	}
}

// StartUpdateSync consumes the client's update stream. With a saved checkpoint
// it first fetches missed updates; without one it starts at Telegram's current
// state. Consume either this stream or Client.Updates, not both.
func (c *Client) startUpdateSync(ctx context.Context, initial *UpdateState) (*UpdateStream, error) {
	c.mu.Lock()
	if !c.authorized {
		c.mu.Unlock()
		return nil, errors.New("telegram: account authorization is required for update synchronization")
	}
	if c.closed {
		c.mu.Unlock()
		return nil, errors.New("telegram: client closed")
	}
	if c.syncActive {
		c.mu.Unlock()
		return nil, errors.New("telegram: update synchronization already running")
	}
	c.syncActive = true
	authDone := c.authEpoch
	c.mu.Unlock()
	fail := func(err error) (*UpdateStream, error) {
		c.mu.Lock()
		c.syncActive = false
		c.mu.Unlock()
		return nil, err
	}
	state := UpdateState{Channels: make(map[int64]ChannelState)}
	if initial == nil {
		value, err := c.Invoke(ctx, &schema.FUpdatesGetState{})
		if err != nil {
			return fail(err)
		}
		current, ok := value.(*schema.CUpdatesState)
		if !ok {
			return fail(fmt.Errorf("telegram: unexpected updates state %T", value))
		}
		state = fromState(current, state)
		if err := validateUpdateState(state); err != nil {
			return fail(err)
		}
	} else {
		if err := validateUpdateState(*initial); err != nil {
			return fail(err)
		}
		state = cloneState(*initial)
	}
	streamCtx, cancel := context.WithCancel(ctx)
	u := &UpdateStream{client: c, ctx: streamCtx, cancel: cancel, events: make(chan UpdateEvent, 64), done: make(chan struct{}), state: state, channels: make(chan channelRecovery, 16), authDone: authDone}
	go u.run(initial != nil)
	return u, nil
}
func fromState(s *schema.CUpdatesState, previous UpdateState) UpdateState {
	qts := s.Qts
	// Some server responses omit the secondary sequence as zero.
	if qts <= 0 && previous.Qts > 0 {
		qts = previous.Qts
	} else if qts < 0 {
		qts = 0
	}
	return UpdateState{Pts: s.Pts, Qts: qts, Date: s.Date, Seq: s.Seq, Channels: previous.Channels}
}
func (u *UpdateStream) emit(value any, next UpdateState, channel int64, gap bool, err error) error {
	ack := &updateAck{done: make(chan struct{})}
	event := UpdateEvent{Value: value, State: cloneState(next), ChannelID: channel, Gap: gap, Err: err, ack: ack}
	select {
	case u.events <- event:
	case <-u.ctx.Done():
		return u.ctx.Err()
	case <-u.client.ctx.Done():
		return context.Canceled
	case <-u.authDone:
		return ErrLoggedOut
	}
	select {
	case <-ack.done:
		u.state = next
		return nil
	case <-u.ctx.Done():
		return u.ctx.Err()
	case <-u.client.ctx.Done():
		return context.Canceled
	case <-u.authDone:
		return ErrLoggedOut
	}
}
func (u *UpdateStream) run(catchUp bool) {
	defer close(u.done)
	defer close(u.events)
	defer func() { u.client.mu.Lock(); u.client.syncActive = false; u.client.mu.Unlock() }()
	var err error
	if catchUp {
		err = u.recoverAll()
	} else {
		err = u.emit(nil, u.state, 0, false, nil)
	}
	idle := time.NewTimer(15 * time.Minute)
	defer idle.Stop()
	for err == nil {
		select {
		case <-u.ctx.Done():
			err = u.ctx.Err()
		case <-u.client.ctx.Done():
			err = context.Canceled
		case <-u.authDone:
			err = ErrLoggedOut
		case <-idle.C:
			err = u.recoverAll()
			idle.Reset(15 * time.Minute)
		case request := <-u.channels:
			next := cloneState(u.state)
			request.state.Pending = false
			next.Channels[request.id] = request.state
			u.state = next
			err = u.recoverChannel(request.id)
		case update, ok := <-u.client.Updates():
			if !ok {
				err = context.Canceled
				break
			}
			if !idle.Stop() {
				select {
				case <-idle.C:
				default:
				}
			}
			idle.Reset(15 * time.Minute)
			err = u.process(update)
		}
	}
	select {
	case <-u.authDone:
		err = ErrLoggedOut
	default:
	}
	if !errors.Is(err, context.Canceled) {
		u.mu.Lock()
		u.err = err
		u.mu.Unlock()
	}
}
func rememberChats(state *UpdateState, chats []schema.TChat) {
	for _, chat := range chats {
		switch v := chat.(type) {
		case *schema.CChannel:
			if v.AccessHash != nil && !v.Min {
				ch := state.Channels[v.Id]
				ch.AccessHash = *v.AccessHash
				ch.HasAccessHash = true
				state.Channels[v.Id] = ch
			}
		case *schema.CChannelForbidden:
			ch := state.Channels[v.Id]
			ch.AccessHash = v.AccessHash
			ch.HasAccessHash = true
			state.Channels[v.Id] = ch
		}
	}
}
func (u *UpdateStream) recoverAll() error {
	if err := u.recoverCommon(); err != nil {
		return err
	}
	var ids []int64
	for id, state := range u.state.Channels {
		if state.Pending {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		if err := u.recoverChannel(id); err != nil {
			return err
		}
	}
	return nil
}

// invokeRecovery retries only difference/state reads after transport failures.
// The checkpoint cannot advance until emit has been acknowledged, so a retry
// uses the same counters and cannot acknowledge an unprocessed difference page.
func (u *UpdateStream) invokeRecovery(request schema.Request) (any, error) {
	delay := 250 * time.Millisecond
	for {
		value, err := u.client.Invoke(u.ctx, request)
		if err == nil {
			return value, nil
		}
		if u.ctx.Err() != nil {
			return nil, u.ctx.Err()
		}
		var rpcErr *schema.RPCError
		var delivery *mtproto.DeliveryError
		var network net.Error
		if errors.As(err, &rpcErr) || !(errors.As(err, &delivery) || errors.As(err, &network) || errors.Is(err, mtproto.ErrClosed) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)) {
			return nil, err
		}
		timer := time.NewTimer(delay)
		select {
		case <-timer.C:
		case <-u.ctx.Done():
			timer.Stop()
			return nil, u.ctx.Err()
		case <-u.client.ctx.Done():
			timer.Stop()
			return nil, context.Canceled
		case <-u.authDone:
			timer.Stop()
			return nil, ErrLoggedOut
		}
		if delay < 8*time.Second {
			delay *= 2
		}
	}
}

func (u *UpdateStream) recoverCommon() error {
	resetPending := false
	for page := 0; page < 10000; page++ {
		old := u.state
		value, err := u.invokeRecovery(&schema.FUpdatesGetDifference{Pts: old.Pts, Date: old.Date, Qts: old.Qts})
		if err != nil {
			return err
		}
		next := cloneState(old)
		var final bool
		var channelUpdates []schema.TUpdate
		var tooLong bool
		switch d := value.(type) {
		case *schema.CUpdatesDifferenceEmpty:
			next.Date = d.Date
			next.Seq = d.Seq
			final = true
		case *schema.CUpdatesDifference:
			state, ok := d.State.(*schema.CUpdatesState)
			if !ok {
				return errors.New("telegram: invalid difference state")
			}
			rememberChats(&next, d.Chats)
			next = fromState(state, next)
			channelUpdates = d.OtherUpdates
			final = true
		case *schema.CUpdatesDifferenceSlice:
			state, ok := d.IntermediateState.(*schema.CUpdatesState)
			if !ok {
				return errors.New("telegram: invalid intermediate difference state")
			}
			rememberChats(&next, d.Chats)
			next = fromState(state, next)
			channelUpdates = d.OtherUpdates
		case *schema.CUpdatesDifferenceTooLong:
			tooLong = true
			final = true
		default:
			return fmt.Errorf("telegram: unexpected difference %T", value)
		}
		if tooLong {
			if resetPending {
				return errors.New("telegram: difference remains too long after state reset")
			}
			current, err := u.invokeRecovery(&schema.FUpdatesGetState{})
			if err != nil {
				return err
			}
			state, ok := current.(*schema.CUpdatesState)
			if !ok {
				return errors.New("telegram: invalid reset state")
			}
			next = fromState(state, next)
			if err = validateUpdateState(next); err != nil {
				return err
			}
			if err = u.emit(value, next, 0, true, ErrUpdateGap); err != nil {
				return err
			}
			resetPending = true
			continue
		}
		if err := validateUpdateState(next); err != nil {
			return err
		}
		if !final && old.Pts == next.Pts && old.Qts == next.Qts && old.Date == next.Date && old.Seq == next.Seq {
			return errors.New("telegram: update difference did not advance")
		}
		value, next, channelUpdates, err = u.prepareDifferenceChannels(value, next, channelUpdates)
		if err != nil {
			return err
		}
		for _, item := range channelUpdates {
			if marker, ok := item.(*schema.CUpdateChannelTooLong); ok && marker.ChannelId > 0 {
				ch := next.Channels[marker.ChannelId]
				ch.Pending = true
				next.Channels[marker.ChannelId] = ch
			}
		}
		if err = u.emit(value, next, 0, false, nil); err != nil {
			return err
		}
		for _, update := range channelUpdates {
			if tooLong, ok := update.(*schema.CUpdateChannelTooLong); ok {
				if err = u.recoverChannel(tooLong.ChannelId); err != nil {
					return err
				}
			}
		}
		if final {
			return nil
		}
	}
	return errors.New("telegram: update difference page limit exceeded")
}

// prepareDifferenceChannels advances channel counters in common difference
// pages before publishing them. Missing channel ranges are recovered first.
func (u *UpdateStream) prepareDifferenceChannels(value any, next UpdateState, items []schema.TUpdate) (any, UpdateState, []schema.TUpdate, error) {
	if len(items) == 0 {
		return value, next, items, nil
	}
	filtered := make([]schema.TUpdate, 0, len(items))
	for _, item := range items {
		if marker, ok := item.(*schema.CUpdateChannelTooLong); ok {
			if marker.ChannelId > 0 && marker.Pts != nil && *marker.Pts > 0 {
				ch := next.Channels[marker.ChannelId]
				if !ch.HasPts {
					ch.Pts = *marker.Pts
					ch.HasPts = true
					ch.Pending = true
					checkpoint := cloneState(u.state)
					checkpoint.Channels[marker.ChannelId] = ch
					if err := u.emit(nil, checkpoint, marker.ChannelId, true, ErrChannelStateMissing); err != nil {
						return nil, next, nil, err
					}
					next.Channels[marker.ChannelId] = ch
				}
			}
			filtered = append(filtered, item)
			continue
		}
		id, isChannel := channelForUpdate(item)
		if !isChannel {
			filtered = append(filtered, item)
			continue
		}
		if id <= 0 {
			if err := u.emit(nil, u.state, id, true, ErrChannelStateMissing); err != nil {
				return nil, next, nil, err
			}
			filtered = append(filtered, item)
			continue
		}
		trial := cloneState(next)
		apply, gap, baseline := applyOne(&trial, item)
		if gap != nil {
			previous := u.state.Channels[id]
			metadata := next.Channels[id]
			if metadata.HasAccessHash {
				previous.AccessHash = metadata.AccessHash
				previous.HasAccessHash = true
			}
			u.state.Channels[id] = previous
			if !previous.HasPts || !previous.HasAccessHash {
				if err := u.emit(nil, u.state, id, true, ErrChannelStateMissing); err != nil {
					return nil, next, nil, err
				}
				filtered = append(filtered, item)
				continue
			}
			if err := u.recoverChannel(id); err != nil {
				return nil, next, nil, err
			}
			recovered := u.state.Channels[id]
			if metadata.HasAccessHash {
				recovered.AccessHash = metadata.AccessHash
				recovered.HasAccessHash = true
			}
			next.Channels[id] = recovered
			trial = cloneState(next)
			apply, gap, baseline = applyOne(&trial, item)
			if gap != nil {
				if err := u.emit(nil, u.state, id, true, ErrUpdateGap); err != nil {
					return nil, next, nil, err
				}
				filtered = append(filtered, item)
				continue
			}
		}
		if baseline {
			if err := u.emit(nil, u.state, id, true, ErrChannelStateMissing); err != nil {
				return nil, next, nil, err
			}
		}
		next = trial
		if apply {
			filtered = append(filtered, item)
		}
	}
	switch d := value.(type) {
	case *schema.CUpdatesDifference:
		copy := *d
		copy.OtherUpdates = filtered
		value = &copy
	case *schema.CUpdatesDifferenceSlice:
		copy := *d
		copy.OtherUpdates = filtered
		value = &copy
	}
	return value, next, filtered, nil
}
func (u *UpdateStream) recoverChannel(id int64) error {
	channel, ok := u.state.Channels[id]
	if !ok || !channel.HasPts || !channel.HasAccessHash {
		next := cloneState(u.state)
		channel.Pending = true
		next.Channels[id] = channel
		return u.emit(nil, next, id, true, ErrChannelStateMissing)
	}
	if !channel.Pending {
		next := cloneState(u.state)
		channel.Pending = true
		next.Channels[id] = channel
		if err := u.emit(nil, next, id, false, nil); err != nil {
			return err
		}
	}
	for page := 0; page < 10000; page++ {
		old := u.state
		previous := old.Channels[id]
		request := &schema.FUpdatesGetChannelDifference{Channel: &schema.CInputChannel{ChannelId: id, AccessHash: previous.AccessHash}, Filter: &schema.CChannelMessagesFilterEmpty{}, Pts: previous.Pts, Limit: 100}
		value, err := u.invokeRecovery(request)
		if err != nil {
			return err
		}
		next := cloneState(old)
		state := next.Channels[id]
		final := false
		gap := false
		switch d := value.(type) {
		case *schema.CUpdatesChannelDifferenceEmpty:
			state.Pts = d.Pts
			final = d.Final
		case *schema.CUpdatesChannelDifference:
			state.Pts = d.Pts
			final = d.Final
			rememberChats(&next, d.Chats)
		case *schema.CUpdatesChannelDifferenceTooLong:
			dialog, ok := d.Dialog.(*schema.CDialog)
			if !ok || dialog.Pts == nil {
				return errors.New("telegram: channel difference has no pts")
			}
			state.Pts = *dialog.Pts
			final = d.Final
			gap = true
			rememberChats(&next, d.Chats)
		default:
			return fmt.Errorf("telegram: unexpected channel difference %T", value)
		}
		if state.Pts < previous.Pts {
			return errors.New("telegram: channel difference regressed")
		}
		if !final && state.Pts == previous.Pts {
			return errors.New("telegram: channel difference did not advance")
		}
		if metadata := next.Channels[id]; metadata.HasAccessHash {
			state.AccessHash = metadata.AccessHash
			state.HasAccessHash = true
		}
		state.HasPts = true
		state.Pending = !final
		next.Channels[id] = state
		var warning error
		if gap {
			warning = ErrUpdateGap
		}
		if err = u.emit(value, next, id, gap, warning); err != nil {
			return err
		}
		if final {
			return nil
		}
	}
	return errors.New("telegram: channel difference page limit exceeded")
}

// counters reads schema-generated counters without relying on a fixed list of
// constructors. Reflection is limited to incoming updates, not wire decoding.
func counters(value any) (pts, count, qts int32, hasPts, hasQts bool) {
	v := reflect.ValueOf(value)
	if !v.IsValid() || v.Kind() != reflect.Pointer || v.IsNil() {
		return
	}
	v = v.Elem()
	if v.Kind() != reflect.Struct {
		return
	}
	if p, n := v.FieldByName("Pts"), v.FieldByName("PtsCount"); p.IsValid() && n.IsValid() && p.Kind() == reflect.Int32 && n.Kind() == reflect.Int32 {
		pts = int32(p.Int())
		count = int32(n.Int())
		hasPts = true
	}
	if q := v.FieldByName("Qts"); q.IsValid() && q.Kind() == reflect.Int32 {
		qts = int32(q.Int())
		// A zero qts denotes an unsequenced update and may carry useful data.
		hasQts = qts != 0
	}
	return
}
func peerChannel(peer schema.TPeer) (int64, bool) {
	v, ok := peer.(*schema.CPeerChannel)
	if !ok || v == nil {
		return 0, false
	}
	return v.ChannelId, true
}
func messageChannel(m schema.TMessage) (int64, bool) {
	switch v := m.(type) {
	case *schema.CMessage:
		return peerChannel(v.PeerId)
	case *schema.CMessageService:
		return peerChannel(v.PeerId)
	case *schema.CMessageEmpty:
		if v.PeerId != nil {
			return peerChannel(*v.PeerId)
		}
	}
	return 0, false
}
func channelForUpdate(v schema.TUpdate) (int64, bool) {
	switch x := v.(type) {
	case *schema.CUpdateNewChannelMessage:
		id, ok := messageChannel(x.Message)
		if !ok {
			return -1, true
		}
		return id, true
	case *schema.CUpdateEditChannelMessage:
		id, ok := messageChannel(x.Message)
		if !ok {
			return -1, true
		}
		return id, true
	case *schema.CUpdateDeleteChannelMessages:
		return x.ChannelId, true
	case *schema.CUpdateChannelWebPage:
		return x.ChannelId, true
	case *schema.CUpdatePinnedChannelMessages:
		return x.ChannelId, true
	case *schema.CUpdateMessageWidgetData:
		return peerChannel(x.Peer)
	case *schema.CUpdatePinnedMessages:
		return peerChannel(x.Peer)
	case *schema.CUpdateReadHistoryInbox:
		return peerChannel(x.Peer)
	case *schema.CUpdateReadHistoryOutbox:
		return peerChannel(x.Peer)
	}
	return 0, false
}

type updateGap struct {
	channel   int64
	marker    bool
	markerPts *int32
}

func advanceCounter(local, remote, count int32) (bool, bool) {
	if count < 0 || remote < 0 {
		return false, true
	}
	sum := int64(local) + int64(count)
	if sum > int64(remote) {
		return false, false
	}
	if sum < int64(remote) {
		return false, true
	}
	return true, false
}
func applyOne(state *UpdateState, update schema.TUpdate) (bool, *updateGap, bool) {
	pts, count, qts, hasPts, hasQts := counters(update)
	baseline := false
	if hasPts {
		if id, channel := channelForUpdate(update); channel {
			if id <= 0 {
				return false, &updateGap{channel: -1}, false
			}
			value := state.Channels[id]
			if !value.HasPts {
				if pts < count {
					return false, &updateGap{channel: id}, false
				}
				value.Pts = pts - count
				value.HasPts = true
				baseline = true
			}
			apply, gap := advanceCounter(value.Pts, pts, count)
			if gap {
				return false, &updateGap{channel: id}, false
			}
			if !apply {
				return false, nil, false
			}
			value.Pts = pts
			state.Channels[id] = value
		} else {
			apply, gap := advanceCounter(state.Pts, pts, count)
			if gap {
				return false, &updateGap{}, false
			}
			if !apply {
				return false, nil, false
			}
			state.Pts = pts
		}
	}
	if hasQts {
		apply, gap := advanceCounter(state.Qts, qts, 1)
		if gap {
			return false, &updateGap{}, false
		}
		if !apply {
			return false, nil, false
		}
		state.Qts = qts
	}
	return true, nil, baseline
}
func (u *UpdateStream) process(value schema.TUpdates) error {
	if _, ok := value.(*schema.CUpdatesTooLong); ok {
		return u.recoverAll()
	}
	resolvedMarkers := make(map[int64]bool)
	for attempt := 0; attempt < 3; attempt++ {
		next := cloneState(u.state)
		var seqStart, seqEnd, date int32
		var sequenceEnvelope bool
		var updates []schema.TUpdate
		switch v := value.(type) {
		case *schema.CUpdates:
			sequenceEnvelope = true
			seqStart = v.Seq
			seqEnd = v.Seq
			date = v.Date
			updates = v.Updates
			rememberChats(&next, v.Chats)
		case *schema.CUpdatesCombined:
			sequenceEnvelope = true
			seqStart = v.SeqStart
			seqEnd = v.Seq
			date = v.Date
			updates = v.Updates
			rememberChats(&next, v.Chats)
		case *schema.CUpdateShort:
			date = v.Date
			updates = []schema.TUpdate{v.Update}
		case *schema.CUpdateShortMessage:
			apply, gap := advanceCounter(next.Pts, v.Pts, v.PtsCount)
			if gap {
				if err := u.recoverAll(); err != nil {
					return err
				}
				continue
			}
			if !apply {
				return nil
			}
			next.Pts = v.Pts
		case *schema.CUpdateShortChatMessage:
			apply, gap := advanceCounter(next.Pts, v.Pts, v.PtsCount)
			if gap {
				if err := u.recoverAll(); err != nil {
					return err
				}
				continue
			}
			if !apply {
				return nil
			}
			next.Pts = v.Pts
		case *schema.CUpdateShortSentMessage:
			apply, gap := advanceCounter(next.Pts, v.Pts, v.PtsCount)
			if gap {
				if err := u.recoverAll(); err != nil {
					return err
				}
				continue
			}
			if !apply {
				return nil
			}
			next.Pts = v.Pts
		default:
			return u.emit(value, next, 0, false, nil)
		}
		if seqStart < 0 || seqEnd < 0 || (seqStart != 0 && seqEnd < seqStart) {
			return errors.New("telegram: invalid update sequence")
		}
		seqDuplicate := false
		if seqStart != 0 {
			seqDuplicate = int64(next.Seq)+1 > int64(seqStart)
			if int64(next.Seq)+1 < int64(seqStart) {
				if err := u.recoverAll(); err != nil {
					return err
				}
				continue
			}
		}
		filtered := make([]schema.TUpdate, 0, len(updates))
		var gap *updateGap
		var baselineIDs []int64
		for _, item := range updates {
			if seqDuplicate {
				_, _, _, hasPts, hasQts := counters(item)
				_, marker := item.(*schema.CUpdateChannelTooLong)
				if !hasPts && !hasQts && !marker {
					continue
				}
			}
			if t, ok := item.(*schema.CUpdateChannelTooLong); ok {
				if resolvedMarkers[t.ChannelId] {
					filtered = append(filtered, item)
					continue
				}
				gap = &updateGap{channel: t.ChannelId, marker: true, markerPts: t.Pts}
				break
			}
			apply, g, b := applyOne(&next, item)
			if g != nil {
				gap = g
				break
			}
			if b {
				id, _ := channelForUpdate(item)
				baselineIDs = append(baselineIDs, id)
			}
			if apply {
				filtered = append(filtered, item)
			}
		}
		if gap != nil {
			// Access hashes often arrive in the same envelope as a channel gap.
			if gap.channel != 0 {
				for id, ch := range next.Channels {
					old := u.state.Channels[id]
					if ch.HasAccessHash {
						old.AccessHash = ch.AccessHash
						old.HasAccessHash = true
						u.state.Channels[id] = old
					}
				}
				before := u.state.Channels[gap.channel]
				if !before.HasPts && gap.markerPts != nil && *gap.markerPts > 0 {
					baseline := cloneState(u.state)
					before.Pts = *gap.markerPts
					before.HasPts = true
					before.Pending = true
					baseline.Channels[gap.channel] = before
					if !before.HasAccessHash {
						return u.emit(value, baseline, gap.channel, true, ErrChannelStateMissing)
					}
					if err := u.emit(nil, baseline, gap.channel, true, ErrChannelStateMissing); err != nil {
						return err
					}
				}
				if !before.HasPts || !before.HasAccessHash {
					next := cloneState(u.state)
					if gap.channel > 0 {
						before.Pending = true
						next.Channels[gap.channel] = before
					}
					return u.emit(value, next, gap.channel, true, ErrChannelStateMissing)
				}
				if err := u.recoverChannel(gap.channel); err != nil {
					return err
				}
				after := u.state.Channels[gap.channel]
				if gap.marker {
					resolvedMarkers[gap.channel] = true
				} else if before.Pts == after.Pts {
					return u.emit(value, u.state, gap.channel, true, ErrUpdateGap)
				}
			} else {
				if err := u.recoverAll(); err != nil {
					return err
				}
			}
			continue
		}
		if seqDuplicate && len(filtered) == 0 {
			return nil
		}
		if seqEnd != 0 && !seqDuplicate {
			next.Seq = seqEnd
		}
		if sequenceEnvelope && date != 0 && !seqDuplicate {
			next.Date = date
		}
		switch v := value.(type) {
		case *schema.CUpdates:
			copy := *v
			copy.Updates = filtered
			value = &copy
		case *schema.CUpdatesCombined:
			copy := *v
			copy.Updates = filtered
			value = &copy
		case *schema.CUpdateShort:
			if len(filtered) == 0 {
				return nil
			}
		}
		for _, id := range baselineIDs {
			if err := u.emit(nil, u.state, id, true, ErrChannelStateMissing); err != nil {
				return err
			}
		}
		if err := u.emit(value, next, 0, false, nil); err != nil {
			return err
		}
		return nil
	}
	return ErrUpdateGap
}
