package agent

import (
	"errors"
	"testing"

	"trpc.group/trpc-go/trpc-agent-go/event"
)

func TestToEventsReturnsModelError(t *testing.T) {
	evt := event.NewErrorEvent("invocation", "agent", "api_error", "model request failed")
	events := func(yield func(*event.Event, error) bool) {
		yield(evt, nil)
	}

	for got, err := range ToEvents(events) {
		if got != nil || !errors.Is(err, evt.Error) {
			t.Fatalf("ToEvents yielded (%v, %v), want (nil, %v)", got, err, evt.Error)
		}
		return
	}
	t.Fatal("ToEvents did not yield the model error")
}
