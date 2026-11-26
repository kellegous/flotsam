package geonames

import (
	"archive/zip"
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"iter"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/kellegous/glue/fn"
	"github.com/kellegous/poop"

	"kellegous/jqmcp/internal/data"
)

const geonamesDir = "geonames"
const dumpURL = "https://download.geonames.org/export/dump/"

type CitiesSelector int

const (
	PopulationOver500   CitiesSelector = 500
	PopulationOver1000  CitiesSelector = 1000
	PopulationOver5000  CitiesSelector = 5000
	PopulationOver15000 CitiesSelector = 15000
)

func (s CitiesSelector) filename() (string, error) {
	switch s {
	case PopulationOver500, PopulationOver1000, PopulationOver5000, PopulationOver15000:
		return fmt.Sprintf("cities%d.zip", s), nil
	default:
		return "", poop.Newf("invalid cities selector: %d", s)
	}
}

type ClientOption func(*Client)

func WithDownloader(downloader data.Downloader) ClientOption {
	return func(c *Client) {
		c.downloader = downloader
	}
}

func WithHTTPClient(httpClient *http.Client) ClientOption {
	return func(c *Client) {
		c.httpClient = httpClient
	}
}

type Client struct {
	dataDir    string
	downloader data.Downloader
	httpClient *http.Client
}

func NewClient(dataDir string, opts ...ClientOption) *Client {
	c := &Client{
		dataDir:    dataDir,
		downloader: data.NewDownloader(http.DefaultClient),
		httpClient: http.DefaultClient,
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// GetCities streams the selected GeoNames population dataset from the local cache,
// downloading the archive when it is missing.
func (c *Client) GetCities(ctx context.Context, sel CitiesSelector) iter.Seq2[*Geoname, error] {
	return func(yield func(*Geoname, error) bool) {
		name, err := sel.filename()
		if err != nil {
			yield(nil, err)
			return
		}

		countriesByCode, err := c.getCountriesByCode(ctx)
		if err != nil {
			yield(nil, err)
			return
		}

		r, err := c.downloader(ctx,
			dumpURL+name,
			filepath.Join(c.dataDir, geonamesDir, name))
		if err != nil {
			yield(nil, poop.Chain(err))
			return
		}
		defer fn.WithAbandon(r.Close)

		info, err := r.Stat()
		if err != nil {
			yield(nil, poop.Chain(err))
			return
		}
		archive, err := zip.NewReader(r, info.Size())
		if err != nil {
			yield(nil, poop.Chain(err))
			return
		}
		file, err := archive.Open(strings.TrimSuffix(name, ".zip") + ".txt")
		if err != nil {
			yield(nil, poop.Chain(err))
			return
		}
		defer fn.WithAbandon(file.Close)

		reader := bufio.NewReader(file)
		for line := 1; ; line++ {
			if err := ctx.Err(); err != nil {
				yield(nil, poop.Chain(err))
				return
			}
			text, err := reader.ReadString('\n')
			if err != nil && !errors.Is(err, io.EOF) {
				yield(nil, poop.Chain(err))
				return
			}
			if text == "" && errors.Is(err, io.EOF) {
				return
			}
			city, err := geonameFromLine(strings.TrimRight(text, "\r\n"), countriesByCode)
			if err != nil {
				yield(nil, poop.ChainWithf(err, "parse %s line %d", name, line))
				return
			}
			if !yield(city, nil) {
				return
			}
		}
	}
}

// getCountriesByCode is a helper function to get a map of countries by code.
func (c *Client) getCountriesByCode(ctx context.Context) (map[string]*Country, error) {
	countriesByCode := make(map[string]*Country)
	for country, err := range c.GetCountries(ctx) {
		if err != nil {
			return nil, poop.Chain(err)
		}
		countriesByCode[country.Code] = country
	}
	return countriesByCode, nil
}

// GetCountries streams GeoNames country records from the local cache,
// downloading countryInfo.txt when it is missing.
func (c *Client) GetCountries(ctx context.Context) iter.Seq2[*Country, error] {
	return func(yield func(*Country, error) bool) {
		const name = "countryInfo.txt"
		r, err := c.downloader(ctx, dumpURL+name, filepath.Join(c.dataDir, geonamesDir, name))
		if err != nil {
			yield(nil, poop.Chain(err))
			return
		}
		defer fn.WithAbandon(r.Close)

		scanner := bufio.NewScanner(r)
		for line := 1; ; line++ {
			if err := ctx.Err(); err != nil {
				yield(nil, poop.Chain(err))
				return
			}
			if !scanner.Scan() {
				break
			}
			text := scanner.Text()
			if strings.TrimSpace(text) == "" || strings.HasPrefix(text, "#") {
				continue
			}
			country, err := countryFromLine(text)
			if err != nil {
				yield(nil, poop.ChainWithf(err, "parse %s line %d", name, line))
				return
			}
			if !yield(country, nil) {
				return
			}
		}
		if err := scanner.Err(); err != nil {
			yield(nil, poop.Chain(err))
		}
	}
}
