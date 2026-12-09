// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package forwarder_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	forwarder "github.com/MainfluxLabs/mainflux/kafka-forwarder"
	"github.com/MainfluxLabs/mainflux/kafka-forwarder/mocks"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/pkg/messaging"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	mfjson "github.com/MainfluxLabs/mainflux/pkg/transformers/json"
	"github.com/MainfluxLabs/mainflux/pkg/transformers/senml"
	"github.com/segmentio/kafka-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	thingID      = "5384fb1c-d0ae-4cbe-be52-c54223150fe0"
	otherThingID = "a0f5ec1b-c1a5-4a3e-a2b1-3f6d0b7e1c11"
	subtopic     = "engine.temp"
	protocol     = "mqtt"
	created      = int64(1700000000000000000)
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
)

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
		_, err := forwarder.New(mocks.NewWriter(0), tc.format)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err))
	}
}

func TestForward(t *testing.T) {
	cases := []struct {
		desc     string
		format   string
		failures int
		msgs     []protomfx.Message
		records  []kafka.Message
		err      error
	}{
		{
			desc:    "forward json message as one record per measurement",
			format:  forwarder.FormatJSON,
			msgs:    []protomfx.Message{jsonMsg},
			records: jsonRecords(t, jsonMsg),
			err:     nil,
		},
		{
			desc:    "forward senml message as json",
			format:  forwarder.FormatJSON,
			msgs:    []protomfx.Message{senmlMsg},
			records: senmlRecords(t, senmlMsg),
			err:     nil,
		},
		{
			desc:    "forward batch of messages keyed by their things",
			format:  forwarder.FormatJSON,
			msgs:    []protomfx.Message{jsonMsg, senmlMsg},
			records: append(jsonRecords(t, jsonMsg), senmlRecords(t, senmlMsg)...),
			err:     nil,
		},
		{
			desc:    "forward message as protobuf",
			format:  forwarder.FormatProtobuf,
			msgs:    []protomfx.Message{jsonMsg, senmlMsg},
			records: append(protobufRecords(t, jsonMsg), protobufRecords(t, senmlMsg)...),
			err:     nil,
		},
		{
			desc:    "forward invalid senml message as protobuf",
			format:  forwarder.FormatProtobuf,
			msgs:    []protomfx.Message{invalidSenMLMsg},
			records: protobufRecords(t, invalidSenMLMsg),
			err:     nil,
		},
		{
			desc:    "forward empty batch",
			format:  forwarder.FormatJSON,
			msgs:    []protomfx.Message{},
			records: nil,
			err:     nil,
		},
		{
			desc:    "forward invalid senml message as json",
			format:  forwarder.FormatJSON,
			msgs:    []protomfx.Message{jsonMsg, invalidSenMLMsg},
			records: nil,
			err:     forwarder.ErrEncode,
		},
		{
			desc:     "forward message with failing writer",
			format:   forwarder.FormatJSON,
			failures: 1,
			msgs:     []protomfx.Message{jsonMsg},
			records:  nil,
			err:      forwarder.ErrForward,
		},
	}

	for _, tc := range cases {
		writer := mocks.NewWriter(tc.failures)
		svc, err := forwarder.New(writer, tc.format)
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error: %s", tc.desc, err))

		err = svc.Forward(context.Background(), tc.msgs)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err))
		assert.Equal(t, tc.records, writer.Records(), fmt.Sprintf("%s: unexpected records", tc.desc))
	}
}

func jsonRecords(t *testing.T, msg protomfx.Message) []kafka.Message {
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
		records = append(records, kafka.Message{Key: []byte(msg.ThingId), Value: value})
	}

	return records
}

func senmlRecords(t *testing.T, msg protomfx.Message) []kafka.Message {
	var records []kafka.Message
	for _, record := range msg.Records {
		var m senml.Message
		err := json.Unmarshal(record.Payload, &m)
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
		m.ThingID, m.Subtopic, m.Protocol = msg.ThingId, msg.Subtopic, msg.Protocol

		value, err := json.Marshal(m)
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
		records = append(records, kafka.Message{Key: []byte(msg.ThingId), Value: value})
	}

	return records
}

func protobufRecords(t *testing.T, msg protomfx.Message) []kafka.Message {
	value, err := msg.Marshal()
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	return []kafka.Message{{Key: []byte(msg.ThingId), Value: value}}
}
