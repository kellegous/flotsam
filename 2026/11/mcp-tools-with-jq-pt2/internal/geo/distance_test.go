package geo

import (
	"math"
	"testing"
)

func TestDistance(t *testing.T) {
	tests := []struct {
		name string
		a, b Location
		want float64
		tol  float64
	}{
		{"same location", Location{Lat: 40.7, Lng: -74}, Location{Lat: 40.7, Lng: -74}, 0, 0},
		{"one degree on equator", Location{}, Location{Lng: 1}, 111195.08, 0.01},
		{"one degree latitude", Location{}, Location{Lat: 1}, 111195.08, 0.01},
		{"London to New York", Location{Lat: 51.5074, Lng: -0.1278}, Location{Lat: 40.7128, Lng: -74.006}, 5570229.87, 0.01},
		{"across antimeridian", Location{Lng: 179}, Location{Lng: -179}, 222390.16, 0.01},
		{"same pole", Location{Lat: 90}, Location{Lat: 90, Lng: 180}, 0, 1e-8},
		{"antipodal", Location{}, Location{Lng: 180}, 20015114.44, 0.01},
		{"nearly antipodal", Location{}, Location{Lat: 0.000001, Lng: 180}, 20015114.44, 0.2},
		{"nearby", Location{}, Location{Lat: 0.000001}, 0.11119508, 1e-8},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, pair := range [][2]Location{{tt.a, tt.b}, {tt.b, tt.a}} {
				got := DistanceBetween(pair[0], pair[1])
				if math.IsNaN(got) || math.Abs(got-tt.want) > tt.tol {
					t.Errorf("Distance(%+v, %+v) = %v, want %v ± %v", pair[0], pair[1], got, tt.want, tt.tol)
				}
			}
		})
	}
}
