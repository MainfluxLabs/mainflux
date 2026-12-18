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

type Subscriber interface {
	Fetch(ctx context.Context, batch int) ([]*broker.Msg, error)
}

type consumer struct {
	sub    Subscriber
	svc    Service
	cfg    ConsumerConfig
	logger logger.Logger
}

func Consume(ctx context.Context, sub Subscriber, svc Service, cfg ConsumerConfig, logger logger.Logger) {
	c := consumer{sub: sub, svc: svc, cfg: cfg, logger: logger}
	for ctx.Err() == nil {
		c.fetch(ctx)
	}
}

func (c consumer) fetch(ctx context.Context) {
	fetchCtx, cancel := context.WithTimeout(ctx, c.cfg.BatchTimeout)
	defer cancel()

	msgs, err := c.sub.Fetch(fetchCtx, c.cfg.BatchSize)
	if len(msgs) > 0 {
		c.forward(ctx, msgs)
		return
	}

	if err != nil && fetchCtx.Err() == nil {
		c.logger.Warn(fmt.Sprintf("Failed to fetch messages: %s", err))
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
			if err := m.Term(); err != nil {
				c.logger.Warn(fmt.Sprintf("Failed to acknowledge message: %s", err))
			}
			continue
		}
		pending = append(pending, m)
		decoded = append(decoded, msg)
	}

	if len(pending) == 0 {
		return
	}

	errs := c.svc.Forward(ctx, decoded)
	for i, m := range pending {
		var err error
		switch {
		case errs[i] == nil:
			err = m.Ack()
		case errors.Contains(errs[i], ErrEncode) || errors.Contains(errs[i], ErrUnknownThing) || errors.Contains(errs[i], ErrMessageTooLarge):
			c.logger.Warn(fmt.Sprintf("Failed to forward message from subject %s, dropping it: %s", m.Subject, errs[i]))
			err = m.Term()
		default:
			err = m.NakWithDelay(c.cfg.RetryDelay)
		}

		if err != nil {
			c.logger.Warn(fmt.Sprintf("Failed to acknowledge message: %s", err))
		}
	}
}

func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}
