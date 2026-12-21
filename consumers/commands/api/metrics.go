// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

//go:build !test
// +build !test

package api

import (
	"context"
	"time"

	"github.com/MainfluxLabs/mainflux/consumers/commands"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	"github.com/go-kit/kit/metrics"
)

var _ commands.Service = (*metricsMiddleware)(nil)

type metricsMiddleware struct {
	counter metrics.Counter
	latency metrics.Histogram
	svc     commands.Service
}

// MetricsMiddleware instruments core service by tracking request count and
// latency.
func MetricsMiddleware(svc commands.Service, counter metrics.Counter, latency metrics.Histogram) commands.Service {
	return &metricsMiddleware{
		counter: counter,
		latency: latency,
		svc:     svc,
	}
}

func (ms *metricsMiddleware) ListCommandsByThing(ctx context.Context, token, thingID string, pm commands.PageMetadata) (commands.CommandsPage, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "list_commands_by_thing").Add(1)
		ms.latency.With("method", "list_commands_by_thing").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ListCommandsByThing(ctx, token, thingID, pm)
}

func (ms *metricsMiddleware) ListCommandsByGroup(ctx context.Context, token, groupID string, pm commands.PageMetadata) (commands.CommandsPage, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "list_commands_by_group").Add(1)
		ms.latency.With("method", "list_commands_by_group").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ListCommandsByGroup(ctx, token, groupID, pm)
}

func (ms *metricsMiddleware) RemoveThingCommands(ctx context.Context, token, thingID string, pm commands.PageMetadata) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "remove_thing_commands").Add(1)
		ms.latency.With("method", "remove_thing_commands").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.RemoveThingCommands(ctx, token, thingID, pm)
}

func (ms *metricsMiddleware) RemoveGroupCommands(ctx context.Context, token, groupID string, pm commands.PageMetadata) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "remove_group_commands").Add(1)
		ms.latency.With("method", "remove_group_commands").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.RemoveGroupCommands(ctx, token, groupID, pm)
}

func (ms *metricsMiddleware) RemoveCommandsByThing(ctx context.Context, thingID string) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "remove_commands_by_thing").Add(1)
		ms.latency.With("method", "remove_commands_by_thing").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.RemoveCommandsByThing(ctx, thingID)
}

func (ms *metricsMiddleware) RemoveCommandsByGroup(ctx context.Context, groupID string, thingIDs []string) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "remove_commands_by_group").Add(1)
		ms.latency.With("method", "remove_commands_by_group").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.RemoveCommandsByGroup(ctx, groupID, thingIDs)
}

func (ms *metricsMiddleware) ConsumeCommand(subject string, cmd protomfx.Command) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "consume_command").Add(1)
		ms.latency.With("method", "consume_command").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ConsumeCommand(subject, cmd)
}
