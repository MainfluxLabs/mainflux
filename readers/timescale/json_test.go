// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package timescale_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	twriter "github.com/MainfluxLabs/mainflux/consumers/writers/timescale"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	mfreaders "github.com/MainfluxLabs/mainflux/pkg/readers"
	"github.com/MainfluxLabs/mainflux/readers"
	treader "github.com/MainfluxLabs/mainflux/readers/timescale"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Stored positions are at 45.07, 7.68.
var (
	locationArea = domain.Area{
		{Lat: 45, Lon: 7},
		{Lat: 46, Lon: 7},
		{Lat: 46, Lon: 8},
		{Lat: 45, Lon: 8},
	}
	// locationTriangleArea has the locationArea bounding box but excludes the stored positions.
	locationTriangleArea = domain.Area{
		{Lat: 45, Lon: 7},
		{Lat: 46, Lon: 7},
		{Lat: 46, Lon: 8},
	}
)

func TestListAllMessagesJSON(t *testing.T) {
	reader := treader.NewJSONRepository(db)
	writer := twriter.New(db)

	id1, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))
	pyd := map[string]any{
		"field_1": 123.0,
		"field_2": "value",
		"field_3": false,
		"field_4": 12.344,
		"field_5": map[string]any{
			"field_1": "value",
			"field_2": 42.0,
		},
	}
	payload, err := json.Marshal(pyd)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	m := protomfx.Message{
		ThingId:     id1,
		Subtopic:    subtopic,
		Protocol:    coapProt,
		ContentType: jsonCT,
	}

	var messages []protomfx.Message
	created := time.Now().Unix()
	for i := 0; i < msgsNum; i++ {
		msg := m
		msg.Created = created + int64(i)
		msg.Records = []*protomfx.Record{
			{
				Payload: payload,
				Time:    msg.Created,
			},
		}
		messages = append(messages, msg)
	}

	id2, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))
	pyd2 := map[string]any{
		"field_1":     "other_value",
		"false_value": false,
		"field_pi":    3.14159265,
	}
	payload2, err := json.Marshal(pyd2)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	m2 := protomfx.Message{
		ThingId:     id2,
		Subtopic:    subtopic,
		Protocol:    udpProt,
		ContentType: jsonCT,
	}

	for i := 0; i < msgsNum; i++ {
		msg := m2
		msg.Created = created + int64(i)
		msg.Records = []*protomfx.Record{
			{
				Payload: payload2,
				Time:    msg.Created,
			},
		}
		if i%2 == 0 {
			msg.Protocol = httpProt
			msg.Records[0].Location = &protomfx.Location{
				Lat: 45.07,
				Lon: 7.68,
			}
		}

		messages = append(messages, msg)
	}

	var msgs, httpMsgs []map[string]any
	for _, m := range messages {
		err := writer.ConsumeMessage(subject, m)
		assert.Nil(t, err, fmt.Sprintf("expected no error got %s\n", err))

		mapped, err := toMap(m)
		require.Nil(t, err, fmt.Sprintf("expected no error got %s\n", err))

		if m.Protocol == httpProt {
			httpMsgs = append(httpMsgs, mapped)
		}
		msgs = append(msgs, mapped)
	}

	cases := map[string]struct {
		pageMeta readers.JSONPageMetadata
		page     readers.JSONMessagesPage
	}{
		"read all json messages": {
			pageMeta: readers.JSONPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					Limit: noLimit,
				},
			},
			page: readers.JSONMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    uint64(len(msgs)),
					Messages: fromJSON(msgs),
				},
			},
		},
		"read json messages with protocol": {
			pageMeta: readers.JSONPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					Limit:    noLimit,
					Protocol: httpProt,
				},
			},
			page: readers.JSONMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    uint64(len(httpMsgs)),
					Messages: fromJSON(httpMsgs),
				},
			},
		},
		"read json messages in area": {
			pageMeta: readers.JSONPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					Limit: noLimit,
					Area:  locationArea,
				},
			},
			page: readers.JSONMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    uint64(len(httpMsgs)),
					Messages: fromJSON(httpMsgs),
				},
			},
		},
		"read json messages in area with positions only inside its bounding box": {
			pageMeta: readers.JSONPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					Limit: noLimit,
					Area:  locationTriangleArea,
				},
			},
			page: readers.JSONMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    0,
					Messages: nil,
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

