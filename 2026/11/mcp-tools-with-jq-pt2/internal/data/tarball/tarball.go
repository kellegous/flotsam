package tarball

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"io"
	"iter"

	"github.com/kellegous/glue/fn"
	"github.com/kellegous/poop"
)

var ErrFileNotFound = errors.New("file not found")

type File struct {
	Header *tar.Header
	io.Reader
}

func (f File) Name() string {
	return f.Header.Name
}

func GetFiles(r io.Reader) iter.Seq2[File, error] {
	return func(yield func(File, error) bool) {
		gz, err := gzip.NewReader(r)
		if err != nil {
			yield(File{}, err)
			return
		}
		defer fn.WithAbandon(gz.Close)

		tr := tar.NewReader(gz)
		for {
			hdr, err := tr.Next()
			if err != nil {
				if errors.Is(err, io.EOF) {
					return
				}
				yield(File{}, err)
				return
			}

			if !hdr.FileInfo().Mode().IsRegular() {
				continue
			}

			if !yield(File{Header: hdr, Reader: tr}, nil) {
				return
			}
		}
	}
}

func GetFile(r io.Reader, predicate func(File) bool) (File, error) {
	for file, err := range GetFiles(r) {
		if err != nil {
			return File{}, err
		}

		if predicate(file) {
			return file, nil
		}
	}
	return File{}, poop.Chain(ErrFileNotFound)
}
