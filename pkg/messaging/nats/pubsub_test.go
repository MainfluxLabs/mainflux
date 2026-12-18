// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package nats_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/messaging"
	"github.com/MainfluxLabs/mainflux/pkg/messaging/nats"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	broker "github.com/nats-io/nats.go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	subtopic         = "engine"
	clientID         = "9b7b1b3f-b1b0-46a8-a717-b8213f9eda3b"
	senmlContentType = "application/senml+json"
	topicPrefix      = "things." + clientID
	messagesSuffix   = "messages"
	streamName       = "mainflux"
	receiveTimeout   = 2 * time.Second
	fetchTimeout     = 500 * time.Millisecond
	// Covers the shortened inactive threshold and the server's check interval.
	consumerRemovalTimeout = 15 * time.Second
	// The server's page size for consumer names.
	consumerPageSize = 1024
)

var (
	msgChan   = make(chan protomfx.Message)
	data      = []byte("payload")
	errFailed = errors.New("failed")
)

func TestPublisher(t *testing.T) {
	format := topicPrefix + "." + messagesSuffix
	err := pubsub.Subscribe(clientID, format, handler{})
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))
	err = pubsub.Subscribe(clientID, fmt.Sprintf("%s.%s", format, subtopic), handler{})
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))

	cases := []struct {
		desc     string
		subtopic string
		payload  []byte
	}{
		{
			desc:    "publish message with nil payload",
			payload: nil,
		},
		{
			desc:    "publish message with string payload",
			payload: data,
		},
		{
			desc:     "publish message with subtopic",
			payload:  data,
			subtopic: subtopic,
		},
	}

	for _, tc := range cases {
		expectedMsg := protomfx.Message{
			Subtopic:    tc.subtopic,
			ContentType: senmlContentType,
			Records:     []*protomfx.Record{{Payload: tc.payload}},
		}

		err = pubsub.Publish(fmt.Sprintf("%s.%s", format, subtopic), expectedMsg)
		require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))

		receivedMsg := <-msgChan
		assert.Equal(t, expectedMsg, receivedMsg, fmt.Sprintf("%s: expected %+v got %+v\n", tc.desc, expectedMsg, receivedMsg))
	}
}

