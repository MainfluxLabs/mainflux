// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package transformers

import (
	"math"
	"strconv"
	"strings"

	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
)

const (
	maxLatitude  = 90
	maxLongitude = 180
)

// ParseLatLon parses a "latitude,longitude" string value.
func ParseLatLon(val any) *protomfx.Location {
	str, ok := val.(string)
	if !ok {
		return nil
	}

	// Values after the longitude, such as altitude, are ignored.
	parts := strings.Split(str, ",")
	if len(parts) < 2 {
		return nil
	}

	return ParseLocation(parts[0], parts[1])
}

// ParseLocation parses number or numeric string latitude and longitude values.
func ParseLocation(latVal, lonVal any) *protomfx.Location {
	lat, ok := parseCoordinate(latVal)
	if !ok {
		return nil
	}

	lon, ok := parseCoordinate(lonVal)
	if !ok {
		return nil
	}

	return newLocation(lat, lon)
}

func parseCoordinate(val any) (float64, bool) {
	switch v := val.(type) {
	case float64:
		return v, true
	case string:
		coordinate, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			return 0, false
		}
		return coordinate, true
	default:
		return 0, false
	}
}

func newLocation(lat, lon float64) *protomfx.Location {
	if !isInRange(lat, maxLatitude) || !isInRange(lon, maxLongitude) {
		return nil
	}

	return &protomfx.Location{
		Lat: lat,
		Lon: lon,
	}
}

func isInRange(coordinate, limit float64) bool {
	if math.IsNaN(coordinate) || math.IsInf(coordinate, 0) {
		return false
	}

	return coordinate >= -limit && coordinate <= limit
}
