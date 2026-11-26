package api

import (
	"context"
	"errors"

	"github.com/kellegous/poop"

	"kellegous/jqmcp/internal/data/tarball"
	"kellegous/jqmcp/internal/noaa/ghcnd"
	"kellegous/jqmcp/internal/noaa/ssodv2"
)

const (
	// The range of years for which daily summaries are available.
	// The range is inclusive: 2000-01-01 through 2025-12-31.
	minDailySummaryYear = 2000
	maxDailySummaryYear = 2025
)

// GetDailySummaries returns the daily summaries for the given station for
// every day in [from, to] (inclusive), ordered by day.
//
// An error is returned if the station is unknown, if to is before from, or
// if either end of the range falls outside of 2000 through 2025. If the
// station is known but has no data for some (or all) of the years in the
// range, those years simply contribute no summaries.
func (a *API) GetDailySummaries(
	ctx context.Context,
	id ghcnd.StationID,
	from ssodv2.Day,
	to ssodv2.Day,
) ([]*ssodv2.DailySummary, error) {
	if _, ok := a.stationsByID[id]; !ok {
		return nil, poop.Newf("unknown station: %s", id)
	}

	if to.Before(from) {
		return nil, poop.New("to must not be before from")
	}

	for _, day := range []ssodv2.Day{from, to} {
		if y := day.Year(); y < minDailySummaryYear || y > maxDailySummaryYear {
			return nil, poop.Newf(
				"date %s is out of range: daily summaries are only available from %d-01-01 through %d-12-31",
				day,
				minDailySummaryYear,
				maxDailySummaryYear,
			)
		}
	}

	var summaries []*ssodv2.DailySummary
	for year := from.Year(); year <= to.Year(); year++ {
		if err := ctx.Err(); err != nil {
			return nil, poop.Chain(err)
		}

		for summary, err := range a.ssodClient.GetDailySummariesForStationYear(ctx, year, id) {
			if errors.Is(err, tarball.ErrFileNotFound) {
				// The station is real, but it has no data for this year.
				break
			}
			if err != nil {
				return nil, poop.Chain(err)
			}

			if summary.Day.Before(from) || summary.Day.After(to) {
				continue
			}

			summaries = append(summaries, summary)
		}
	}

	return summaries, nil
}
