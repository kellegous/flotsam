package stream

import (
	"fmt"
	"io"
	"iter"

	"kellegous/jqmcp/internal/agent"

	"github.com/fatih/color"
	"github.com/kellegous/poop"
)

var (
	dimColor   = color.New(color.Faint)
	greenColor = color.New(color.FgGreen)
)

type outputStream struct {
	w        io.Writer
	thinking bool
}

func (s *outputStream) writeEvent(evt agent.Event) error {
	switch evt := evt.(type) {
	case *agent.ToolCallEvent:
		return s.writeToolCall(evt)
	case *agent.AssistantChunkEvent:
		if evt.IsThinking {
			s.thinking = true
			if _, err := dimColor.Fprint(s.w, evt.Chunk); err != nil {
				return poop.Chain(err)
			}
		} else {
			if s.thinking {
				s.thinking = false
				if _, err := fmt.Fprintln(s.w); err != nil {
					return poop.Chain(err)
				}
			}

			if _, err := fmt.Fprint(s.w, evt.Chunk); err != nil {
				return poop.Chain(err)
			}
		}
		return nil
	case *agent.AssistantDoneEvent:
		if _, err := fmt.Fprintln(s.w); err != nil {
			return poop.Chain(err)
		}
	}
	return nil
}

func (s *outputStream) writeToolCall(evt *agent.ToolCallEvent) error {
	if _, err := greenColor.Fprintf(s.w, "%s(%s)\n", evt.ToolName, evt.ToolArgs.Format()); err != nil {
		return poop.Chain(err)
	}

	if _, err := greenColor.Fprintln(s.w, evt.ToolResult.Format()); err != nil {
		return poop.Chain(err)
	}

	return nil
}

func ToTerminal(w io.Writer, it iter.Seq2[agent.Event, error]) error {
	s := outputStream{w: w}
	for event, err := range it {
		if err != nil {
			return poop.Chain(err)
		}
		if err := s.writeEvent(event); err != nil {
			return poop.Chain(err)
		}
	}
	return nil
}

func ToNowhere(it iter.Seq2[agent.Event, error]) error {
	for _, err := range it {
		if err != nil {
			return poop.Chain(err)
		}
	}
	return nil
}
