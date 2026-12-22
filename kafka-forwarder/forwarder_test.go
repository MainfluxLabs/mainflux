// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package forwarder_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	forwarder "github.com/MainfluxLabs/mainflux/kafka-forwarder"
	fwdevents "github.com/MainfluxLabs/mainflux/kafka-forwarder/events"
	"github.com/MainfluxLabs/mainflux/kafka-forwarder/mocks"
	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/pkg/events"
	"github.com/MainfluxLabs/mainflux/pkg/messaging"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	mfjson "github.com/MainfluxLabs/mainflux/pkg/transformers/json"
	"github.com/MainfluxLabs/mainflux/pkg/transformers/senml"
	"github.com/segmentio/kafka-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	thingID        = "5384fb1c-d0ae-4cbe-be52-c54223150fe0"
	otherThingID   = "a0f5ec1b-c1a5-4a3e-a2b1-3f6d0b7e1c11"
	unknownThingID = "f3b2c1d0-9e8f-4a7b-8c6d-5e4f3a2b1c00"
	sameOrgThingID = "b6c7d8e9-f0a1-4b2c-9d3e-4f5a6b7c8d54"
	groupID        = "1d4b6c3a-2f8e-4b9a-9c7d-6e5f4a3b2c10"
	otherGroupID   = "7a8b9c0d-1e2f-4a3b-8c5d-6e7f8a9b0c21"
	orgID          = "c2d3e4f5-a6b7-4c8d-9e0f-1a2b3c4d5e32"
	otherOrgID     = "e5f6a7b8-c9d0-4e1f-8a3b-4c5d6e7f8a43"
	topicPrefix    = "mainflux.messages"
	subtopic       = "engine.temp"
	protocol       = "mqtt"
	created        = int64(1700000000000000000)
	maxBytes       = 1024
)

var (
	jsonMsg = protomfx.Message{
		ThingId:     thingID,
		Subtopic:    subtopic,
		Protocol:    protocol,
		ContentType: messaging.JSONContentType,
		Created:     created,
		Records: []*protomfx.Record{
			{Payload: []byte(`{"temp":21}`), Time: created},
			{Payload: []byte(`{"temp":22}`), Time: created + 1},
		},
	}
	senmlMsg = protomfx.Message{
		ThingId:     otherThingID,
		Protocol:    protocol,
		ContentType: messaging.SenMLContentType,
		Created:     created,
		Records: []*protomfx.Record{
			{Payload: []byte(`{"name":"voltage","unit":"V","value":1.5,"time":10}`), Time: created},
		},
	}
	invalidSenMLMsg = protomfx.Message{
		ThingId:     thingID,
		ContentType: messaging.SenMLContentType,
		Records:     []*protomfx.Record{{Payload: []byte("invalid")}},
	}
	unknownThingMsg = protomfx.Message{
		ThingId:     unknownThingID,
		ContentType: messaging.JSONContentType,
		Records:     []*protomfx.Record{{Payload: []byte(`{"temp":20}`)}},
	}
	largeMsg = protomfx.Message{
		ThingId:     otherThingID,
		ContentType: messaging.JSONContentType,
		Records:     []*protomfx.Record{{Payload: []byte(fmt.Sprintf(`{"data":"%s"}`, strings.Repeat("x", maxBytes)))}},
	}
	sameOrgMsg = protomfx.Message{
		ThingId:     sameOrgThingID,
		Protocol:    protocol,
		ContentType: messaging.JSONContentType,
		Created:     created,
		Records:     []*protomfx.Record{{Payload: []byte(`{"temp":23}`), Time: created}},
	}
	thingGroups = map[string]string{thingID: groupID, otherThingID: otherGroupID, sameOrgThingID: groupID}
	groupOrgs   = map[string]string{groupID: orgID, otherGroupID: otherOrgID}
	topic       = topicPrefix + "." + orgID
	otherTopic  = topicPrefix + "." + otherOrgID
)

