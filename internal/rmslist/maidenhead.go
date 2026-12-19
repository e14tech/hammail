package rmslist

import (
	"fmt"
	"math"
	"strings"
)

const earthRadiusKm = 6371.0

// Point is a geographic coordinate in decimal degrees.
type Point struct {
	Lat float64
	Lon float64
}

// GridToPoint converts a Maidenhead locator to the center of the square.
func GridToPoint(grid string) (Point, error) {
	grid = strings.ToUpper(strings.TrimSpace(grid))
	n := len(grid)
	if n != 4 && n != 6 && n != 8 {
		return Point{}, fmt.Errorf("invalid grid square %q", grid)
	}
	for i, r := range grid {
		switch {
		case i < 2:
			if r < 'A' || r > 'R' {
				return Point{}, fmt.Errorf("invalid grid square %q", grid)
			}
		case i < 4:
			if r < '0' || r > '9' {
				return Point{}, fmt.Errorf("invalid grid square %q", grid)
			}
		case i < 6:
			if r < 'A' || r > 'X' {
				return Point{}, fmt.Errorf("invalid grid square %q", grid)
			}
		default:
			if r < '0' || r > '9' {
				return Point{}, fmt.Errorf("invalid grid square %q", grid)
			}
		}
	}

	lon := float64(grid[0]-'A')*20 - 180
	lat := float64(grid[1]-'A')*10 - 90
	lon += float64(grid[2]-'0') * 2
	lat += float64(grid[3] - '0')
	lonSize, latSize := 2.0, 1.0

	if n >= 6 {
		lon += float64(grid[4]-'A') * (2.0 / 24.0)
		lat += float64(grid[5]-'A') * (1.0 / 24.0)
		lonSize, latSize = 2.0/24.0, 1.0/24.0
	}
	if n >= 8 {
		lon += float64(grid[6]-'0') * (2.0 / 240.0)
		lat += float64(grid[7]-'0') * (1.0 / 240.0)
		lonSize, latSize = 2.0/240.0, 1.0/240.0
	}

	return Point{Lat: lat + latSize/2, Lon: lon + lonSize/2}, nil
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

// DistanceMi returns the Haversine distance in statute miles.
func DistanceMi(a, b Point) float64 {
	return DistanceKm(a, b) * 0.621371
}

// BearingDeg returns the initial azimuth from a to b in degrees (0-360).
func BearingDeg(a, b Point) float64 {
	lat1 := rad(a.Lat)
	lat2 := rad(b.Lat)
	dLon := rad(b.Lon - a.Lon)
	y := math.Sin(dLon) * math.Cos(lat2)
	x := math.Cos(lat1)*math.Sin(lat2) - math.Sin(lat1)*math.Cos(lat2)*math.Cos(dLon)
	deg := math.Atan2(y, x) * 180 / math.Pi
	if deg < 0 {
		deg += 360
	}
	return deg
}

func rad(deg float64) float64 { return deg * math.Pi / 180 }