func TestListJSONMessagesByKeyValue(t *testing.T) {
	reader := treader.NewJSONRepository(db)
	writer := twriter.New(db)

	thingID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))

	pyd := map[string]any{
		"field_1": 123.0,
		"field_2": "value",
		"field_3": false,
		"field_4": 12.344,
		"field_5": map[string]any{
			"field_1": "value",
			"field_2": 42.0,
		},
	}
	pyd2 := map[string]any{
		"field_1":     "other_value",
		"false_value": false,
		"field_pi":    3.14159265,
		"field_array": []any{
			map[string]any{
				"field_1": "value_1",
			},
			map[string]any{
				"field_1": "value_2",
			},
		},
	}

	var msgs []map[string]any
	created := time.Now().Unix()
	for i, p := range []map[string]any{pyd, pyd2} {
		payload, err := json.Marshal(p)
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

		msg := protomfx.Message{
			ThingId:     thingID,
			Subtopic:    subtopic,
			Protocol:    mqttProt,
			ContentType: jsonCT,
			Created:     created + int64(i),
			Records: []*protomfx.Record{
				{
					Payload: payload,
					Time:    created + int64(i),
				},
			},
		}
		err = writer.ConsumeMessage(subject, msg)
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

		mapped, err := toMap(msg)
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
		msgs = append(msgs, mapped)
	}

	pageMeta := readers.MessagesPageMetadata{
		Limit:   noLimit,
		ThingID: thingID,
	}

	cases := map[string]struct {
		pageMeta readers.JSONPageMetadata
		page     readers.JSONMessagesPage
	}{
		"read messages with nested key": {
			pageMeta: readers.JSONPageMetadata{
				MessagesPageMetadata: pageMeta,
				KeyValues:            []readers.KeyValue{{Key: "field_5.field_2"}},
			},
			page: readers.JSONMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    uint64(len(msgs[0:1])),
					Messages: fromJSON(msgs[0:1]),
				},
			},
		},
		"read messages with key containing a quote": {
			pageMeta: readers.JSONPageMetadata{
				MessagesPageMetadata: pageMeta,
				KeyValues:            []readers.KeyValue{{Key: "it's"}},
			},
			page: readers.JSONMessagesPage{},
		},
		"read messages with array index key": {
			pageMeta: readers.JSONPageMetadata{
				MessagesPageMetadata: pageMeta,
				KeyValues:            []readers.KeyValue{{Key: "field_array[1].field_1", Value: "value_2"}},
			},
			page: readers.JSONMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    uint64(len(msgs[1:2])),
					Messages: fromJSON(msgs[1:2]),
				},
			},
		},
		"read messages with key through array wildcard": {
			pageMeta: readers.JSONPageMetadata{
				MessagesPageMetadata: pageMeta,
				KeyValues:            []readers.KeyValue{{Key: "field_array[*].field_1", Value: "value_2"}},
			},
			page: readers.JSONMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    uint64(len(msgs[1:2])),
					Messages: fromJSON(msgs[1:2]),
				},
			},
		},
		"read messages with key through array without index": {
			pageMeta: readers.JSONPageMetadata{
				MessagesPageMetadata: pageMeta,
				KeyValues:            []readers.KeyValue{{Key: "field_array.field_1", Value: "value_2"}},
			},
			page: readers.JSONMessagesPage{},
		},
		"read messages with key and exact value": {
			pageMeta: readers.JSONPageMetadata{
				MessagesPageMetadata: pageMeta,
				KeyValues:            []readers.KeyValue{{Key: "field_5.field_1", Value: "value"}},
			},
			page: readers.JSONMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    uint64(len(msgs[0:1])),
					Messages: fromJSON(msgs[0:1]),
				},
			},
		},
		"read messages with key and value in different case": {
			pageMeta: readers.JSONPageMetadata{
				MessagesPageMetadata: pageMeta,
				KeyValues:            []readers.KeyValue{{Key: "field_5.field_1", Value: "VALUE"}},
			},
			page: readers.JSONMessagesPage{},
		},
		"read messages with key and value prefix": {
			pageMeta: readers.JSONPageMetadata{
				MessagesPageMetadata: pageMeta,
				KeyValues:            []readers.KeyValue{{Key: "field_1", Value: "OTHER"}},
				Comparator:           mfreaders.StartsWithKey,
			},
			page: readers.JSONMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    uint64(len(msgs[1:2])),
					Messages: fromJSON(msgs[1:2]),
				},
			},
		},
		"read messages with key and value substring": {
			pageMeta: readers.JSONPageMetadata{
				MessagesPageMetadata: pageMeta,
				KeyValues:            []readers.KeyValue{{Key: "field_1", Value: "her_va"}},
				Comparator:           mfreaders.ContainsKey,
			},
			page: readers.JSONMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    uint64(len(msgs[1:2])),
					Messages: fromJSON(msgs[1:2]),
				},
			},
		},
		"read messages with key and underscore not used as wildcard": {
			pageMeta: readers.JSONPageMetadata{
				MessagesPageMetadata: pageMeta,
				KeyValues:            []readers.KeyValue{{Key: "field_1", Value: "othe_"}},
				Comparator:           mfreaders.StartsWithKey,
			},
			page: readers.JSONMessagesPage{},
		},
		"read messages with key and number value": {
			pageMeta: readers.JSONPageMetadata{
				MessagesPageMetadata: pageMeta,
				KeyValues:            []readers.KeyValue{{Key: "field_1", Value: "123"}},
			},
			page: readers.JSONMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    uint64(len(msgs[0:1])),
					Messages: fromJSON(msgs[0:1]),
				},
			},
		},
		"read messages with key and number value in different format": {
			pageMeta: readers.JSONPageMetadata{
				MessagesPageMetadata: pageMeta,
				KeyValues:            []readers.KeyValue{{Key: "field_4", Value: "12.3440"}},
			},
			page: readers.JSONMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    uint64(len(msgs[0:1])),
					Messages: fromJSON(msgs[0:1]),
				},
			},
		},
		"read messages with key and value at object": {
			pageMeta: readers.JSONPageMetadata{
				MessagesPageMetadata: pageMeta,
				KeyValues:            []readers.KeyValue{{Key: "field_5", Value: "value"}},
				Comparator:           mfreaders.ContainsKey,
			},
			page: readers.JSONMessagesPage{},
		},
		"read messages with value in nested fields": {
			pageMeta: readers.JSONPageMetadata{
				MessagesPageMetadata: pageMeta,
				KeyValues:            []readers.KeyValue{{Value: "42"}},
			},
			page: readers.JSONMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    uint64(len(msgs[0:1])),
					Messages: fromJSON(msgs[0:1]),
				},
			},
		},
		"read messages with value in array element": {
			pageMeta: readers.JSONPageMetadata{
				MessagesPageMetadata: pageMeta,
				KeyValues:            []readers.KeyValue{{Value: "value_2"}},
			},
			page: readers.JSONMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    uint64(len(msgs[1:2])),
					Messages: fromJSON(msgs[1:2]),
				},
			},
		},
		"read messages with key-value pairs": {
			pageMeta: readers.JSONPageMetadata{
				MessagesPageMetadata: pageMeta,
				KeyValues: []readers.KeyValue{
					{Key: "field_2", Value: "value"},
					{Key: "field_5.field_2", Value: "42"},
				},
			},
			page: readers.JSONMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    uint64(len(msgs[0:1])),
					Messages: fromJSON(msgs[0:1]),
				},
			},
		},
		"read messages with key-value pair and key without value": {
			pageMeta: readers.JSONPageMetadata{
				MessagesPageMetadata: pageMeta,
				KeyValues: []readers.KeyValue{
					{Key: "field_1", Value: "other_value"},
					{Key: "field_array[*].field_1"},
				},
			},
			page: readers.JSONMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    uint64(len(msgs[1:2])),
					Messages: fromJSON(msgs[1:2]),
				},
			},
		},
		"read messages with key-value pairs matching different messages": {
			pageMeta: readers.JSONPageMetadata{
				MessagesPageMetadata: pageMeta,
				KeyValues: []readers.KeyValue{
					{Key: "field_2", Value: "value"},
					{Key: "false_value"},
				},
			},
			page: readers.JSONMessagesPage{},
		},
		"read messages with key-value pairs and value prefix": {
			pageMeta: readers.JSONPageMetadata{
				MessagesPageMetadata: pageMeta,
				KeyValues: []readers.KeyValue{
					{Key: "field_1", Value: "oth"},
					{Key: "field_array[0].field_1", Value: "value_"},
				},
				Comparator: mfreaders.StartsWithKey,
			},
			page: readers.JSONMessagesPage{
				MessagesPage: readers.MessagesPage{
					Total:    uint64(len(msgs[1:2])),
					Messages: fromJSON(msgs[1:2]),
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

func TestJSONAggregationFieldName(t *testing.T) {
	reader := treader.NewJSONRepository(db)
	writer := twriter.New(db)

	thingID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))

	fields := map[string]float64{
		"bob's field":   1,
		"a:b":           2,
		"Ambient T [%]": 3,
		"x', 'y":        4,
	}
	payload, err := json.Marshal(fields)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	now := time.Now().Unix()
	msg := protomfx.Message{
		ThingId:     thingID,
		Subtopic:    subtopic,
		Protocol:    mqttProt,
		ContentType: jsonCT,
		Created:     now,
		Records:     []*protomfx.Record{{Payload: payload, Time: now}},
	}
	err = writer.ConsumeMessage(subject, msg)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	for field, value := range fields {
		values := map[string]any{
			readers.AggregationMax:   value,
			readers.AggregationCount: 1.0,
			readers.AggregationLast:  value,
		}

		for aggType, expected := range values {
			result, err := reader.Retrieve(context.Background(), readers.JSONPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					Limit:       noLimit,
					ThingID:     thingID,
					AggType:     aggType,
					AggInterval: "hour",
					AggValue:    1,
					AggFields:   []string{field},
				},
			})
			require.Nil(t, err, fmt.Sprintf("%s of %q: expected no error got %s", aggType, field, err))
			require.Len(t, result.Messages, 1, fmt.Sprintf("%s of %q: expected one bucket", aggType, field))

			got := result.Messages[0].(map[string]any)["payload"].(map[string]any)[field]
			valueMsg := fmt.Sprintf("%s of %q: expected %v got %v", aggType, field, expected, got)
			assert.Equal(t, expected, got, valueMsg)
		}
	}
}

