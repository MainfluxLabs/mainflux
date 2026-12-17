// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package forwarder_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	forwarder "github.com/MainfluxLabs/mainflux/kafka-forwarder"
	"github.com/MainfluxLabs/mainflux/kafka-forwarder/mocks"
	"github.com/MainfluxLabs/mainflux/logger"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	"github.com/segmentio/kafka-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	streamName    = "mainflux"
	waitFor       = 10 * time.Second
	tick          = 50 * time.Millisecond
	durablePrefix = "kafka-forwarder-test"
)

var (
	consumerConfig = forwarder.ConsumerConfig{
		BatchSize:    10,
		BatchTimeout: 100 * time.Millisecond,
		RetryDelay:   200 * time.Millisecond,
	}
	invalidData = []byte{0xff, 0xff, 0xff}
)

func TestConsume(t *testing.T) {
	cases := []struct {
		desc           string
		failures       int
		maxBytes       int
		thingsFailures int
		payloads       [][]byte
		records        []kafka.Message
		minWrites      int
	}{
		{
			desc:      "forward batch of messages",
			payloads:  [][]byte{marshal(t, jsonMsg), marshal(t, senmlMsg)},
			records:   append(jsonRecords(t, topic, jsonMsg), senmlRecords(t, otherTopic, senmlMsg)...),
			minWrites: 1,
		},
		{
			desc:      "redeliver messages after failed writes",
			failures:  2,
			payloads:  [][]byte{marshal(t, jsonMsg)},
			records:   jsonRecords(t, topic, jsonMsg),
			minWrites: 3,
		},
		{
			desc:           "redeliver messages after failed org lookups",
			thingsFailures: 2,
			payloads:       [][]byte{marshal(t, jsonMsg)},
			records:        jsonRecords(t, topic, jsonMsg),
			minWrites:      1,
		},
		{
			desc:      "drop message that cannot be decoded",
			payloads:  [][]byte{invalidData, marshal(t, senmlMsg)},
			records:   senmlRecords(t, otherTopic, senmlMsg),
			minWrites: 1,
		},
		{
			desc:      "drop message that cannot be encoded without blocking its batch",
			payloads:  [][]byte{marshal(t, invalidSenMLMsg), marshal(t, jsonMsg), marshal(t, senmlMsg)},
			records:   append(jsonRecords(t, topic, jsonMsg), senmlRecords(t, otherTopic, senmlMsg)...),
			minWrites: 2,
		},
		{
			desc:      "drop message of unknown thing without blocking its batch",
			payloads:  [][]byte{marshal(t, unknownThingMsg), marshal(t, jsonMsg)},
			records:   jsonRecords(t, topic, jsonMsg),
			minWrites: 1,
		},
		{
			desc:      "drop message too large for kafka without blocking its batch",
			maxBytes:  maxBytes,
			payloads:  [][]byte{marshal(t, largeMsg), marshal(t, jsonMsg), marshal(t, senmlMsg)},
			records:   append(jsonRecords(t, topic, jsonMsg), senmlRecords(t, otherTopic, senmlMsg)...),
			minWrites: 3,
		},
	}

	for i, tc := range cases {
		subject := fmt.Sprintf("things.consume-%d.messages", i)
		durable := fmt.Sprintf("%s-%d", durablePrefix, i)
		for _, payload := range tc.payloads {
			_, err := js.Publish(subject, payload)
			require.Nil(t, err, fmt.Sprintf("%s: unexpected error: %s", tc.desc, err))
		}

		writer := mocks.NewWriter(tc.failures, tc.maxBytes)
		svc := newService(t, writer, mocks.NewTopicCreator(false), mocks.NewThings(thingGroups, groupOrgs, tc.thingsFailures), forwarder.FormatJSON)

		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error)
		go func() {
			done <- forwarder.Consume(ctx, js, subject, durable, svc, consumerConfig, logger.NewMock())
		}()

		settled := assert.Eventually(t, func() bool {
			info, err := js.ConsumerInfo(streamName, durable)
			return err == nil && info.NumPending == 0 && info.NumAckPending == 0
		}, waitFor, tick, fmt.Sprintf("%s: messages were not acknowledged", tc.desc))

		cancel()
		assert.Nil(t, <-done, fmt.Sprintf("%s: unexpected consume error", tc.desc))
		if !settled {
			continue
		}

		assert.ElementsMatch(t, tc.records, writer.Records(), fmt.Sprintf("%s: unexpected records", tc.desc))
		assert.GreaterOrEqual(t, writer.Calls(), tc.minWrites, fmt.Sprintf("%s: unexpected number of writes", tc.desc))
	}
}

func TestConsumeInvalidSubject(t *testing.T) {
	svc := newService(t, mocks.NewWriter(0, 0), mocks.NewTopicCreator(false), mocks.NewThings(thingGroups, groupOrgs, 0), forwarder.FormatJSON)

	err := forwarder.Consume(context.Background(), js, "unknown.subject", durablePrefix+"-invalid", svc, consumerConfig, logger.NewMock())
	assert.NotNil(t, err, "consume on a subject outside the stream: expected error got nil")
}

func marshal(t *testing.T, msg protomfx.Message) []byte {
	data, err := msg.Marshal()
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	return data
}