func newService(t *testing.T, writer forwarder.Writer, creator forwarder.TopicCreator, things forwarder.Things, format string, orgs ...string) forwarder.Service {
	svc, err := forwarder.New(writer, creator, things, forwarder.Routing{Format: format, TopicPrefix: topicPrefix, Orgs: orgs}, logger.NewMock())
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	return svc
}

func TestNew(t *testing.T) {
	cases := []struct {
		desc   string
		format string
		err    error
	}{
		{
			desc:   "create forwarder with json format",
			format: forwarder.FormatJSON,
			err:    nil,
		},
		{
			desc:   "create forwarder with protobuf format",
			format: forwarder.FormatProtobuf,
			err:    nil,
		},
		{
			desc:   "create forwarder with invalid format",
			format: "xml",
			err:    forwarder.ErrInvalidFormat,
		},
		{
			desc:   "create forwarder with empty format",
			format: "",
			err:    forwarder.ErrInvalidFormat,
		},
	}

	for _, tc := range cases {
		routing := forwarder.Routing{Format: tc.format, TopicPrefix: topicPrefix}
		_, err := forwarder.New(mocks.NewWriter(0, 0), mocks.NewTopicCreator(false), mocks.NewThings(thingGroups, groupOrgs, 0), routing, logger.NewMock())
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err))
	}
}

