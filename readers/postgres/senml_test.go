// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package postgres_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	pwriter "github.com/MainfluxLabs/mainflux/consumers/writers/postgres"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	mfreaders "github.com/MainfluxLabs/mainflux/pkg/readers"
	"github.com/MainfluxLabs/mainflux/pkg/transformers/senml"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"github.com/MainfluxLabs/mainflux/readers"
	preader "github.com/MainfluxLabs/mainflux/readers/postgres"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	subtopic    = "subtopic"
	msgsNum     = 101
	noLimit     = 0
	valueFields = 5
	mqttProt    = "mqtt"
	httpProt    = "http"
	coapProt    = "coap"
	udpProt     = "udp"
	msgName     = "temperature"
	jsonCT      = "application/json"
	minAgg      = "min"
	maxAgg      = "max"
	countAgg    = "count"
	avgAgg      = "avg"
	firstAgg    = "first"
	lastAgg     = "last"
	subject     = "things.fa9b4ead-4b5a-4d34-a6a0-b33dd2e5f5f3.messages"
)

var (
	v   float64 = 5
	vs          = "value"
	vb          = true
	vd          = "dataValue"
	sum float64 = 42

	idProvider = uuid.New()
)

func TestListSenMLMessages(t *testing.T) {
	reader := preader.NewSenMLRepository(db)
	writer := pwriter.New(db)

	thingID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))
	thingID2, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))

	m := senml.Message{
		ThingID:  thingID,
		Protocol: mqttProt,
	}

	messages := []senml.Message{}
	valueMsgs := []senml.Message{}
	boolMsgs := []senml.Message{}
	stringMsgs := []senml.Message{}
	dataMsgs := []senml.Message{}
	queryMsgs := []senml.Message{}

	lat := 45.07
	lon := 7.68
	now := int64(time.Now().Unix())
	for i := 0; i < msgsNum; i++ {
		// Mix possible values as well as value sum.
		msg := m
		msg.Time = now - int64(i)

		count := i % valueFields
		switch count {
		case 0:
			msg.Value = &v
			msg.Lat = &lat
			msg.Lon = &lon
			valueMsgs = append(valueMsgs, msg)
		case 1:
			msg.BoolValue = &vb
			boolMsgs = append(boolMsgs, msg)
		case 2:
			msg.StringValue = &vs
			stringMsgs = append(stringMsgs, msg)
		case 3:
			msg.DataValue = &vd
			dataMsgs = append(dataMsgs, msg)
		case 4:
			msg.Sum = &sum
			msg.Subtopic = subtopic
			msg.Protocol = httpProt
			msg.ThingID = thingID2
			msg.Name = msgName
			queryMsgs = append(queryMsgs, msg)
		}

		messages = append(messages, msg)
	}

	for _, m := range messages {
		pyd := senml.Message{
			Name:        m.Name,
			Unit:        m.Unit,
			Time:        m.Time,
			Value:       m.Value,
			BoolValue:   m.BoolValue,
			StringValue: m.StringValue,
			DataValue:   m.DataValue,
			Sum:         m.Sum,
		}

		payload, err := json.Marshal(pyd)
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

		var location *protomfx.Location
		if m.Lat != nil && m.Lon != nil {
			location = &protomfx.Location{
				Lat: *m.Lat,
				Lon: *m.Lon,
			}
		}

		pm := protomfx.Message{
			ThingId:     m.ThingID,
			Subtopic:    m.Subtopic,
			Protocol:    m.Protocol,
			ContentType: senml.JSON,
			Records: []*protomfx.Record{
				{
					Payload:  payload,
					Location: location,
				},
			},
		}

		err = writer.ConsumeMessage(subject, pm)
		assert.Nil(t, err, fmt.Sprintf("expected no error got %s\n", err))
	}

	// Since messages are not saved in natural order,
	// cases that return subset of messages are only
	// checking data result set size, but not content.
	cases := map[string]struct {
		pageMeta readers.SenMLPageMetadata
		page     readers.SenMLMessagesPage
	}{
		"read all messages": {
			pageMeta: readers.SenMLPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					Limit: noLimit,
				},
			},
			page: readers.SenMLMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    msgsNum,
					Messages: fromSenml(messages),
				},
			},
		},
		"read messages with non-existent subtopic": {
			pageMeta: readers.SenMLPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					Limit:    noLimit,
					Subtopic: "not-present",
				},
			},
			page: readers.SenMLMessagesPage{
				MessagesPage: readers.MessagesPage{
					Messages: []readers.Message{},
				},
			},
		},
		"read messages with subtopic": {
			pageMeta: readers.SenMLPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					Limit:    noLimit,
					Subtopic: subtopic,
				},
			},
			page: readers.SenMLMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    uint64(len(queryMsgs)),
					Messages: fromSenml(queryMsgs),
				},
			},
		},
		"read messages with thing ID": {
			pageMeta: readers.SenMLPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					Limit:   noLimit,
					ThingID: thingID2,
				},
			},
			page: readers.SenMLMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    uint64(len(queryMsgs)),
					Messages: fromSenml(queryMsgs),
				},
			},
		},
		"read messages with protocol": {
			pageMeta: readers.SenMLPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					Limit:    noLimit,
					Protocol: httpProt,
				},
			},
			page: readers.SenMLMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    uint64(len(queryMsgs)),
					Messages: fromSenml(queryMsgs),
				},
			},
		},
		"read messages with name": {
			pageMeta: readers.SenMLPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					Limit: noLimit,
				},
				Name: msgName,
			},
			page: readers.SenMLMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    uint64(len(queryMsgs)),
					Messages: fromSenml(queryMsgs),
				},
			},
		},
		"read messages with value": {
			pageMeta: readers.SenMLPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					Limit: noLimit,
				},
				Value: v,
			},
			page: readers.SenMLMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    uint64(len(valueMsgs)),
					Messages: fromSenml(valueMsgs),
				},
			},
		},
		"read messages with value and equal comparator": {
			pageMeta: readers.SenMLPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					Limit: noLimit,
				},
				Value:      v,
				Comparator: mfreaders.EqualKey,
			},
			page: readers.SenMLMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    uint64(len(valueMsgs)),
					Messages: fromSenml(valueMsgs),
				},
			},
		},
		"read messages with value and lower-than comparator": {
			pageMeta: readers.SenMLPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					Limit: noLimit,
				},
				Value:      v + 1,
				Comparator: mfreaders.LowerThanKey,
			},
			page: readers.SenMLMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    uint64(len(valueMsgs)),
					Messages: fromSenml(valueMsgs),
				},
			},
		},
		"read messages with value and lower-than-or-equal comparator": {
			pageMeta: readers.SenMLPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					Limit: noLimit,
				},
				Value:      v + 1,
				Comparator: mfreaders.LowerThanEqualKey,
			},
			page: readers.SenMLMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    uint64(len(valueMsgs)),
					Messages: fromSenml(valueMsgs),
				},
			},
		},
		"read messages with value and greater-than comparator": {
			pageMeta: readers.SenMLPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					Limit: noLimit,
				},
				Value:      v - 1,
				Comparator: mfreaders.GreaterThanKey,
			},
			page: readers.SenMLMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    uint64(len(valueMsgs)),
					Messages: fromSenml(valueMsgs),
				},
			},
		},
		"read messages with value and greater-than-or-equal comparator": {
			pageMeta: readers.SenMLPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					Limit: noLimit,
				},
				Value:      v - 1,
				Comparator: mfreaders.GreaterThanEqualKey,
			},
			page: readers.SenMLMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    uint64(len(valueMsgs)),
					Messages: fromSenml(valueMsgs),
				},
			},
		},
		"read messages with boolean value": {
			pageMeta: readers.SenMLPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					Limit: noLimit,
				},
				BoolValue: vb,
			},
			page: readers.SenMLMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    uint64(len(boolMsgs)),
					Messages: fromSenml(boolMsgs),
				},
			},
		},
		"read messages with string value": {
			pageMeta: readers.SenMLPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					Limit: noLimit,
				},
				StringValue: vs,
			},
			page: readers.SenMLMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    uint64(len(stringMsgs)),
					Messages: fromSenml(stringMsgs),
				},
			},
		},
		"read messages with data value": {
			pageMeta: readers.SenMLPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					Limit: noLimit,
				},
				DataValue: vd,
			},
			page: readers.SenMLMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    uint64(len(dataMsgs)),
					Messages: fromSenml(dataMsgs),
				},
			},
		},
		"read messages with from": {
			pageMeta: readers.SenMLPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					Limit: noLimit,
					From:  messages[20].Time,
				},
			},
			page: readers.SenMLMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    uint64(len(messages[0:21])),
					Messages: fromSenml(messages[0:21]),
				},
			},
		},
		"read messages with to": {
			pageMeta: readers.SenMLPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					Limit: noLimit,
					To:    messages[20].Time + 1,
				},
			},
			page: readers.SenMLMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    uint64(len(messages[20:])),
					Messages: fromSenml(messages[20:]),
				},
			},
		},
		"read messages with from/to": {
			pageMeta: readers.SenMLPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					Limit: noLimit,
					From:  messages[5].Time,
					To:    messages[0].Time + 1,
				},
			},
			page: readers.SenMLMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    6,
					Messages: fromSenml(messages[0:6]),
				},
			},
		},
		"count aggregation": {
			pageMeta: readers.SenMLPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					Limit:   noLimit,
					AggType: countAgg,
				},
			},
			page: readers.SenMLMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    msgsNum,
					Messages: fromSenml(messages),
				},
			},
		},
		"min aggregation with name filter": {
			pageMeta: readers.SenMLPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					Limit:   noLimit,
					AggType: minAgg,
				},
				Name: msgName,
			},
			page: readers.SenMLMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    uint64(len(queryMsgs)),
					Messages: fromSenml(queryMsgs),
				},
			},
		},
		"max aggregation with name filter": {
			pageMeta: readers.SenMLPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					Limit:   noLimit,
					AggType: maxAgg,
				},
				Name: msgName,
			},
			page: readers.SenMLMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    uint64(len(queryMsgs)),
					Messages: fromSenml(queryMsgs),
				},
			},
		},
		"avg aggregation on sum field": {
			pageMeta: readers.SenMLPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					Limit:     noLimit,
					AggType:   avgAgg,
					AggFields: []string{"sum"},
				},
				Name: msgName,
			},
			page: readers.SenMLMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    uint64(len(queryMsgs)),
					Messages: fromSenml(queryMsgs),
				},
			},
		},
		"read messages in area": {
			pageMeta: readers.SenMLPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					Limit: noLimit,
					Area:  locationArea,
				},
			},
			page: readers.SenMLMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    uint64(len(valueMsgs)),
					Messages: fromSenml(valueMsgs),
				},
			},
		},
		"read messages on area edge": {
			pageMeta: readers.SenMLPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					Limit: noLimit,
					Area:  locationEdgeArea,
				},
			},
			page: readers.SenMLMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    uint64(len(valueMsgs)),
					Messages: fromSenml(valueMsgs),
				},
			},
		},
		"read messages in area without messages": {
			pageMeta: readers.SenMLPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					Limit: noLimit,
					Area:  emptyArea,
				},
			},
			page: readers.SenMLMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    0,
					Messages: []readers.Message{},
				},
			},
		},
		"read messages in area with positions only inside its bounding box": {
			pageMeta: readers.SenMLPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					Limit: noLimit,
					Area:  locationTriangleArea,
				},
			},
			page: readers.SenMLMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    0,
					Messages: []readers.Message{},
				},
			},
		},
	}

	for desc, tc := range cases {
		result, err := reader.Retrieve(context.Background(), tc.pageMeta)
		assert.Nil(t, err, fmt.Sprintf("%s: expected no error got %s", desc, err))
		assert.ElementsMatch(t, tc.page.Messages, result.Messages, fmt.Sprintf("%s: expected %v got %v", desc, tc.page.Messages, result.Messages))
		assert.Equal(t, tc.page.Total, result.Total, fmt.Sprintf("%s: expected %v got %v", desc, tc.page.Total, result.Total))
	}
}

