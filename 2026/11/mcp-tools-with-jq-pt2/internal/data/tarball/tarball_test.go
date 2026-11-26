package tarball

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"slices"
	"testing"
)

type tarEntry struct {
	name     string
	body     string
	typeflag byte
	linkname string
}

func TestGetFiles(t *testing.T) {
	first := tarEntry{name: "data/first.txt", body: "first\n"}
	empty := tarEntry{name: "data/empty.txt"}
	last := tarEntry{name: "last.txt", body: "last\x00\xff"}
	archive := makeTarball(t,
		tarEntry{name: "data/", typeflag: tar.TypeDir},
		first,
		tarEntry{name: "shortcut", typeflag: tar.TypeSymlink, linkname: first.name},
		empty,
		last,
	)

	type Expected struct {
		Entries []tarEntry
		Err     error
	}

	tests := []struct {
		Name      string
		Archive   []byte
		StopAfter int
		Expected  Expected
	}{
		{
			Name:     "regular files in archive order",
			Archive:  archive,
			Expected: Expected{Entries: []tarEntry{first, empty, last}},
		},
		{
			Name:      "stop after first file",
			Archive:   archive,
			StopAfter: 1,
			Expected:  Expected{Entries: []tarEntry{first}},
		},
		{
			Name:    "empty archive",
			Archive: makeTarball(t),
		},
		{
			Name:    "archive with only a directory",
			Archive: makeTarball(t, tarEntry{name: "data/", typeflag: tar.TypeDir}),
		},
		{
			Name:     "invalid gzip header",
			Archive:  bytes.Repeat([]byte("x"), 10),
			Expected: Expected{Err: gzip.ErrHeader},
		},
		{
			Name:     "truncated tar header",
			Archive:  gzipBytes(t, []byte("partial tar header")),
			Expected: Expected{Err: io.ErrUnexpectedEOF},
		},
	}

	for _, tt := range tests {
		t.Run(tt.Name, func(t *testing.T) {
			// Hide ReadByte so gzip is free to buffer from the stream.
			input := struct{ io.Reader }{bytes.NewReader(tt.Archive)}
			var count int
			var gotErr error
			for file, err := range GetFiles(input) {
				if gotErr != nil {
					t.Fatalf("iterator yielded again after error %v", gotErr)
				}
				if err != nil {
					gotErr = err
					continue
				}
				if count >= len(tt.Expected.Entries) {
					t.Fatalf("iterator yielded an unexpected file %q", file.Name())
				}
				checkFile(t, file, tt.Expected.Entries[count])
				count++
				if count == tt.StopAfter {
					break
				}
			}
			if count != len(tt.Expected.Entries) {
				t.Errorf("got %d files, want %d", count, len(tt.Expected.Entries))
			}
			if !errors.Is(gotErr, tt.Expected.Err) {
				t.Errorf("got error %v, want %v", gotErr, tt.Expected.Err)
			}
		})
	}
}

func TestGetFile(t *testing.T) {
	first := tarEntry{name: "data/first.txt", body: "first"}
	match := tarEntry{name: "data/match.txt", body: "the first match"}
	archive := makeTarball(t,
		first,
		tarEntry{name: match.name, typeflag: tar.TypeSymlink, linkname: first.name},
		match,
		tarEntry{name: match.name, body: "a later match"},
	)

	type Expected struct {
		File tarEntry
		Seen []string
		Err  error
	}

	tests := []struct {
		Name     string
		Archive  []byte
		Find     string
		Expected Expected
	}{
		{
			Name:     "first entry matches",
			Archive:  archive,
			Find:     first.name,
			Expected: Expected{File: first, Seen: []string{first.name}},
		},
		{
			Name:     "first regular match wins",
			Archive:  archive,
			Find:     match.name,
			Expected: Expected{File: match, Seen: []string{first.name, match.name}},
		},
		{
			Name:    "no matching entry",
			Archive: archive,
			Find:    "missing.txt",
			Expected: Expected{
				Seen: []string{first.name, match.name, match.name},
				Err:  ErrFileNotFound,
			},
		},
		{
			Name:     "empty archive",
			Archive:  makeTarball(t),
			Find:     first.name,
			Expected: Expected{Err: ErrFileNotFound},
		},
		{
			Name:     "invalid gzip header",
			Archive:  bytes.Repeat([]byte("x"), 10),
			Expected: Expected{Err: gzip.ErrHeader},
		},
		{
			Name:     "truncated tar header",
			Archive:  gzipBytes(t, []byte("partial tar header")),
			Expected: Expected{Err: io.ErrUnexpectedEOF},
		},
	}

	for _, tt := range tests {
		t.Run(tt.Name, func(t *testing.T) {
			var seen []string
			file, err := GetFile(bytes.NewReader(tt.Archive), func(file File) bool {
				name := file.Name()
				seen = append(seen, name)
				return name == tt.Find
			})
			if !slices.Equal(seen, tt.Expected.Seen) {
				t.Errorf("predicate saw %q, want %q", seen, tt.Expected.Seen)
			}
			if !errors.Is(err, tt.Expected.Err) {
				t.Fatalf("got error %v, want %v", err, tt.Expected.Err)
			}
			if tt.Expected.Err != nil {
				if file.Header != nil || file.Reader != nil {
					t.Errorf("got nonzero File with error %v", err)
				}
				return
			}
			checkFile(t, file, tt.Expected.File)
		})
	}
}

func checkFile(t *testing.T, file File, want tarEntry) {
	t.Helper()
	if file.Header == nil || file.Reader == nil {
		t.Fatalf("file %q has a missing header or reader", want.name)
	}
	if got := file.Name(); got != want.name {
		t.Errorf("file name = %q, want %q", got, want.name)
	}
	if got := file.Header.Size; got != int64(len(want.body)) {
		t.Errorf("file %q size = %d, want %d", want.name, got, len(want.body))
	}
	body, err := io.ReadAll(file)
	if err != nil {
		t.Fatalf("reading %q: %v", want.name, err)
	}
	if got := string(body); got != want.body {
		t.Errorf("file %q body = %q, want %q", want.name, got, want.body)
	}
}

func makeTarball(t *testing.T, entries ...tarEntry) []byte {
	t.Helper()
	var archive bytes.Buffer
	tw := tar.NewWriter(&archive)
	for _, entry := range entries {
		if err := tw.WriteHeader(&tar.Header{
			Name:     entry.name,
			Size:     int64(len(entry.body)),
			Typeflag: entry.typeflag,
			Linkname: entry.linkname,
		}); err != nil {
			t.Fatal(err)
		}

		if _, err := io.WriteString(tw, entry.body); err != nil {
			t.Fatal(err)
		}
	}

	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}

	return gzipBytes(t, archive.Bytes())
}

func gzipBytes(t *testing.T, data []byte) []byte {
	t.Helper()
	var compressed bytes.Buffer
	gz := gzip.NewWriter(&compressed)

	if _, err := gz.Write(data); err != nil {
		t.Fatal(err)
	}

	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}

	return compressed.Bytes()
}