func TestForward(t *testing.T) {
	cases := []struct {
		desc           string
		format         string
		orgs           []string
		failures       int
		failTopics     map[string]int
		maxBytes       int
		brokerBytes    int
		failKeys       []string
		thingsFailures int
		failCreate     bool
		msgs           []protomfx.Message
		records        []kafka.Message
		topics         []string
		errs           []error
	}{
		{
			desc:    "forward json message as one record per measurement",
			format:  forwarder.FormatJSON,
			msgs:    []protomfx.Message{jsonMsg},
			records: jsonRecords(t, topic, jsonMsg),
			topics:  []string{topic},
			errs:    []error{nil},
		},
		{
			desc:    "forward senml message as json",
			format:  forwarder.FormatJSON,
			msgs:    []protomfx.Message{senmlMsg},
			records: senmlRecords(t, otherTopic, senmlMsg),
			topics:  []string{otherTopic},
			errs:    []error{nil},
		},
		{
			desc:    "forward batch of messages to the topics of their orgs",
			format:  forwarder.FormatJSON,
			msgs:    []protomfx.Message{jsonMsg, senmlMsg},
			records: append(jsonRecords(t, topic, jsonMsg), senmlRecords(t, otherTopic, senmlMsg)...),
			topics:  []string{topic, otherTopic},
			errs:    []error{nil, nil},
		},
		{
			desc:    "forward messages of selected orgs only",
			format:  forwarder.FormatJSON,
			orgs:    []string{orgID},
			msgs:    []protomfx.Message{jsonMsg, senmlMsg},
			records: jsonRecords(t, topic, jsonMsg),
			topics:  []string{topic},
			errs:    []error{nil, nil},
		},
		{
			desc:    "forward messages of no selected org",
			format:  forwarder.FormatJSON,
			orgs:    []string{"unselected"},
			msgs:    []protomfx.Message{jsonMsg, senmlMsg},
			records: nil,
			topics:  nil,
			errs:    []error{nil, nil},
		},
		{
			desc:    "forward message as protobuf",
			format:  forwarder.FormatProtobuf,
			msgs:    []protomfx.Message{jsonMsg, senmlMsg},
			records: append(protobufRecords(t, topic, jsonMsg), protobufRecords(t, otherTopic, senmlMsg)...),
			topics:  []string{topic, otherTopic},
			errs:    []error{nil, nil},
		},
		{
			desc:    "forward invalid senml message as protobuf",
			format:  forwarder.FormatProtobuf,
			msgs:    []protomfx.Message{invalidSenMLMsg},
			records: protobufRecords(t, topic, invalidSenMLMsg),
			topics:  []string{topic},
			errs:    []error{nil},
		},
		{
			desc:    "forward empty batch",
			format:  forwarder.FormatJSON,
			msgs:    []protomfx.Message{},
			records: nil,
			topics:  nil,
			errs:    []error{},
		},
		{
			desc:       "forward message when topic creation fails",
			format:     forwarder.FormatJSON,
			failCreate: true,
			msgs:       []protomfx.Message{jsonMsg},
			records:    jsonRecords(t, topic, jsonMsg),
			topics:     nil,
			errs:       []error{nil},
		},
		{
			desc:    "forward invalid senml message as json",
			format:  forwarder.FormatJSON,
			msgs:    []protomfx.Message{jsonMsg, invalidSenMLMsg},
			records: jsonRecords(t, topic, jsonMsg),
			topics:  []string{topic},
			errs:    []error{nil, forwarder.ErrEncode},
		},
		{
			desc:    "forward message of unknown thing",
			format:  forwarder.FormatJSON,
			msgs:    []protomfx.Message{jsonMsg, unknownThingMsg},
			records: jsonRecords(t, topic, jsonMsg),
			topics:  []string{topic},
			errs:    []error{nil, forwarder.ErrUnknownThing},
		},
		{
			desc:           "forward message with failing things service",
			format:         forwarder.FormatJSON,
			thingsFailures: 1,
			msgs:           []protomfx.Message{jsonMsg},
			records:        nil,
			topics:         nil,
			errs:           []error{forwarder.ErrResolveOrg},
		},
		{
			desc:     "forward message with failing writer",
			format:   forwarder.FormatJSON,
			failures: 1,
			msgs:     []protomfx.Message{jsonMsg},
			records:  nil,
			topics:   []string{topic},
			errs:     []error{forwarder.ErrForward},
		},
		{
			desc:       "forward messages of other orgs when the topic of one org fails",
			format:     forwarder.FormatJSON,
			failTopics: map[string]int{otherTopic: 1},
			msgs:       []protomfx.Message{jsonMsg, senmlMsg},
			records:    jsonRecords(t, topic, jsonMsg),
			topics:     []string{topic, otherTopic},
			errs:       []error{nil, forwarder.ErrForward},
		},
		{
			desc:     "forward message too large for kafka",
			format:   forwarder.FormatJSON,
			maxBytes: maxBytes,
			msgs:     []protomfx.Message{jsonMsg, largeMsg},
			records:  jsonRecords(t, topic, jsonMsg),
			topics:   []string{topic, otherTopic},
			errs:     []error{nil, forwarder.ErrMessageTooLarge},
		},
		{
			desc:     "forward messages of the topic of a message too large for kafka",
			format:   forwarder.FormatJSON,
			maxBytes: maxBytes,
			msgs:     []protomfx.Message{largeMsg, senmlMsg},
			records:  senmlRecords(t, otherTopic, senmlMsg),
			topics:   []string{otherTopic},
			errs:     []error{forwarder.ErrMessageTooLarge, nil},
		},
		{
			desc:        "forward messages of the topic of a message too large for the kafka broker",
			format:      forwarder.FormatJSON,
			brokerBytes: maxBytes,
			msgs:        []protomfx.Message{largeMsg, senmlMsg},
			records:     senmlRecords(t, otherTopic, senmlMsg),
			topics:      []string{otherTopic},
			errs:        []error{forwarder.ErrMessageTooLarge, nil},
		},
		{
			desc:     "forward messages of a topic partially written to kafka",
			format:   forwarder.FormatJSON,
			failKeys: []string{sameOrgThingID},
			msgs:     []protomfx.Message{jsonMsg, sameOrgMsg},
			records:  jsonRecords(t, topic, jsonMsg),
			topics:   []string{topic},
			errs:     []error{nil, forwarder.ErrForward},
		},
	}

	for _, tc := range cases {
		writer := mocks.NewWriter(tc.failures, tc.maxBytes)
		writer.LimitBrokerBytes(tc.brokerBytes)
		for _, key := range tc.failKeys {
			writer.FailKey(key)
		}
		for topic, times := range tc.failTopics {
			writer.FailTopic(topic, times, mocks.ErrWrite)
		}
		creator := mocks.NewTopicCreator(tc.failCreate)
		svc := newService(t, writer, creator, mocks.NewThings(thingGroups, groupOrgs, tc.thingsFailures), tc.format, tc.orgs...)

		errs := svc.Forward(context.Background(), tc.msgs)
		require.Len(t, errs, len(tc.errs), fmt.Sprintf("%s: unexpected number of errors", tc.desc))
		for i, err := range errs {
			assert.True(t, errors.Contains(err, tc.errs[i]), fmt.Sprintf("%s: message %d: expected %s got %s\n", tc.desc, i, tc.errs[i], err))
		}
		assert.ElementsMatch(t, tc.records, writer.Records(), fmt.Sprintf("%s: unexpected records", tc.desc))
		assert.ElementsMatch(t, tc.topics, creator.Topics(), fmt.Sprintf("%s: unexpected created topics", tc.desc))
	}
}

