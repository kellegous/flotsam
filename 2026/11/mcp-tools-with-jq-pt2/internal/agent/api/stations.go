package api

import (
	"context"
	"strings"

	"kellegous/jqmcp/internal/agent/api/search"
	"kellegous/jqmcp/internal/geo"
	"kellegous/jqmcp/internal/geo/index"
	"kellegous/jqmcp/internal/noaa/ghcnd"

	"github.com/kellegous/poop"
)

func (a *API) FindStationsByName(
	ctx context.Context,
	query string,
	k int,
) ([]*ghcnd.Station, error) {
	if query == "" {
		return nil, poop.New("query must not be empty")
	}
	if k < 0 {
		return nil, poop.New("limit must be non-negative")
	}

	matches := a.stationsByName.Find(query)
	if k > 0 && len(matches) > k {
		matches = matches[:k]
	}

	return matches, nil
}

func (a *API) FindStationsNear(
	ctx context.Context,
	location geo.Location,
	k int,
) ([]index.Neighbor[*ghcnd.Station], error) {
	return a.stationsByLocation.Nearest(location, k)
}

func toStationName(station *ghcnd.Station) string {
	parts := []string{
		station.ID.String(),
		station.Name,
		station.State,
		station.Country,
		station.ICAO,
		station.WMO,
	}
	return strings.Join(parts, " ")
}

func buildStationIDMap(
	stations []*ghcnd.Station,
) map[ghcnd.StationID]*ghcnd.Station {
	m := make(map[ghcnd.StationID]*ghcnd.Station, len(stations))
	for _, station := range stations {
		m[station.ID] = station
	}
	return m
}

func buildStationNameIndex(
	stations []*ghcnd.Station,
) (*search.Index[*ghcnd.Station], error) {
	return search.New(
		stations,
		func(station *ghcnd.Station) string {
			return toStationName(station)
		}), nil
}

func buildStationLocationIndex(
	stations []*ghcnd.Station,
) (*index.Index[*ghcnd.Station], error) {
	var index index.Index[*ghcnd.Station]
	for _, station := range stations {
		if l := station.Location; l != nil {
			if err := index.Add(*l, station); err != nil {
				return nil, poop.Chain(err)
			}
		}
	}
	return &index, nil
}
