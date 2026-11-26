package search

import (
	"slices"
	"testing"
)

func TestFindRanksMoreSpecificText(t *testing.T) {
	type station struct {
		code string
		text string
	}
	index := New([]station{
		{"prefix", "São Paulo Norte"},
		{"typo", "São Paluo"},
		{"exact", "São Paulo SAO PAULO São Paulo Centro"},
	}, func(s station) string { return s.text })

	var got []string
	for _, result := range index.Find(" SA\u0303O--PAULO ") {
		got = append(got, result.code)
	}
	want := []string{"exact", "prefix"}
	if !slices.Equal(got, want) {
		t.Fatalf("Find returned %v, want %v", got, want)
	}
}

func TestFindRequiresEveryTerm(t *testing.T) {
	index := New([]string{"Rome", "Ulm"}, func(s string) string { return s })
	if got := index.Find("ulm"); !slices.Equal(got, []string{"Ulm"}) {
		t.Fatalf("Find returned %v, want [Ulm]", got)
	}
	if got := index.Find("lum"); len(got) != 0 {
		t.Fatalf("Find returned %v, want none", got)
	}
}

func TestFindMatchesTermsInName(t *testing.T) {
	type station struct {
		id   string
		text string
	}
	index := New([]station{
		{"beaufort", "BEAUFORT 3 W NC, US"},
		{"loose", "MOREHEAD CITY AIRPORT 2 WNW NC, US"},
		{"morehead", "USC00315830 MOREHEAD CITY 2 WNW NC, US"},
		{"tight", "MOREHEAD CITY NC, US"},
	}, func(s station) string { return s.text })

	var got []string
	for _, result := range index.Find("morehead city nc") {
		got = append(got, result.id)
	}
	if len(got) != 3 || got[0] != "tight" {
		t.Fatalf("Find returned %v, want tight first among three matches", got)
	}

	got = nil
	for _, result := range index.Find("beaufort nc") {
		got = append(got, result.id)
	}
	if !slices.Equal(got, []string{"beaufort"}) {
		t.Fatalf("Find returned %v, want [beaufort]", got)
	}

	got = nil
	for _, result := range index.Find("city nc") {
		got = append(got, result.id)
	}
	if len(got) != 3 || got[0] != "tight" {
		t.Fatalf("Find returned %v, want tight first among three matches", got)
	}
}

func TestFindPrefersTighterName(t *testing.T) {
	index := New([]string{
		"Quito San Francisco de Quito",
		"San Francisco",
	}, func(text string) string { return text })
	got := index.Find("san francisco")
	if len(got) != 2 || got[0] != "San Francisco" {
		t.Fatalf("Find returned %v, want San Francisco before Quito", got)
	}
}

func TestFindBreaksScoreTiesByItemOrder(t *testing.T) {
	index := New([]string{"Paris", "Paris", "Lyon"}, func(s string) string { return s })
	if got := index.Find("paris"); !slices.Equal(got, []string{"Paris", "Paris"}) {
		t.Fatalf("Find returned %v, want both Paris items in index order", got)
	}
}
