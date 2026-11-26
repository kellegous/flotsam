package data

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/kellegous/glue/fn"
	"github.com/kellegous/poop"
)

type Downloader func(ctx context.Context, url string, dst string) (File, error)

type File interface {
	io.Reader
	io.ReaderAt
	io.Closer
	Stat() (os.FileInfo, error)
}

func NewDownloader(httpClient *http.Client) Downloader {
	return func(ctx context.Context, url string, dst string) (File, error) {
		return downloadAndOpen(ctx, httpClient, url, dst)
	}
}

func downloadAndOpen(
	ctx context.Context,
	httpClient *http.Client,
	url string,
	dst string,
) (_ File, err error) {
	r, err := os.Open(dst)
	if !errors.Is(err, os.ErrNotExist) {
		return r, err
	}

	if err := download(ctx, httpClient, url, dst); err != nil {
		return nil, err
	}

	return os.Open(dst)
}

func download(
	ctx context.Context,
	httpClient *http.Client,
	url string,
	dst string,
) (err error) {
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return poop.Chain(err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return poop.Chain(err)
	}

	res, err := httpClient.Do(req)
	if err != nil {
		return poop.Chain(err)
	}
	defer fn.WithCare(res.Body.Close, &err)

	if res.StatusCode != http.StatusOK {
		return poop.Newf("http status: %s", res.Status)
	}

	w, err := newAtomicFileWriter(dst)
	if err != nil {
		return poop.Chain(err)
	}
	defer fn.WithCare(w.Rollback, &err)

	if _, err := io.Copy(w, res.Body); err != nil {
		return poop.Chain(err)
	}

	if err := w.Commit(); err != nil {
		return poop.Chain(err)
	}

	return nil
}

type atomicFileWriter struct {
	*os.File
	dst string
}

func (w *atomicFileWriter) Rollback() error {
	if w.File == nil {
		return nil
	}
	err := errors.Join(w.Close(), os.Remove(w.Name()))
	w.File = nil
	return err
}

func (w *atomicFileWriter) Commit() (err error) {
	if w.File == nil {
		return poop.New("file already aborted")
	}
	defer fn.WithCare(func() error {
		if w.File == nil {
			return nil
		}

		f := w.File
		w.File = nil
		_ = f.Close()
		return os.Remove(f.Name())
	}, &err)

	if err := w.Close(); err != nil {
		return poop.Chain(err)
	}

	if err := os.Rename(w.Name(), w.dst); err != nil {
		return poop.Chain(err)
	}

	w.File = nil

	return nil
}

func newAtomicFileWriter(dst string) (*atomicFileWriter, error) {
	tmp, err := os.CreateTemp(filepath.Dir(dst), filepath.Base(dst)+"-*")
	if err != nil {
		return nil, poop.Chain(err)
	}
	return &atomicFileWriter{File: tmp, dst: dst}, nil
}
