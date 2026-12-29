// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package nats

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/gogo/protobuf/proto"

	log "github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/messaging"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	broker "github.com/nats-io/nats.go"
)

// ErrInvalidType indicates a subscription received a message whose type
// doesn't match what it expected to unmarshal.
var ErrInvalidType = errors.New("invalid message type")

const (
	// SubjectThings represents the wildcard subject covering all thing subjects.
	SubjectThings = "things.>"
	// SubjectGroups represents the wildcard subject covering all group subjects.
	SubjectGroups = "groups.>"
	// SubjectMessages represents subject used to subscribe to the global message stream.
	SubjectMessages = "things.*.messages"
	// SubjectMessagesWithSubtopic represents subject used to subscribe to the global message stream with subtopic.
	SubjectMessagesWithSubtopic = "things.*.messages.>"
	// SubjectThingCommands represents subject used to subscribe to thing commands.
	SubjectThingCommands = "things.*.commands"
	// SubjectThingCommandsWithSubtopic represents subject used to subscribe to thing commands with subtopic.
	SubjectThingCommandsWithSubtopic = "things.*.commands.>"
	// SubjectGroupCommands represents subject used to subscribe to group commands.
	SubjectGroupCommands = "groups.*.commands"
	// SubjectGroupCommandsWithSubtopic represents subject used to subscribe to group commands with subtopic.
	SubjectGroupCommandsWithSubtopic = "groups.*.commands.>"
	// SubjectSmtp represents subject used to subscribe to SMTP notifications.
	SubjectSmtp = "smtp.*"
	// SubjectSmpp represents subject used to subscribe to SMPP notifications.
	SubjectSmpp = "smpp.*"
	// SubjectAlarms represents subject used to subscribe to alarm triggers.
	SubjectAlarms = "alarms.*"
	// SubjectWebhooks represents subject used to subscribe to webhook forwarding — both rule-triggered and integration-based.
	SubjectWebhooks = "webhooks"
	// SubjectWebRTC represents the wildcard subject covering all WebRTC signaling messages.
	SubjectWebRTC = "webrtc.>"
	// SubjectRules represents subject used to route messages to the rules service.
	SubjectRules = "rules"
	// SubjectOTAUpdates represents subject used to forward OTA updates to things.
	SubjectOTAUpdates = "things.*.ota.update"
	// SubjectOTAStatuses represents subject used to route OTA status reports to the OTA service.
	SubjectOTAStatuses = "things.*.ota.status"
)

// connectionInactiveThreshold is how long the server keeps a connection-bound consumer without a subscriber.
var connectionInactiveThreshold = time.Hour

type subscription struct {
	*broker.Subscription
	cancel  func() error
	durable string
}

type pubsub struct {
	publisher
	logger        log.Logger
	mu            sync.Mutex
	queue         string
	subscriptions map[string]map[string]subscription
}

// NewPubSub returns NATS message publisher/subscriber.
// Parameter queue specifies the queue for the Subscribe method.
// If queue is specified (is not an empty string), Subscribe method
// will execute NATS QueueSubscribe which is conceptually different
// from ordinary subscribe. For more information, please take a look
// here: https://docs.nats.io/developing-with-nats/receiving/queues.
// If the queue is empty, Subscribe will be used.
func NewPubSub(url, queue string, cfg StreamConfig, logger log.Logger) (*pubsub, error) {
	conn, js, err := connect(url, cfg)
	if err != nil {
		return nil, err
	}

	ret := &pubsub{
		publisher: publisher{
			conn: conn,
			js:   js,
		},
		queue:         queue,
		logger:        logger,
		subscriptions: make(map[string]map[string]subscription),
	}
	conn.SetReconnectHandler(func(*broker.Conn) { ret.cancelLostSubscriptions() })

	return ret, nil
}

func (ps *pubsub) Subscribe(id, topic string, handler messaging.MessageHandler) error {
	var cancelFn func() error
	if c, ok := handler.(messaging.Canceler); ok {
		cancelFn = c.Cancel
	}
	newFn := func() proto.Message { return &protomfx.Message{} }
	handleFn := func(subject string, msg proto.Message) error {
		v, ok := msg.(*protomfx.Message)
		if !ok {
			return fmt.Errorf("%w %T for subject %s", ErrInvalidType, msg, subject)
		}
		return handler.Handle(subject, *v)
	}
	return ps.subscribeWithCancel(id, topic, newFn, handleFn, cancelFn)
}

