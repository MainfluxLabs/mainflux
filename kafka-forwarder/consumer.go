// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package forwarder

import (
	"context"
	"fmt"
	"time"

	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	broker "github.com/nats-io/nats.go"
)

type ConsumerConfig struct {
	BatchSize    int
	BatchTimeout time.Duration
	RetryDelay   time.Duration
}

type consumer struct {
	sub    *broker.Subscription
	svc    Service
	cfg    ConsumerConfig
	logger logger.Logger
}

func Consume(ctx context.Context, js broker.JetStreamContext, subject, durable string, svc Service, cfg ConsumerConfig, logger logger.Logger) error {
	sub, err := js.PullSubscribe(subject, durable)
	if err != nil {
		return err
	}

	c := consumer{sub: sub, svc: svc, cfg: cfg, logger: logger}
	for ctx.Err() == nil {
		c.fetch(ctx)
	}

	return nil
}

func (c consumer) fetch(ctx context.Context) {
	fetchCtx, cancel := context.WithTimeout(ctx, c.cfg.BatchTimeout)
	defer cancel()

	msgs, err := c.sub.Fetch(c.cfg.BatchSize, broker.Context(fetchCtx))
	if len(msgs) > 0 {
		c.forward(ctx, msgs)
		return
	}

	if err != nil && fetchCtx.Err() == nil {
		c.logger.Warn(fmt.Sprintf("Failed to fetch messages for subject %s: %s", c.sub.Subject, err))
		sleep(ctx, c.cfg.RetryDelay)
	}
}

func (c consumer) forward(ctx context.Context, msgs []*broker.Msg) {
	var (
		pending []*broker.Msg
		decoded []protomfx.Message
	)
	for _, m := range msgs {
		var msg protomfx.Message
		if err := msg.Unmarshal(m.Data); err != nil {
			c.logger.Warn(fmt.Sprintf("Failed to decode message from subject %s, dropping it: %s", m.Subject, err))
			c.settle(m.Term())
			continue
		}
		pending = append(pending, m)
		decoded = append(decoded, msg)
	}

	if len(pending) == 0 {
		return
	}

	err := c.svc.Forward(ctx, decoded)
	switch {
	case err == nil:
		for _, m := range pending {
			c.settle(m.Ack())
		}
	case undeliverable(err) && len(pending) > 1:
		for _, m := range pending {
			c.forward(ctx, []*broker.Msg{m})
		}
	case undeliverable(err):
		c.logger.Warn(fmt.Sprintf("Failed to forward message from subject %s, dropping it: %s", pending[0].Subject, err))
		c.settle(pending[0].Term())
	default:
		for _, m := range pending {
			c.settle(m.NakWithDelay(c.cfg.RetryDelay))
		}
	}
}

func undeliverable(err error) bool {
	return errors.Contains(err, ErrEncode) || errors.Contains(err, ErrUnknownThing) || errors.Contains(err, ErrMessageTooLarge)
}

func (c consumer) settle(err error) {
	if err != nil {
		c.logger.Warn(fmt.Sprintf("Failed to acknowledge message: %s", err))
	}
}

func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}
