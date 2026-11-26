package api

import (
	"context"

	"github.com/kellegous/glue/seq"
	"github.com/kellegous/poop"

	"kellegous/jqmcp/internal/agent/api/search"
	"kellegous/jqmcp/internal/geo/index"
	"kellegous/jqmcp/internal/geonames"
	"kellegous/jqmcp/internal/noaa"
	"kellegous/jqmcp/internal/noaa/ghcnd"
	"kellegous/jqmcp/internal/noaa/ssodv2"
)

type API struct {
	citiesByName     *search.Index[*geonames.Geoname]
	citiesByLocation *index.Index[*geonames.Geoname]

	stationsByName     *search.Index[*ghcnd.Station]
	stationsByLocation *index.Index[*ghcnd.Station]
	stationsByID       map[ghcnd.StationID]*ghcnd.Station

	ssodClient *ssodv2.Client
}

func New(
	ctx context.Context,
	geonamesClient *geonames.Client,
	noaaClient noaa.Client,
) (*API, error) {
	cities, err := seq.CollectErr(geonamesClient.GetCities(ctx, geonames.PopulationOver500))
	if err != nil {
		return nil, poop.Chain(err)
	}

	citiesByName, err := buildCityNameIndex(cities)
	if err != nil {
		return nil, poop.Chain(err)
	}

	citiesByLocation, err := buildCityLocationIndex(cities)
	if err != nil {
		return nil, poop.Chain(err)
	}

	stations, err := seq.CollectErr(noaaClient.GHCNd().Stations(ctx))
	if err != nil {
		return nil, poop.Chain(err)
	}

	stationsByName, err := buildStationNameIndex(stations)
	if err != nil {
		return nil, poop.Chain(err)
	}

	stationsByLocation, err := buildStationLocationIndex(stations)
	if err != nil {
		return nil, poop.Chain(err)
	}

	return &API{
		citiesByName:       citiesByName,
		citiesByLocation:   citiesByLocation,
		stationsByName:     stationsByName,
		stationsByLocation: stationsByLocation,
		stationsByID:       buildStationIDMap(stations),
		ssodClient:         noaaClient.SSODV2(),
	}, nil
}