func (ps *pubsub) Unsubscribe(id, topic string) error {
	if id == "" {
		return messaging.ErrEmptyID
	}
	if topic == "" {
		return messaging.ErrEmptyTopic
	}

	ps.mu.Lock()
	defer ps.mu.Unlock()

	return ps.unsubscribe(id, topic)
}

func (ps *pubsub) SubscribeAlarms(id string, handler messaging.AlarmHandler) error {
	newFn := func() proto.Message { return &protomfx.Alarm{} }
	handleFn := func(subject string, msg proto.Message) error {
		v, ok := msg.(*protomfx.Alarm)
		if !ok {
			return fmt.Errorf("%w %T for subject %s", ErrInvalidType, msg, subject)
		}
		return handler(subject, *v)
	}
	return ps.subscribe(id, SubjectAlarms, newFn, handleFn)
}

func (ps *pubsub) SubscribeCommands(id, topic string, handler messaging.CommandHandler) error {
	var cancelFn func() error
	if c, ok := handler.(messaging.Canceler); ok {
		cancelFn = c.Cancel
	}
	newFn := func() proto.Message { return &protomfx.Command{} }
	handleFn := func(subject string, msg proto.Message) error {
		v, ok := msg.(*protomfx.Command)
		if !ok {
			return fmt.Errorf("%w %T for subject %s", ErrInvalidType, msg, subject)
		}
		return handler.HandleCommand(subject, *v)
	}
	return ps.subscribeWithCancel(id, topic, newFn, handleFn, cancelFn)
}

func (ps *pubsub) SubscribeNotifications(id, topic string, handler messaging.NotificationHandler) error {
	newFn := func() proto.Message { return &protomfx.Notification{} }
	handleFn := func(subject string, msg proto.Message) error {
		v, ok := msg.(*protomfx.Notification)
		if !ok {
			return fmt.Errorf("%w %T for subject %s", ErrInvalidType, msg, subject)
		}
		return handler(subject, *v)
	}
	return ps.subscribe(id, topic, newFn, handleFn)
}

func (ps *pubsub) SubscribeWebhooks(id string, handler messaging.WebhookHandler) error {
	newFn := func() proto.Message { return &protomfx.Webhook{} }
	handleFn := func(subject string, msg proto.Message) error {
		v, ok := msg.(*protomfx.Webhook)
		if !ok {
			return fmt.Errorf("%w %T for subject %s", ErrInvalidType, msg, subject)
		}
		return handler(subject, *v)
	}
	return ps.subscribe(id, SubjectWebhooks, newFn, handleFn)
}

// unsubscribe removes the subscription for the given id and topic.
// Must be called with ps.mu held.
func (ps *pubsub) unsubscribe(id, topic string) error {
	s, ok := ps.subscriptions[topic]
	if !ok {
		return messaging.ErrNotSubscribed
	}
	current, ok := s[id]
	if !ok {
		return messaging.ErrNotSubscribed
	}

	// Removed first, since a failed cleanup could not be retried: the handler and the subscription are already closed.
	delete(s, id)
	if len(s) == 0 {
		delete(ps.subscriptions, topic)
	}

	var cancelErr error
	if current.cancel != nil {
		cancelErr = current.cancel()
	}
	// The server may already have removed the consumer.
	if err := current.Unsubscribe(); err != nil && !errors.Is(err, broker.ErrConsumerNotFound) {
		return err
	}
	return cancelErr
}

// subscribe is the shared Subscribe entry point for typed streams whose
// handler doesn't need cleanup on unsubscribe.
func (ps *pubsub) subscribe(id, topic string, newFn func() proto.Message, handleFn func(subject string, msg proto.Message) error) error {
	return ps.subscribeWithCancel(id, topic, newFn, handleFn, nil)
}

