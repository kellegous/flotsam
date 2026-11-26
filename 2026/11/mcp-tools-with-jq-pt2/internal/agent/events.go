package agent

import (
	"encoding/json"
	"fmt"
	"iter"
	"strings"

	"github.com/kellegous/poop"
	"trpc.group/trpc-go/trpc-agent-go/event"
	"trpc.group/trpc-go/trpc-agent-go/model"
)

type EventType string

const (
	EventTypeUserMessage    EventType = "user_message"
	EventTypeAssistantChunk EventType = "assistant_chunk"
	EventTypeAssistantDone  EventType = "assistant_done"
	EventTypeToolCall       EventType = "tool_call"
)

type Event interface {
	Type() EventType
	isEvent()
}

type UserMessageEvent struct {
	Message string `json:"message"`
}

func (e *UserMessageEvent) Type() EventType {
	return EventTypeUserMessage
}

func (e *UserMessageEvent) isEvent() {}

type AssistantChunkEvent struct {
	IsThinking bool   `json:"is_thinking"`
	Chunk      string `json:"chunk"`
}

func (e *AssistantChunkEvent) Type() EventType {
	return EventTypeAssistantChunk
}

func (e *AssistantChunkEvent) isEvent() {}

type AssistantDoneEvent struct {
	Thinking string `json:"thinking"`
	Content  string `json:"content"`
}

func (e *AssistantDoneEvent) Type() EventType {
	return EventTypeAssistantDone
}

func (e *AssistantDoneEvent) isEvent() {}

type ToolCallEvent struct {
	ToolName   string    `json:"tool_name"`
	ToolArgs   MaybeJSON `json:"tool_args"`
	ToolID     string    `json:"tool_id"`
	ToolResult MaybeJSON `json:"tool_result"`
}

func (e *ToolCallEvent) Type() EventType {
	return EventTypeToolCall
}

func (e *ToolCallEvent) isEvent() {}

func ToEvents(
	it iter.Seq2[*event.Event, error],
) iter.Seq2[Event, error] {
	return func(yield func(Event, error) bool) {

		pendingToolCalls := make(map[string]*ToolCallEvent)

		for e, err := range it {
			if err != nil {
				yield(nil, poop.Chain(err))
				return
			}
			if e == nil || e.Response == nil {
				continue
			}
			if e.Error != nil {
				yield(nil, poop.Chain(fmt.Errorf("%w (%s)", e.Error, describeError(e.Error))))
				return
			}

			switch e.Object {
			case "chat.completion.chunk":
				evt, err := processChatCompletionChunk(e)
				if err != nil {
					yield(nil, poop.Chain(err))
					return
				}
				if !yield(evt, nil) {
					return
				}
			case "chat.completion":
				event, tools, err := processChatCompletion(e)
				if err != nil {
					yield(nil, poop.Chain(err))
					return
				}

				for _, evt := range tools {
					pendingToolCalls[evt.ToolID] = evt
				}

				if !yield(event, nil) {
					return
				}
			case "tool.response":
				events, err := processToolResponse(e, pendingToolCalls)
				if err != nil {
					yield(nil, poop.Chain(err))
					return
				}
				for _, evt := range events {
					if !yield(evt, nil) {
						return
					}
				}
			}
		}
	}
}

// describeError renders every populated field of a model error, since the
// message alone is often a generic fallback (e.g. "responses stream did not
// complete") and the type/code/param carry the real cause.
func describeError(e *model.ResponseError) string {
	var parts []string
	if e.Type != "" {
		parts = append(parts, fmt.Sprintf("type=%q", e.Type))
	}
	if e.Code != nil {
		parts = append(parts, fmt.Sprintf("code=%q", *e.Code))
	}
	if e.Param != nil {
		parts = append(parts, fmt.Sprintf("param=%q", *e.Param))
	}
	return strings.Join(parts, " ")
}

func processChatCompletionChunk(e *event.Event) (*AssistantChunkEvent, error) {
	res := e.Response
	if res == nil {
		return nil, poop.New("chat.completion.chunk has no response")
	}

	if len(res.Choices) == 0 {
		return nil, poop.New("chat.completion.chunk has no choices")
	}

	choice := res.Choices[0]

	if choice.Delta.ReasoningContent != "" {
		return &AssistantChunkEvent{
			IsThinking: true,
			Chunk:      choice.Delta.ReasoningContent,
		}, nil
	}

	return &AssistantChunkEvent{
		IsThinking: false,
		Chunk:      choice.Delta.Content,
	}, nil
}

func processChatCompletion(e *event.Event) (*AssistantDoneEvent, []*ToolCallEvent, error) {
	res := e.Response
	if res == nil {
		return nil, nil, poop.New("chat.completion has no response")
	}

	if len(res.Choices) == 0 {
		return nil, nil, poop.New("chat.completion has no choices")
	}

	choice := res.Choices[0]

	toolCalls := choice.Message.ToolCalls
	events := make([]*ToolCallEvent, 0, len(toolCalls))
	for _, call := range toolCalls {
		events = append(events, &ToolCallEvent{
			ToolName: call.Function.Name,
			ToolID:   call.ID,
			ToolArgs: maybeJSONFromBytes(call.Function.Arguments),
		})
	}

	return &AssistantDoneEvent{
		Thinking: choice.Message.ReasoningContent,
		Content:  choice.Message.Content,
	}, events, nil
}

func decodeToolResult(content string) (MaybeJSON, error) {
	mj := maybeJSONFromString(content)
	if !mj.IsJSON {
		return mj, nil
	}

	// Tools served over MCP report their result as an array of content blocks
	// (e.g. [{"type":"text","text":"..."}]). Local tools, such as submit_answer,
	// return their JSON-encoded result directly, so anything that is not a
	// single-element array of text blocks is passed through as-is.
	var msg []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}

	if err := json.Unmarshal(mj.Content, &msg); err != nil {
		return mj, nil
	}

	if len(msg) == 0 || msg[0].Type != "text" {
		return mj, nil
	}

	if len(msg) != 1 {
		return mj, poop.New("tool.response has multiple messages")
	}

	return maybeJSONFromString(msg[0].Text), nil
}

func processToolResponse(
	e *event.Event,
	pendingToolCalls map[string]*ToolCallEvent,
) ([]*ToolCallEvent, error) {
	res := e.Response
	if res == nil {
		return nil, poop.New("tool.response has no response")
	}

	events := make([]*ToolCallEvent, 0, len(res.Choices))
	for _, choice := range res.Choices {
		msg := choice.Message
		if msg.Role != "tool" {
			return nil, poop.New("tool.response has no tool message")
		}

		call, ok := pendingToolCalls[msg.ToolID]
		if !ok {
			return nil, poop.New("tool.response has no pending tool call")
		}

		var err error
		call.ToolResult, err = decodeToolResult(msg.Content)
		if err != nil {
			return nil, poop.Chain(err)
		}

		events = append(events, call)
		delete(pendingToolCalls, msg.ToolID)
	}

	return events, nil
}
