package ghcnd

import (
	"context"
	"iter"
	"net/http"
	"path/filepath"

	"github.com/kellegous/glue/fn"
	"github.com/kellegous/poop"

	"kellegous/jqmcp/internal/data"
	"kellegous/jqmcp/internal/noaa/internal"
)

const (
	stationListURL = "https://www.ncei.noaa.gov/oa/global-historical-climatology-network/hourly/doc/ghcnh-station-list.csv"
	ghcndDir       = "ghcnd"
)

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

func (c *Client) Stations(ctx context.Context) iter.Seq2[*Station, error] {
	return func(yield func(*Station, error) bool) {
		r, err := c.deps.Downloader()(
			ctx,
			stationListURL,
			filepath.Join(
				c.deps.DataDir(),
				ghcndDir,
				filepath.Base(stationListURL),
			),
		)
		if err != nil {
			yield(nil, poop.Chain(err))
			return
		}
		defer fn.WithAbandon(r.Close)

		internal.ReadCSV(r, stationColumns, stationFromRecord)(yield)
	}
}
