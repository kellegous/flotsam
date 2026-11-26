package ssodv2

import (
	"context"
	"encoding/xml"
	"iter"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"github.com/kellegous/glue/fn"
	"github.com/kellegous/poop"
)

const archiveBaseURL = "https://www.ncei.noaa.gov/oa/synoptic-summary-of-the-day/"

// SSOD v2 technically starts in 1900, but bulk collection did not begin until 1929.
const MinYear = 1929

// SSOD v2 goes to present day but we are only interested in completed years.
var MaxYear = time.Now().UTC().Year() - 1

var archiveKey = regexp.MustCompile(`^v2/archive/ssod_v2\.[0-9]+\.[0-9]+_d([0-9]{4})_c([0-9]{8})\.tar\.gz$`)

func ContainsYear(year int) bool {
	return year >= MinYear && year <= MaxYear
}

func findLatestIn(
	entries iter.Seq2[*archiveEntry, error],
	year int,
) (*archiveEntry, error) {
	var latest *archiveEntry
	for entry, err := range entries {
		if err != nil {
			return nil, poop.Chain(err)
		}

		if entry.Year != year {
			continue
		}

		if latest == nil || entry.SnapshotTime.After(latest.SnapshotTime) {
			latest = entry
		}
	}
	return latest, nil
}

type archiveEntry struct {
	Year         int
	SnapshotTime time.Time
	Path         string
}

func (e *archiveEntry) URL() string {
	return archiveBaseURL + e.Path
}

func (e *archiveEntry) File() string {
	return filepath.Base(e.Path)
}

func (c *Client) getArchiveEntries(
	ctx context.Context,
) iter.Seq2[*archiveEntry, error] {
	return func(yield func(*archiveEntry, error) bool) {
		for path, err := range c.getArchivePaths(ctx) {
			if err != nil {
				yield(nil, err)
				return
			}

			entry, err := toArchiveEntry(path)
			if err != nil {
				yield(nil, err)
				return
			}

			if !yield(entry, nil) {
				return
			}
		}
	}
}

func toArchiveEntry(path string) (*archiveEntry, error) {
	m := archiveKey.FindStringSubmatch(path)
	if m == nil {
		return nil, poop.Newf("invalid SSOD archive path: %s", path)
	}

	year, err := strconv.Atoi(m[1])
	if err != nil {
		return nil, poop.Chain(err)
	}

	snapshotTime, err := time.Parse("20060102", m[2])
	if err != nil {
		return nil, poop.Chain(err)
	}

	return &archiveEntry{
		Year:         year,
		SnapshotTime: snapshotTime,
		Path:         path,
	}, nil
}

func (c *Client) getArchivePaths(ctx context.Context) iter.Seq2[string, error] {
	type archivePage struct {
		Truncated bool `xml:"IsTruncated"`
		Objects   []struct {
			Key string `xml:"Key"`
		} `xml:"Contents"`
	}

	getArchivePage := func(ctx context.Context, cursor string) (_ *archivePage, err error) {
		var page archivePage

		query := url.Values{"prefix": {"v2/archive/ssod_v2."}}
		if cursor != "" {
			query.Set("marker", cursor)
		}

		req, err := http.NewRequestWithContext(
			ctx,
			http.MethodGet,
			archiveBaseURL+"?"+query.Encode(),
			nil,
		)
		if err != nil {
			return nil, poop.Chain(err)
		}

		res, err := c.deps.HTTPClient().Do(req)
		if err != nil {
			return nil, poop.Chain(err)
		}
		defer fn.WithCare(res.Body.Close, &err)

		if res.StatusCode != http.StatusOK {
			return nil, poop.Newf("HTTP %s", res.Status)
		}

		if err := xml.NewDecoder(res.Body).Decode(&page); err != nil {
			return nil, poop.Chain(err)
		}

		return &page, nil
	}

	return func(yield func(string, error) bool) {
		var cursor string
		for {
			page, err := getArchivePage(ctx, cursor)
			if err != nil {
				yield("", err)
				return
			}

			for _, object := range page.Objects {
				if !yield(object.Key, nil) {
					return
				}
			}

			if !page.Truncated {
				break
			}

			if len(page.Objects) == 0 {
				yield("", poop.New("SSOD archive listing is truncated but has no entries"))
				return
			}

			cursor = page.Objects[len(page.Objects)-1].Key
		}
	}
}