func TestForwardReusesLookups(t *testing.T) {
	writer := mocks.NewWriter(0, 0)
	creator := mocks.NewTopicCreator(false)
	things := mocks.NewThings(thingGroups, groupOrgs, 0)
	svc := newService(t, writer, creator, things, forwarder.FormatJSON)

	for i := 0; i < 3; i++ {
		errs := svc.Forward(context.Background(), []protomfx.Message{jsonMsg})
		require.Equal(t, []error{nil}, errs, fmt.Sprintf("unexpected errors: %v", errs))
	}

	assert.Equal(t, 1, things.ThingCalls(), "unexpected number of thing lookups")
	assert.Equal(t, 1, things.GroupCalls(), "unexpected number of group lookups")
	assert.Equal(t, []string{topic}, creator.Topics(), "unexpected created topics")
	assert.Len(t, writer.Records(), 3*len(jsonMsg.Records), "unexpected number of records")
}

func TestForwardLooksUpThingsConcurrently(t *testing.T) {
	const (
		numThings = 10
		delay     = 100 * time.Millisecond
	)

	groups := make(map[string]string, numThings)
	var msgs []protomfx.Message
	for i := 0; i < numThings; i++ {
		msg := jsonMsg
		msg.ThingId = fmt.Sprintf("%s-%d", thingID, i)
		groups[msg.ThingId] = groupID
		msgs = append(msgs, msg)
	}

	things := mocks.NewThings(groups, groupOrgs, 0)
	things.Delay(delay)
	svc := newService(t, mocks.NewWriter(0, 0), mocks.NewTopicCreator(false), things, forwarder.FormatJSON)

	start := time.Now()
	errs := svc.Forward(context.Background(), msgs)
	elapsed := time.Since(start)

	require.Equal(t, make([]error, numThings), errs, fmt.Sprintf("unexpected errors: %v", errs))
	assert.Less(t, elapsed, numThings*delay/2, fmt.Sprintf("things lookups took %s", elapsed))
}

func TestHandleEvents(t *testing.T) {
	cases := []struct {
		desc  string
		event events.EventAction
		topic string
	}{
		{
			desc:  "handle thing group update",
			event: events.ThingGroupAndProfileUpdated{ID: thingID, GroupID: otherGroupID},
			topic: otherTopic,
		},
		{
			desc:  "handle thing removal",
			event: events.ThingRemoved{ID: thingID},
			topic: otherTopic,
		},
		{
			desc:  "handle group removal",
			event: events.GroupRemoved{ID: groupID, ThingIDs: []string{thingID}},
			topic: otherTopic,
		},
		{
			desc:  "handle removal of another thing",
			event: events.ThingRemoved{ID: otherThingID},
			topic: topic,
		},
	}

	for _, tc := range cases {
		writer := mocks.NewWriter(0, 0)
		things := mocks.NewThings(thingGroups, groupOrgs, 0)
		svc := newService(t, writer, mocks.NewTopicCreator(false), things, forwarder.FormatJSON)
		handler := fwdevents.NewEventHandler(svc)

		errs := svc.Forward(context.Background(), []protomfx.Message{jsonMsg})
		require.Equal(t, []error{nil}, errs, fmt.Sprintf("%s: unexpected errors: %v", tc.desc, errs))

		things.MoveThing(thingID, otherGroupID)
		err := handler.Handle(context.Background(), events.Event{Action: tc.event})
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error: %s", tc.desc, err))

		errs = svc.Forward(context.Background(), []protomfx.Message{jsonMsg})
		require.Equal(t, []error{nil}, errs, fmt.Sprintf("%s: unexpected errors: %v", tc.desc, errs))

		records := writer.Records()
		assert.Equal(t, tc.topic, records[len(records)-1].Topic, fmt.Sprintf("%s: unexpected topic", tc.desc))
	}
}

