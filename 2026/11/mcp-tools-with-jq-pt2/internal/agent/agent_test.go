package agent

import (
	"context"
	"testing"

	"trpc.group/trpc-go/trpc-agent-go/event"
	"trpc.group/trpc-go/trpc-agent-go/model"
)

func TestTurnUsageAccumulatesFinalResponses(t *testing.T) {
	ch := make(chan *event.Event, 8)
	ch <- &event.Event{Response: &model.Response{
		// Partial chunks carry no usage in practice, but if they did they
		// must not be counted again on top of the final response.
		Object:    "chat.completion.chunk",
		Choices:   []model.Choice{{}},
		IsPartial: true,
		Usage:     &model.Usage{PromptTokens: 1000, CompletionTokens: 1000, TotalTokens: 2000},
	}}
	ch <- &event.Event{Response: &model.Response{
		Object:  "chat.completion",
		Choices: []model.Choice{{}},
		Usage: &model.Usage{
			PromptTokens:            145,
			CompletionTokens:        20,
			TotalTokens:             165,
			PromptTokensDetails:     model.PromptTokensDetails{CachedTokens: 10, CacheCreationTokens: 5, CacheReadTokens: 7},
			CompletionTokensDetails: model.CompletionTokensDetails{ReasoningTokens: 3},
		},
	}}
	// Tool responses and nil-usage responses contribute nothing.
	ch <- &event.Event{Response: &model.Response{}}
	ch <- &event.Event{}
	ch <- &event.Event{Response: &model.Response{
		Object:  "chat.completion",
		Choices: []model.Choice{{}},
		Usage:   &model.Usage{PromptTokens: 150, CompletionTokens: 30, TotalTokens: 180},
	}}
	close(ch)

	usage := &tokenUsage{}
	turn := &Turn{
		Events: ToEvents(toEventIter(context.Background(), ch, usage)),
		usage:  usage,
	}

	count := 0
	for _, err := range turn.Events {
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		count++
	}
	if count != 3 {
		t.Fatalf("saw %d events, want 3", count)
	}

	if got := turn.PeakInputTokens(); got != 157 {
		t.Errorf("PeakInputTokens() = %d, want 157", got)
	}
	got := turn.Usage()
	want := model.Usage{
		PromptTokens:            295,
		CompletionTokens:        50,
		TotalTokens:             345,
		PromptTokensDetails:     model.PromptTokensDetails{CachedTokens: 10, CacheCreationTokens: 5, CacheReadTokens: 7},
		CompletionTokensDetails: model.CompletionTokensDetails{ReasoningTokens: 3},
	}
	if got != want {
		t.Fatalf("Usage() = %+v, want %+v", got, want)
	}
}

func TestTurnUsageZeroWithoutUsage(t *testing.T) {
	var turn Turn
	if got := turn.Usage(); got != (model.Usage{}) {
		t.Fatalf("Usage() = %+v, want zero", got)
	}
}
