package geonames

import (
	"strconv"
	"strings"

	"kellegous/jqmcp/internal/geo"

	"github.com/kellegous/poop"
)

type FeatureClass string

const (
	FeatureClassA FeatureClass = "A"
	FeatureClassH FeatureClass = "H"
	FeatureClassL FeatureClass = "L"
	FeatureClassP FeatureClass = "P"
	FeatureClassR FeatureClass = "R"
	FeatureClassS FeatureClass = "S"
	FeatureClassT FeatureClass = "T"
	FeatureClassU FeatureClass = "U"
	FeatureClassV FeatureClass = "V"
)

type Geoname struct {
	ID             int32        `json:"id" jsonschema:"Unique identifier for this record in the GeoNames database."`
	Name           string       `json:"name" jsonschema:"Name of the geographic feature in UTF-8."`
	ASCIIName      string       `json:"ascii_name,omitempty" jsonschema:"ASCII rendering of the geographic feature's name."`
	AlternateNames []string     `json:"alternate_names,omitempty" jsonschema:"List of alternative names for the feature, including ASCII transliterations."`
	Location       geo.Location `json:"location" jsonschema:"Latitude and longitude of the feature in WGS 84 decimal degrees."`
	FeatureClass   FeatureClass `json:"feature_class,omitempty" jsonschema:"Single-letter GeoNames category for the feature, such as P for populated places."`
	FeatureCode    string       `json:"feature_code,omitempty" jsonschema:"GeoNames code for the specific feature type, such as PPLC for a national capital."`
	Country        *Country     `json:"country,omitempty" jsonschema:"Country record associated with the feature's primary two-letter ISO 3166-1 country code."`
	CC2            string       `json:"cc2,omitempty" jsonschema:"Comma-separated list of additional two-letter ISO 3166-1 country codes."`
	Admin1Code     string       `json:"admin1_code,omitempty" jsonschema:"Code for the first-level administrative division. GeoNames uses FIPS codes for most countries and 00 when no specific division is assigned."`
	Admin2Code     string       `json:"admin2_code,omitempty" jsonschema:"Code for the second-level administrative division, such as a county in the United States."`
	Admin3Code     string       `json:"admin3_code,omitempty" jsonschema:"Code for the third-level administrative division."`
	Admin4Code     string       `json:"admin4_code,omitempty" jsonschema:"Code for the fourth-level administrative division."`
	Population     *int64       `json:"population,omitempty" jsonschema:"Number of inhabitants recorded by GeoNames. Omitted when unavailable."`
	Elevation      *int32       `json:"elevation,omitempty" jsonschema:"Elevation of the feature in meters. Omitted when unavailable."`
}

func geonameFromLine(
	line string,
	countries map[string]*Country,
) (*Geoname, error) {
	columns := strings.Split(line, "\t")

	if len(columns) < 16 {
		return nil, poop.Newf("expected at least 16 columns, got %d", len(columns))
	}

	for i := range columns {
		columns[i] = strings.TrimSpace(columns[i])
	}

	id, err := strconv.ParseInt(columns[0], 10, 32)
	if err != nil {
		return nil, poop.ChainWithf(err, "parse id")
	}

	lat, err := strconv.ParseFloat(columns[4], 64)
	if err != nil {
		return nil, poop.ChainWithf(err, "parse latitude")
	}

	lng, err := strconv.ParseFloat(columns[5], 64)
	if err != nil {
		return nil, poop.ChainWithf(err, "parse longitude")
	}

	class := FeatureClass(columns[6])
	switch class {
	case "",
		FeatureClassA,
		FeatureClassH,
		FeatureClassL,
		FeatureClassP,
		FeatureClassR,
		FeatureClassS,
		FeatureClassT,
		FeatureClassU,
		FeatureClassV:
	default:
		return nil, poop.Newf("invalid feature_class: %s", class)
	}

	var population *int64
	if columns[14] != "" {
		n, err := strconv.ParseInt(columns[14], 10, 64)
		if err != nil {
			return nil, poop.ChainWithf(err, "parse population")
		}
		population = &n
	}

	var elevation *int32
	if columns[15] != "" {
		n, err := strconv.ParseInt(columns[15], 10, 32)
		if err != nil {
			return nil, poop.ChainWithf(err, "parse elevation")
		}
		v := int32(n)
		elevation = &v
	}

	var alternates []string
	if columns[3] != "" {
		alternates = strings.Split(columns[3], ",")
		for i := range alternates {
			alternates[i] = strings.TrimSpace(alternates[i])
		}
	}

	country, ok := countries[columns[8]]
	if !ok {
		return nil, poop.Newf("unknown country code: %s", columns[8])
	}

	return &Geoname{
		ID:             int32(id),
		Name:           columns[1],
		ASCIIName:      columns[2],
		AlternateNames: alternates,
		Location:       geo.Location{Lat: lat, Lng: lng},
		FeatureClass:   class,
		FeatureCode:    columns[7],
		Country:        country,
		CC2:            columns[9],
		Admin1Code:     columns[10],
		Admin2Code:     columns[11],
		Admin3Code:     columns[12],
		Admin4Code:     columns[13],
		Population:     population,
		Elevation:      elevation,
	}, nil
}
