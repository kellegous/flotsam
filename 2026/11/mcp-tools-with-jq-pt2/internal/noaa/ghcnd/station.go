package ghcnd

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"kellegous/jqmcp/internal/geo"
	"kellegous/jqmcp/internal/noaa/internal"
)

const missingValue = "-9999.9"

type Station struct {
	ID        StationID     `json:"id" jsonschema:"11-character GHCN station identifier."`
	Name      string        `json:"name" jsonschema:"Station name as listed by NOAA."`
	Country   string        `json:"country" jsonschema:"ISO country code for the station's location. Empty if unavailable."`
	State     string        `json:"state" jsonschema:"Postal code for the station's U.S. state or territory or Canadian province. Empty if unavailable."`
	ICAO      string        `json:"icao" jsonschema:"International Civil Aviation Organization (ICAO) location identifier for the station. Empty if unavailable."`
	WMO       string        `json:"wmo" jsonschema:"World Meteorological Organization (WMO) station identifier. Empty if unavailable."`
	Location  *geo.Location `json:"location,omitempty" jsonschema:"Station latitude and longitude in decimal degrees. Omitted if either coordinate is missing or outside its valid range."`
	Elevation *float64      `json:"elevation,omitempty" jsonschema:"Station elevation in meters. Omitted if unavailable."`
}

var stationColumns = []string{
	"GHCN_ID", "NAME", "ISO_CODE", "STATE", "ICAO", "WMO_ID",
	"LATITUDE", "LONGITUDE", "ELEVATION",
}

type StationID string

// ParseStationID validates a GHCN identifier without interpreting its network code.
func ParseStationID(s string) (StationID, error) {
	if len(s) != 11 || strings.ContainsAny(s, " /\\\t\n\r") {
		return "", fmt.Errorf("invalid GHCN station identifier %q", s)
	}
	return StationID(s), nil
}

func (id StationID) String() string {
	return string(id)
}

func stationFromRecord(row internal.CSVRow) (*Station, error) {
	id, err := ParseStationID(row.Get("GHCN_ID"))
	if err != nil {
		return nil, err
	}
	lat, err := stationNumber(row, "LATITUDE")
	if err != nil {
		return nil, err
	}
	lng, err := stationNumber(row, "LONGITUDE")
	if err != nil {
		return nil, err
	}
	elevation, err := stationNumber(row, "ELEVATION")
	if err != nil {
		return nil, err
	}
	var location *geo.Location
	if lat != nil && lng != nil && math.Abs(*lat) <= 90 && math.Abs(*lng) <= 180 {
		location = &geo.Location{Lat: *lat, Lng: *lng}
	}
	// The GHCNh station list uses 9999.0 for missing elevation.
	if elevation != nil && *elevation == 9999 {
		elevation = nil
	}
	return &Station{
		ID: id, Name: row.Get("NAME"), Country: row.Get("ISO_CODE"), State: row.Get("STATE"),
		ICAO: row.Get("ICAO"), WMO: row.Get("WMO_ID"), Location: location, Elevation: elevation,
	}, nil
}

func stationNumber(row internal.CSVRow, column string) (*float64, error) {
	value := row.Get(column)
	if value == "" || value == missingValue {
		return nil, nil
	}
	n, err := parseNumber(column, value)
	if err != nil {
		return nil, err
	}
	return &n, nil
}

func parseNumber(column, value string) (float64, error) {
	n, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", column, err)
	}
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return 0, fmt.Errorf("%s must be finite, got %q", column, value)
	}
	return n, nil
}
