// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package postgres_test

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/MainfluxLabs/mainflux/consumers/writers/postgres"
	"github.com/MainfluxLabs/mainflux/pkg/messaging"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	"github.com/MainfluxLabs/mainflux/pkg/transformers/senml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gofrs/uuid"
)

const (
	msgsNum     = 42
	valueFields = 5
	mqttProt    = "mqtt"
	subtopic    = "topic"
	subject     = "things.fa9b4ead-4b5a-4d34-a6a0-b33dd2e5f5f3.messages"
)

var (
	v       float64 = 5
	stringV         = "value"
	boolV           = true
	dataV           = "base64"
	sum     float64 = 42
)

func TestSaveSenML(t *testing.T) {
	repo := postgres.New(db)

	thingID, err := uuid.NewV4()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))

	now := time.Now().Unix()

	for i := 0; i < msgsNum; i++ {
		msg := senml.Message{
			Time: int64(now + int64(i)),
		}
		switch i % valueFields {
		case 0:
			msg.Value = &v
		case 1:
			msg.BoolValue = &boolV
		case 2:
			msg.StringValue = &stringV
		case 3:
			msg.DataValue = &dataV
		case 4:
			msg.Sum = &sum
		}

		payload, err := json.Marshal(msg)
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

		var location *protomfx.Location
		if i == 0 {
			location = &protomfx.Location{
				Lat: 45.07,
				Lon: 7.68,
			}
		}

		pm := protomfx.Message{
			ThingId:     thingID.String(),
			Subtopic:    subtopic,
			Protocol:    mqttProt,
			ContentType: senml.JSON,
			Created:     now + int64(i),
			Records: []*protomfx.Record{
				{
					Payload:  payload,
					Time:     now + int64(i),
					Location: location,
				},
			},
		}

		err = repo.ConsumeMessage(subject, pm)
		assert.Nil(t, err, fmt.Sprintf("expected no error got %s\n", err))
	}

	var locations []struct {
		Lat float64 `db:"lat"`
		Lon float64 `db:"lon"`
	}
	q := `SELECT lat, lon FROM senml WHERE thing_id = $1 AND lat IS NOT NULL`
	err = db.Select(&locations, q, thingID.String())
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	require.Len(t, locations, 1, "expected one stored location")
	assert.Equal(t, 45.07, locations[0].Lat, "expected stored latitude")
	assert.Equal(t, 7.68, locations[0].Lon, "expected stored longitude")
}

func TestSaveJSON(t *testing.T) {
	repo := postgres.New(db)

	thingID, err := uuid.NewV4()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))

	payload := map[string]any{
		"field_1": 123,
		"field_2": "value",
		"field_3": false,
		"field_4": 12.344,
		"field_5": map[string]any{
			"field_1": "value",
			"field_2": 42,
		},
	}
	payloadBytes, err := json.Marshal(payload)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	pm := protomfx.Message{
		ThingId:     thingID.String(),
		Created:     time.Now().Unix(),
		Subtopic:    subtopic,
		Protocol:    mqttProt,
		ContentType: messaging.JSONContentType,
		Records: []*protomfx.Record{
			{
				Payload: payloadBytes,
				Time:    time.Now().Unix(),
			},
			{
				Payload: payloadBytes,
				Time:    time.Now().Unix() + 1,
				Location: &protomfx.Location{
					Lat: 45.07,
					Lon: 7.68,
				},
			},
		},
	}

	err = repo.ConsumeMessage(subject, pm)
	assert.Nil(t, err, fmt.Sprintf("expected no error on Consume, got %s", err))

	var locations []struct {
		Lat float64 `db:"lat"`
		Lon float64 `db:"lon"`
	}
	q := `SELECT lat, lon FROM json WHERE thing_id = $1 AND lat IS NOT NULL`
	err = db.Select(&locations, q, thingID.String())
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	require.Len(t, locations, 1, "expected one stored location")
	assert.Equal(t, 45.07, locations[0].Lat, "expected stored latitude")
	assert.Equal(t, 7.68, locations[0].Lon, "expected stored longitude")
}