// subscribeWithCancel is the shared Subscribe entry point for every typed
// stream. newFn allocates the concrete proto.Message to unmarshal into,
// handleFn dispatches the unmarshaled message to the caller's typed handler,
// and cancelFn, if set, runs on unsubscribe and marks a connection-bound
// subscription, whose consumer the server removes after connectionInactiveThreshold
// without a subscriber.
func (ps *pubsub) subscribeWithCancel(id, topic string, newFn func() proto.Message, handleFn func(subject string, msg proto.Message) error, cancelFn func() error) error {
	if id == "" {
		return messaging.ErrEmptyID
	}
	if topic == "" {
		return messaging.ErrEmptyTopic
	}

	ps.mu.Lock()
	defer ps.mu.Unlock()

	if s, ok := ps.subscriptions[topic]; ok {
		if _, ok := s[id]; ok {
			if err := ps.unsubscribe(id, topic); err != nil {
				return err
			}
		}
	}

	s, ok := ps.subscriptions[topic]
	if !ok {
		s = make(map[string]subscription)
		ps.subscriptions[topic] = s
	}

	nh := ps.natsHandler(newFn, handleFn)
	var (
		sub *broker.Subscription
		err error
	)
	durable := durableName(ps.queue, id, topic)
	if err := ps.ensureDeliverNew(durable); err != nil {
		return err
	}

	opts := []broker.SubOpt{broker.Durable(durable), broker.DeliverNew()}
	// Removes the consumers that a crash or restart leaves without a subscriber.
	if cancelFn != nil {
		opts = append(opts, broker.InactiveThreshold(connectionInactiveThreshold))
	}

	switch ps.queue {
	case "":
		sub, err = ps.js.Subscribe(topic, nh, opts...)
	default:
		sub, err = ps.js.QueueSubscribe(topic, ps.queue, nh, opts...)
	}
	if err != nil {
		return err
	}

	s[id] = subscription{Subscription: sub, cancel: cancelFn, durable: durable}
	return nil
}

// cancelLostSubscriptions ends the connection-bound subscriptions whose consumer the server
// removed while disconnected, since nats.go does not recreate it, so their clients subscribe again.
func (ps *pubsub) cancelLostSubscriptions() {
	type candidate struct {
		id    string
		topic string
		subscription
	}

	ps.mu.Lock()
	var candidates []candidate
	for topic, s := range ps.subscriptions {
		for id, sub := range s {
			if sub.cancel != nil {
				candidates = append(candidates, candidate{id: id, topic: topic, subscription: sub})
			}
		}
	}
	ps.mu.Unlock()

	if len(candidates) == 0 {
		return
	}

	// Listed after the snapshot, so a missing consumer was removed rather than not yet created.
	consumers := make(map[string]bool)
	for info := range ps.js.ConsumersInfo(streamName) {
		consumers[info.Name] = true
	}

	// The listing drops its errors, so each missing consumer is confirmed.
	var lost []candidate
	for _, c := range candidates {
		if consumers[c.durable] {
			continue
		}

		_, err := ps.js.ConsumerInfo(streamName, c.durable)
		switch {
		case errors.Is(err, broker.ErrConsumerNotFound):
			lost = append(lost, c)
		case err != nil:
			ps.logger.Warn(fmt.Sprintf("Failed to check consumer %s, keeping all subscriptions: %s", c.durable, err))
			return
		}
	}

	ps.mu.Lock()
	defer ps.mu.Unlock()

	for _, c := range lost {
		// Skip subscriptions replaced or removed since the snapshot.
		if current, ok := ps.subscriptions[c.topic][c.id]; !ok || current.Subscription != c.Subscription {
			continue
		}

		ps.logger.Warn(fmt.Sprintf("Consumer %s was removed while disconnected, cancelling its subscription", c.durable))
		if err := ps.unsubscribe(c.id, c.topic); err != nil {
			ps.logger.Warn(fmt.Sprintf("Failed to cancel subscription of consumer %s: %s", c.durable, err))
		}
	}
}

// ensureDeliverNew deletes the durable consumer if it was created with a
// deliver policy other than DeliverNew, so that subscribing recreates it.
func (ps *pubsub) ensureDeliverNew(durable string) error {
	info, err := ps.js.ConsumerInfo(streamName, durable)
	switch {
	case errors.Is(err, broker.ErrConsumerNotFound):
		return nil
	case err != nil:
		return err
	case info.Config.DeliverPolicy == broker.DeliverNewPolicy:
		return nil
	}

	ps.logger.Info(fmt.Sprintf("Recreating durable consumer %s with deliver policy new", durable))
	if err := ps.js.DeleteConsumer(streamName, durable); err != nil && !errors.Is(err, broker.ErrConsumerNotFound) {
		return err
	}

	return nil
}

// natsHandler wraps newFn/handleFn into the broker's raw message callback:
// it allocates the concrete proto.Message, unmarshals into it, then dispatches.
func (ps *pubsub) natsHandler(newFn func() proto.Message, handleFn func(subject string, msg proto.Message) error) broker.MsgHandler {
	return func(m *broker.Msg) {
		msg := newFn()
		if err := proto.Unmarshal(m.Data, msg); err != nil {
			ps.logger.Warn(fmt.Sprintf("Failed to unmarshal received %T for subject %s: %s", msg, m.Subject, err))
			return
		}
		if err := handleFn(m.Subject, msg); err != nil {
			ps.logger.Warn(fmt.Sprintf("Failed to handle %T for subject %s: %s", msg, m.Subject, err))
		}
	}
}
