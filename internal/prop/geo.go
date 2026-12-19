package prop

import "math"

const earthRadiusKm = 6371.0

// Point is a geographic coordinate in decimal degrees.
type Point struct {
	Lat float64
	Lon float64
}

// DistanceKm returns the Haversine distance between two points in kilometers.
func DistanceKm(a, b Point) float64 {
	lat1 := rad(a.Lat)
	lat2 := rad(b.Lat)
	dLat := rad(b.Lat - a.Lat)
	dLon := rad(b.Lon - a.Lon)
	h := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1)*math.Cos(lat2)*math.Sin(dLon/2)*math.Sin(dLon/2)
	return 2 * earthRadiusKm * math.Asin(math.Min(1, math.Sqrt(h)))
}

// Midpoint returns the great-circle midpoint between a and b.
func Midpoint(a, b Point) Point {
	return PointAlong(a, b, DistanceKm(a, b)/2)
}

// PointAlong returns the point distKm along the great circle from a toward b.
func PointAlong(a, b Point, distKm float64) Point {
	total := DistanceKm(a, b)
	if total < 1e-6 {
		return a
	}
	frac := distKm / total
	if frac <= 0 {
		return a
	}
	if frac >= 1 {
		return b
	}
	lat1 := rad(a.Lat)
	lon1 := rad(a.Lon)
	lat2 := rad(b.Lat)
	lon2 := rad(b.Lon)
	ang := total / earthRadiusKm
	sinAng := math.Sin(ang)
	if math.Abs(sinAng) < 1e-12 {
		return a
	}
	aFrac := math.Sin((1-frac)*ang) / sinAng
	bFrac := math.Sin(frac*ang) / sinAng
	x := aFrac*math.Cos(lat1)*math.Cos(lon1) + bFrac*math.Cos(lat2)*math.Cos(lon2)
	y := aFrac*math.Cos(lat1)*math.Sin(lon1) + bFrac*math.Cos(lat2)*math.Sin(lon2)
	z := aFrac*math.Sin(lat1) + bFrac*math.Sin(lat2)
	return Point{
		Lat: math.Atan2(z, math.Sqrt(x*x+y*y)) * 180 / math.Pi,
		Lon: math.Atan2(y, x) * 180 / math.Pi,
	}
}

func rad(deg float64) float64 { return deg * math.Pi / 180 }
