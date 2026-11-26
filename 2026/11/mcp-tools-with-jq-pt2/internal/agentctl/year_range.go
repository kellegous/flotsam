package agentctl

import (
	"fmt"
	"iter"
	"strconv"
	"strings"
)

const (
	minYear = 2000
	maxYear = 2025
)

type yearRange struct {
	Since int
	Until int // inclusive
}

func (r yearRange) String() string {
	return fmt.Sprintf("%d-%d", r.Since, r.Until)
}

func (r yearRange) Years() iter.Seq[int] {
	return func(yield func(int) bool) {
		for y := r.Since; y <= r.Until; y++ {
			if !yield(y) {
				break
			}
		}
	}
}

func parseYearRange(s string) (yearRange, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return yearRange{}, fmt.Errorf("year range is empty")
	}

	since := minYear
	until := maxYear

	if s == "*" {
		return yearRange{Since: since, Until: until}, nil
	}

	s, u, ok := strings.Cut(s, "-")
	if !ok {
		u = s
	}

	var err error

	if s := strings.TrimSpace(s); s != "" {
		since, err = strconv.Atoi(s)
		if err != nil {
			return yearRange{}, fmt.Errorf("invalid year range: %s", s)
		}
	}

	if u := strings.TrimSpace(u); u != "" {
		until, err = strconv.Atoi(u)
		if err != nil {
			return yearRange{}, fmt.Errorf("invalid year range: %s", u)
		}
	}

	if since < minYear {
		return yearRange{}, fmt.Errorf("year range: %d is before %d", since, minYear)
	}

	if until > maxYear {
		return yearRange{}, fmt.Errorf("year range: %d is after %d", until, maxYear)
	}

	if since > until {
		return yearRange{}, fmt.Errorf("year range: %d-%d is invalid", since, until)
	}

	return yearRange{Since: since, Until: until}, nil
}
