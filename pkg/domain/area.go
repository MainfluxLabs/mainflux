// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package domain

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"

	"github.com/MainfluxLabs/mainflux/pkg/errors"
)

const (
	// MinAreaPoints is the minimum number of points in an area.
	MinAreaPoints = 3
	// MaxAreaPoints is the maximum number of points in an area.
	MaxAreaPoints = 100

	maxLatitude  = 90
	maxLongitude = 180

	coordinateSeparator = ","

	// edgeTolerance matches the tolerance of Postgres geometric operators on the scaled area
	// of the readers, so a position on an edge is inside here and in the readers.
	edgeTolerance = 1e-12
)

// ErrMalformedPoint indicates a point without a valid latitude and longitude.
var ErrMalformedPoint = errors.New("malformed point")

// Point is a position given by latitude and longitude.
type Point struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

// UnmarshalJSON rejects a point without a latitude or longitude.
func (p *Point) UnmarshalJSON(data []byte) error {
	var point struct {
		Lat *float64 `json:"lat"`
		Lon *float64 `json:"lon"`
	}
	if err := json.Unmarshal(data, &point); err != nil {
		return err
	}

	if point.Lat == nil || point.Lon == nil {
		return ErrMalformedPoint
	}

	p.Lat = *point.Lat
	p.Lon = *point.Lon

	return nil
}

// Area is a polygon given by its points in order. The last point connects to the first.
type Area []Point

// ParsePoint parses a point written as a lat,lon pair.
func ParsePoint(text string) (Point, error) {
	latText, lonText, ok := strings.Cut(text, coordinateSeparator)
	if !ok {
		return Point{}, ErrMalformedPoint
	}

	lat, err := strconv.ParseFloat(strings.TrimSpace(latText), 64)
	if err != nil {
		return Point{}, ErrMalformedPoint
	}

	lon, err := strconv.ParseFloat(strings.TrimSpace(lonText), 64)
	if err != nil {
		return Point{}, ErrMalformedPoint
	}

	return Point{Lat: lat, Lon: lon}, nil
}

// String writes the point as a lat,lon pair.
func (p Point) String() string {
	lat := strconv.FormatFloat(p.Lat, 'f', -1, 64)
	lon := strconv.FormatFloat(p.Lon, 'f', -1, 64)

	return lat + coordinateSeparator + lon
}

// IsValid reports whether the area has an allowed number of points within coordinate limits
// and edges that do not cross or touch.
func (a Area) IsValid() bool {
	if len(a) < MinAreaPoints || len(a) > MaxAreaPoints {
		return false
	}

	for _, point := range a {
		if !isInRange(point.Lat, point.Lon) {
			return false
		}
	}

	return !a.hasTouchingEdges()
}

// isInRange reports whether a latitude and longitude are within coordinate limits.
func isInRange(lat, lon float64) bool {
	return math.Abs(lat) <= maxLatitude && math.Abs(lon) <= maxLongitude
}

// hasTouchingEdges reports whether two edges that do not follow each other cross or touch,
// or the area is a triangle with its points on one line. Postgres and Contains disagree
// on such areas, so they are rejected.
func (a Area) hasTouchingEdges() bool {
	isFlatTriangle := len(a) == MinAreaPoints &&
		math.Abs(crossProduct(a[2], a[0], a[1])) <= edgeTolerance
	if isFlatTriangle {
		return true
	}

	lastEdge := len(a) - 1
	for i := range lastEdge {
		for j := i + 2; j <= lastEdge; j++ {
			isFirstAndLastEdge := i == 0 && j == lastEdge
			if isFirstAndLastEdge {
				continue
			}

			if edgesTouch(a[i], a[i+1], a[j], a[(j+1)%len(a)]) {
				return true
			}
		}
	}

	return false
}

// Bounds returns the smallest latitude and longitude ranges that hold the area.
func (a Area) Bounds() (minLat, maxLat, minLon, maxLon float64) {
	minLat, maxLat = math.Inf(1), math.Inf(-1)
	minLon, maxLon = math.Inf(1), math.Inf(-1)
	for _, point := range a {
		minLat = min(minLat, point.Lat)
		maxLat = max(maxLat, point.Lat)
		minLon = min(minLon, point.Lon)
		maxLon = max(maxLon, point.Lon)
	}

	return minLat, maxLat, minLon, maxLon
}

// Contains reports whether the position is inside the area or on its edge.
func (a Area) Contains(lat, lon float64) bool {
	position := Point{
		Lat: lat,
		Lon: lon,
	}

	isInside := false
	for i, start := range a {
		end := a[(i+1)%len(a)]
		if isOnEdge(position, start, end) {
			return true
		}

		crossesLat := (start.Lat > lat) != (end.Lat > lat)
		if !crossesLat {
			continue
		}

		crossingLon := start.Lon + (lat-start.Lat)*(end.Lon-start.Lon)/(end.Lat-start.Lat)
		if lon < crossingLon {
			isInside = !isInside
		}
	}

	return isInside
}

// edgesTouch reports whether two edges cross or one has an end on the other.
func edgesTouch(start1, end1, start2, end2 Point) bool {
	hasEndOnEdge := isOnEdge(start2, start1, end1) ||
		isOnEdge(end2, start1, end1) ||
		isOnEdge(start1, start2, end2) ||
		isOnEdge(end1, start2, end2)
	if hasEndOnEdge {
		return true
	}

	separatesSecond := isOnLeft(start2, start1, end1) != isOnLeft(end2, start1, end1)
	separatesFirst := isOnLeft(start1, start2, end2) != isOnLeft(end1, start2, end2)

	return separatesSecond && separatesFirst
}

func isOnLeft(point, start, end Point) bool {
	return crossProduct(point, start, end) > 0
}

func isOnEdge(point, start, end Point) bool {
	if math.Abs(crossProduct(point, start, end)) > edgeTolerance {
		return false
	}

	isWithinLat := point.Lat >= min(start.Lat, end.Lat) && point.Lat <= max(start.Lat, end.Lat)
	isWithinLon := point.Lon >= min(start.Lon, end.Lon) && point.Lon <= max(start.Lon, end.Lon)

	return isWithinLat && isWithinLon
}

func crossProduct(point, start, end Point) float64 {
	return (end.Lon-start.Lon)*(point.Lat-start.Lat) - (end.Lat-start.Lat)*(point.Lon-start.Lon)
}
