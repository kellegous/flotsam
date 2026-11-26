package ghcnd

import (
	"reflect"
	"strings"
	"testing"

	"kellegous/jqmcp/internal/geo"
	"kellegous/jqmcp/internal/noaa/internal"

	"github.com/kellegous/glue/seq"
)

func TestStationFromRecord(t *testing.T) {
	const header = "GHCN_ID,NAME,ISO_CODE,STATE,ICAO,WMO_ID,LATITUDE,LONGITUDE,ELEVATION\n"
	input := header +
		"ACU55-00189,SOMBRERO,AI,,,00189,18.6,-63.47,0\n" +
		"NOM00001001,JAN MAYEN,NO,,ENJA,01001,,,9999.0\n"

	stations, err := seq.CollectErr(internal.ReadCSV(strings.NewReader(input), stationColumns, stationFromRecord))
	if err != nil {
		t.Fatalf("collect stations: %v", err)
	}

	want := []*Station{
		{
			ID:      "ACU55-00189",
			Name:    "SOMBRERO",
			Country: "AI", WMO: "00189",
			Location:  &geo.Location{Lat: 18.6, Lng: -63.47},
			Elevation: new(0.0),
		},
		{
			ID:        "NOM00001001",
			Name:      "JAN MAYEN",
			Country:   "NO",
			ICAO:      "ENJA",
			WMO:       "01001",
			Location:  nil,
			Elevation: nil,
		},
	}
	if !reflect.DeepEqual(stations, want) {
		t.Fatalf("decoded stations = %+v, want %+v", stations, want)
	}
}
