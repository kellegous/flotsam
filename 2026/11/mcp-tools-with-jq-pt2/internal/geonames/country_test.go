package geonames

import (
	"os"
	"path/filepath"
	"testing"
)

func TestClientGetCountries(t *testing.T) {
	dir := t.TempDir()
	cache := filepath.Join(dir, "geonames")
	if err := os.Mkdir(cache, 0755); err != nil {
		t.Fatal(err)
	}
	contents := "#ISO\tISO3\tISO-Numeric\tfips\tCountry\r\n\r\nGB\tGBR\t826\tUK\tUnited Kingdom\tLondon\r\nXK\tXKX\t0\tKV\tKosovo\tPristina"
	if err := os.WriteFile(filepath.Join(cache, "countryInfo.txt"), []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}

	countries := make(map[string]string)
	for country, err := range NewClient(dir).GetCountries(t.Context()) {
		if err != nil {
			t.Fatal(err)
		}
		countries[country.Code] = country.Name
	}
	if len(countries) != 2 || countries["GB"] != "United Kingdom" || countries["XK"] != "Kosovo" {
		t.Fatalf("unexpected country lookup: %v", countries)
	}
}
