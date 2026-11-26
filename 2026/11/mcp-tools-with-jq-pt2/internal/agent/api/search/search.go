// Package search provides an in-memory term index for names and aliases.
package search

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

type posting struct {
	doc int
	tf  int
}

// Index is safe for concurrent searches after construction.
type Index[T any] struct {
	items    []T
	norms    []float64
	idf      map[string]float64
	postings map[string][]posting
}

// New builds an index with one document per item, using the text returned for
// each item. Item order breaks ties between equal scores.
func New[T any](items []T, text func(T) string) *Index[T] {
	fold := cases.Fold()
	counts := make([]map[string]int, len(items))
	df := make(map[string]int)
	for item, value := range items {
		tf := make(map[string]int)
		for _, term := range tokenize(text(value), fold) {
			tf[term]++
		}
		for term := range tf {
			df[term]++
		}
		counts[item] = tf
	}

	index := &Index[T]{
		items:    slices.Clone(items),
		norms:    make([]float64, len(items)),
		idf:      make(map[string]float64, len(df)),
		postings: make(map[string][]posting, len(df)),
	}
	documents := float64(len(items) + 1)
	for term, freq := range df {
		index.idf[term] = math.Log(documents/float64(freq+1)) + 1
	}
	for doc, tf := range counts {
		var sum float64
		for term, freq := range tf {
			weight := float64(freq) * index.idf[term]
			sum += weight * weight
			index.postings[term] = append(index.postings[term], posting{doc, freq})
		}
		index.norms[doc] = math.Sqrt(sum)
	}
	return index
}

func tokenize(text string, fold cases.Caser) []string {
	return strings.FieldsFunc(norm.NFC.String(fold.String(text)), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsMark(r)
	})
}

type scored struct {
	doc   int
	score float64
}

// Find returns each item whose text contains every query term, ranked by
// TF-IDF cosine similarity. Item order breaks ties.
func (index *Index[T]) Find(query string) []T {
	counts := make(map[string]int)
	for _, term := range tokenize(query, cases.Fold()) {
		if _, ok := index.idf[term]; !ok {
			return nil
		}
		counts[term]++
	}
	if len(counts) == 0 {
		return nil
	}

	terms := make([]string, 0, len(counts))
	var querySum float64
	for term, freq := range counts {
		weight := float64(freq) * index.idf[term]
		querySum += weight * weight
		terms = append(terms, term)
	}
	queryNorm := math.Sqrt(querySum)
	slices.SortFunc(terms, func(a, b string) int {
		return cmp.Compare(len(index.postings[a]), len(index.postings[b]))
	})

	matched := index.postings[terms[0]]
	for _, term := range terms[1:] {
		matched = intersect(matched, index.postings[term])
		if len(matched) == 0 {
			return nil
		}
	}

	ranked := make([]scored, 0, len(matched))
	for _, hit := range matched {
		ranked = append(ranked, scored{hit.doc, index.score(hit.doc, counts, queryNorm)})
	}
	slices.SortFunc(ranked, func(a, b scored) int {
		if a.score != b.score {
			if a.score > b.score {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.doc, b.doc)
	})
	items := make([]T, len(ranked))
	for i, match := range ranked {
		items[i] = index.items[match.doc]
	}
	return items
}

func (index *Index[T]) score(doc int, counts map[string]int, queryNorm float64) float64 {
	var dot float64
	for term, freq := range counts {
		idf := index.idf[term]
		dot += float64(freq) * idf * float64(termFrequency(index.postings[term], doc)) * idf
	}
	return dot / (queryNorm * index.norms[doc])
}

func termFrequency(list []posting, doc int) int {
	i, ok := slices.BinarySearchFunc(list, doc, func(p posting, want int) int {
		return cmp.Compare(p.doc, want)
	})
	if !ok {
		return 0
	}
	return list[i].tf
}

func intersect(a, b []posting) []posting {
	out := make([]posting, 0, min(len(a), len(b)))
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		switch cmp.Compare(a[i].doc, b[j].doc) {
		case 0:
			out = append(out, a[i])
			i++
			j++
		case -1:
			i++
		default:
			j++
		}
	}
	return out
}
