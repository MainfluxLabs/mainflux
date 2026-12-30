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
	"github.com/MainfluxLabs/mainflux/pkg/transformers/senml"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"github.com/MainfluxLabs/mainflux/readers"
	treader "github.com/MainfluxLabs/mainflux/readers/timescale"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	subtopic    = "subtopic"
	msgsNum     = 101
	valueFields = 5
	mqttProt    = "mqtt"
	httpProt    = "http"
	udpProt     = "udp"
	coapProt    = "coap"
	msgName     = "temperature"
	jsonCT      = "application/json"
	noLimit     = 0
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
	reader := treader.NewSenMLRepository(db)
	writer := twriter.New(db)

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

	now := int64(time.Now().Unix())
	for i := 0; i < msgsNum; i++ {
		// Mix possible values as well as value sum.
		msg := m
		msg.Time = now - int64(i)

		count := i % valueFields
		switch count {
		case 0:
			msg.Value = &v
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

		pm := protomfx.Message{
			ThingId:     m.ThingID,
			Subtopic:    m.Subtopic,
			Protocol:    m.Protocol,
			ContentType: senml.JSON,
			Records:     []*protomfx.Record{{Payload: payload}},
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
		"read all senml messages": {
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
		"read senml messages with non-existent subtopic": {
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
		"read senml messages with subtopic": {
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
		"read senml messages with thing ID": {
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
		"read senml messages with protocol": {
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
		"read senml messages with name": {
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
		"read senml messages with value": {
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
		"read senml messages with value and equal comparator": {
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
		"read senml messages with value and lower-than comparator": {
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
		"read senml messages with value and lower-than-or-equal comparator": {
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
		"read senml messages with value and greater-than comparator": {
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
		"read senml messages with value and greater-than-or-equal comparator": {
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
		"read senml messages with boolean value": {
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
		"read senml messages with string value": {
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
		"read senml messages with data value": {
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
		"read senml messages with from": {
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
		"read senml messages with to": {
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
		"read senml messages with from/to": {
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
	}

	for desc, tc := range cases {
		result, err := reader.Retrieve(context.Background(), tc.pageMeta)
		assert.Nil(t, err, fmt.Sprintf("%s: expected no error got %s", desc, err))
		assert.ElementsMatch(t, tc.page.Messages, result.Messages, fmt.Sprintf("%s: expected %v got %v", desc, tc.page.Messages, result.Messages))
		assert.Equal(t, tc.page.Total, result.Total, fmt.Sprintf("%s: expected %v got %v", desc, tc.page.Total, result.Total))
	}
}

func TestDeleteSenMLMessagesByArea(t *testing.T) {
	reader := treader.NewSenMLRepository(db)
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
		payload, err := json.Marshal(senml.Message{
			Name:  msgName,
			Time:  created + int64(i),
			Value: &v,
		})
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

		msg := protomfx.Message{
			ThingId:     thingID,
			Subtopic:    subtopic,
			Protocol:    httpProt,
			ContentType: senml.JSON,
			Records: []*protomfx.Record{
				{
					Payload:  payload,
					Location: location,
				},
			},
		}

		err = writer.ConsumeMessage(subject, msg)
		require.Nil(t, err, fmt.Sprintf("expected no error got %s", err))
	}

	// Each case deletes from the messages left by the previous one.
	cases := []struct {
		desc      string
		area      domain.Area
		remaining uint64
	}{
		{
			desc:      "delete senml messages in area with positions only inside its bounding box",
			area:      locationTriangleArea,
			remaining: 3,
		},
		{
			desc:      "delete senml messages in area",
			area:      locationArea,
			remaining: 2,
		},
		{
			desc:      "delete senml messages without area",
			area:      nil,
			remaining: 0,
		},
	}

	for _, tc := range cases {
		err := reader.Remove(context.Background(), readers.SenMLPageMetadata{
			MessagesPageMetadata: readers.MessagesPageMetadata{
				ThingID: thingID,
				Area:    tc.area,
			},
		})
		assert.Nil(t, err, fmt.Sprintf("%s: expected no error got %s", tc.desc, err))

		page, err := reader.Retrieve(context.Background(), readers.SenMLPageMetadata{
			MessagesPageMetadata: readers.MessagesPageMetadata{
				ThingID: thingID,
				Limit:   noLimit,
			},
		})
		require.Nil(t, err, fmt.Sprintf("%s: expected no error got %s", tc.desc, err))
		assert.Equal(t, tc.remaining, page.Total, fmt.Sprintf("%s: expected %d remaining got %d", tc.desc, tc.remaining, page.Total))
	}
}

func fromSenml(msg []senml.Message) []readers.Message {
	var ret []readers.Message
	for _, m := range msg {
		ret = append(ret, m)
	}
	return ret
}

func TestRetrieveSenMLCounts(t *testing.T) {
	reader := treader.NewSenMLRepository(db)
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
