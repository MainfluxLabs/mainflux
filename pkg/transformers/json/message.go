// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package json

import (
	"encoding/json"

	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
)

// Message represents a JSON messages.
type Message struct {
	Created  int64           `json:"created,omitempty" db:"created" bson:"created"`
	Subtopic string          `json:"subtopic,omitempty" db:"subtopic" bson:"subtopic,omitempty"`
	ThingID  string          `json:"thing_id,omitempty" db:"thing_id" bson:"thing_id"`
	Protocol string          `json:"protocol,omitempty" db:"protocol" bson:"protocol"`
	Payload  json.RawMessage `json:"payload,omitempty" db:"payload" bson:"payload,omitempty"`
	Lat      *float64        `json:"lat,omitempty" db:"lat" bson:"lat,omitempty"`
	Lon      *float64        `json:"lon,omitempty" db:"lon" bson:"lon,omitempty"`
}

func (msg Message) ToMap() (map[string]any, error) {
	ret := map[string]any{
		"created":  msg.Created,
		"subtopic": msg.Subtopic,
		"thing_id": msg.ThingID,
		"protocol": msg.Protocol,
		"payload":  map[string]any{},
	}
	pld := make(map[string]any)
	if err := json.Unmarshal(msg.Payload, &pld); err != nil {
		return nil, err
	}
	ret["payload"] = pld

	if msg.Lat != nil && msg.Lon != nil {
		ret["lat"] = *msg.Lat
		ret["lon"] = *msg.Lon
	}

	return ret, nil
}

// Location returns the message position, or nil when it has none.
func (msg Message) Location() *protomfx.Location {
	if msg.Lat == nil || msg.Lon == nil {
		return nil
	}

	return &protomfx.Location{
		Lat: *msg.Lat,
		Lon: *msg.Lon,
	}
}

func (msg Message) ToProtoMessage() protomfx.Message {
	return protomfx.Message{
		Created:  msg.Created,
		Subtopic: msg.Subtopic,
		ThingId:  msg.ThingID,
		Protocol: msg.Protocol,
		Records: []*protomfx.Record{
			{
				Payload:  msg.Payload,
				Time:     msg.Created,
				Location: msg.Location(),
			},
		},
	}
}
