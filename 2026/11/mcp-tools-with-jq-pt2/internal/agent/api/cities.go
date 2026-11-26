package api

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/kellegous/poop"

	"kellegous/jqmcp/internal/agent/api/search"
	"kellegous/jqmcp/internal/geo"
	"kellegous/jqmcp/internal/geo/index"
	"kellegous/jqmcp/internal/geonames"
)

var states = map[string]string{
	"AL": "Alabama",
	"AK": "Alaska",
	"AZ": "Arizona",
	"AR": "Arkansas",
	"CA": "California",
	"CO": "Colorado",
	"CT": "Connecticut",
	"DE": "Delaware",
	"FL": "Florida",
	"GA": "Georgia",
	"HI": "Hawaii",
	"ID": "Idaho",
	"IL": "Illinois",
	"IN": "Indiana",
	"IA": "Iowa",
	"KS": "Kansas",
	"KY": "Kentucky",
	"LA": "Louisiana",
	"ME": "Maine",
	"MD": "Maryland",
	"MA": "Massachusetts",
	"MI": "Michigan",
	"MN": "Minnesota",
	"MS": "Mississippi",
	"MO": "Missouri",
	"MT": "Montana",
	"NE": "Nebraska",
	"NV": "Nevada",
	"NH": "New Hampshire",
	"NJ": "New Jersey",
	"NM": "New Mexico",
	"NY": "New York",
	"NC": "North Carolina",
	"ND": "North Dakota",
	"OH": "Ohio",
	"OK": "Oklahoma",
	"OR": "Oregon",
	"PA": "Pennsylvania",
	"RI": "Rhode Island",
	"SC": "South Carolina",
	"SD": "South Dakota",
	"TN": "Tennessee",
	"TX": "Texas",
	"UT": "Utah",
	"VT": "Vermont",
	"VA": "Virginia",
	"WA": "Washington",
	"WV": "West Virginia",
	"WI": "Wisconsin",
	"WY": "Wyoming",
}

func (a *API) FindCities(
	ctx context.Context,
	query string,
	k int,
) ([]*geonames.Geoname, error) {
	if query == "" {
		return nil, poop.New("query must be non-empty")
	}

	if k < 0 {
		return nil, poop.New("k must be non-negative")
	}

	cities := a.citiesByName.Find(query)
	if k != 0 && len(cities) > k {
		return cities[:k], nil
	}
	return cities, nil
}

func (a *API) FindCitiesNear(
	ctx context.Context,
	location geo.Location,
	k int,
) ([]index.Neighbor[*geonames.Geoname], error) {
	return a.citiesByLocation.Nearest(location, k)
}

func toCityName(city *geonames.Geoname) string {
	parts := []string{city.Name}
	if strings.EqualFold(city.Name, city.ASCIIName) {
		parts = append(parts, city.ASCIIName)
	}

	parts = append(parts, city.Admin1Code)
	if name, ok := states[city.Admin1Code]; ok {
		parts = append(parts, name)
	}

	parts = append(parts, city.Country.Code, city.Country.Name)
	return strings.Join(parts, " ")
}

func buildCityNameIndex(
	cities []*geonames.Geoname,
) (*search.Index[*geonames.Geoname], error) {
	slices.SortFunc(cities, func(a, b *geonames.Geoname) int {
		if order := cmp.Compare(populationOf(b), populationOf(a)); order != 0 {
			return order
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return search.New(
		cities,
		func(city *geonames.Geoname) string {
			return toCityName(city)
		}), nil
}

func buildCityLocationIndex(
	cities []*geonames.Geoname,
) (*index.Index[*geonames.Geoname], error) {
	var index index.Index[*geonames.Geoname]
	for _, city := range cities {
		if err := index.Add(city.Location, city); err != nil {
			return nil, poop.Chain(err)
		}
	}
	return &index, nil
}

func populationOf(city *geonames.Geoname) int64 {
	if city.Population == nil {
		return 0
	}
	return *city.Population
}
