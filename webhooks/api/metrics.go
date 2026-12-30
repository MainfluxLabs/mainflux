// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

//go:build !test
// +build !test

package api

import (
	"context"
	"time"

	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"

	"github.com/MainfluxLabs/mainflux/webhooks"
	"github.com/go-kit/kit/metrics"
)

var _ webhooks.Service = (*metricsMiddleware)(nil)

type metricsMiddleware struct {
	counter metrics.Counter
	latency metrics.Histogram
	svc     webhooks.Service
}

// MetricsMiddleware instruments core service by tracking request count and
// latency.
func MetricsMiddleware(svc webhooks.Service, counter metrics.Counter, latency metrics.Histogram) webhooks.Service {
	return &metricsMiddleware{
		counter: counter,
		latency: latency,
		svc:     svc,
	}
}

func (ms *metricsMiddleware) CreateWebhooks(ctx context.Context, token, thingID string, webhooks ...webhooks.Webhook) (response []webhooks.Webhook, err error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "create_webhooks").Add(1)
		ms.latency.With("method", "create_webhooks").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.CreateWebhooks(ctx, token, thingID, webhooks...)
}

func (ms *metricsMiddleware) ListWebhooksByGroup(ctx context.Context, token, groupID string, pm webhooks.PageMetadata) (webhooks.WebhooksPage, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "list_webhooks_by_group").Add(1)
		ms.latency.With("method", "list_webhooks_by_group").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ListWebhooksByGroup(ctx, token, groupID, pm)
}

func (ms *metricsMiddleware) ListWebhooksByThing(ctx context.Context, token, thingID string, pm webhooks.PageMetadata) (webhooks.WebhooksPage, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "list_webhooks_by_thing").Add(1)
		ms.latency.With("method", "list_webhooks_by_thing").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ListWebhooksByThing(ctx, token, thingID, pm)
}

func (ms *metricsMiddleware) ViewWebhook(ctx context.Context, token, id string) (webhooks.Webhook, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "view_webhook").Add(1)
		ms.latency.With("method", "view_webhook").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ViewWebhook(ctx, token, id)
}

func (ms *metricsMiddleware) UpdateWebhook(ctx context.Context, token string, webhook webhooks.Webhook) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "update_webhook").Add(1)
		ms.latency.With("method", "update_webhook").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.UpdateWebhook(ctx, token, webhook)
}

func (ms *metricsMiddleware) UpdateWebhooksGroup(ctx context.Context, thingID, groupID string) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "update_webhooks_group").Add(1)
		ms.latency.With("method", "update_webhooks_group").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.UpdateWebhooksGroup(ctx, thingID, groupID)
}

func (ms *metricsMiddleware) RemoveWebhooks(ctx context.Context, token string, id ...string) ([]webhooks.Webhook, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "remove_webhooks").Add(1)
		ms.latency.With("method", "remove_webhooks").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.RemoveWebhooks(ctx, token, id...)
}

func (ms *metricsMiddleware) RemoveWebhooksByThing(ctx context.Context, thingID string) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "remove_webhooks_by_thing").Add(1)
		ms.latency.With("method", "remove_webhooks_by_thing").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.RemoveWebhooksByThing(ctx, thingID)
}

func (ms *metricsMiddleware) RemoveWebhooksByGroup(ctx context.Context, groupID string) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "remove_webhooks_by_group").Add(1)
		ms.latency.With("method", "remove_webhooks_by_group").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.RemoveWebhooksByGroup(ctx, groupID)
}

func (ms *metricsMiddleware) ConsumeWebhook(subject string, webhook protomfx.Webhook) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "consume_webhook").Add(1)
		ms.latency.With("method", "consume_webhook").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ConsumeWebhook(subject, webhook)
}
