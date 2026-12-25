package telegram

import (
	"context"
	"errors"
	"sync"

	"github.com/IMXD20/gaespagram/schema"
)

// HandlerID identifies a registered callback in an UpdateHandlers registry.
type HandlerID uint64

// UpdateHandler receives each complete Telegram updates object.
type UpdateHandler func(context.Context, schema.TUpdates)

// UpdateObjectHandler receives each individual update carried by an envelope.
// Short message constructors are delivered as the schema.TUpdates object to
// UpdateHandler because they do not implement schema.TUpdate.
type UpdateObjectHandler func(context.Context, schema.TUpdate)

type updateHandlerEntry struct {
	whole  UpdateHandler
	object UpdateObjectHandler
}

// UpdateHandlers is a small synchronous callback registry. It does not start
// goroutines and never reads Client.Updates unless RunHandlers is called.
// This keeps the raw update channel available to applications that manage it.
type UpdateHandlers struct {
	mu       sync.RWMutex
	nextID   HandlerID
	handlers map[HandlerID]updateHandlerEntry
}

// NewUpdateHandlers creates an empty callback registry.
func NewUpdateHandlers() *UpdateHandlers {
	return &UpdateHandlers{handlers: make(map[HandlerID]updateHandlerEntry)}
}

func (h *UpdateHandlers) add(entry updateHandlerEntry) HandlerID {
	if h == nil || (entry.whole == nil && entry.object == nil) {
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.handlers == nil {
		h.handlers = make(map[HandlerID]updateHandlerEntry)
	}
	h.nextID++
	if h.nextID == 0 { // reserve zero for invalid registrations after wraparound
		h.nextID++
	}
	h.handlers[h.nextID] = entry
	return h.nextID
}

// AddHandler registers a callback for complete updates envelopes.
func (h *UpdateHandlers) AddHandler(handler UpdateHandler) HandlerID {
	return h.add(updateHandlerEntry{whole: handler})
}

// AddUpdateHandler registers a callback for each schema.TUpdate in an
// updates, combined-updates, or short-update envelope.
func (h *UpdateHandlers) AddUpdateHandler(handler UpdateObjectHandler) HandlerID {
	return h.add(updateHandlerEntry{object: handler})
}

// RemoveHandler removes a callback. It returns false when id is unknown.
func (h *UpdateHandlers) RemoveHandler(id HandlerID) bool {
	if h == nil || id == 0 {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.handlers[id]; !ok {
		return false
	}
	delete(h.handlers, id)
	return true
}

func (h *UpdateHandlers) snapshot() []updateHandlerEntry {
	h.mu.RLock()
	defer h.mu.RUnlock()
	entries := make([]updateHandlerEntry, 0, len(h.handlers))
	for _, entry := range h.handlers {
		entries = append(entries, entry)
	}
	return entries
}

// Dispatch calls registered handlers synchronously in an unspecified order.
// Removing a handler prevents later dispatches; an already-started dispatch
// may still call its snapshot. A slow callback backpressures the caller.
func (h *UpdateHandlers) Dispatch(ctx context.Context, updates schema.TUpdates) error {
	if updates == nil {
		return errors.New("telegram: updates are required")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	entries := h.snapshot()
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.whole != nil {
			entry.whole(ctx, updates)
		}
	}
	objects := updateObjects(updates)
	for _, update := range objects {
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			if entry.object != nil {
				entry.object(ctx, update)
			}
		}
	}
	return nil
}

func updateObjects(updates schema.TUpdates) []schema.TUpdate {
	switch value := updates.(type) {
	case *schema.CUpdates:
		return value.Updates
	case *schema.CUpdatesCombined:
		return value.Updates
	case *schema.CUpdateShort:
		if value.Update == nil {
			return nil
		}
		return []schema.TUpdate{value.Update}
	default:
		return nil
	}
}

// Run consumes the supplied update channel until it closes or ctx is canceled.
func (h *UpdateHandlers) Run(ctx context.Context, updates <-chan schema.TUpdates) error {
	if h == nil || updates == nil {
		return errors.New("telegram: handlers and update channel are required")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case update, ok := <-updates:
			if !ok {
				return nil
			}
			if err := h.Dispatch(ctx, update); err != nil {
				return err
			}
		}
	}
}

// RunHandlers is the explicit Client integration for callback dispatch. It
// consumes Client.Updates, so callers should not also read that channel or
// start update synchronization at the same time.
func (c *Client) RunHandlers(ctx context.Context, handlers *UpdateHandlers) error {
	if c == nil || handlers == nil {
		return errors.New("telegram: client and handlers are required")
	}
	return handlers.Run(ctx, c.Updates())
}
