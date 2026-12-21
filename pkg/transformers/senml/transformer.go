// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package senml

import (
	"encoding/json"

	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	"github.com/MainfluxLabs/mainflux/pkg/transformers"
	"github.com/MainfluxLabs/senml"
)

const (
	// JSON represents SenML in JSON format content type.
	JSON = "application/senml+json"
	// CBOR represents SenML in CBOR format content type.
	CBOR = "application/senml+cbor"
)

var (
	errDecode    = errors.New("failed to decode senml")
	errNormalize = errors.New("failed to normalize senml")
)

var formats = map[string]senml.Format{
	JSON: senml.JSON,
	CBOR: senml.CBOR,
}

// TransformPayload converts a SenML pack into one record per normalized SenML record.
// Records without a time value are assigned the created timestamp.
// Records sharing a time get the location read from the coordinate records at that time.
func TransformPayload(transformer domain.Transformer, contentType string, payload []byte, created int64) ([]*protomfx.Record, error) {
	format, ok := formats[contentType]
	if !ok {
		format = formats[JSON]
	}

	raw, err := senml.Decode(payload, format)
	if err != nil {
		return nil, errors.Wrap(errDecode, err)
	}

	normalized, err := senml.Normalize(raw)
	if err != nil {
		return nil, errors.Wrap(errNormalize, err)
	}

	records := make([]*protomfx.Record, len(normalized.Records))
	for i, v := range normalized.Records {
		// Use reception timestamp if SenML message Time is missing
		var t int64
		switch v.Time {
		case 0:
			t = created
		default:
			ts, err := transformers.SecondsToNanos(v.Time)
			if err != nil {
				return nil, err
			}
			t = ts
		}

		data, err := json.Marshal(Message{
			Name:        v.Name,
			Unit:        v.Unit,
			Time:        t,
			UpdateTime:  v.UpdateTime,
			Value:       v.Value,
			BoolValue:   v.BoolValue,
			DataValue:   v.DataValue,
			StringValue: v.StringValue,
			Sum:         v.Sum,
		})
		if err != nil {
			return nil, err
		}
		records[i] = &protomfx.Record{
			Payload: data,
			Time:    t,
		}
	}

	locations := transformLocations(records, normalized.Records, transformer)
	for _, record := range records {
		record.Location = locations[record.Time]
	}

	return records, nil
}

// transformLocations returns locations by record time.
func transformLocations(records []*protomfx.Record, senmlRecords []senml.Record, transformer domain.Transformer) map[int64]*protomfx.Location {
	if transformer.LatLonField != "" {
		return findLatLonLocations(records, senmlRecords, transformer.LatLonField)
	}

	if transformer.LatField == "" || transformer.LonField == "" {
		return nil
	}

	return findPairLocations(records, senmlRecords, transformer.LatField, transformer.LonField)
}

func findLatLonLocations(records []*protomfx.Record, senmlRecords []senml.Record, latLonField string) map[int64]*protomfx.Location {
	locations := make(map[int64]*protomfx.Location)
	for i, v := range senmlRecords {
		if v.Name != latLonField {
			continue
		}

		locations[records[i].Time] = transformers.ParseLatLon(recordValue(v))
	}

	return locations
}

func findPairLocations(records []*protomfx.Record, senmlRecords []senml.Record, latField, lonField string) map[int64]*protomfx.Location {
	lats := make(map[int64]any)
	lons := make(map[int64]any)
	for i, v := range senmlRecords {
		switch v.Name {
		case latField:
			lats[records[i].Time] = recordValue(v)
		case lonField:
			lons[records[i].Time] = recordValue(v)
		}
	}

	locations := make(map[int64]*protomfx.Location)
	for t, lat := range lats {
		lon, ok := lons[t]
		if !ok {
			continue
		}

		locations[t] = transformers.ParseLocation(lat, lon)
	}

	return locations
}

// recordValue returns the numeric or string value of a record.
func recordValue(record senml.Record) any {
	if record.Value != nil {
		return *record.Value
	}

	if record.StringValue != nil {
		return *record.StringValue
	}

	return nil
}
