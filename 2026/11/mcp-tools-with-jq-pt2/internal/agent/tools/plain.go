package tools

import (
	"context"

	"kellegous/jqmcp/internal/agent/api"
	"kellegous/jqmcp/internal/geo"
	"kellegous/jqmcp/internal/geonames"
	"kellegous/jqmcp/internal/noaa/ghcnd"
	"kellegous/jqmcp/internal/noaa/ssodv2"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/kellegous/poop"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func newAnnotations(title string) *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{
		Title:         title,
		ReadOnlyHint:  true,
		OpenWorldHint: new(false),
	}
}

func AddPlainTools(
	s *mcp.Server,
	a *api.API,
	counters *Counters,
) {
	addPlainTools(s, a, counters, false)
}

func addPlainTools(s *mcp.Server, a *api.API, counters *Counters, withJQ bool) {
	addCountedTool(s, findCitiesByNameTool(), newFindCitiesByNameFunc(a), counters, withJQ)
	addCountedTool(s, findCitiesNearTool(), newFindCitiesNearFunc(a), counters, withJQ)
	addCountedTool(s, findStationsByNameTool(), newFindStationsByNameFunc(a), counters, withJQ)
	addCountedTool(s, findStationsNearTool(), newFindStationsNearFunc(a), counters, withJQ)
	addCountedTool(s, getDailySummariesTool(), newGetDailySummariesFunc(a), counters, withJQ)
}

func addCountedTool[In, Out any](
	s *mcp.Server,
	tool *mcp.Tool,
	handler mcp.ToolHandlerFor[In, Out],
	counters *Counters,
	withJQ bool,
) {
	mcp.AddTool(s, tool, func(ctx context.Context, req *mcp.CallToolRequest, params In) (*mcp.CallToolResult, Out, error) {
		counters.addCall(withJQ)
		return handler(ctx, req, params)
	})
}

func findCitiesByNameTool() *mcp.Tool {
	return &mcp.Tool{
		Name:        "find_cities_by_name",
		Description: "Search cities by their name using approximate search",
		Annotations: newAnnotations("Find Cities By Name"),
	}
}

func findCitiesNearTool() *mcp.Tool {
	return &mcp.Tool{
		Name: "find_nearest_cities",
		Description: "Find the nearest cities to a given location. " +
			"Location is specified by latitude and longitude in decimal degrees.",
		Annotations: newAnnotations("Find Nearest Cities"),
	}
}

func findStationsByNameTool() *mcp.Tool {
	return &mcp.Tool{
		Name:        "find_stations_by_name",
		Description: "Find stations by name using approximate search",
		Annotations: newAnnotations("Find Stations By Name"),
	}
}

func findStationsNearTool() *mcp.Tool {
	return &mcp.Tool{
		Name: "find_nearest_stations",
		Description: "Find the nearest stations to a given location. " +
			"Location is specified by latitude and longitude in decimal degrees.",
		Annotations: newAnnotations("Find Nearest Stations"),
	}
}

func getDailySummariesTool() *mcp.Tool {
	return &mcp.Tool{
		Name:        "get_daily_summaries",
		Description: "Get the daily summaries for a given station for a given range of days.",
		Annotations: newAnnotations("Get Daily Summaries"),
		// ssodv2.Day marshals as a string, which schema inference can't see,
		// so the output schema must be built with explicit type overrides.
		OutputSchema: mustSchemaFor[getDailySummariesResult](ssodv2.SchemaOptions()),
	}
}

// mustSchemaFor infers the schema for T. Like mcp.AddTool, it panics if the
// schema cannot be built, since that is a programming error.
func mustSchemaFor[T any](opts *jsonschema.ForOptions) *jsonschema.Schema {
	s, err := jsonschema.For[T](opts)
	if err != nil {
		panic(err)
	}
	return s
}

type findCitiesByNameParams struct {
	Query string `json:"query" jsonschema:"City name to search for. Every term must appear in a name. Matches are ranked by TF-IDF."`
	Limit int    `json:"limit,omitempty" jsonschema:"Maximum number of results to return. If not specified, all matches will be returned."`
}

type findCitiesByNameResult struct {
	Cities []*geonames.Geoname `json:"cities"`
}

func newFindCitiesByNameFunc(
	a *api.API,
) func(
	ctx context.Context,
	req *mcp.CallToolRequest,
	params *findCitiesByNameParams,
) (*mcp.CallToolResult, *findCitiesByNameResult, error) {
	return func(
		ctx context.Context,
		req *mcp.CallToolRequest,
		params *findCitiesByNameParams,
	) (*mcp.CallToolResult, *findCitiesByNameResult, error) {
		if params.Limit < 0 {
			return nil, nil, poop.New("limit must be non-negative")
		}

		if params.Query == "" {
			return nil, nil, poop.New("query must be non-empty")
		}

		cities, err := a.FindCities(ctx, params.Query, params.Limit)
		if err != nil {
			return nil, nil, poop.Chain(err)
		}

		return nil, &findCitiesByNameResult{
			Cities: cities,
		}, nil
	}
}

type findCitiesNearParams struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	K         int     `json:"k"`
}

type findCitiesNearResult struct {
	Cities []*NearbyCity `json:"cities" jsonschema:"List of cities near the specified location in order of increasing distance"`
}