func TestJSONAggregationNestedField(t *testing.T) {
	reader := treader.NewJSONRepository(db)
	writer := twriter.New(db)

	payloads := map[string][]string{
		"nested field":                         {`{"nested":{"value":1}}`, `{"nested":{"value":3}}`},
		"nested field stored by a data filter": {`{"nested.value":1}`, `{"nested.value":3}`},
		"dotted key holding null over a nested path value": {
			`{"nested.value":1}`,
			`{"nested.value":null,"nested":{"value":7}}`,
			`{"nested.value":3}`,
		},
	}
	values := map[string]any{
		readers.AggregationMax:   3.0,
		readers.AggregationMin:   1.0,
		readers.AggregationAvg:   2.0,
		readers.AggregationCount: 2.0,
		readers.AggregationFirst: 1.0,
		readers.AggregationLast:  3.0,
	}

	for desc, pyds := range payloads {
		thingID, err := idProvider.ID()
		require.Nil(t, err, fmt.Sprintf("%s: got unexpected error: %s", desc, err))

		now := time.Now().Unix()
		for i, pyd := range pyds {
			msg := protomfx.Message{
				ThingId:     thingID,
				Subtopic:    subtopic,
				Protocol:    mqttProt,
				ContentType: jsonCT,
				Created:     now + int64(i),
				Records:     []*protomfx.Record{{Payload: []byte(pyd), Time: now + int64(i)}},
			}
			err := writer.ConsumeMessage(subject, msg)
			require.Nil(t, err, fmt.Sprintf("%s: unexpected error: %s", desc, err))
		}

		for aggType, value := range values {
			result, err := reader.Retrieve(context.Background(), readers.JSONPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{
					Limit:       noLimit,
					ThingID:     thingID,
					AggType:     aggType,
					AggInterval: "hour",
					AggValue:    1,
					AggFields:   []string{"nested.value"},
				},
			})
			require.Nil(t, err, fmt.Sprintf("%s of %s: expected no error got %s", aggType, desc, err))
			require.Len(t, result.Messages, 1, fmt.Sprintf("%s of %s: expected one bucket", aggType, desc))

			msg := result.Messages[0].(map[string]any)
			got := msg["payload"].(map[string]any)["nested.value"]
			valueMsg := fmt.Sprintf("%s of %s: expected %v got %v", aggType, desc, value, got)
			assert.Equal(t, value, got, valueMsg)
		}
	}
}

