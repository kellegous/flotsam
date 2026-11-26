package ssodv2

import (
	"context"
	"fmt"
	"iter"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/kellegous/glue/fn"
	"github.com/kellegous/poop"

	"kellegous/jqmcp/internal/data"
	"kellegous/jqmcp/internal/data/tarball"
	"kellegous/jqmcp/internal/noaa/ghcnd"
	"kellegous/jqmcp/internal/noaa/internal"
)

const ssodDir = "ssod-v2"

type Deps interface {
	DataDir() string
	Downloader() data.Downloader
	HTTPClient() *http.Client
}

type Client struct {
	deps Deps
}

func NewClient(deps Deps) *Client {
	return &Client{deps: deps}
}

func (c *Client) GetDailySummary(
	ctx context.Context,
	day Day,
	id ghcnd.StationID,
) (*DailySummary, error) {
	for summary, err := range c.GetDailySummariesForStationYear(ctx, day.Year(), id) {
		if err != nil {
			return nil, err
		}
		if summary.Day.Equal(day) {
			return summary, nil
		}
	}
	return nil, nil
}

func (c *Client) openDataForYear(
	ctx context.Context,
	year int,
) (data.File, error) {
	if !ContainsYear(year) {
		return nil, poop.Newf("SSOD year %d is outside %d–%d", year, MinYear, MaxYear)
	}

	latest, err := findLatestIn(c.getArchiveEntries(ctx), year)
	if err != nil {
		return nil, poop.Chain(err)
	} else if latest == nil {
		return nil, poop.Newf("SSOD year %d has no archive", year)
	}

	return c.deps.Downloader()(
		ctx,
		latest.URL(),
		filepath.Join(c.deps.DataDir(), ssodDir, latest.File()),
	)
}

func (c *Client) GetDailySummariesForYear(ctx context.Context, year int) iter.Seq2[*DailySummary, error] {
	return func(yield func(*DailySummary, error) bool) {
		r, err := c.openDataForYear(ctx, year)
		if err != nil {
			yield(nil, err)
			return
		}
		defer fn.WithAbandon(r.Close)

		for file, err := range tarball.GetFiles(r) {
			if err != nil {
				yield(nil, poop.Chain(err))
				return
			}

			if !strings.HasSuffix(file.Name(), ".csv") {
				continue
			}

			for summary, err := range internal.ReadCSV(file, dailyColumns, dailySummaryFromRecord) {
				if !yield(summary, err) || err != nil {
					return
				}
			}
		}
	}
}

func (c *Client) GetDailySummariesForStationYear(
	ctx context.Context,
	year int,
	id ghcnd.StationID,
) iter.Seq2[*DailySummary, error] {
	return func(yield func(*DailySummary, error) bool) {
		r, err := c.openDataForYear(ctx, year)
		if err != nil {
			yield(nil, err)
			return
		}
		defer fn.WithAbandon(r.Close)

		name := fmt.Sprintf("SSOD_%s_%04d.csv", id, year)

		file, err := tarball.GetFile(
			r,
			func(file tarball.File) bool {
				return file.Name() == name
			},
		)
		if err != nil {
			yield(nil, poop.Chain(err))
			return
		}

		internal.ReadCSV(file, dailyColumns, dailySummaryFromRecord)(yield)
	}
}
