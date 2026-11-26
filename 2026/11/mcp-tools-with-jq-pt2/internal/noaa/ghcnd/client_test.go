package ghcnd

import (
	"context"
	"encoding/csv"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kellegous/jqmcp/internal/data"
	"kellegous/jqmcp/internal/geo"
	"kellegous/jqmcp/internal/noaa/internal"
)

const clientStationURL = "https://www.ncei.noaa.gov/oa/global-historical-climatology-network/hourly/doc/ghcnh-station-list.csv"

func TestClient_Stations(t *testing.T) {
	const (
		header = "GHCN_ID,LATITUDE,LONGITUDE,ELEVATION,STATE,NAME,GSN,(US)HCN_(US)CRN,WMO_ID,ICAO,ISO_CODE\n"
		north  = `USW00012345,37.123,-122.456,123.5,CA,"TEST STATION, NORTH",,,00123,KABC,US` + "\n"
		mayen  = "NOM00001001,,,,,JAN MAYEN NOR NAVY,,,01001,ENJA,NO\n"
	)
	elevation := 123.5
	northStation := &Station{
		ID: "USW00012345", Name: "TEST STATION, NORTH", Country: "US", State: "CA",
		ICAO: "KABC", WMO: "00123", Location: &geo.Location{Lat: 37.123, Lng: -122.456}, Elevation: &elevation,
	}
	mayenStation := &Station{ID: "NOM00001001", Name: "JAN MAYEN NOR NAVY", Country: "NO", ICAO: "ENJA", WMO: "01001"}

	type Expected struct {
		Stations []*Station
		Error    error
	}

	tests := []struct {
		Name     string
		CSV      string
		Expected Expected
	}{
		{
			Name: "valid stations",
			CSV:  header + north + mayen,
			Expected: Expected{
				Stations: []*Station{northStation, mayenStation},
			},
		},
		{
			Name: "short row after valid station",
			CSV:  header + north + "short,row\n" + mayen,
			Expected: Expected{
				Stations: []*Station{northStation},
				Error:    csv.ErrFieldCount,
			},
		},
		{
			Name: "invalid latitude",
			CSV:  header + strings.Replace(north, "37.123", "invalid", 1) + mayen,
			Expected: Expected{
				Error: strconv.ErrSyntax,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.Name, func(t *testing.T) {
			client := clientWithFixture(t, clientStationURL, []byte(tt.CSV))
			var got []*Station
			var gotErr error
			for station, err := range client.Stations(t.Context()) {
				if gotErr != nil {
					t.Fatalf("iterator yielded again after error %v", gotErr)
				}
				if err != nil {
					if station != nil {
						t.Fatalf("iterator yielded a station with error %v: %+v", err, station)
					}
					gotErr = err
					continue
				}
				got = append(got, station)
			}
			if !errors.Is(gotErr, tt.Expected.Error) {
				t.Errorf("iterator error = %v, want %v", gotErr, tt.Expected.Error)
			}
			if len(got) != len(tt.Expected.Stations) {
				t.Fatalf("got %d stations, want %d", len(got), len(tt.Expected.Stations))
			}
			for i, want := range tt.Expected.Stations {
				if !reflect.DeepEqual(got[i], want) {
					t.Errorf("station %d = %+v, want %+v", i, got[i], want)
				}
			}
		})
	}
}

func clientWithFixture(t *testing.T, wantURL string, contents []byte) *Client {
	t.Helper()
	dir := t.TempDir()
	fixture := filepath.Join(dir, "fixture")
	if err := os.WriteFile(fixture, contents, 0600); err != nil {
		t.Fatal(err)
	}
	cache := filepath.Join(dir, "cache")
	wantPath := filepath.Join(cache, "ghcnd", filepath.Base(wantURL))
	var opened []*os.File
	t.Cleanup(func() {
		if len(opened) != 1 {
			t.Errorf("opened %d fixture files, want 1", len(opened))
		}
		for _, file := range opened {
			if _, err := file.Stat(); !errors.Is(err, os.ErrClosed) {
				t.Errorf("client did not close the fixture: Stat returned %v", err)
				_ = file.Close()
			}
		}
	})
	downloader := func(_ context.Context, url, dst string) (data.File, error) {
		if url != wantURL || dst != wantPath {
			t.Fatalf("download requested (%q, %q), want (%q, %q)", url, dst, wantURL, wantPath)
		}
		file, err := os.Open(fixture)
		if err == nil {
			opened = append(opened, file)
		}
		return file, err
	}
	return NewClient(internal.NewClient(cache, downloader, &http.Client{}))
}
