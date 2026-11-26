package agentctl

import (
	"context"
	"encoding/json"
	"os"

	"github.com/kellegous/poop"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"kellegous/jqmcp/internal/agent/api"
	"kellegous/jqmcp/internal/geo"
	"kellegous/jqmcp/internal/geonames"
	"kellegous/jqmcp/internal/noaa"
)

type findCitiesFlags struct {
	Location bool
	Limit    int
	*globalFlags
}

func (f *findCitiesFlags) Register(fs *pflag.FlagSet) {
	fs.BoolVar(&f.Location, "location", false, "find cities by location")
	fs.IntVar(&f.Limit, "limit", 0, "maximum number of results to return")
}

func newFindCitiesCmd(gf *globalFlags) *cobra.Command {
	flags := findCitiesFlags{
		globalFlags: gf,
	}

	cmd := &cobra.Command{
		Use:     "find-cities QUERY [QUERY...]",
		Short:   "Find cities by name and print ranked matches as JSON",
		Example: `  agentctl find-cities "san francisco"`,
		Args:    cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			if err := findCities(cmd.Context(), &flags, args[0]); err != nil {
				poop.HitFan(err)
			}
		},
	}
	flags.Register(cmd.Flags())
	return cmd
}

func findCities(
	ctx context.Context,
	flags *findCitiesFlags,
	query string,
) error {
	cities, err := api.New(
		ctx,
		geonames.NewClient(flags.dataDir),
		noaa.NewClient(flags.dataDir))
	if err != nil {
		return poop.Chain(err)
	}

	var matches []*geonames.Geoname
	if flags.Location {
		location, err := geo.ParseLocation(query)
		if err != nil {
			return poop.Chain(err)
		}

		limit := flags.Limit
		if limit == 0 {
			limit = 10
		}

		neighbors, err := cities.FindCitiesNear(ctx, location, limit)
		if err != nil {
			return poop.Chain(err)
		}
		matches = make([]*geonames.Geoname, 0, len(neighbors))
		for _, neighbor := range neighbors {
			matches = append(matches, neighbor.Value)
		}
	} else {
		matches, err = cities.FindCities(ctx, query, flags.Limit)
		if err != nil {
			return poop.Chain(err)
		}
		if matches == nil {
			matches = []*geonames.Geoname{}
		}
	}

	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(matches)
}