func TestDeleteJSONMessagesByArea(t *testing.T) {
	reader := treader.NewJSONRepository(db)
	writer := twriter.New(db)

	thingID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))

	locations := []*protomfx.Location{
		{
			Lat: 45.07,
			Lon: 7.68,
		},
		{
			Lat: 50,
			Lon: 10,
		},
		nil,
	}

	created := time.Now().Unix()
	for i, location := range locations {
		msg := protomfx.Message{
			ThingId:     thingID,
			Subtopic:    subtopic,
			Protocol:    httpProt,
			ContentType: jsonCT,
			Created:     created + int64(i),
			Records: []*protomfx.Record{
				{
					Payload:  []byte(`{"temperature": 20}`),
					Time:     created + int64(i),
					Location: location,
				},
			},
		}

		err := writer.ConsumeMessage(subject, msg)
		require.Nil(t, err, fmt.Sprintf("expected no error got %s", err))
	}

	// Each case deletes from the messages left by the previous one.
	cases := []struct {
		desc      string
		area      domain.Area
		remaining uint64
	}{
		{
			desc:      "delete json messages in area with positions only inside its bounding box",
			area:      locationTriangleArea,
			remaining: 3,
		},
		{
			desc:      "delete json messages in area",
			area:      locationArea,
			remaining: 2,
		},
		{
			desc:      "delete json messages without area",
			area:      nil,
			remaining: 0,
		},
	}

	for _, tc := range cases {
		err := reader.Remove(context.Background(), readers.JSONPageMetadata{
			MessagesPageMetadata: readers.MessagesPageMetadata{
				ThingID: thingID,
				Area:    tc.area,
			},
		})
		assert.Nil(t, err, fmt.Sprintf("%s: expected no error got %s", tc.desc, err))

		page, err := reader.Retrieve(context.Background(), readers.JSONPageMetadata{
			MessagesPageMetadata: readers.MessagesPageMetadata{
				ThingID: thingID,
				Limit:   noLimit,
			},
		})
		require.Nil(t, err, fmt.Sprintf("%s: expected no error got %s", tc.desc, err))
		assert.Equal(t, tc.remaining, page.Total, fmt.Sprintf("%s: expected %d remaining got %d", tc.desc, tc.remaining, page.Total))
	}
}

