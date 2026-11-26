package agentctl

import (
	"context"
	"encoding/json"
	"os"

	"kellegous/jqmcp/internal/agent/api"
	"kellegous/jqmcp/internal/geo"
	"kellegous/jqmcp/internal/geonames"
	"kellegous/jqmcp/internal/noaa"
	"kellegous/jqmcp/internal/noaa/ghcnd"

	"github.com/kellegous/poop"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

type findStationsFlags struct {
	Location bool
	Limit    int
	*globalFlags
}

func (f *findStationsFlags) Register(fs *pflag.FlagSet) {
	fs.BoolVar(&f.Location, "location", false, "find stations by location")
	fs.IntVar(&f.Limit, "limit", 0, "maximum number of results to return")
}

func newFindStationsCmd(gf *globalFlags) *cobra.Command {
	flags := findStationsFlags{
		globalFlags: gf,
	}

	cmd := &cobra.Command{
		Use:     "find-stations QUERY [QUERY...]",
		Short:   "Find stations by name and print ranked matches as JSON",
		Example: `  agentctl find-stations "morehead city nc"`,
		Args:    cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			if err := findStations(cmd.Context(), &flags, args[0]); err != nil {
				poop.HitFan(err)
			}
		},
	}
	flags.Register(cmd.Flags())
	return cmd
}

func findStations(
	ctx context.Context,
	flags *findStationsFlags,
	query string,
) error {
	client, err := api.New(
		ctx,
		geonames.NewClient(flags.dataDir),
		noaa.NewClient(flags.dataDir))
	if err != nil {
		return poop.Chain(err)
	}

	var matches []*ghcnd.Station
	if flags.Location {
		location, err := geo.ParseLocation(query)
		if err != nil {
			return poop.Chain(err)
		}

		limit := flags.Limit
		if limit == 0 {
			limit = 10
		}

		neighbors, err := client.FindStationsNear(ctx, location, limit)
		if err != nil {
			return poop.Chain(err)
		}
		matches = make([]*ghcnd.Station, 0, len(neighbors))
		for _, neighbor := range neighbors {
			matches = append(matches, neighbor.Value)
		}
	} else {
		matches, err = client.FindStationsByName(
			ctx,
			query,
			flags.Limit,
		)
		if err != nil {
			return poop.Chain(err)
		}
		if matches == nil {
			matches = []*ghcnd.Station{}
		}
	}

	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(matches)
}
