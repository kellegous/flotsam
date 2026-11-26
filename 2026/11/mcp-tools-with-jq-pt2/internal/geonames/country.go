package geonames

import (
	"strings"

	"github.com/kellegous/poop"
)

type Country struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

func countryFromLine(line string) (*Country, error) {
	columns := strings.SplitN(line, "\t", 6)
	if len(columns) < 5 {
		return nil, poop.Newf("expected at least 5 columns, got %d", len(columns))
	}

	code := strings.TrimSpace(columns[0])
	if len(code) != 2 || code[0] < 'A' || code[0] > 'Z' || code[1] < 'A' || code[1] > 'Z' {
		return nil, poop.Newf("invalid country code: %q", code)
	}
	name := strings.TrimSpace(columns[4])
	if name == "" {
		return nil, poop.New("missing country name")
	}

	return &Country{Code: code, Name: name}, nil
}