func fromJSON(msg []map[string]any) []readers.Message {
	var ret []readers.Message
	for _, m := range msg {
		ret = append(ret, m)
	}
	return ret
}

func toMap(msg protomfx.Message) (map[string]any, error) {
	var payload map[string]any
	if err := json.Unmarshal(msg.Records[0].Payload, &payload); err != nil {
		return nil, err
	}

	m := map[string]any{
		"created":  msg.Created,
		"subtopic": msg.Subtopic,
		"thing_id": msg.ThingId,
		"protocol": msg.Protocol,
		"payload":  payload,
	}

	if location := msg.Records[0].Location; location != nil {
		m["lat"] = location.Lat
		m["lon"] = location.Lon
	}

	return m, nil
}

func TestRetrieveJSONCounts(t *testing.T) {
	reader := treader.NewJSONRepository(db)
	writer := twriter.New(db)

	thingID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))
	otherThingID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))

	from := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC).UnixNano()
	to := from + int64(2*time.Hour)
	secondBucket := from + int64(time.Hour)
	epochTime := int64(time.Second)
	epochWeekStart := time.Date(1969, 12, 29, 0, 0, 0, 0, time.UTC).UnixNano()

	messages := []struct {
		thingID  string
		protocol string
		created  int64
	}{
		{thingID: thingID, protocol: mqttProt, created: from + int64(time.Minute)},
		{thingID: thingID, protocol: mqttProt, created: from + int64(2*time.Minute)},
		{thingID: thingID, protocol: "", created: from + int64(3*time.Minute)},
		{thingID: thingID, protocol: mqttProt, created: secondBucket + int64(time.Minute)},
		{thingID: thingID, protocol: mqttProt, created: from - int64(time.Minute)},
		{thingID: thingID, protocol: mqttProt, created: to},
		{thingID: otherThingID, protocol: mqttProt, created: from + int64(time.Minute)},
		{thingID: thingID, protocol: mqttProt, created: epochTime},
		{thingID: thingID, protocol: mqttProt, created: epochTime + int64(120*time.Millisecond)},
		{thingID: thingID, protocol: mqttProt, created: epochTime + int64(450*time.Millisecond)},
	}
	for _, msg := range messages {
		name, err := idProvider.ID()
		require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))
		payload := fmt.Sprintf(`{"name": "%s"}`, name)

		err = writer.ConsumeMessage(subject, protomfx.Message{
			ThingId:     msg.thingID,
			Subtopic:    subtopic,
			Protocol:    msg.protocol,
			ContentType: jsonCT,
			Created:     msg.created,
			Records: []*protomfx.Record{
				{
					Payload: []byte(payload),
					Time:    msg.created,
				},
			},
		})
		require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))
	}

	// The test image runs TimescaleDB 2.4, which has no month buckets.
	hourQuery := readers.MessageStatsQuery{
		From:        from,
		To:          to,
		AggInterval: mfreaders.HourInterval,
		AggValue:    1,
	}
	twoHourQuery := hourQuery
	twoHourQuery.AggValue = 2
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
			desc:     "retrieve json counts per hour",
			thingIDs: []string{thingID},
			query:    hourQuery,
			counts: []readers.MessageCount{
				{Time: from, Protocol: mqttProt, ThingID: thingID, Count: 2},
				{Time: from, Protocol: "", ThingID: thingID, Count: 1},
				{Time: secondBucket, Protocol: mqttProt, ThingID: thingID, Count: 1},
			},
		},
		{
			desc:     "retrieve json counts per two hours",
			thingIDs: []string{thingID},
			query:    twoHourQuery,
			counts: []readers.MessageCount{
				{Time: from, Protocol: mqttProt, ThingID: thingID, Count: 3},
				{Time: from, Protocol: "", ThingID: thingID, Count: 1},
			},
		},
		{
			desc:     "retrieve json counts per week at the epoch",
			thingIDs: []string{thingID},
			query:    epochWeekQuery,
			counts: []readers.MessageCount{
				{Time: epochWeekStart, Protocol: mqttProt, ThingID: thingID, Count: 3},
			},
		},
		{
			desc:     "retrieve json counts per hundred milliseconds",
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
			desc:     "retrieve json counts of several things",
			thingIDs: []string{thingID, otherThingID},
			query:    firstBucketQuery,
			counts: []readers.MessageCount{
				{Time: from, Protocol: mqttProt, ThingID: thingID, Count: 2},
				{Time: from, Protocol: "", ThingID: thingID, Count: 1},
				{Time: from, Protocol: mqttProt, ThingID: otherThingID, Count: 1},
			},
		},
		{
			desc:     "retrieve json counts without thing ids",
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
