package plugin

import (
	"context"
	"encoding/json"
	"testing"
)

func TestStreamHubLiveAndDisposalAreNotHistory(t *testing.T) {
	hub := NewStreamHub()
	stop := hub.Register("registration", StreamEvent{Plugin: "fixture", InstanceID: "one", Channel: "preview"}, nil)
	events, unsubscribe := hub.Subscribe()
	defer unsubscribe()
	hub.Publish("registration", json.RawMessage(`{"type":"frame"}`))
	if event := <-events; string(event.Message) != `{"type":"frame"}` {
		t.Fatal(event)
	}
	for range 100 {
		hub.Publish("registration", json.RawMessage(`{"type":"frame"}`))
	}
	if len(events) > 16 {
		t.Fatal("unbounded stream")
	}
	stop()
	stop()
	// A later reader does not receive past operations.
	fresh, off := hub.Subscribe()
	defer off()
	select {
	case <-fresh:
		t.Fatal("replayed transient event")
	default:
	}
}

func TestStreamRequestsReachOnlyTheirLiveChannel(t *testing.T) {
	hub := NewStreamHub()
	stop := hub.Register("a", StreamEvent{InstanceID: "one", Channel: "preview"}, func(ctx context.Context, input json.RawMessage) (json.RawMessage, error) { return input, nil })
	out, err := hub.Request(t.Context(), "one", "preview", json.RawMessage(`{"action":"select"}`))
	if err != nil || string(out) != `{"action":"select"}` {
		t.Fatal(string(out), err)
	}
	if _, err = hub.Request(t.Context(), "other", "preview", json.RawMessage(`{}`)); err == nil {
		t.Fatal("wrong instance accepted")
	}
	stop()
	if _, err = hub.Request(t.Context(), "one", "preview", json.RawMessage(`{}`)); err == nil {
		t.Fatal("disposed stream accepted")
	}
}