func TestPubsub(t *testing.T) {
	// Test Subscribe and Unsubscribe
	subcases := []struct {
		desc         string
		topic        string
		clientID     string
		errorMessage error
		pubsub       bool //true for subscribe and false for unsubscribe
		handler      messaging.MessageHandler
	}{
		{
			desc:         "Subscribe to a topic with an ID",
			topic:        fmt.Sprintf("%s.%s", topicPrefix, messagesSuffix),
			clientID:     "clientid1",
			errorMessage: nil,
			pubsub:       true,
			handler:      handler{false},
		},
		{
			desc:         "Subscribe to the same topic with a different ID",
			topic:        fmt.Sprintf("%s.%s", topicPrefix, messagesSuffix),
			clientID:     "clientid2",
			errorMessage: nil,
			pubsub:       true,
			handler:      handler{false},
		},
		{
			desc:         "Subscribe to an already subscribed topic with an ID",
			topic:        fmt.Sprintf("%s.%s", topicPrefix, messagesSuffix),
			clientID:     "clientid1",
			errorMessage: nil,
			pubsub:       true,
			handler:      handler{false},
		},
		{
			desc:         "Unsubscribe from a topic with an ID",
			topic:        fmt.Sprintf("%s.%s", topicPrefix, messagesSuffix),
			clientID:     "clientid1",
			errorMessage: nil,
			pubsub:       false,
			handler:      handler{false},
		},
		{
			desc:         "Unsubscribe from a non-existent topic with an ID",
			topic:        "h",
			clientID:     "clientid1",
			errorMessage: messaging.ErrNotSubscribed,
			pubsub:       false,
			handler:      handler{false},
		},
		{
			desc:         "Unsubscribe from the same topic with a different ID",
			topic:        fmt.Sprintf("%s.%s", topicPrefix, messagesSuffix),
			clientID:     "clientidd2",
			errorMessage: messaging.ErrNotSubscribed,
			pubsub:       false,
			handler:      handler{false},
		},
		{
			desc:         "Unsubscribe from the same topic with a different ID not subscribed",
			topic:        fmt.Sprintf("%s.%s", topicPrefix, messagesSuffix),
			clientID:     "clientidd3",
			errorMessage: messaging.ErrNotSubscribed,
			pubsub:       false,
			handler:      handler{false},
		},
		{
			desc:         "Unsubscribe from an already unsubscribed topic with an ID",
			topic:        fmt.Sprintf("%s.%s", topicPrefix, messagesSuffix),
			clientID:     "clientid1",
			errorMessage: messaging.ErrNotSubscribed,
			pubsub:       false,
			handler:      handler{false},
		},
		{
			desc:         "Subscribe to a topic with a subtopic with an ID",
			topic:        fmt.Sprintf("%s.%s.%s", topicPrefix, messagesSuffix, subtopic),
			clientID:     "clientidd1",
			errorMessage: nil,
			pubsub:       true,
			handler:      handler{false},
		},
		{
			desc:         "Subscribe to an already subscribed topic with a subtopic with an ID",
			topic:        fmt.Sprintf("%s.%s.%s", topicPrefix, messagesSuffix, subtopic),
			clientID:     "clientidd1",
			errorMessage: nil,
			pubsub:       true,
			handler:      handler{false},
		},
		{
			desc:         "Unsubscribe from a topic with a subtopic with an ID",
			topic:        fmt.Sprintf("%s.%s.%s", topicPrefix, messagesSuffix, subtopic),
			clientID:     "clientidd1",
			errorMessage: nil,
			pubsub:       false,
			handler:      handler{false},
		},
		{
			desc:         "Unsubscribe from an already unsubscribed topic with a subtopic with an ID",
			topic:        fmt.Sprintf("%s.%s.%s", topicPrefix, messagesSuffix, subtopic),
			clientID:     "clientid1",
			errorMessage: messaging.ErrNotSubscribed,
			pubsub:       false,
			handler:      handler{false},
		},
		{
			desc:         "Subscribe to an empty topic with an ID",
			topic:        "",
			clientID:     "clientid1",
			errorMessage: messaging.ErrEmptyTopic,
			pubsub:       true,
			handler:      handler{false},
		},
		{
			desc:         "Unsubscribe from an empty topic with an ID",
			topic:        "",
			clientID:     "clientid1",
			errorMessage: messaging.ErrEmptyTopic,
			pubsub:       false,
			handler:      handler{false},
		},
		{
			desc:         "Subscribe to a topic with empty id",
			topic:        fmt.Sprintf("%s.%s", topicPrefix, messagesSuffix),
			clientID:     "",
			errorMessage: messaging.ErrEmptyID,
			pubsub:       true,
			handler:      handler{false},
		},
		{
			desc:         "Unsubscribe from a topic with empty id",
			topic:        fmt.Sprintf("%s.%s", topicPrefix, messagesSuffix),
			clientID:     "",
			errorMessage: messaging.ErrEmptyID,
			pubsub:       false,
			handler:      handler{false},
		},
		{
			desc:         "Subscribe to another topic with an ID",
			topic:        fmt.Sprintf("%s.%s", topicPrefix, messagesSuffix+"1"),
			clientID:     "clientid3",
			errorMessage: nil,
			pubsub:       true,
			handler:      handler{true},
		},
		{
			desc:         "Subscribe to another already subscribed topic with an ID with Unsubscribe failing",
			topic:        fmt.Sprintf("%s.%s", topicPrefix, messagesSuffix+"1"),
			clientID:     "clientid3",
			errorMessage: errFailed,
			pubsub:       true,
			handler:      handler{true},
		},
		{
			desc:         "Subscribe to a new topic with an ID",
			topic:        fmt.Sprintf("%s.%s", topicPrefix, messagesSuffix+"2"),
			clientID:     "clientid4",
			errorMessage: nil,
			pubsub:       true,
			handler:      handler{true},
		},
		{
			desc:         "Unsubscribe from a topic with an ID with failing handler",
			topic:        fmt.Sprintf("%s.%s", topicPrefix, messagesSuffix+"2"),
			clientID:     "clientid4",
			errorMessage: errFailed,
			pubsub:       false,
			handler:      handler{true},
		},
	}

	for _, pc := range subcases {
		if pc.pubsub == true {
			err := pubsub.Subscribe(pc.clientID, pc.topic, pc.handler)
			if pc.errorMessage == nil {
				require.Nil(t, err, fmt.Sprintf("%s got unexpected error: %s", pc.desc, err))
			} else {
				assert.Equal(t, err, pc.errorMessage)
			}
		} else {
			err := pubsub.Unsubscribe(pc.clientID, pc.topic)
			if pc.errorMessage == nil {
				require.Nil(t, err, fmt.Sprintf("%s got unexpected error: %s", pc.desc, err))
			} else {
				assert.Equal(t, err, pc.errorMessage)
			}
		}
	}
}

