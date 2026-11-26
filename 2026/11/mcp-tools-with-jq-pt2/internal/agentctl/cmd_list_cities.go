package agentctl

import (
	"context"
	"encoding/json"
	"fmt"

	"kellegous/jqmcp/internal/geonames"

	"github.com/kellegous/poop"
	"github.com/spf13/cobra"
)

func newListCitiesCmd(flags *globalFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "list-cities",
		Short: "List cities",
		Run: func(cmd *cobra.Command, args []string) {
			if err := runListCities(cmd.Context(), flags); err != nil {
				poop.HitFan(err)
			}
		},
	}

	return cmd
}

func runListCities(
	ctx context.Context,
	flags *globalFlags,
) error {
	client := geonames.NewClient(flags.dataDir)

	for city, err := range client.GetCities(ctx, geonames.PopulationOver500) {
		if err != nil {
			return poop.Chain(err)
		}

		b, err := json.Marshal(city)
		if err != nil {
			return poop.Chain(err)
		}
		fmt.Println(string(b))
	}
	return nil
}
