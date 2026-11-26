package geonames

import (
	"archive/zip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kellegous/jqmcp/internal/data"
	"kellegous/jqmcp/internal/geo"
)

const cityLine = "5128581\t New York City \tNew York City\tNYC, New York\t40.71427\t-74.00597\tP\tPPL\tUS\t\tNY\t061\t\t\t8804190\t10\t10\tAmerica/New_York\t2026-01-01"

func TestGeonameFromLine(t *testing.T) {
	country := &Country{Code: "US", Name: "United States"}
	countries := map[string]*Country{country.Code: country}
	population, elevation := int64(8804190), int32(10)
	want := &Geoname{
		ID: 5128581, Name: "New York City", ASCIIName: "New York City",
		AlternateNames: []string{"NYC", "New York"}, Location: geo.Location{Lat: 40.71427, Lng: -74.00597},
		FeatureClass: FeatureClassP, FeatureCode: "PPL", Country: country, Admin1Code: "NY", Admin2Code: "061",
		Population: &population, Elevation: &elevation,
	}
	got, err := geonameFromLine(cityLine, countries)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, %v; want %+v", got, err, want)
	}
	columns := strings.Split(cityLine, "\t")
	for _, i := range []int{2, 3, 6, 7, 9, 10, 11, 12, 13, 14, 15} {
		columns[i] = ""
	}
	got, err = geonameFromLine(strings.Join(columns[:16], "\t"), countries)
	if err != nil {
		t.Fatal(err)
	}
	if got.Population != nil || got.Elevation != nil || got.FeatureClass != "" || len(got.AlternateNames) != 0 {
		t.Fatalf("missing values: %+v", got)
	}
	for _, column := range []int{0, 4, 5, 6, 8, 14, 15} {
		t.Run(strconv.Itoa(column), func(t *testing.T) {
			columns := strings.Split(cityLine, "\t")
			columns[column] = "invalid"
			if _, err := geonameFromLine(strings.Join(columns, "\t"), countries); err == nil {
				t.Fatal("expected parse error")
			}
		})
	}
	if _, err := geonameFromLine("short\trow", countries); err == nil {
		t.Fatal("expected missing column error")
	}
}

func TestClientGetCities(t *testing.T) {
	for _, tt := range []struct {
		name                   string
		contents               string
		missing, corrupt, stop bool
		wantCount              int
		wantErr                bool
	}{
		{name: "cities and README", contents: cityLine + "\r\n" + cityLine, wantCount: 2},
		{name: "long alternate names", contents: strings.Replace(cityLine, "NYC, New York", strings.Repeat("a", 100000), 1), wantCount: 1},
		{name: "parse failure stops iteration", contents: cityLine + "\ninvalid\n" + cityLine, wantCount: 1, wantErr: true},
		{name: "consumer stops iteration", contents: cityLine + "\ninvalid", stop: true, wantCount: 1},
		{name: "missing city file", missing: true, wantErr: true},
		{name: "invalid ZIP", corrupt: true, wantErr: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "fixture.zip")
			w, err := os.Create(path)
			if err != nil {
				t.Fatal(err)
			}
			archive := zip.NewWriter(w)
			readme, err := archive.Create("readme.txt")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := readme.Write([]byte("not city data")); err != nil {
				t.Fatal(err)
			}
			if !tt.missing {
				file, err := archive.Create("cities500.txt")
				if err != nil {
					t.Fatal(err)
				}
				if _, err := file.Write([]byte(tt.contents)); err != nil {
					t.Fatal(err)
				}
			}
			if err := archive.Close(); err != nil {
				t.Fatal(err)
			}
			if err := w.Close(); err != nil {
				t.Fatal(err)
			}
			if tt.corrupt {
				if err := os.WriteFile(path, []byte("invalid"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			countryPath := filepath.Join(dir, "countryInfo.txt")
			if err := os.WriteFile(countryPath, []byte("US\tUSA\t840\tUS\tUnited States\n"), 0600); err != nil {
				t.Fatal(err)
			}
			var opened *os.File
			ctx := t.Context()
			client := NewClient(dir, WithDownloader(func(gotCtx context.Context, url, dst string) (data.File, error) {
				if gotCtx != ctx {
					t.Fatal("unexpected download context")
				}
				switch {
				case url == dumpURL+"countryInfo.txt" && dst == filepath.Join(dir, "geonames", "countryInfo.txt"):
					return os.Open(countryPath)
				case url == dumpURL+"cities500.zip" && dst == filepath.Join(dir, "geonames", "cities500.zip"):
					var err error
					opened, err = os.Open(path)
					return opened, err
				default:
					t.Fatalf("unexpected download: %s %s", url, dst)
					return nil, nil
				}
			}))
			count := 0
			var gotErr error
			for city, err := range client.GetCities(ctx, PopulationOver500) {
				if gotErr != nil {
					t.Fatal("yield after error")
				}
				if err != nil {
					if city != nil {
						t.Fatal("city with error")
					}
					gotErr = err
					continue
				}
				wantCountry := &Country{Code: "US", Name: "United States"}
				if !reflect.DeepEqual(city.Country, wantCountry) {
					t.Fatalf("got country %+v; want %+v", city.Country, wantCountry)
				}
				count++
				if tt.stop {
					break
				}
			}
			if count != tt.wantCount || (gotErr != nil) != tt.wantErr {
				t.Fatalf("got %d cities, %v; want %d cities, error=%v", count, gotErr, tt.wantCount, tt.wantErr)
			}
			if opened == nil {
				t.Fatal("download not called")
			}
			if _, err := opened.Stat(); !errors.Is(err, os.ErrClosed) {
				t.Errorf("archive not closed: %v", err)
				_ = opened.Close()
			}
		})
	}
}

func TestClientGetCitiesErrors(t *testing.T) {
	sentinel := errors.New("download failed")
	calls := 0
	client := NewClient(t.TempDir(), WithDownloader(func(context.Context, string, string) (data.File, error) { calls++; return nil, sentinel }))
	for _, sel := range []CitiesSelector{PopulationOver500, PopulationOver1000, PopulationOver5000, PopulationOver15000, 0} {
		count := 0
		for city, err := range client.GetCities(t.Context(), sel) {
			count++
			if city != nil || err == nil {
				t.Fatalf("got %v, %v", city, err)
			}
			if sel != 0 && !errors.Is(err, sentinel) {
				t.Fatalf("lost download error: %v", err)
			}
		}
		if count != 1 {
			t.Fatalf("yielded %d errors", count)
		}
	}
	if calls != 4 {
		t.Fatalf("download called %d times", calls)
	}
}