func TestSubscribeDeliverNew(t *testing.T) {
	js := newJetStream(t)

	legacyID := "legacy"
	legacyTopic := "things.legacy.messages"
	_, err := js.AddConsumer(streamName, &broker.ConsumerConfig{
		Durable:        "legacy_things_legacy_messages",
		DeliverSubject: "legacy.deliver",
		DeliverPolicy:  broker.DeliverAllPolicy,
		AckPolicy:      broker.AckExplicitPolicy,
	})
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))

	cases := []struct {
		desc    string
		id      string
		topic   string
		durable string
	}{
		{
			desc:    "subscribe with a new durable consumer",
			id:      "fresh",
			topic:   "things.fresh.messages",
			durable: "fresh_things_fresh_messages",
		},
		{
			desc:    "subscribe with a durable consumer created with deliver policy all",
			id:      legacyID,
			topic:   legacyTopic,
			durable: "legacy_things_legacy_messages",
		},
	}

	for _, tc := range cases {
		oldMsg := protomfx.Message{Subtopic: "old", Records: []*protomfx.Record{{Payload: data}}}
		err := publisher.Publish(tc.topic, oldMsg)
		require.Nil(t, err, fmt.Sprintf("%s: got unexpected error: %s", tc.desc, err))

		err = pubsub.Subscribe(tc.id, tc.topic, serviceHandler{})
		require.Nil(t, err, fmt.Sprintf("%s: got unexpected error: %s", tc.desc, err))

		info, err := js.ConsumerInfo(streamName, tc.durable)
		require.Nil(t, err, fmt.Sprintf("%s: got unexpected error: %s", tc.desc, err))
		assert.Equal(t, broker.DeliverNewPolicy, info.Config.DeliverPolicy, fmt.Sprintf("%s: expected deliver policy new got %v", tc.desc, info.Config.DeliverPolicy))

		newMsg := protomfx.Message{Subtopic: "new", Records: []*protomfx.Record{{Payload: data}}}
		err = publisher.Publish(tc.topic, newMsg)
		require.Nil(t, err, fmt.Sprintf("%s: got unexpected error: %s", tc.desc, err))

		select {
		case received := <-msgChan:
			assert.Equal(t, newMsg, received, fmt.Sprintf("%s: expected %+v got %+v", tc.desc, newMsg, received))
		case <-time.After(receiveTimeout):
			t.Fatalf("%s: no message received", tc.desc)
		}

		err = pubsub.Unsubscribe(tc.id, tc.topic)
		require.Nil(t, err, fmt.Sprintf("%s: got unexpected error: %s", tc.desc, err))
	}
}

