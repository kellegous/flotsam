package ssodv2

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/csv"
	"errors"
	"io"
	"iter"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"kellegous/jqmcp/internal/data"
	"kellegous/jqmcp/internal/data/tarball"
	"kellegous/jqmcp/internal/noaa/ghcnd"
	"kellegous/jqmcp/internal/noaa/internal"
)

const (
	clientYearKey = "v2/archive/ssod_v2.0.0_d2023_c20260323.tar.gz"
	clientYearURL = archiveBaseURL + clientYearKey
)

func TestClientDailySummaries(t *testing.T) {
	const firstID, otherID = "USW00003812", "ACU55-00189"
	secondRow := strings.Replace(dailySummaryCSV, "2023-01-01,2023,1,1", "2023-01-02,2023,1,2", 1)
	secondRow = strings.Replace(secondRow, ",9.8,", ",9.6,", 1)
	otherRow := strings.Replace(dailySummaryCSV, firstID, otherID, 1)
	archive := makeClientTarball(t,
		clientArchiveEntry{"README.txt", dailySummaryHeader + "\n" + dailySummaryCSV + "\n"},
		clientArchiveEntry{"SSOD_" + otherID + "_2023.csv", dailySummaryHeader + "\n" + otherRow + "\n"},
		clientArchiveEntry{"SSOD_" + firstID + "_2023.csv", dailySummaryHeader + "\n" + dailySummaryCSV + "\n" + secondRow + "\n"},
	)

	type reading struct {
		station ghcnd.StationID
		day     Day
		temp    *float64
	}
	check := func(t *testing.T, summaries []*DailySummary, want ...reading) {
		t.Helper()
		var got []reading
		for _, s := range summaries {
			got = append(got, reading{s.StationID, s.Day, s.Temperature})
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("summaries = %v, want %v", got, want)
		}
	}
	jan1 := NewDay(2023, time.January, 1)
	jan2 := NewDay(2023, time.January, 2)
	first := reading{firstID, jan1, floatPtr(9.8)}
	second := reading{firstID, jan2, floatPtr(9.6)}

	t.Run("year reads CSV members only", func(t *testing.T) {
		client := clientWithFixture(t, archive)
		check(t, collectClientRecords(t, client.GetDailySummariesForYear(t.Context(), 2023)),
			reading{otherID, jan1, floatPtr(9.8)}, first, second)
	})
	t.Run("year stops when caller breaks", func(t *testing.T) {
		client := clientWithFixture(t, archive)
		var summaries []*DailySummary
		for summary, err := range client.GetDailySummariesForYear(t.Context(), 2023) {
			if err != nil || summary == nil {
				t.Fatalf("got (%v, %v), want a record", summary, err)
			}
			summaries = append(summaries, summary)
			break
		}
		check(t, summaries, reading{otherID, jan1, floatPtr(9.8)})
	})
	t.Run("year stops after CSV error", func(t *testing.T) {
		archive := makeClientTarball(t,
			clientArchiveEntry{"malformed.csv", dailySummaryHeader + "\nshort,row\n"},
			clientArchiveEntry{"valid.csv", dailySummaryHeader + "\n" + dailySummaryCSV + "\n"},
		)
		client := clientWithFixture(t, archive)
		checkClientReadError(t, client.GetDailySummariesForYear(t.Context(), 2023), csv.ErrFieldCount)
	})
	t.Run("station selects its member", func(t *testing.T) {
		client := clientWithFixture(t, archive)
		check(t, collectClientRecords(t, client.GetDailySummariesForStationYear(t.Context(), 2023, firstID)),
			first, second)
	})
	t.Run("day selects its row", func(t *testing.T) {
		client := clientWithFixture(t, archive)
		summary, err := client.GetDailySummary(t.Context(), jan2, firstID)
		if err != nil || summary == nil {
			t.Fatalf("GetDailySummary = (%v, %v), want a summary", summary, err)
		}
		check(t, []*DailySummary{summary}, second)
	})
	t.Run("missing day", func(t *testing.T) {
		client := clientWithFixture(t, archive)
		summary, err := client.GetDailySummary(t.Context(), NewDay(2023, time.January, 3), firstID)
		if err != nil || summary != nil {
			t.Errorf("GetDailySummary = (%v, %v), want (nil, nil)", summary, err)
		}
	})
	t.Run("missing station", func(t *testing.T) {
		client := clientWithFixture(t, archive)
		summary, err := client.GetDailySummary(t.Context(), jan1, "USW00000000")
		if summary != nil || !errors.Is(err, tarball.ErrFileNotFound) {
			t.Errorf("GetDailySummary = (%v, %v), want (nil, tarball.ErrFileNotFound)", summary, err)
		}
	})
}