func TestSenMLAggregation(t *testing.T) {
	reader := preader.NewSenMLRepository(db)
	writer := pwriter.New(db)

	thingID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))

	now := time.Now().Unix()
	val := 10.0
	for i := 0; i < 10; i++ {
		msg := senml.Message{
			Name:  "sensor",
			Value: &val,
			Time:  now + int64(i),
		}
		payload, err := json.Marshal(msg)
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

		err = writer.ConsumeMessage(subject, protomfx.Message{
			ThingId:     thingID,
			Protocol:    mqttProt,
			ContentType: senml.JSON,
			Records: []*protomfx.Record{
				{
					Payload: payload,
					Location: &protomfx.Location{
						Lat: float64(i),
						Lon: float64(i),
					},
				},
			},
		})
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	}

	cases := map[string]readers.SenMLPageMetadata{
		"max aggregation": {
			MessagesPageMetadata: readers.MessagesPageMetadata{
				Limit:       noLimit,
				ThingID:     thingID,
				AggType:     maxAgg,
				AggInterval: "hour",
				AggValue:    1,
				AggFields:   []string{"value"},
			},
		},
		"min aggregation": {
			MessagesPageMetadata: readers.MessagesPageMetadata{
				Limit:       noLimit,
				ThingID:     thingID,
				AggType:     minAgg,
				AggInterval: "hour",
				AggValue:    1,
				AggFields:   []string{"value"},
			},
		},
		"avg aggregation": {
			MessagesPageMetadata: readers.MessagesPageMetadata{
				Limit:       noLimit,
				ThingID:     thingID,
				AggType:     avgAgg,
				AggInterval: "hour",
				AggValue:    1,
				AggFields:   []string{"value"},
			},
		},
		"count aggregation": {
			MessagesPageMetadata: readers.MessagesPageMetadata{
				Limit:       noLimit,
				ThingID:     thingID,
				AggType:     countAgg,
				AggInterval: "hour",
				AggValue:    1,
				AggFields:   []string{"value"},
			},
		},
	}

	for desc, pm := range cases {
		result, err := reader.Retrieve(context.Background(), pm)
		assert.Nil(t, err, fmt.Sprintf("%s: expected no error got %s", desc, err))
		assert.NotEmpty(t, result.Messages, fmt.Sprintf("%s: expected non-empty messages", desc))
		assert.GreaterOrEqual(t, result.Total, uint64(1), fmt.Sprintf("%s: expected total >= 1", desc))
	}

	positionCases := map[string]struct {
		aggType  string
		position float64
	}{
		"first aggregation returns the position of the first message": {
			aggType:  firstAgg,
			position: 0,
		},
		"last aggregation returns the position of the last message": {
			aggType:  lastAgg,
			position: 9,
		},
	}

	for desc, tc := range positionCases {
		pageMeta := readers.SenMLPageMetadata{
			MessagesPageMetadata: readers.MessagesPageMetadata{
				Limit:       noLimit,
				ThingID:     thingID,
				AggType:     tc.aggType,
				AggInterval: "hour",
				AggValue:    1,
			},
		}
		result, err := reader.Retrieve(context.Background(), pageMeta)
		require.Nil(t, err, fmt.Sprintf("%s: expected no error got %s", desc, err))
		require.Len(t, result.Messages, 1, fmt.Sprintf("%s: expected one bucket", desc))

		msg := result.Messages[0].(senml.Message)
		require.NotNil(t, msg.Lat, fmt.Sprintf("%s: expected lat", desc))
		require.NotNil(t, msg.Lon, fmt.Sprintf("%s: expected lon", desc))
		latMsg := fmt.Sprintf("%s: expected lat %v got %v", desc, tc.position, *msg.Lat)
		assert.Equal(t, tc.position, *msg.Lat, latMsg)
		lonMsg := fmt.Sprintf("%s: expected lon %v got %v", desc, tc.position, *msg.Lon)
		assert.Equal(t, tc.position, *msg.Lon, lonMsg)
	}
}