func TestSubscribeConnectionBound(t *testing.T) {
	js := newJetStream(t)

	threshold := time.Second
	defer nats.SetConnectionInactiveThreshold(threshold)()

	cases := []struct {
		desc        string
		id          string
		topic       string
		durable     string
		unsubscribe bool
	}{
		{
			desc:        "subscribe a connection-bound handler and unsubscribe",
			id:          "connection1",
			topic:       "things.connection1.messages",
			durable:     "connection1_things_connection1_messages",
			unsubscribe: true,
		},
		{
			desc:        "subscribe a connection-bound handler and close the connection without unsubscribing",
			id:          "connection2",
			topic:       "things.connection2.messages",
			durable:     "connection2_things_connection2_messages",
			unsubscribe: false,
		},
	}

	for _, tc := range cases {
		ps, err := nats.NewPubSub(address, "", nats.StreamConfig{}, logger.NewMock())
		require.Nil(t, err, fmt.Sprintf("%s: got unexpected error: %s", tc.desc, err))

		err = ps.Subscribe(tc.id, tc.topic, handler{})
		require.Nil(t, err, fmt.Sprintf("%s: got unexpected error: %s", tc.desc, err))

		info, err := js.ConsumerInfo(streamName, tc.durable)
		require.Nil(t, err, fmt.Sprintf("%s: got unexpected error: %s", tc.desc, err))
		assert.Equal(t, threshold, info.Config.InactiveThreshold, fmt.Sprintf("%s: expected inactive threshold %s got %s", tc.desc, threshold, info.Config.InactiveThreshold))

		msg := protomfx.Message{Subtopic: "new", Records: []*protomfx.Record{{Payload: data}}}
		err = publisher.Publish(tc.topic, msg)
		require.Nil(t, err, fmt.Sprintf("%s: got unexpected error: %s", tc.desc, err))

		select {
		case received := <-msgChan:
			assert.Equal(t, msg, received, fmt.Sprintf("%s: expected %+v got %+v", tc.desc, msg, received))
		case <-time.After(receiveTimeout):
			t.Fatalf("%s: no message received", tc.desc)
		}

		if tc.unsubscribe {
			err = ps.Unsubscribe(tc.id, tc.topic)
		} else {
			err = ps.Close()
		}
		require.Nil(t, err, fmt.Sprintf("%s: got unexpected error: %s", tc.desc, err))

		removed := func() bool {
			_, err := js.ConsumerInfo(streamName, tc.durable)
			return errors.Is(err, broker.ErrConsumerNotFound)
		}
		assert.Eventually(t, removed, consumerRemovalTimeout, 100*time.Millisecond, fmt.Sprintf("%s: expected the consumer to be removed", tc.desc))

		ps.Close()
	}
}

func TestCancelLostSubscriptions(t *testing.T) {
	js := newJetStream(t)

	cases := []struct {
		desc            string
		id              string
		topic           string
		durable         string
		connectionBound bool
		removeConsumer  bool
		cancelled       bool
	}{
		{
			desc:            "connection-bound subscription whose consumer was removed",
			id:              "lost1",
			topic:           "things.lost1.messages",
			durable:         "lost1_things_lost1_messages",
			connectionBound: true,
			removeConsumer:  true,
			cancelled:       true,
		},
		{
			desc:            "connection-bound subscription whose consumer still exists",
			id:              "lost2",
			topic:           "things.lost2.messages",
			durable:         "lost2_things_lost2_messages",
			connectionBound: true,
			removeConsumer:  false,
			cancelled:       false,
		},
		{
			desc:            "service subscription whose consumer was removed",
			id:              "lost3",
			topic:           "things.lost3.messages",
			durable:         "lost3_things_lost3_messages",
			connectionBound: false,
			removeConsumer:  true,
			cancelled:       false,
		},
	}

	for _, tc := range cases {
		ps, err := nats.NewPubSub(address, "", nats.StreamConfig{}, logger.NewMock())
		require.Nil(t, err, fmt.Sprintf("%s: got unexpected error: %s", tc.desc, err))

		cancelled := false
		var h messaging.MessageHandler = serviceHandler{}
		if tc.connectionBound {
			h = cancelRecorder{cancelled: &cancelled}
		}

		err = ps.Subscribe(tc.id, tc.topic, h)
		require.Nil(t, err, fmt.Sprintf("%s: got unexpected error: %s", tc.desc, err))

		if tc.removeConsumer {
			err = js.DeleteConsumer(streamName, tc.durable)
			require.Nil(t, err, fmt.Sprintf("%s: got unexpected error: %s", tc.desc, err))
		}

		ps.CancelLostSubscriptions()
		assert.Equal(t, tc.cancelled, cancelled, fmt.Sprintf("%s: expected cancelled %t got %t", tc.desc, tc.cancelled, cancelled))

		var expected error
		if tc.cancelled {
			expected = messaging.ErrNotSubscribed
		}
		err = ps.Unsubscribe(tc.id, tc.topic)
		assert.Equal(t, expected, err, fmt.Sprintf("%s: expected %v got %v", tc.desc, expected, err))

		ps.Close()
	}
}

