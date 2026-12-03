// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"math"
	"sort"
)

// benchLoop holds a closed driving loop through the centre of Belgrade that never reverses or
// crosses itself. The waypoints follow an OSRM street route over OpenStreetMap data.
var benchLoop = []benchPlace{
	{44.82491, 20.45567}, {44.82540, 20.45578}, {44.82541, 20.45632}, {44.82142, 20.46369},
	{44.81864, 20.45996}, {44.81971, 20.45845}, {44.82040, 20.45750}, {44.81960, 20.45635},
	{44.81654, 20.46054}, {44.81584, 20.46109}, {44.81522, 20.46557}, {44.81746, 20.46625},
	{44.81840, 20.46648}, {44.81855, 20.46683}, {44.81550, 20.47058}, {44.81338, 20.47213},
	{44.81237, 20.47057}, {44.81082, 20.46665}, {44.80760, 20.47060}, {44.80701, 20.47156},
	{44.80861, 20.47358}, {44.80961, 20.47537}, {44.80612, 20.47852}, {44.80583, 20.47848},
	{44.80482, 20.47707}, {44.80590, 20.47450}, {44.80367, 20.47155}, {44.80268, 20.47049},
	{44.80225, 20.47120}, {44.80098, 20.46980}, {44.80076, 20.46909}, {44.79934, 20.46989},
	{44.79905, 20.46859}, {44.80259, 20.46667}, {44.80263, 20.46549}, {44.80793, 20.45679},
	{44.80743, 20.45549}, {44.80647, 20.45469}, {44.80672, 20.45356}, {44.80751, 20.45404},
	{44.80647, 20.44977}, {44.80825, 20.45016}, {44.80951, 20.45014}, {44.80914, 20.45195},
	{44.81053, 20.45322}, {44.81146, 20.45229}, {44.81211, 20.45103}, {44.81337, 20.45246},
	{44.81370, 20.45033}, {44.81472, 20.45071}, {44.81681, 20.44991}, {44.81978, 20.44978},
	{44.81857, 20.45121}, {44.82091, 20.45424}, {44.82237, 20.45533}, {44.82491, 20.45567},
}

// benchLoopDistances hold the distance in meters from the start of the loop to each waypoint.
var benchLoopDistances = func() []float64 {
	distances := make([]float64, len(benchLoop))
	for i := 1; i < len(benchLoop); i++ {
		distances[i] = distances[i-1] + benchDistance(benchLoop[i-1], benchLoop[i])
	}
	return distances
}()

// benchLoopLength is the length of the loop in meters.
var benchLoopLength = benchLoopDistances[len(benchLoopDistances)-1]

// benchDistance returns the equirectangular distance in meters between two nearby places.
func benchDistance(a, b benchPlace) float64 {
	dLat := (b.lat - a.lat) * benchMetersPerDegree
	dLon := (b.lon - a.lon) * benchMetersPerDegree * math.Cos(a.lat*math.Pi/180)
	return math.Hypot(dLat, dLon)
}

// benchLoopPosition returns the position at the distance in meters along the loop, which wraps at
// the loop length.
func benchLoopPosition(distance float64) (float64, float64) {
	distance = math.Mod(distance, benchLoopLength)

	i := max(sort.SearchFloat64s(benchLoopDistances, distance), 1)
	from, to := benchLoop[i-1], benchLoop[i]
	f := (distance - benchLoopDistances[i-1]) / (benchLoopDistances[i] - benchLoopDistances[i-1])
	return from.lat + (to.lat-from.lat)*f, from.lon + (to.lon-from.lon)*f
}
