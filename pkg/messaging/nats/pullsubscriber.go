// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package nats

import (
	"context"
	"errors"
	"time"

	broker "github.com/nats-io/nats.go"
)

// PullSubscriber fetches messages of a durable JetStream pull consumer in batches.
// Fetched messages must be acknowledged by the caller.
type PullSubscriber struct {
	conn *broker.Conn
	sub  *broker.Subscription
}

// NewPullSubscriber returns a PullSubscriber of the durable consumer of subject.
func NewPullSubscriber(url, subject, durable string, ackWait time.Duration, cfg StreamConfig) (*PullSubscriber, error) {
	conn, js, err := connect(url, cfg)
	if err != nil {
		return nil, err
	}

	if err := ensureAckWait(js, durable, ackWait); err != nil {
		conn.Close()
		return nil, err
	}

	sub, err := js.PullSubscribe(subject, durable, broker.AckWait(ackWait))
	if err != nil {
		conn.Close()
		return nil, err
	}

	return &PullSubscriber{conn: conn, sub: sub}, nil
}

func ensureAckWait(js broker.JetStreamContext, durable string, ackWait time.Duration) error {
	info, err := js.ConsumerInfo(streamName, durable)
	switch {
	case errors.Is(err, broker.ErrConsumerNotFound):
		return nil
	case err != nil:
		return err
	case info.Config.AckWait == ackWait:
		return nil
	}

	cfg := info.Config
	cfg.AckWait = ackWait
	_, err = js.UpdateConsumer(streamName, &cfg)
	return err
}

// Fetch returns up to batch messages, waiting for them until ctx is done.
func (ps *PullSubscriber) Fetch(ctx context.Context, batch int) ([]*broker.Msg, error) {
	return ps.sub.Fetch(batch, broker.Context(ctx))
}

// Close closes the connection of the subscriber.
func (ps *PullSubscriber) Close() {
	ps.conn.Close()
}
