package agentctl

import (
	"os"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func Execute() {
	if err := newRootCmd().Execute(); err != nil {
		os.Exit(1)
	}
}

type globalFlags struct {
	dataDir string
}

func (f *globalFlags) Register(fs *pflag.FlagSet) {
	fs.StringVar(
		&f.dataDir,
		"data-dir",
		"data",
		"directory for the cached data directory",
	)
}

func newRootCmd() *cobra.Command {
	var flags globalFlags
	cmd := &cobra.Command{
		Use:   "agentctl",
		Short: "Tool for managing the agent experiments in MCP/JQ",
		Long:  "Tool for managing the agent experiments in MCP/JQ",
	}

	flags.Register(cmd.PersistentFlags())

	cmd.AddCommand(newDownloadCmd(&flags))
	cmd.AddCommand(newDebugCmd(&flags))
	cmd.AddCommand(newRunCmd(&flags))
	cmd.AddCommand(newListCitiesCmd(&flags))
	cmd.AddCommand(newFindCitiesCmd(&flags))
	cmd.AddCommand(newFindStationsCmd(&flags))
	cmd.AddCommand(newRunPromptsCmd(&flags))

	return cmd
}
