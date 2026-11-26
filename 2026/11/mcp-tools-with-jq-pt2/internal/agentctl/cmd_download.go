package agentctl

import (
	"context"

	"github.com/fullstorydev/go/errgroup"
	"github.com/kellegous/poop"
	"github.com/spf13/cobra"

	"kellegous/jqmcp/internal/noaa"
)

func newDownloadCmd(flags *globalFlags) *cobra.Command {
	return &cobra.Command{
		Use:   "download",
		Short: "Download NOAA data locally to avoid network access during agent runs",
		Args:  cobra.MaximumNArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			arg := "*"
			if len(args) > 0 {
				arg = args[0]
			}
			if err := runDownload(cmd.Context(), flags, arg); err != nil {
				poop.HitFan(err)
			}
		},
	}
}

func runDownload(
	ctx context.Context,
	flags *globalFlags,
	arg string,
) error {
	rng, err := parseYearRange(arg)
	if err != nil {
		return poop.Chain(err)
	}

	client := noaa.NewClient(flags.dataDir)

	g := errgroup.WithLimit(2).New(ctx)

	g.Go(func(ctx context.Context) error {
		for _, err := range client.GHCNd().Stations(ctx) {
			return poop.Chain(err)
		}
		return nil
	})

	for year := range rng.Years() {
		g.Go(func(ctx context.Context) error {
			for _, err := range client.SSODV2().GetDailySummariesForYear(ctx, year) {
				return poop.Chain(err)
			}
			return nil
		})
	}

	return poop.Chain(g.Wait())
}