func TestDeleteSenMLMessages(t *testing.T) {
	reader := preader.NewSenMLRepository(db)
	writer := pwriter.New(db)

	thingID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))
	thingID2, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))

	m := senml.Message{
		ThingID:  thingID,
		Protocol: mqttProt,
	}

	messages := []senml.Message{}
	queryMsgs := []senml.Message{}
	locatedMsgs := []senml.Message{}

	lat := 45.07
	lon := 7.68
	now := int64(time.Now().Unix())
	for i := 0; i < msgsNum; i++ {
		msg := m
		msg.Time = now - int64(i)

		count := i % valueFields
		switch count {
		case 0:
			msg.Value = &v
			msg.Lat = &lat
			msg.Lon = &lon
			locatedMsgs = append(locatedMsgs, msg)
		case 1:
			msg.BoolValue = &vb
		case 2:
			msg.StringValue = &vs
		case 3:
			msg.DataValue = &vd
		case 4:
			msg.Sum = &sum
			msg.Subtopic = subtopic
			msg.Protocol = httpProt
			msg.ThingID = thingID2
			msg.Name = msgName
			queryMsgs = append(queryMsgs, msg)
		}

		messages = append(messages, msg)
	}

	for _, m := range messages {
		pyd := senml.Message{
			Name:        m.Name,
			Unit:        m.Unit,
			Time:        m.Time,
			Value:       m.Value,
			BoolValue:   m.BoolValue,
			StringValue: m.StringValue,
			DataValue:   m.DataValue,
			Sum:         m.Sum,
		}

		payload, err := json.Marshal(pyd)
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

		var location *protomfx.Location
		if m.Lat != nil && m.Lon != nil {
			location = &protomfx.Location{
				Lat: *m.Lat,
				Lon: *m.Lon,
			}
		}

		pm := protomfx.Message{
			ThingId:     m.ThingID,
			Subtopic:    m.Subtopic,
			Protocol:    m.Protocol,
			ContentType: senml.JSON,
			Records: []*protomfx.Record{
				{
					Payload:  payload,
					Location: location,
				},
			},
		}

		err = writer.ConsumeMessage(subject, pm)
		assert.Nil(t, err, fmt.Sprintf("expected no error got %s\n", err))
	}

	cases := map[string]struct {
		pageMeta      readers.SenMLPageMetadata
		expectedCount uint64
		description   string
	}{
		"delete senml messages with subtopic": {
			pageMeta: readers.SenMLPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					ThingID:  thingID2,
					Subtopic: subtopic,
					From:     0,
					To:       now + 1,
				},
			},
			expectedCount: uint64(len(queryMsgs)),
			description:   "should delete messages with specific subtopic",
		},
		"delete senml messages with protocol": {
			pageMeta: readers.SenMLPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					ThingID:  thingID2,
					Protocol: httpProt,
					From:     0,
					To:       now + 1,
				},
			},
			expectedCount: uint64(len(queryMsgs)),
			description:   "should delete messages with specific protocol",
		},
		"delete senml messages with time range from": {
			pageMeta: readers.SenMLPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					ThingID: thingID,
					From:    messages[20].Time,
					To:      now + 1,
				},
			},
			expectedCount: 17,
			description:   "should delete messages from specific time",
		},
		"delete senml messages with time range to": {
			pageMeta: readers.SenMLPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					ThingID: thingID,
					From:    0,
					To:      messages[20].Time + 1,
				},
			},
			expectedCount: 65,
			description:   "should delete messages to specific time",
		},
		"delete senml messages with time range from/to": {
			pageMeta: readers.SenMLPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					ThingID: thingID,
					From:    messages[50].Time,
					To:      messages[20].Time + 1,
				},
			},
			expectedCount: 25,
			description:   "should delete messages within time range",
		},
		"delete all senml messages for thing ID": {
			pageMeta: readers.SenMLPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					ThingID: thingID,
					From:    0,
					To:      now + 1,
				},
			},
			expectedCount: uint64(msgsNum - len(queryMsgs)),
			description:   "should delete all messages for specific thing",
		},
		"delete senml messages in area": {
			pageMeta: readers.SenMLPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					ThingID: thingID,
					Area:    locationArea,
				},
			},
			expectedCount: uint64(len(locatedMsgs)),
			description:   "should delete only messages positioned in area",
		},
		"delete senml messages in area with positions only inside its bounding box": {
			pageMeta: readers.SenMLPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					ThingID: thingID,
					Area:    locationTriangleArea,
				},
			},
			expectedCount: 0,
			description:   "should not delete messages positioned outside area",
		},
	}

	for desc, tc := range cases {
		_ = reader.Remove(context.Background(), readers.SenMLPageMetadata{
			MessagesPageMetadata: readers.MessagesPageMetadata{
				ThingID: thingID,
				From:    0,
				To:      now + 1,
			},
		})
		_ = reader.Remove(context.Background(), readers.SenMLPageMetadata{
			MessagesPageMetadata: readers.MessagesPageMetadata{
				ThingID: thingID2,
				From:    0,
				To:      now + 1,
			},
		})

		for _, m := range messages {
			pyd := senml.Message{
				Name:        m.Name,
				Unit:        m.Unit,
				Time:        m.Time,
				Value:       m.Value,
				BoolValue:   m.BoolValue,
				StringValue: m.StringValue,
				DataValue:   m.DataValue,
				Sum:         m.Sum,
			}

			payload, err := json.Marshal(pyd)
			require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

			var location *protomfx.Location
			if m.Lat != nil && m.Lon != nil {
				location = &protomfx.Location{
					Lat: *m.Lat,
					Lon: *m.Lon,
				}
			}

			pm := protomfx.Message{
				ThingId:     m.ThingID,
				Subtopic:    m.Subtopic,
				Protocol:    m.Protocol,
				ContentType: senml.JSON,
				Records: []*protomfx.Record{
					{
						Payload:  payload,
						Location: location,
					},
				},
			}

			err = writer.ConsumeMessage(subject, pm)
			require.Nil(t, err, fmt.Sprintf("expected no error got %s\n", err))
		}

		beforePage, err := reader.Retrieve(context.Background(), readers.SenMLPageMetadata{
			MessagesPageMetadata: readers.MessagesPageMetadata{
				ThingID:  tc.pageMeta.ThingID,
				Subtopic: tc.pageMeta.Subtopic,
				Protocol: tc.pageMeta.Protocol,
				From:     tc.pageMeta.From,
				To:       tc.pageMeta.To,
				Limit:    noLimit,
			},
		})

		require.Nil(t, err)
		beforeCount := beforePage.Total

		err = reader.Remove(context.Background(), tc.pageMeta)
		assert.Nil(t, err, fmt.Sprintf("%s: expected no error got %s", desc, err))

		afterPage, err := reader.Retrieve(context.Background(), readers.SenMLPageMetadata{
			MessagesPageMetadata: readers.MessagesPageMetadata{
				ThingID:  tc.pageMeta.ThingID,
				Subtopic: tc.pageMeta.Subtopic,
				Protocol: tc.pageMeta.Protocol,
				From:     tc.pageMeta.From,
				To:       tc.pageMeta.To,
				Limit:    noLimit,
			},
		})
		require.Nil(t, err)
		afterCount := afterPage.Total

		actualDeleted := beforeCount - afterCount
		assert.Equal(t, tc.expectedCount, actualDeleted, fmt.Sprintf("%s: %s - expected %d deleted, got %d", desc, tc.description, tc.expectedCount, actualDeleted))
	}
}

