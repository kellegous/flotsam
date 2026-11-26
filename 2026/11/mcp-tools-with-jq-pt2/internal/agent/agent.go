package agent

import (
	"context"
	"io"
	"iter"
	"strings"
	"sync"

	"kellegous/jqmcp/internal/agent/sessionid"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/kellegous/poop"
	"trpc.group/trpc-go/trpc-agent-go/agent"
	"trpc.group/trpc-go/trpc-agent-go/agent/llmagent"
	"trpc.group/trpc-go/trpc-agent-go/event"
	"trpc.group/trpc-go/trpc-agent-go/model"
	"trpc.group/trpc-go/trpc-agent-go/runner"
	"trpc.group/trpc-go/trpc-agent-go/session"
	"trpc.group/trpc-go/trpc-agent-go/session/inmemory"
	"trpc.group/trpc-go/trpc-agent-go/tool"
	"trpc.group/trpc-go/trpc-agent-go/tool/mcp"
)

const (
	AgentName    = "climate-dude"
	userID       = "kellegous"
	instructions = `
You are a climate data analyst who answers quantitative
questions about historical weather data from NOAA's
Synoptic Surface Observation Database (SSODV2).
`
)

type Runner interface {
	Run(ctx context.Context, prompt string, opts ...agent.RunOption) (*Turn, error)
	io.Closer
}

type Turn struct {
	SessionID string
	Prompt    string
	Events    iter.Seq2[Event, error]

	usage    *tokenUsage
	answer   *answer
	sessions session.Service
}

func (t *Turn) GetAnswer() any {
	if a := t.answer; a != nil {
		return a.GetValue()
	}
	return nil
}

func (t *Turn) GetSession(ctx context.Context) (*session.Session, error) {
	return t.sessions.GetSession(ctx, session.Key{
		AppName:   AgentName,
		UserID:    userID,
		SessionID: t.SessionID,
	})
}

// Usage returns the token usage summed across every model call made during
// this turn. It is only complete once Events has been fully consumed.
func (t *Turn) Usage() model.Usage {
	return t.usage.get()
}

// PeakInputTokens returns the largest input context reported for a model call.
func (t *Turn) PeakInputTokens() int {
	if t.usage == nil {
		return 0
	}
	t.usage.mu.Lock()
	defer t.usage.mu.Unlock()
	return t.usage.peakInput
}

// tokenUsage accumulates token usage across the model calls of a turn.
type tokenUsage struct {
	mu        sync.Mutex
	total     model.Usage
	peakInput int
}

// add folds the usage from a single response into the running total. Partial
// (streaming) responses are skipped, since usage is reported on the final
// response for each model call.
func (u *tokenUsage) add(rsp *model.Response) {
	if rsp == nil || rsp.IsPartial || rsp.Usage == nil {
		return
	}
	src := rsp.Usage

	u.mu.Lock()
	defer u.mu.Unlock()

	// Anthropic reports cache reads and writes separately. OpenAI includes
	// cached input in PromptTokens and leaves these Anthropic fields zero.
	details := src.PromptTokensDetails
	u.peakInput = max(u.peakInput, src.PromptTokens+details.CacheCreationTokens+details.CacheReadTokens)

	u.total.PromptTokens += src.PromptTokens
	u.total.CompletionTokens += src.CompletionTokens
	u.total.TotalTokens += src.TotalTokens

	u.total.PromptTokensDetails.CachedTokens += src.PromptTokensDetails.CachedTokens
	u.total.PromptTokensDetails.CacheCreationTokens += src.PromptTokensDetails.CacheCreationTokens
	u.total.PromptTokensDetails.CacheReadTokens += src.PromptTokensDetails.CacheReadTokens

	u.total.CompletionTokensDetails.ReasoningTokens += src.CompletionTokensDetails.ReasoningTokens
}

// get returns a snapshot of the running total. It is safe to call on a nil
// receiver, which yields zero usage.
func (u *tokenUsage) get() model.Usage {
	if u == nil {
		return model.Usage{}
	}

	u.mu.Lock()
	defer u.mu.Unlock()

	return u.total
}

type runnerImpl struct {
	impl     runner.Runner
	answer   *answer
	sessions session.Service
}

func (r *runnerImpl) Close() error {
	return r.impl.Close()
}

func (r *runnerImpl) Run(
	ctx context.Context,
	prompt string,
	opts ...agent.RunOption,
) (*Turn, error) {
	sessionID := sessionid.New()
	events, err := r.impl.Run(
		ctx,
		userID,
		sessionID,
		model.Message{
			Role:    "user",
			Content: prompt,
		},
		opts...,
	)
	if err != nil {
		return nil, poop.Chain(err)
	}

	usage := &tokenUsage{}
	turn := &Turn{
		SessionID: sessionID,
		Prompt:    prompt,
		Events:    ToEvents(toEventIter(ctx, events, usage)),
		usage:     usage,
		sessions:  r.sessions,
		answer:    r.answer,
	}
	return turn, nil
}

func toEventIter(
	ctx context.Context,
	ch <-chan *event.Event,
	usage *tokenUsage,
) iter.Seq2[*event.Event, error] {
	return func(yield func(*event.Event, error) bool) {
		for {
			select {
			case <-ctx.Done():
				return
			case event, ok := <-ch:
				if !ok {
					return
				}
				if event != nil {
					usage.add(event.Response)
				}
				if !yield(event, nil) {
					return
				}
			}
		}
	}
}

type Options struct {
	answer *jsonschema.Schema
}

type Option func(*Options)

func WithSubmitAnswer(schema *jsonschema.Schema) Option {
	return func(o *Options) {
		o.answer = schema
	}
}

func New(
	m model.Model,
	mcpURL string,
	opts ...Option,
) (Runner, error) {
	options := &Options{}
	for _, opt := range opts {
		opt(options)
	}

	var err error
	var answer *answer
	var tools []tool.Tool
	if options.answer != nil {
		answer, err = newAnswer(options.answer)
		if err != nil {
			return nil, poop.Chain(err)
		}

		tools = append(tools, answer)
	}

	mcpTools := mcp.NewMCPToolSet(
		mcp.ConnectionConfig{
			Transport: "streamable",
			ServerURL: mcpURL,
		},
	)

	agent := llmagent.New(
		AgentName,
		llmagent.WithModel(m),
		llmagent.WithGenerationConfig(
			model.GenerationConfig{
				Stream:          true,
				ReasoningEffort: new("low"),
			},
		),
		llmagent.WithInstruction(strings.TrimSpace(instructions)),
		llmagent.WithToolSets([]tool.ToolSet{mcpTools}),
		llmagent.WithTools(tools),
	)

	store := inmemory.NewSessionService()

	return &runnerImpl{
		impl: runner.NewRunner(AgentName, agent,
			runner.WithSessionService(store),
		),
		answer:   answer,
		sessions: store,
	}, nil
}