func TestForwardSkipsLookupsRemovedWhileRunning(t *testing.T) {
	const delay = 200 * time.Millisecond

	writer := mocks.NewWriter(0, 0)
	things := mocks.NewThings(thingGroups, groupOrgs, 0)
	things.Delay(delay)
	svc := newService(t, writer, mocks.NewTopicCreator(false), things, forwarder.FormatJSON)
	handler := fwdevents.NewEventHandler(svc)

	done := make(chan []error)
	go func() {
		done <- svc.Forward(context.Background(), []protomfx.Message{jsonMsg})
	}()

	time.Sleep(delay / 4)
	things.MoveThing(thingID, otherGroupID)
	err := handler.Handle(context.Background(), events.Event{Action: events.ThingGroupAndProfileUpdated{ID: thingID, GroupID: otherGroupID}})
	assert.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	require.Equal(t, []error{nil}, <-done, "unexpected errors")

	things.Delay(0)
	errs := svc.Forward(context.Background(), []protomfx.Message{jsonMsg})
	require.Equal(t, []error{nil}, errs, fmt.Sprintf("unexpected errors: %v", errs))

	records := writer.Records()
	assert.Equal(t, otherTopic, records[len(records)-1].Topic, "unexpected topic")
}

func TestForwardRecreatesDeletedTopic(t *testing.T) {
	writer := mocks.NewWriter(0, 0)
	writer.FailTopic(topic, 1, kafka.UnknownTopicOrPartition)
	creator := mocks.NewTopicCreator(false)
	svc := newService(t, writer, creator, mocks.NewThings(thingGroups, groupOrgs, 0), forwarder.FormatJSON)

	errs := svc.Forward(context.Background(), []protomfx.Message{jsonMsg})
	assert.True(t, errors.Contains(errs[0], forwarder.ErrForward), fmt.Sprintf("expected %s got %s", forwarder.ErrForward, errs[0]))

	errs = svc.Forward(context.Background(), []protomfx.Message{jsonMsg})
	assert.Equal(t, []error{nil}, errs, fmt.Sprintf("unexpected errors: %v", errs))
	assert.Equal(t, []string{topic, topic}, creator.Topics(), "deleted topic was not recreated")
}

func jsonRecords(t *testing.T, topic string, msg protomfx.Message) []kafka.Message {
	var records []kafka.Message
	for _, record := range msg.Records {
		value, err := json.Marshal(mfjson.Message{
			Created:  record.Time,
			Subtopic: msg.Subtopic,
			ThingID:  msg.ThingId,
			Protocol: msg.Protocol,
			Payload:  record.Payload,
		})
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
		records = append(records, kafka.Message{Topic: topic, Key: []byte(msg.ThingId), Value: value})
	}

	return records
}

func senmlRecords(t *testing.T, topic string, msg protomfx.Message) []kafka.Message {
	var records []kafka.Message
	for _, record := range msg.Records {
		var m senml.Message
		err := json.Unmarshal(record.Payload, &m)
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
		m.ThingID, m.Subtopic, m.Protocol = msg.ThingId, msg.Subtopic, msg.Protocol

		value, err := json.Marshal(m)
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
		records = append(records, kafka.Message{Topic: topic, Key: []byte(msg.ThingId), Value: value})
	}

	return records
}

func protobufRecords(t *testing.T, topic string, msg protomfx.Message) []kafka.Message {
	value, err := msg.Marshal()
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	return []kafka.Message{{Topic: topic, Key: []byte(msg.ThingId), Value: value}}
}