func TestCancelLostPaging(t *testing.T) {
	js := newJetStream(t)

	// More consumers than the server returns in one page of names, all listed before the subscription's.
	for i := 0; i < consumerPageSize+100; i++ {
		name := fmt.Sprintf("filler%04d", i)
		_, err := js.AddConsumer(streamName, &broker.ConsumerConfig{
			Durable:        name,
			DeliverSubject: name + ".deliver",
			AckPolicy:      broker.AckExplicitPolicy,
		})
		require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))
		t.Cleanup(func() { js.DeleteConsumer(streamName, name) })
	}

	ps, err := nats.NewPubSub(address, "", nats.StreamConfig{}, logger.NewMock())
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))
	defer ps.Close()

	cancelled := false
	id, topic := "zzhealthy", "things.zzhealthy.messages"
	err = ps.Subscribe(id, topic, cancelRecorder{cancelled: &cancelled})
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))

	ps.CancelLostSubscriptions()
	assert.False(t, cancelled, "expected the subscription with an existing consumer to be kept")

	err = ps.Unsubscribe(id, topic)
	assert.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))
}

func TestUnsubscribeBrokerFailure(t *testing.T) {
	ps, err := nats.NewPubSub(address, "", nats.StreamConfig{}, logger.NewMock())
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))

	cancelled := false
	id, topic := "brokerfailure", "things.brokerfailure.messages"
	err = ps.Subscribe(id, topic, cancelRecorder{cancelled: &cancelled})
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))

	// A closed connection makes the broker call fail.
	ps.Close()

	cases := []struct {
		desc string
		err  error
	}{
		{
			desc: "unsubscribe when the broker call fails",
			err:  broker.ErrConnectionClosed,
		},
		{
			desc: "unsubscribe again after the broker call failed",
			err:  messaging.ErrNotSubscribed,
		},
	}

	for _, tc := range cases {
		err := ps.Unsubscribe(id, topic)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected %v got %v", tc.desc, tc.err, err))
	}
	assert.True(t, cancelled, "expected the handler to be cancelled")
}

func TestStreamLimits(t *testing.T) {
	js := newJetStream(t)

	cases := []struct {
		desc     string
		cfg      nats.StreamConfig
		maxAge   time.Duration
		maxBytes int64
	}{
		{
			desc:     "apply limits to an existing stream",
			cfg:      nats.StreamConfig{MaxAge: time.Hour, MaxBytes: 1 << 20},
			maxAge:   time.Hour,
			maxBytes: 1 << 20,
		},
		{
			desc:     "apply the same limits again",
			cfg:      nats.StreamConfig{MaxAge: time.Hour, MaxBytes: 1 << 20},
			maxAge:   time.Hour,
			maxBytes: 1 << 20,
		},
		{
			desc:     "apply a max age shorter than the duplicates window",
			cfg:      nats.StreamConfig{MaxAge: time.Minute, MaxBytes: 1 << 20},
			maxAge:   time.Minute,
			maxBytes: 1 << 20,
		},
		{
			desc:     "remove limits from an existing stream",
			cfg:      nats.StreamConfig{},
			maxAge:   0,
			maxBytes: -1,
		},
	}

	for _, tc := range cases {
		pub, err := nats.NewPublisher(address, tc.cfg)
		require.Nil(t, err, fmt.Sprintf("%s: got unexpected error: %s", tc.desc, err))
		pub.Close()

		info, err := js.StreamInfo(streamName)
		require.Nil(t, err, fmt.Sprintf("%s: got unexpected error: %s", tc.desc, err))
		assert.Equal(t, tc.maxAge, info.Config.MaxAge, fmt.Sprintf("%s: expected max age %s got %s", tc.desc, tc.maxAge, info.Config.MaxAge))
		assert.Equal(t, tc.maxBytes, info.Config.MaxBytes, fmt.Sprintf("%s: expected max bytes %d got %d", tc.desc, tc.maxBytes, info.Config.MaxBytes))
		assert.Equal(t, broker.DiscardOld, info.Config.Discard, fmt.Sprintf("%s: expected discard old got %s", tc.desc, info.Config.Discard))
	}
}

