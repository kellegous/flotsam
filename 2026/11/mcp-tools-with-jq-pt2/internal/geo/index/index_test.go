package index

import (
	"math"
	"math/rand/v2"
	"slices"
	"sort"
	"testing"

	"kellegous/jqmcp/internal/geo"
)

func TestNearest(t *testing.T) {
	var idx Index[int]
	random := rand.New(rand.NewPCG(1, 2))
	location := func() geo.Location {
		return geo.Location{Lat: 180*random.Float64() - 90, Lng: 360*random.Float64() - 180}
	}
	locations := []geo.Location{
		{Lng: 179.9}, {Lng: -179.9}, {Lat: 90, Lng: 45}, {Lat: -90, Lng: -45},
	}
	for range 256 {
		locations = append(locations, location())
	}
	for i, loc := range locations {
		if err := idx.Add(loc, i); err != nil {
			t.Fatal(err)
		}
	}

	queries := []geo.Location{{Lng: -179.99}, {Lat: 90}, {Lat: -90}}
	for range 20 {
		queries = append(queries, location())
	}
	for _, query := range queries {
		want := make([]Neighbor[int], len(locations))
		for i, loc := range locations {
			want[i] = Neighbor[int]{Value: i, Location: loc, DistanceMeters: geo.DistanceBetween(query, loc)}
		}
		sort.SliceStable(want, func(i, j int) bool {
			return want[i].DistanceMeters < want[j].DistanceMeters
		})
		for _, k := range []int{0, 1, 5, 20, len(locations) + 1} {
			got, err := idx.Nearest(query, k)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, want[:min(k, len(want))]) {
				t.Fatalf("Nearest(%+v, %d) differs from full sort", query, k)
			}
		}
	}
}

func TestNearestAfterAdd(t *testing.T) {
	var idx Index[string]
	query := geo.Location{Lng: 180}
	if got, err := idx.Nearest(query, 1); err != nil || len(got) != 0 {
		t.Fatalf("Nearest on empty index = %v, %v", got, err)
	}
	if err := idx.Add(geo.Location{}, "far"); err != nil {
		t.Fatal(err)
	}
	if got, err := idx.Nearest(query, 1); err != nil || len(got) != 1 || got[0].Value != "far" {
		t.Fatalf("Nearest before additions = %v, %v", got, err)
	}
	for _, value := range []string{"first", "second", "third"} {
		if err := idx.Add(query, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := idx.Add(geo.Location{Lng: -180}, "fourth"); err != nil {
		t.Fatal(err)
	}
	got, err := idx.Nearest(query, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].Value != "first" || got[1].Value != "second" || got[2].Value != "third" {
		t.Fatalf("Nearest after additions = %v, want first three tied values in insertion order", got)
	}
}

func TestInvalidInput(t *testing.T) {
	var idx Index[struct{}]
	for _, loc := range []geo.Location{
		{Lat: 91}, {Lng: -181}, {Lat: math.NaN()}, {Lng: math.Inf(1)},
	} {
		if err := idx.Add(loc, struct{}{}); err == nil {
			t.Errorf("Add(%+v) succeeded", loc)
		}
		if _, err := idx.Nearest(loc, 1); err == nil {
			t.Errorf("Nearest(%+v, 1) succeeded", loc)
		}
	}
	if _, err := idx.Nearest(geo.Location{}, -1); err == nil {
		t.Error("Nearest with negative k succeeded")
	}
}
