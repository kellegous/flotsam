package agentctl

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/url"
	"os"
	"strings"

	"kellegous/jqmcp/internal/agent"
	"kellegous/jqmcp/internal/agent/api"
	"kellegous/jqmcp/internal/agent/stream"
	"kellegous/jqmcp/internal/agent/tools"
	"kellegous/jqmcp/internal/geonames"
	"kellegous/jqmcp/internal/mcp"
	"kellegous/jqmcp/internal/noaa"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/kellegous/glue/fn"
	"github.com/kellegous/poop"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"trpc.group/trpc-go/trpc-agent-go/model"
	"trpc.group/trpc-go/trpc-agent-go/session"
)

type runPromptsFlags struct {
	*globalFlags
	Model        Model
	ToolStrategy toolStrategy
}

func (f *runPromptsFlags) Register(fs *pflag.FlagSet) {
	fs.Var(
		&f.ToolStrategy,
		"tool-strategy",
		"The strategy to use for calling tools (plain, jq-tool, jq-param)",
	)
	fs.Var(
		&f.Model,
		"model",
		"The model to use",
	)
}

func newRunPromptsCmd(gf *globalFlags) *cobra.Command {
	flags := runPromptsFlags{
		globalFlags:  gf,
		ToolStrategy: toolStrategyPlain,
		Model:        defaultModel,
	}

	cmd := &cobra.Command{
		Use:   "run-prompts",
		Short: "Run a set of prompts through the agent",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			if err := runPrompts(cmd.Context(), &flags, os.Stdin); err != nil {
				poop.HitFan(err)
			}
		},
	}

	flags.Register(cmd.Flags())

	return cmd
}

func runPrompts(
	ctx context.Context,
	flags *runPromptsFlags,
	r io.Reader,
) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	prompts, err := readPromptsFrom(r)
	if err != nil {
		return poop.Chain(err)
	}

	ms, err := mcp.NewServer()
	if err != nil {
		return poop.Chain(err)
	}
	defer fn.WithCare(ms.Close, &err)

	a, err := api.New(
		ctx,
		geonames.NewClient(flags.dataDir),
		noaa.NewClient(flags.dataDir))
	if err != nil {
		return poop.Chain(err)
	}

	counters := &tools.Counters{}
	registerToolStrategies(ms, a, counters)

	mcpErr := make(chan error)
	go func() {
		mcpErr <- poop.Chain(ms.Serve(ctx))
	}()

	results := make([]promptResult, 0, len(prompts))

	for _, prompt := range prompts {
		if err := func() error {
			agtErr := make(chan error)
			go func() {
				res, err := runAgentWithPrompt(ctx, flags.Model, flags.ToolStrategy, ms.URL(), prompt)
				if err != nil {
					agtErr <- poop.Chain(err)
					return
				}
				state := counters.GetAndReset()
				res.Counters = state
				results = append(results, *res)
				agtErr <- nil
			}()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case err := <-mcpErr:
				return poop.Chain(err)
			case err := <-agtErr:
				return poop.Chain(err)
			}
		}(); err != nil {
			return poop.Chain(err)
		}
	}

	b, err := json.MarshalIndent(results, "", "  ")
	if err != nil {
		return poop.Chain(err)
	}
	fmt.Println(string(b))

	return nil
}

type Prompt struct {
	Prompt   string             `json:"prompt"`
	Expected any                `json:"expected"`
	Schema   *jsonschema.Schema `json:"schema"`
}

type promptResult struct {
	Prompt
	Counters        tools.CountersState `json:"counters"`
	Passed          bool                `json:"passed"`
	PeakInputTokens int                 `json:"peak_input_tokens"`
	Usage           model.Usage         `json:"usage"`
	Session         *session.Session    `json:"session"`
	Answer          any                 `json:"answer"`
}

func runAgentWithPrompt(
	ctx context.Context,
	model Model,
	toolStrategy toolStrategy,
	mcpBaseURL *url.URL,
	prompt Prompt,
) (*promptResult, error) {
	agt, err := agent.New(
		model,
		mcpBaseURL.JoinPath(toolStrategy.MCPPath()).String(),
		agent.WithSubmitAnswer(prompt.Schema))
	if err != nil {
		return nil, poop.Chain(err)
	}

	turn, err := agt.Run(ctx, prompt.Prompt)
	if err != nil {
		return nil, poop.Chain(err)
	}

	if err := stream.ToNowhere(turn.Events); err != nil {
		return nil, poop.Chain(err)
	}

	session, err := turn.GetSession(ctx)
	if err != nil {
		return nil, poop.Chain(err)
	}

	return &promptResult{
		Prompt:          prompt,
		Passed:          matchesExpected(prompt.Expected, turn.GetAnswer(), 0.01),
		PeakInputTokens: turn.PeakInputTokens(),
		Usage:           turn.Usage(),
		Session:         session,
		Answer:          turn.GetAnswer(),
	}, nil
}

var answerApostrophes = strings.NewReplacer("’", "'")

func matchesExpected(expected any, answer any, tolerance float64) bool {
	switch expected := expected.(type) {
	case string:
		answer, ok := answer.(string)
		return ok && strings.Contains(answerApostrophes.Replace(answer), answerApostrophes.Replace(expected))
	case float64:
		answer, ok := answer.(float64)
		return ok && (expected == answer || math.Abs(expected-answer) <= tolerance)
	case map[string]any:
		answer, ok := answer.(map[string]any)
		if !ok || len(expected) != len(answer) {
			return false
		}
		for key, value := range expected {
			other, ok := answer[key]
			if !ok || !matchesExpected(value, other, tolerance) {
				return false
			}
		}
		return true
	case []any:
		answer, ok := answer.([]any)
		if !ok || len(expected) != len(answer) {
			return false
		}
		for i, value := range expected {
			if !matchesExpected(value, answer[i], tolerance) {
				return false
			}
		}
		return true
	default:
		// The remaining decoded JSON values are booleans and null.
		return expected == answer
	}
}

func readPromptsFrom(r io.Reader) (_ []Prompt, err error) {
	var prompts []Prompt
	if err := json.NewDecoder(r).Decode(&prompts); err != nil {
		return nil, err
	}
	return prompts, nil
}