func TestClientCorruptArchives(t *testing.T) {
	client := clientWithFixture(t, []byte("not a gzip archive"))
	checkClientReadError(t, client.GetDailySummariesForYear(t.Context(), 2023), gzip.ErrHeader)
}

func collectClientRecords[T any](t *testing.T, records iter.Seq2[*T, error]) []*T {
	t.Helper()
	var result []*T
	for record, err := range records {
		if err != nil || record == nil {
			t.Fatalf("got (%v, %v), want a record", record, err)
		}
		result = append(result, record)
	}
	return result
}

func checkClientReadError[T any](t *testing.T, records iter.Seq2[*T, error], want error) {
	t.Helper()
	count := 0
	for record, err := range records {
		if record != nil || !errors.Is(err, want) {
			t.Fatalf("got (%v, %v), want (nil, %v)", record, err, want)
		}
		count++
	}
	if count != 1 {
		t.Errorf("iterator yielded %d errors, want 1", count)
	}
}

func clientWithFixture(t *testing.T, contents []byte) *Client {
	t.Helper()
	dir := t.TempDir()
	fixture := filepath.Join(dir, "fixture")
	if err := os.WriteFile(fixture, contents, 0600); err != nil {
		t.Fatal(err)
	}
	cache := filepath.Join(dir, "cache")
	wantPath := filepath.Join(cache, "ssod-v2", filepath.Base(clientYearKey))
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
		if url != clientYearURL || dst != wantPath {
			t.Fatalf("download requested (%q, %q), want (%q, %q)", url, dst, clientYearURL, wantPath)
		}
		file, err := os.Open(fixture)
		if err == nil {
			opened = append(opened, file)
		}
		return file, err
	}
	httpClient := &http.Client{Transport: archiveTransport(func(request *http.Request) (*http.Response, error) {
		if request.URL.Query().Get("prefix") != "v2/archive/ssod_v2." {
			t.Fatalf("unexpected archive listing request: %s", request.URL)
		}
		listing := "<ListBucketResult><Contents><Key>v2/archive/ssod_v2.0.0_d2023_c20260302.tar.gz</Key></Contents>" +
			"<Contents><Key>" + clientYearKey + "</Key></Contents>" +
			"<Contents><Key>v2/archive/ssod_v2.0.0_d2024_c20260401.tar.gz</Key></Contents></ListBucketResult>"
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(listing))}, nil
	})}
	return NewClient(internal.NewClient(cache, downloader, httpClient))
}

type archiveTransport func(*http.Request) (*http.Response, error)

func (f archiveTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

type clientArchiveEntry struct {
	name string
	body string
}

func makeClientTarball(t *testing.T, entries ...clientArchiveEntry) []byte {
	t.Helper()
	var archive bytes.Buffer
	gz := gzip.NewWriter(&archive)
	tw := tar.NewWriter(gz)
	for _, entry := range entries {
		if err := tw.WriteHeader(&tar.Header{Name: entry.name, Mode: 0600, Size: int64(len(entry.body))}); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(tw, entry.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return archive.Bytes()
}
