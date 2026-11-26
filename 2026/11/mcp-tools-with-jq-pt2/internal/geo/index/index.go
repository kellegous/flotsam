// Package index provides nearest-neighbor searches over geographic locations.
package index

import (
	"container/heap"
	"fmt"
	"math"
	"sort"
	"sync"

	"kellegous/jqmcp/internal/geo"

	"gonum.org/v1/gonum/spatial/kdtree"
)

// Index stores values by geographic location. Its zero value is ready to use.
// An Index is safe for concurrent use and must not be copied after first use.
type Index[T any] struct {
	mu      sync.Mutex
	entries entries[T]
	tree    *kdtree.Tree
}

// Neighbor is an indexed value and its great-circle distance from the query.
type Neighbor[T any] struct {
	Value          T
	Location       geo.Location
	DistanceMeters float64
}

// Add stores value at location. Multiple values can share a location.
func (idx *Index[T]) Add(location geo.Location, value T) error {
	point, err := unitPoint(location)
	if err != nil {
		return err
	}

	idx.mu.Lock()
	defer idx.mu.Unlock()
	idx.entries = append(idx.entries, &entry[T]{
		point: point, location: location, value: value, order: len(idx.entries),
	})
	idx.tree = nil
	return nil
}

// Nearest returns up to k values in order of increasing distance. Ties are
// resolved in insertion order. The first query after an addition rebuilds the
// tree. A negative k or an invalid query location returns an error.
func (idx *Index[T]) Nearest(location geo.Location, k int) ([]Neighbor[T], error) {
	if k < 0 {
		return nil, fmt.Errorf("negative neighbor count: %d", k)
	}
	point, err := unitPoint(location)
	if err != nil {
		return nil, err
	}
	if k == 0 {
		return nil, nil
	}

	idx.mu.Lock()
	k = min(k, len(idx.entries))
	if k > 0 && idx.tree == nil {
		// New partitions the slice in place. The entries themselves are immutable.
		idx.tree = kdtree.New(append(entries[T](nil), idx.entries...), false)
	}
	tree := idx.tree
	idx.mu.Unlock()
	if k == 0 {
		return nil, nil
	}

	keep := &keeper[T]{Heap: make(kdtree.Heap, 0, k)}
	tree.NearestSet(keep, &entry[T]{point: point})
	neighbors := make([]Neighbor[T], 0, len(keep.Heap))
	for _, candidate := range keep.Heap {
		e := candidate.Comparable.(*entry[T])
		neighbors = append(neighbors, Neighbor[T]{
			Value:          e.value,
			Location:       e.location,
			DistanceMeters: geo.DistanceBetween(location, e.location),
		})
	}
	return neighbors, nil
}

func unitPoint(location geo.Location) ([3]float64, error) {
	if !(location.Lat >= -90 && location.Lat <= 90 &&
		location.Lng >= -180 && location.Lng <= 180) {
		return [3]float64{}, fmt.Errorf("invalid location: %+v", location)
	}

	// Give equivalent coordinates identical Cartesian representations.
	if math.Abs(location.Lat) == 90 {
		return [3]float64{0, 0, math.Copysign(1, location.Lat)}, nil
	}
	if location.Lng == 180 {
		location.Lng = -180
	}
	const radians = math.Pi / 180
	sinLat, cosLat := math.Sincos(location.Lat * radians)
	sinLng, cosLng := math.Sincos(location.Lng * radians)
	return [3]float64{cosLat * cosLng, cosLat * sinLng, sinLat}, nil
}

type entry[T any] struct {
	point    [3]float64
	location geo.Location
	value    T
	order    int
}

func (e *entry[T]) Dims() int { return len(e.point) }

func (e *entry[T]) Compare(other kdtree.Comparable, dim kdtree.Dim) float64 {
	return e.point[dim] - other.(*entry[T]).point[dim]
}

func (e *entry[T]) Distance(other kdtree.Comparable) float64 {
	p := other.(*entry[T]).point
	x, y, z := e.point[0]-p[0], e.point[1]-p[1], e.point[2]-p[2]
	return x*x + y*y + z*z
}

type entries[T any] []*entry[T]

func (e entries[T]) Len() int                              { return len(e) }
func (e entries[T]) Index(i int) kdtree.Comparable         { return e[i] }
func (e entries[T]) Slice(start, end int) kdtree.Interface { return e[start:end] }

func (e entries[T]) Pivot(dim kdtree.Dim) int {
	// Split at the median by count, including when many coordinates coincide.
	sort.Slice(e, func(i, j int) bool {
		return e[i].point[dim] < e[j].point[dim]
	})
	return len(e) / 2
}

type keeper[T any] struct {
	kdtree.Heap
}

func (k *keeper[T]) Less(i, j int) bool {
	return k.worse(k.Heap[i], k.Heap[j])
}

func (k *keeper[T]) worse(a, b kdtree.ComparableDist) bool {
	if a.Dist != b.Dist {
		return a.Dist > b.Dist
	}
	return a.Comparable.(*entry[T]).order > b.Comparable.(*entry[T]).order
}

func (k *keeper[T]) Max() kdtree.ComparableDist {
	if len(k.Heap) < cap(k.Heap) {
		return kdtree.ComparableDist{Dist: math.Inf(1)}
	}
	return k.Heap[0]
}

func (k *keeper[T]) Keep(candidate kdtree.ComparableDist) {
	if len(k.Heap) < cap(k.Heap) {
		heap.Push(k, candidate)
	} else if k.worse(k.Heap[0], candidate) {
		k.Heap[0] = candidate
		heap.Fix(k, 0)
	}
}
