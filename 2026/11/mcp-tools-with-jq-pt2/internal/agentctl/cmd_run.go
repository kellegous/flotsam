package agentctl

import (
	"context"
	"fmt"
	"os"

	"kellegous/jqmcp/internal/agent"
	"kellegous/jqmcp/internal/agent/api"
	"kellegous/jqmcp/internal/agent/stream"
	"kellegous/jqmcp/internal/agent/tools"
	"kellegous/jqmcp/internal/geonames"
	"kellegous/jqmcp/internal/mcp"
	"kellegous/jqmcp/internal/noaa"

	"github.com/kellegous/glue/fn"
	"github.com/kellegous/poop"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

type runFlags struct {
	*globalFlags
	Model        Model
	ToolStrategy toolStrategy
}

func (f *runFlags) Register(fs *pflag.FlagSet) {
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

func newRunCmd(gf *globalFlags) *cobra.Command {
	flags := &runFlags{
		globalFlags:  gf,
		Model:        defaultModel,
		ToolStrategy: toolStrategyPlain,
	}

	cmd := &cobra.Command{
		Use:   "run",
		Short: "Run the agent",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			if err := runRun(cmd.Context(), flags, args[0]); err != nil {
				poop.HitFan(err)
			}
		},
	}

	flags.Register(cmd.Flags())

	return cmd
}

func runRun(ctx context.Context, flags *runFlags, prompt string) (err error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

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

	agt, err := agent.New(
		flags.Model,
		ms.URL().JoinPath(flags.ToolStrategy.MCPPath()).String())
	if err != nil {
		return poop.Chain(err)
	}

	agtErr := make(chan error)
	go func() {
		turn, err := agt.Run(ctx, prompt)
		if err != nil {
			agtErr <- poop.Chain(err)
			return
		}
		agtErr <- stream.ToTerminal(os.Stdout, turn.Events)
	}()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-mcpErr:
		return poop.Chain(err)
	case err := <-agtErr:
		if err == nil {
			state := counters.GetAndReset()
			fmt.Fprintf(os.Stderr, "Tool calls: %d total, %d with jq\n", state.NumCalls, state.NumCallsWithJQ)
		}
		return poop.Chain(err)
	}
}