type NearbyCity struct {
	City     *geonames.Geoname `json:"city"`
	Distance float64           `json:"distance" jsonschema:"Distance in meters from the specified location"`
}

func newFindCitiesNearFunc(
	a *api.API,
) func(
	ctx context.Context,
	req *mcp.CallToolRequest,
	params *findCitiesNearParams,
) (*mcp.CallToolResult, *findCitiesNearResult, error) {
	return func(
		ctx context.Context,
		req *mcp.CallToolRequest,
		params *findCitiesNearParams,
	) (*mcp.CallToolResult, *findCitiesNearResult, error) {
		location := geo.Location{
			Lat: params.Latitude,
			Lng: params.Longitude,
		}
		cities, err := a.FindCitiesNear(ctx, location, params.K)
		if err != nil {
			return nil, nil, err
		}

		result := make([]*NearbyCity, 0, len(cities))
		for _, city := range cities {
			result = append(result, &NearbyCity{
				City:     city.Value,
				Distance: city.DistanceMeters,
			})
		}

		return nil, &findCitiesNearResult{
			Cities: result,
		}, nil
	}
}

type findStationsByNameParams struct {
	Query string `json:"query" jsonschema:"Station name to search for. Every term must appear in a name. Matches are ranked by TF-IDF."`
	Limit int    `json:"limit,omitempty" jsonschema:"Maximum number of results to return. If not specified, all matches will be returned."`
}

type findStationsByNameResult struct {
	Stations []*ghcnd.Station `json:"stations"`
}

func newFindStationsByNameFunc(
	a *api.API,
) func(
	ctx context.Context,
	req *mcp.CallToolRequest,
	params *findStationsByNameParams,
) (*mcp.CallToolResult, *findStationsByNameResult, error) {
	return func(
		ctx context.Context,
		req *mcp.CallToolRequest,
		params *findStationsByNameParams,
	) (*mcp.CallToolResult, *findStationsByNameResult, error) {
		if params.Limit < 0 {
			return nil, nil, poop.New("limit must be non-negative")
		}

		if params.Query == "" {
			return nil, nil, poop.New("query must be non-empty")
		}

		stations, err := a.FindStationsByName(ctx, params.Query, params.Limit)
		if err != nil {
			return nil, nil, poop.Chain(err)
		}

		return nil, &findStationsByNameResult{
			Stations: stations,
		}, nil
	}
}

type findStationsNearParams struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	K         int     `json:"k"`
}

type findStationsNearResult struct {
	Stations []*NearbyStation `json:"stations" jsonschema:"List of stations near the specified location in order of increasing distance"`
}

type NearbyStation struct {
	Station  *ghcnd.Station `json:"station"`
	Distance float64        `json:"distance" jsonschema:"Distance in meters from the specified location"`
}

func newFindStationsNearFunc(
	a *api.API,
) func(
	ctx context.Context,
	req *mcp.CallToolRequest,
	params *findStationsNearParams,
) (*mcp.CallToolResult, *findStationsNearResult, error) {
	return func(
		ctx context.Context,
		req *mcp.CallToolRequest,
		params *findStationsNearParams,
	) (*mcp.CallToolResult, *findStationsNearResult, error) {
		location := geo.Location{
			Lat: params.Latitude,
			Lng: params.Longitude,
		}
		stations, err := a.FindStationsNear(ctx, location, params.K)
		if err != nil {
			return nil, nil, err
		}

		result := make([]*NearbyStation, 0, len(stations))
		for _, station := range stations {
			result = append(result, &NearbyStation{
				Station:  station.Value,
				Distance: station.DistanceMeters,
			})
		}

		return nil, &findStationsNearResult{
			Stations: result,
		}, nil
	}
}

type getDailySummariesParams struct {
	StationID string `json:"station_id" jsonschema:"GHCNd station ID"`
	From      string `json:"from" jsonschema:"Start date of the range of daily summaries to return. Must be between 2000-01-01 and 2025-12-31."`
	To        string `json:"to" jsonschema:"End date of the range of daily summaries to return. Must be between 2000-01-01 and 2025-12-31."`
}

type getDailySummariesResult struct {
	Summaries []*ssodv2.DailySummary `json:"summaries" jsonschema:"List of daily summaries for the specified station in the specified range"`
}

func newGetDailySummariesFunc(
	a *api.API,
) func(
	ctx context.Context,
	req *mcp.CallToolRequest,
	params *getDailySummariesParams,
) (*mcp.CallToolResult, *getDailySummariesResult, error) {
	return func(
		ctx context.Context,
		req *mcp.CallToolRequest,
		params *getDailySummariesParams,
	) (*mcp.CallToolResult, *getDailySummariesResult, error) {
		stationID, err := ghcnd.ParseStationID(params.StationID)
		if err != nil {
			return nil, nil, poop.Chain(err)
		}

		from, err := ssodv2.ParseDay(params.From)
		if err != nil {
			return nil, nil, poop.Chain(err)
		}

		to, err := ssodv2.ParseDay(params.To)
		if err != nil {
			return nil, nil, poop.Chain(err)
		}

		summaries, err := a.GetDailySummaries(ctx, stationID, from, to)
		if err != nil {
			return nil, nil, poop.Chain(err)
		}

		if summaries == nil {
			summaries = make([]*ssodv2.DailySummary, 0)
		}

		return nil, &getDailySummariesResult{
			Summaries: summaries,
		}, nil
	}
}
