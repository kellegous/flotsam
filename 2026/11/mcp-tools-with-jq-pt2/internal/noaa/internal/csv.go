package internal

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"iter"
	"math"
	"strconv"
	"strings"

	"github.com/kellegous/poop"
)

type CSVRow struct {
	fields  []string
	columns map[string]int
}

func (r CSVRow) Get(name string) string {
	return strings.TrimSpace(r.fields[r.columns[name]])
}

func (r CSVRow) GetNumber(name string) (float64, error) {
	value := r.Get(name)

	n, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0, poop.ChainWithf(err, "parse %s", name)
	}

	if math.IsNaN(n) || math.IsInf(n, 0) {
		return 0, poop.Newf("%s must be finite, got %q", name, value)
	}

	return n, nil
}

// ReadCSV resolves columns once per file and streams the records.
func ReadCSV[T any](r io.Reader, required []string, parse func(CSVRow) (T, error)) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		reader := csv.NewReader(r)
		reader.ReuseRecord = true

		var zero T
		header, err := reader.Read()
		if err != nil {
			yield(zero, fmt.Errorf("read CSV header: %w", err))
			return
		}
		columns := make(map[string]int, len(header))
		for i, name := range header {
			name = strings.TrimSpace(strings.TrimPrefix(name, "\ufeff"))
			if _, exists := columns[name]; exists {
				yield(zero, fmt.Errorf("duplicate CSV column %q", name))
				return
			}
			columns[name] = i
		}
		for _, name := range required {
			if _, exists := columns[name]; !exists {
				yield(zero, fmt.Errorf("missing CSV column %q", name))
				return
			}
		}

		for line := 2; ; line++ {
			fields, err := reader.Read()
			if errors.Is(err, io.EOF) {
				return
			}
			if err != nil {
				yield(zero, fmt.Errorf("read CSV record %d: %w", line, err))
				return
			}
			record, err := parse(CSVRow{fields: fields, columns: columns})
			if err != nil {
				yield(zero, fmt.Errorf("parse CSV record %d: %w", line, err))
				return
			}
			if !yield(record, nil) {
				return
			}
		}
	}
}