func TestPullSubscriber(t *testing.T) {
	js := newJetStream(t)

	cases := []struct {
		desc    string
		subject string
		durable string
		ackWait time.Duration
		err     bool
	}{
		{
			desc:    "subscribe to a subject of the stream",
			subject: "things.pull.messages",
			durable: "pull-valid",
			ackWait: time.Minute,
		},
		{
			desc:    "subscribe to an existing durable with a different ack wait",
			subject: "things.pull.messages",
			durable: "pull-valid",
			ackWait: 2 * time.Minute,
		},
		{
			desc:    "subscribe to a subject outside the stream",
			subject: "unknown.subject",
			durable: "pull-invalid",
			ackWait: time.Minute,
			err:     true,
		},
	}

	for _, tc := range cases {
		sub, err := nats.NewPullSubscriber(address, tc.subject, tc.durable, tc.ackWait, nats.StreamConfig{})
		if tc.err {
			assert.NotNil(t, err, fmt.Sprintf("%s: expected error got nil", tc.desc))
			continue
		}
		require.Nil(t, err, fmt.Sprintf("%s: got unexpected error: %s", tc.desc, err))

		info, err := js.ConsumerInfo(streamName, tc.durable)
		require.Nil(t, err, fmt.Sprintf("%s: got unexpected error: %s", tc.desc, err))
		assert.Equal(t, tc.ackWait, info.Config.AckWait, fmt.Sprintf("%s: expected ack wait %s got %s", tc.desc, tc.ackWait, info.Config.AckWait))

		msg := protomfx.Message{Subtopic: tc.durable, Records: []*protomfx.Record{{Payload: data}}}
		err = publisher.Publish(tc.subject, msg)
		require.Nil(t, err, fmt.Sprintf("%s: got unexpected error: %s", tc.desc, err))

		assert.Equal(t, []protomfx.Message{msg}, fetch(t, sub), fmt.Sprintf("%s: unexpected messages", tc.desc))
		sub.Close()
	}
}

func TestDispatch(t *testing.T) {
	pub, err := nats.NewPublisher(address, nats.StreamConfig{})
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))
	defer pub.Close()

	sub, err := nats.NewPullSubscriber(address, nats.SubjectKafka, "dispatch-kafka", time.Minute, nats.StreamConfig{})
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))
	defer sub.Close()

	cases := []struct {
		desc   string
		config *domain.ProfileConfig
		kafka  bool
	}{
		{
			desc:   "dispatch message with kafka enabled",
			config: &domain.ProfileConfig{KafkaEnabled: true},
			kafka:  true,
		},
		{
			desc:   "dispatch message with kafka disabled",
			config: &domain.ProfileConfig{},
		},
		{
			desc: "dispatch message without profile config",
		},
	}

	for _, tc := range cases {
		msg := protomfx.Message{ThingId: clientID, Subtopic: subtopic, Records: []*protomfx.Record{{Payload: data}}}
		err := pub.Dispatch(msg, tc.config)
		require.Nil(t, err, fmt.Sprintf("%s: got unexpected error: %s", tc.desc, err))

		var expected []protomfx.Message
		if tc.kafka {
			expected = []protomfx.Message{msg}
		}
		assert.Equal(t, expected, fetch(t, sub), fmt.Sprintf("%s: unexpected messages", tc.desc))
	}
}

func fetch(t *testing.T, sub *nats.PullSubscriber) []protomfx.Message {
	ctx, cancel := context.WithTimeout(context.Background(), fetchTimeout)
	defer cancel()

	var msgs []protomfx.Message
	fetched, _ := sub.Fetch(ctx, 10)
	for _, m := range fetched {
		var msg protomfx.Message
		require.Nil(t, msg.Unmarshal(m.Data), "got unexpected unmarshal error")
		require.Nil(t, m.Ack(), "got unexpected ack error")
		msgs = append(msgs, msg)
	}

	return msgs
}

func newJetStream(t *testing.T) broker.JetStreamContext {
	conn, err := broker.Connect(address)
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))
	t.Cleanup(conn.Close)

	js, err := conn.JetStream()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))

	return js
}

// serviceHandler has no Cancel, so its subscriptions get durable consumers.
type serviceHandler struct{}

func (serviceHandler) Handle(_ string, msg protomfx.Message) error {
	msgChan <- msg
	return nil
}

// cancelRecorder records whether its subscription was cancelled.
type cancelRecorder struct {
	cancelled *bool
}

func (cancelRecorder) Handle(_ string, msg protomfx.Message) error {
	msgChan <- msg
	return nil
}

func (r cancelRecorder) Cancel() error {
	*r.cancelled = true
	return nil
}

type handler struct {
	fail bool
}

func (h handler) Handle(_ string, msg protomfx.Message) error {
	msgChan <- msg
	return nil
}

func (h handler) Cancel() error {
	if h.fail {
		return errFailed
	}
	return nil
}