func TestRetrieveSenMLCounts(t *testing.T) {
	reader := preader.NewSenMLRepository(db)
	writer := pwriter.New(db)

	thingID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))
	otherThingID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))

	from := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC).UnixNano()
	to := from + int64(2*time.Hour)
	secondBucket := from + int64(time.Hour)
	monthStart := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC).UnixNano()
	epochTime := int64(time.Second)
	epochWeekStart := time.Date(1969, 12, 29, 0, 0, 0, 0, time.UTC).UnixNano()

	messages := []struct {
		thingID  string
		protocol string
		time     int64
	}{
		{thingID: thingID, protocol: mqttProt, time: from + int64(time.Minute)},
		{thingID: thingID, protocol: mqttProt, time: from + int64(2*time.Minute)},
		{thingID: thingID, protocol: "", time: from + int64(3*time.Minute)},
		{thingID: thingID, protocol: mqttProt, time: secondBucket + int64(time.Minute)},
		{thingID: thingID, protocol: mqttProt, time: from - int64(time.Minute)},
		{thingID: thingID, protocol: mqttProt, time: to},
		{thingID: otherThingID, protocol: mqttProt, time: from + int64(time.Minute)},
		{thingID: thingID, protocol: mqttProt, time: epochTime},
		{thingID: thingID, protocol: mqttProt, time: epochTime + int64(120*time.Millisecond)},
		{thingID: thingID, protocol: mqttProt, time: epochTime + int64(450*time.Millisecond)},
	}
	for _, msg := range messages {
		name, err := idProvider.ID()
		require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))
		payload, err := json.Marshal(senml.Message{Name: name, Time: msg.time})
		require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))

		err = writer.ConsumeMessage(subject, protomfx.Message{
			ThingId:     msg.thingID,
			Subtopic:    subtopic,
			Protocol:    msg.protocol,
			ContentType: senml.JSON,
			Records: []*protomfx.Record{
				{
					Payload: payload,
				},
			},
		})
		require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))
	}

	hourQuery := readers.MessageStatsQuery{
		From:        from,
		To:          to,
		AggInterval: mfreaders.HourInterval,
		AggValue:    1,
	}
	twoHourQuery := hourQuery
	twoHourQuery.AggValue = 2
	monthQuery := hourQuery
	monthQuery.AggInterval = mfreaders.MonthInterval
	firstBucketQuery := hourQuery
	firstBucketQuery.To = secondBucket
	epochWeekQuery := readers.MessageStatsQuery{
		From:        epochTime,
		To:          epochTime + int64(time.Hour),
		AggInterval: mfreaders.WeekInterval,
		AggValue:    1,
	}
	millisecondQuery := epochWeekQuery
	millisecondQuery.AggInterval = mfreaders.MillisecondInterval
	millisecondQuery.AggValue = 100

	cases := []struct {
		desc     string
		thingIDs []string
		query    readers.MessageStatsQuery
		counts   []readers.MessageCount
	}{
		{
			desc:     "retrieve senml counts per hour",
			thingIDs: []string{thingID},
			query:    hourQuery,
			counts: []readers.MessageCount{
				{Time: from, Protocol: mqttProt, ThingID: thingID, Count: 2},
				{Time: from, Protocol: "", ThingID: thingID, Count: 1},
				{Time: secondBucket, Protocol: mqttProt, ThingID: thingID, Count: 1},
			},
		},
		{
			desc:     "retrieve senml counts per two hours",
			thingIDs: []string{thingID},
			query:    twoHourQuery,
			counts: []readers.MessageCount{
				{Time: from, Protocol: mqttProt, ThingID: thingID, Count: 3},
				{Time: from, Protocol: "", ThingID: thingID, Count: 1},
			},
		},
		{
			desc:     "retrieve senml counts per month",
			thingIDs: []string{thingID},
			query:    monthQuery,
			counts: []readers.MessageCount{
				{Time: monthStart, Protocol: mqttProt, ThingID: thingID, Count: 3},
				{Time: monthStart, Protocol: "", ThingID: thingID, Count: 1},
			},
		},
		{
			desc:     "retrieve senml counts per week at the epoch",
			thingIDs: []string{thingID},
			query:    epochWeekQuery,
			counts: []readers.MessageCount{
				{Time: epochWeekStart, Protocol: mqttProt, ThingID: thingID, Count: 3},
			},
		},
		{
			desc:     "retrieve senml counts per hundred milliseconds",
			thingIDs: []string{thingID},
			query:    millisecondQuery,
			counts: []readers.MessageCount{
				{Time: epochTime, Protocol: mqttProt, ThingID: thingID, Count: 1},
				{
					Time:     epochTime + int64(100*time.Millisecond),
					Protocol: mqttProt,
					ThingID:  thingID,
					Count:    1,
				},
				{
					Time:     epochTime + int64(400*time.Millisecond),
					Protocol: mqttProt,
					ThingID:  thingID,
					Count:    1,
				},
			},
		},
		{
			desc:     "retrieve senml counts of several things",
			thingIDs: []string{thingID, otherThingID},
			query:    firstBucketQuery,
			counts: []readers.MessageCount{
				{Time: from, Protocol: mqttProt, ThingID: thingID, Count: 2},
				{Time: from, Protocol: "", ThingID: thingID, Count: 1},
				{Time: from, Protocol: mqttProt, ThingID: otherThingID, Count: 1},
			},
		},
		{
			desc:     "retrieve senml counts without thing ids",
			thingIDs: []string{},
			query:    hourQuery,
			counts:   []readers.MessageCount{},
		},
	}

	for _, tc := range cases {
		counts, err := reader.RetrieveCounts(context.Background(), tc.thingIDs, tc.query)
		assert.Nil(t, err, fmt.Sprintf("%s: expected no error got %s", tc.desc, err))
		msg := fmt.Sprintf("%s: expected %v got %v", tc.desc, tc.counts, counts)
		assert.ElementsMatch(t, tc.counts, counts, msg)
	}
}

func fromSenml(msg []senml.Message) []readers.Message {
	var ret []readers.Message
	for _, m := range msg {
		ret = append(ret, m)
	}
	return ret
}
