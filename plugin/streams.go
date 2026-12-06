package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
)

// StreamEvent is ephemeral plugin UI data, independent of Agent journals.
type StreamEvent struct {
	Plugin     string          `json:"plugin"`
	InstanceID string          `json:"instanceId"`
	Channel    string          `json:"channel"`
	Message    json.RawMessage `json:"message"`
}

const StreamRequestPath = "/v1/host/plugins/streams/request"

type streamSource struct {
	request func(context.Context, json.RawMessage) (json.RawMessage, error)
	event   StreamEvent
}

// StreamHub connects plugin notifications to the existing Host SSE readers.
// Slow readers have bounded queues; these observations are never replayed.
type StreamHub struct {
	mu      sync.Mutex
	sources map[string]streamSource
	readers map[chan StreamEvent]struct{}
}

func NewStreamHub() *StreamHub {
	return &StreamHub{sources: make(map[string]streamSource), readers: make(map[chan StreamEvent]struct{})}
}

func (h *StreamHub) Register(id string, source StreamEvent, request func(context.Context, json.RawMessage) (json.RawMessage, error)) func() {
	h.mu.Lock()
	entry := streamSource{event: source, request: request}
	h.sources[id] = entry
	h.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			h.mu.Lock()
			delete(h.sources, id)
			source.Message = json.RawMessage(`{"type":"stream.closed"}`)
			h.publishLocked(source)
			h.mu.Unlock()
		})
	}
}

func (h *StreamHub) Publish(id string, message json.RawMessage) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if source, ok := h.sources[id]; ok {
		event := source.event
		event.Message = append(json.RawMessage(nil), message...)
		h.publishLocked(event)
	}
}

func (h *StreamHub) publishLocked(event StreamEvent) {
	for reader := range h.readers {
		select {
		case reader <- event:
		default:
			select {
			case <-reader:
			default:
			}
			select {
			case reader <- event:
			default:
			}
		}
	}
}

func (h *StreamHub) Subscribe() (<-chan StreamEvent, func()) {
	reader := make(chan StreamEvent, 16)
	h.mu.Lock()
	h.readers[reader] = struct{}{}
	h.mu.Unlock()
	return reader, func() { h.mu.Lock(); delete(h.readers, reader); h.mu.Unlock() }
}

// Request invokes a live plugin channel callback without an Agent tool turn.
func (h *StreamHub) Request(ctx context.Context, instanceID, channel string, message json.RawMessage) (json.RawMessage, error) {
	h.mu.Lock()
	var handler func(context.Context, json.RawMessage) (json.RawMessage, error)
	for _, source := range h.sources {
		if source.event.InstanceID == instanceID && source.event.Channel == channel {
			handler = source.request
			break
		}
	}
	h.mu.Unlock()
	if handler == nil {
		return nil, errors.New("plugin stream request unavailable")
	}
	return handler(ctx, message)
}
