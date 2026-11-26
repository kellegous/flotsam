package geo

import (
	"strconv"
	"strings"

	"github.com/kellegous/poop"
)

// Location is a geographic coordinate in degrees.
type Location struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}

func ParseLocation(t string) (Location, error) {
	latStr, lngStr, ok := strings.Cut(t, ",")
	if !ok {
		return Location{}, poop.Newf("invalid location: %s", t)
	}

	lat, err := strconv.ParseFloat(latStr, 64)
	if err != nil {
		return Location{}, poop.Newf("invalid latitude: %s", latStr)
	}

	lng, err := strconv.ParseFloat(lngStr, 64)
	if err != nil {
		return Location{}, poop.Newf("invalid longitude: %s", lngStr)
	}

	return Location{
		Lat: lat,
		Lng: lng,
	}, nil
}
