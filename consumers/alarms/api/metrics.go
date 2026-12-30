package api

import (
	"context"
	"time"

	"github.com/MainfluxLabs/mainflux/consumers/alarms"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	"github.com/go-kit/kit/metrics"
)

var _ alarms.Service = (*metricsMiddleware)(nil)

type metricsMiddleware struct {
	counter metrics.Counter
	latency metrics.Histogram
	svc     alarms.Service
}

// MetricsMiddleware instruments core service by tracking request count and latency.
func MetricsMiddleware(svc alarms.Service, counter metrics.Counter, latency metrics.Histogram) alarms.Service {
	return &metricsMiddleware{
		counter: counter,
		latency: latency,
		svc:     svc,
	}
}

func (ms *metricsMiddleware) ListAlarmsByGroup(ctx context.Context, token, groupID string, pm alarms.PageMetadata) (alarms.AlarmsPage, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "list_alarms_by_group").Add(1)
		ms.latency.With("method", "list_alarms_by_group").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ListAlarmsByGroup(ctx, token, groupID, pm)
}

func (ms *metricsMiddleware) ListAlarmsByThing(ctx context.Context, token, thingID string, pm alarms.PageMetadata) (alarms.AlarmsPage, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "list_alarms_by_thing").Add(1)
		ms.latency.With("method", "list_alarms_by_thing").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ListAlarmsByThing(ctx, token, thingID, pm)
}

func (ms *metricsMiddleware) ListAlarmsByOrg(ctx context.Context, token, orgID string, pm alarms.PageMetadata) (alarms.AlarmsPage, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "list_alarms_by_org").Add(1)
		ms.latency.With("method", "list_alarms_by_org").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ListAlarmsByOrg(ctx, token, orgID, pm)
}

func (ms *metricsMiddleware) ViewAlarmStatsByGroup(ctx context.Context, token, groupID string) ([]alarms.AlarmStat, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "view_alarm_stats_by_group").Add(1)
		ms.latency.With("method", "view_alarm_stats_by_group").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ViewAlarmStatsByGroup(ctx, token, groupID)
}

func (ms *metricsMiddleware) ViewAlarmStatsByOrg(ctx context.Context, token, orgID string) ([]alarms.AlarmStat, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "view_alarm_stats_by_org").Add(1)
		ms.latency.With("method", "view_alarm_stats_by_org").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ViewAlarmStatsByOrg(ctx, token, orgID)
}

func (ms *metricsMiddleware) ViewAlarm(ctx context.Context, token, id string) (alarms.Alarm, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "view_alarm").Add(1)
		ms.latency.With("method", "view_alarm").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ViewAlarm(ctx, token, id)
}

func (ms *metricsMiddleware) UpdateAlarmStatus(ctx context.Context, token, id, status string) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "update_alarm_status").Add(1)
		ms.latency.With("method", "update_alarm_status").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.UpdateAlarmStatus(ctx, token, id, status)
}

func (ms *metricsMiddleware) UpdateAlarmsGroup(ctx context.Context, thingID, groupID string) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "update_alarms_group").Add(1)
		ms.latency.With("method", "update_alarms_group").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.UpdateAlarmsGroup(ctx, thingID, groupID)
}

func (ms *metricsMiddleware) RemoveAlarms(ctx context.Context, token string, id ...string) ([]alarms.Alarm, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "remove_alarms").Add(1)
		ms.latency.With("method", "remove_alarms").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.RemoveAlarms(ctx, token, id...)
}

func (ms *metricsMiddleware) RemoveAlarmsByThing(ctx context.Context, thingID string) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "remove_alarms_by_thing").Add(1)
		ms.latency.With("method", "remove_alarms_by_thing").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.RemoveAlarmsByThing(ctx, thingID)
}

func (ms *metricsMiddleware) RemoveAlarmsByGroup(ctx context.Context, groupID string) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "remove_alarms_by_group").Add(1)
		ms.latency.With("method", "remove_alarms_by_group").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.RemoveAlarmsByGroup(ctx, groupID)
}

func (ms *metricsMiddleware) ExportAlarmsByThing(ctx context.Context, token, thingID string, pm alarms.PageMetadata) (alarms.AlarmsPage, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "export_alarms_by_thing").Add(1)
		ms.latency.With("method", "export_alarms_by_thing").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ExportAlarmsByThing(ctx, token, thingID, pm)
}

func (ms *metricsMiddleware) ConsumeAlarm(subject string, alarm protomfx.Alarm) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "consume_alarm").Add(1)
		ms.latency.With("method", "consume_alarm").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ConsumeAlarm(subject, alarm)
}
