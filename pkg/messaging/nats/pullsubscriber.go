// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package nats

import (
	"context"

	broker "github.com/nats-io/nats.go"
)

// PullSubscriber fetches messages of a durable JetStream pull consumer in batches.
// Fetched messages must be acknowledged by the caller.
type PullSubscriber struct {
	conn *broker.Conn
	sub  *broker.Subscription
}

// NewPullSubscriber returns a PullSubscriber of the durable consumer of subject.
func NewPullSubscriber(url, subject, durable string, cfg StreamConfig) (*PullSubscriber, error) {
	conn, js, err := connect(url, cfg)
	if err != nil {
		return nil, err
	}

	sub, err := js.PullSubscribe(subject, durable)
	if err != nil {
		conn.Close()
		return nil, err
	}

	return &PullSubscriber{conn: conn, sub: sub}, nil
}

// Fetch returns up to batch messages, waiting for them until ctx is done.
func (ps *PullSubscriber) Fetch(ctx context.Context, batch int) ([]*broker.Msg, error) {
	return ps.sub.Fetch(batch, broker.Context(ctx))
}

// Close closes the connection of the subscriber.
func (ps *PullSubscriber) Close() {
	ps.conn.Close()
}
