// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

//go:build !test

package api

import (
	"context"
	"time"

	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/readers"
	"github.com/go-kit/kit/metrics"
)

var _ readers.Service = (*metricsMiddleware)(nil)

type metricsMiddleware struct {
	counter metrics.Counter
	latency metrics.Histogram
	svc     readers.Service
}

// MetricsMiddleware instruments core service by tracking request count and latency.
func MetricsMiddleware(svc readers.Service, counter metrics.Counter, latency metrics.Histogram) readers.Service {
	return &metricsMiddleware{
		counter: counter,
		latency: latency,
		svc:     svc,
	}
}

func (mm *metricsMiddleware) ListJSONMessages(ctx context.Context, token string, key domain.ThingKey, rpm readers.JSONPageMetadata) (readers.JSONMessagesPage, error) {
	defer func(begin time.Time) {
		mm.counter.With("method", "list_json_messages").Add(1)
		mm.latency.With("method", "list_json_messages").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return mm.svc.ListJSONMessages(ctx, token, key, rpm)
}

func (mm *metricsMiddleware) ListSenMLMessages(ctx context.Context, token string, key domain.ThingKey, rpm readers.SenMLPageMetadata) (readers.SenMLMessagesPage, error) {
	defer func(begin time.Time) {
		mm.counter.With("method", "list_senml_messages").Add(1)
		mm.latency.With("method", "list_senml_messages").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return mm.svc.ListSenMLMessages(ctx, token, key, rpm)
}

func (mm *metricsMiddleware) SearchJSONMessages(ctx context.Context, token string, rpms []readers.JSONPageMetadata) []readers.JSONSearchResult {
	defer func(begin time.Time) {
		mm.counter.With("method", "search_json_messages").Add(1)
		mm.latency.With("method", "search_json_messages").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return mm.svc.SearchJSONMessages(ctx, token, rpms)
}

func (mm *metricsMiddleware) SearchSenMLMessages(ctx context.Context, token string, rpms []readers.SenMLPageMetadata) []readers.SenMLSearchResult {
	defer func(begin time.Time) {
		mm.counter.With("method", "search_senml_messages").Add(1)
		mm.latency.With("method", "search_senml_messages").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return mm.svc.SearchSenMLMessages(ctx, token, rpms)
}

func (mm *metricsMiddleware) Backup(ctx context.Context, token string) (readers.Backup, error) {
	defer func(begin time.Time) {
		mm.counter.With("method", "backup").Add(1)
		mm.latency.With("method", "backup").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return mm.svc.Backup(ctx, token)
}

func (mm *metricsMiddleware) Restore(ctx context.Context, token string, backup readers.Backup) error {
	defer func(begin time.Time) {
		mm.counter.With("method", "restore").Add(1)
		mm.latency.With("method", "restore").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return mm.svc.Restore(ctx, token, backup)
}

func (mm *metricsMiddleware) ViewMessageStatsByGroup(ctx context.Context, token, groupID string, q readers.MessageStatsQuery) ([]readers.MessageStat, error) {
	defer func(begin time.Time) {
		mm.counter.With("method", "view_message_stats_by_group").Add(1)
		mm.latency.With("method", "view_message_stats_by_group").Observe(
			time.Since(begin).Seconds(),
		)
	}(time.Now())

	return mm.svc.ViewMessageStatsByGroup(ctx, token, groupID, q)
}

func (mm *metricsMiddleware) ViewMessageStatsByOrg(ctx context.Context, token, orgID string, q readers.MessageStatsQuery) ([]readers.MessageStat, error) {
	defer func(begin time.Time) {
		mm.counter.With("method", "view_message_stats_by_org").Add(1)
		mm.latency.With("method", "view_message_stats_by_org").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return mm.svc.ViewMessageStatsByOrg(ctx, token, orgID, q)
}

func (mm *metricsMiddleware) ExportJSONMessages(ctx context.Context, token string, rpm readers.JSONPageMetadata) (readers.JSONMessagesPage, error) {
	defer func(begin time.Time) {
		mm.counter.With("method", "export_json_messages").Add(1)
		mm.latency.With("method", "export_json_messages").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return mm.svc.ExportJSONMessages(ctx, token, rpm)
}

func (mm *metricsMiddleware) ExportSenMLMessages(ctx context.Context, token string, rpm readers.SenMLPageMetadata) (readers.SenMLMessagesPage, error) {
	defer func(begin time.Time) {
		mm.counter.With("method", "export_senml_messages").Add(1)
		mm.latency.With("method", "export_senml_messages").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return mm.svc.ExportSenMLMessages(ctx, token, rpm)
}

func (mm *metricsMiddleware) DeleteJSONMessages(ctx context.Context, token string, rpm readers.JSONPageMetadata) error {
	defer func(begin time.Time) {
		mm.counter.With("method", "delete_json_messages").Add(1)
		mm.latency.With("method", "delete_json_messages").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return mm.svc.DeleteJSONMessages(ctx, token, rpm)
}

func (mm *metricsMiddleware) DeleteSenMLMessages(ctx context.Context, token string, rpm readers.SenMLPageMetadata) error {
	defer func(begin time.Time) {
		mm.counter.With("method", "delete_senml_messages").Add(1)
		mm.latency.With("method", "delete_senml_messages").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return mm.svc.DeleteSenMLMessages(ctx, token, rpm)
}

func (mm *metricsMiddleware) DeleteAllJSONMessages(ctx context.Context, token string, rpm readers.JSONPageMetadata) error {
	defer func(begin time.Time) {
		mm.counter.With("method", "delete_all_json_messages").Add(1)
		mm.latency.With("method", "delete_all_json_messages").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return mm.svc.DeleteAllJSONMessages(ctx, token, rpm)
}

func (mm *metricsMiddleware) DeleteAllSenMLMessages(ctx context.Context, token string, rpm readers.SenMLPageMetadata) error {
	defer func(begin time.Time) {
		mm.counter.With("method", "delete_all_senml_messages").Add(1)
		mm.latency.With("method", "delete_all_senml_messages").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return mm.svc.DeleteAllSenMLMessages(ctx, token, rpm)
}

func (mm *metricsMiddleware) RemoveMessagesByThing(ctx context.Context, thingID string) error {
	defer func(begin time.Time) {
		mm.counter.With("method", "remove_messages_by_thing").Add(1)
		mm.latency.With("method", "remove_messages_by_thing").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return mm.svc.RemoveMessagesByThing(ctx, thingID)
}
