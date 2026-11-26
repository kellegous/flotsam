package agentctl

import (
	"context"
	"fmt"

	"kellegous/jqmcp/internal/geonames"

	"github.com/kellegous/poop"
	"github.com/spf13/cobra"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

func newDebugCmd(flags *globalFlags) *cobra.Command {
	return &cobra.Command{
		Use:   "debug",
		Short: "Debug the agent",
		Run: func(cmd *cobra.Command, args []string) {
			if err := runDebug(cmd.Context(), flags); err != nil {
				poop.HitFan(err)
			}
		},
	}
}

func runDebug(ctx context.Context, flags *globalFlags) error {
	client := geonames.NewClient(flags.dataDir)
	printer := message.NewPrinter(language.English)

	for city, err := range client.GetCities(ctx, geonames.PopulationOver500) {
		if err != nil {
			return poop.Chain(err)
		}

		population := "n/a"
		if city.Population != nil {
			population = printer.Sprintf("%d", *city.Population)
		}
		fmt.Printf("%-40.40s %s\n", city.Name, population)
	}

	return nil
}
