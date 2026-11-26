package geo

import "math"

// DistanceBetween returns the great-circle distance between a and b in meters,
// using a spherical Earth with a mean radius of 6,371,008.8 meters.
// Both locations must contain valid latitude and longitude coordinates in degrees.
func DistanceBetween(a, b Location) float64 {
	const radians = math.Pi / 180
	const earthRadius = 6371008.8

	latA, latB := a.Lat*radians, b.Lat*radians
	dLat := (b.Lat - a.Lat) * radians
	dLng := (b.Lng - a.Lng) * radians
	sinLat, sinLng := math.Sin(dLat/2), math.Sin(dLng/2)
	h := sinLat*sinLat + math.Cos(latA)*math.Cos(latB)*sinLng*sinLng
	// Rounding near antipodal points can put h just outside [0, 1].
	h = math.Max(0, math.Min(1, h))
	return 2 * earthRadius * math.Atan2(math.Sqrt(h), math.Sqrt(1-h))
}
