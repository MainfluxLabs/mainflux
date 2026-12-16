// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package senml_test

import (
	"encoding/hex"
	"fmt"
	"testing"

	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	"github.com/MainfluxLabs/mainflux/pkg/transformers/senml"
	mfsenml "github.com/MainfluxLabs/senml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTransformJSON(t *testing.T) {
	// Following hex-encoded bytes correspond to the content of:
	// [{-2: "base-name", -3: 100.0, -4: "base-unit", -1: 10, -5: 10.0, -6: 100.0, 0: "name", 1: "unit", 6: 300.0, 7: 150.0, 2: 42.0, 5: 10.0}]
	// For more details for mapping SenML labels to integers, please take a look here: https://tools.ietf.org/html/rfc8428#page-19.
	jsonBytes, err := hex.DecodeString("5b7b22626e223a22626173652d6e616d65222c226274223a3130302c226275223a22626173652d756e6974222c2262766572223a31302c226276223a31302c226273223a3130302c226e223a226e616d65222c2275223a22756e6974222c2274223a3330302c227574223a3135302c2276223a34322c2273223a31307d5d")
	require.Nil(t, err, "Decoding JSON expected to succeed")

	cases := []struct {
		desc    string
		payload []byte
		err     error
	}{
		{
			desc:    "test normalize JSON",
			payload: jsonBytes,
			err:     nil,
		},
	}

	for _, tc := range cases {
		_, err := senml.TransformPayload(domain.Transformer{}, senml.JSON, tc.payload, 0)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s expected %s, got %s", tc.desc, tc.err, err))
	}
}

func TestTransformCBOR(t *testing.T) {
	// Following hex-encoded bytes correspond to the content of:
	// [{-2: "base-name", -3: 100.0, -4: "base-unit", -1: 10, -5: 10.0, -6: 100.0, 0: "name", 1: "unit", 6: 300.0, 7: 150.0, 2: 42.0, 5: 10.0}]
	// For more details for mapping SenML labels to integers, please take a look here: https://tools.ietf.org/html/rfc8428#page-19.
	cborBytes, err := hex.DecodeString("81ac2169626173652d6e616d6522fb40590000000000002369626173652d756e6974200a24fb402400000000000025fb405900000000000000646e616d650164756e697406fb4072c0000000000007fb4062c0000000000002fb404500000000000005fb4024000000000000")
	require.Nil(t, err, "Decoding CBOR expected to succeed")

	tooManyBytes, err := hex.DecodeString("82AD2169626173652D6E616D6522F956402369626173652D756E6974200A24F9490025F9564000646E616D650164756E697406F95CB0036331323307F958B002F9514005F94900AA2169626173652D6E616D6522F956402369626173652D756E6974200A24F9490025F9564000646E616D6506F95CB007F958B005F94900")
	require.Nil(t, err, "Decoding CBOR expected to succeed")

	cases := []struct {
		desc    string
		payload []byte
		err     error
	}{
		{
			desc:    "test normalize CBOR",
			payload: cborBytes,
			err:     nil,
		},
		{
			desc:    "test invalid payload",
			payload: tooManyBytes,
			err:     mfsenml.ErrTooManyValues,
		},
	}

	for _, tc := range cases {
		_, err := senml.TransformPayload(domain.Transformer{}, senml.CBOR, tc.payload, 0)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s expected %s, got %s", tc.desc, tc.err, err))
	}
}

func TestTransformSenMLLocation(t *testing.T) {
	pairTr := domain.Transformer{
		LatField: "truck:lat",
		LonField: "truck:lon",
	}

	combinedTr := domain.Transformer{
		LatLonField: "truck:position",
	}

	location := func(lat, lon float64) *protomfx.Location {
		return &protomfx.Location{
			Lat: lat,
			Lon: lon,
		}
	}

	cases := []struct {
		desc        string
		transformer domain.Transformer
		payload     string
		locations   []*protomfx.Location
	}{
		{
			desc:        "transform SenML with latitude and longitude records",
			transformer: pairTr,
			payload: `[{"bn": "truck:", "bt": 1e9, "n": "lat", "v": 45.07}, {"n": "lon", "v": 7.68},
				{"n": "temp", "v": 21}]`,
			locations: []*protomfx.Location{
				location(45.07, 7.68),
				location(45.07, 7.68),
				location(45.07, 7.68),
			},
		},
		{
			desc:        "transform SenML with numeric string latitude and longitude records",
			transformer: pairTr,
			payload:     `[{"bn": "truck:", "bt": 1e9, "n": "lat", "vs": "45.07"}, {"n": "lon", "vs": "7.68"}]`,
			locations:   []*protomfx.Location{location(45.07, 7.68), location(45.07, 7.68)},
		},
		{
			desc:        "transform SenML with latitude-longitude record",
			transformer: combinedTr,
			payload:     `[{"bn": "truck:", "bt": 1e9, "n": "position", "vs": "45.07,7.68"}, {"n": "temp", "v": 21}]`,
			locations:   []*protomfx.Location{location(45.07, 7.68), location(45.07, 7.68)},
		},
		{
			desc:        "transform SenML with location per time",
			transformer: pairTr,
			payload: `[{"bn": "truck:", "bt": 1e9, "n": "lat", "v": 45.07}, {"n": "lon", "v": 7.68},
				{"n": "lat", "t": 1, "v": 45.08}, {"n": "lon", "t": 1, "v": 7.69}]`,
			locations: []*protomfx.Location{
				location(45.07, 7.68),
				location(45.07, 7.68),
				location(45.08, 7.69),
				location(45.08, 7.69),
			},
		},
		{
			desc:        "transform SenML with longitude at another time",
			transformer: pairTr,
			payload:     `[{"bn": "truck:", "bt": 1e9, "n": "lat", "v": 45.07}, {"n": "lon", "t": 1, "v": 7.68}]`,
			locations:   []*protomfx.Location{nil, nil},
		},
		{
			desc:        "transform SenML with latitude out of range",
			transformer: pairTr,
			payload:     `[{"bn": "truck:", "bt": 1e9, "n": "lat", "v": 91}, {"n": "lon", "v": 7.68}]`,
			locations:   []*protomfx.Location{nil, nil},
		},
		{
			desc:        "transform SenML without coordinate fields",
			transformer: domain.Transformer{},
			payload:     `[{"bn": "truck:", "bt": 1e9, "n": "lat", "v": 45.07}, {"n": "lon", "v": 7.68}]`,
			locations:   []*protomfx.Location{nil, nil},
		},
	}

	for _, tc := range cases {
		records, err := senml.TransformPayload(tc.transformer, senml.JSON, []byte(tc.payload), 0)
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error: %s", tc.desc, err))

		var locations []*protomfx.Location
		for _, record := range records {
			locations = append(locations, record.Location)
		}
		resMsg := fmt.Sprintf("%s: expected %v got %v", tc.desc, tc.locations, locations)
		assert.Equal(t, tc.locations, locations, resMsg)
	}
}
