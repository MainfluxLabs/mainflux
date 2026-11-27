// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package events

import (
	"context"

	"github.com/MainfluxLabs/mainflux/consumers/alarms"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/events"
)

type eventStore struct {
	alarms.Service
	things domain.ThingsClient
	pub    events.Publisher
}

// NewEventStoreMiddleware returns an alarms service that publishes an event
// for every successful state-changing operation.
func NewEventStoreMiddleware(svc alarms.Service, things domain.ThingsClient, pub events.Publisher) alarms.Service {
	return eventStore{
		Service: svc,
		things:  things,
		pub:     pub,
	}
}

func (es eventStore) UpdateAlarmStatus(ctx context.Context, token, id, status string) error {
	// The lookup error is ignored so that the update returns its own error.
	alarm, _ := es.Service.ViewAlarm(ctx, token, id)

	if err := es.Service.UpdateAlarmStatus(ctx, token, id, status); err != nil {
		return err
	}

	orgIDs := es.orgIDsByGroups(ctx, []alarms.Alarm{alarm})
	es.pub.Publish(ctx, events.Event{
		Action: events.AlarmStatusUpdated{
			ID:     id,
			Status: status,
		},
		GroupID: alarm.GroupID,
		OrgID:   orgIDs[alarm.GroupID],
	})

	return nil
}

func (es eventStore) RemoveAlarms(ctx context.Context, token string, ids ...string) ([]alarms.Alarm, error) {
	removed, err := es.Service.RemoveAlarms(ctx, token, ids...)
	if err != nil {
		return removed, err
	}

	orgIDs := es.orgIDsByGroups(ctx, removed)
	for _, alarm := range removed {
		es.pub.Publish(ctx, events.Event{
			Action:  events.AlarmRemoved{ID: alarm.ID},
			GroupID: alarm.GroupID,
			OrgID:   orgIDs[alarm.GroupID],
		})
	}

	return removed, nil
}

// orgIDsByGroups looks up the org of each distinct group once; a failed lookup only leaves the org out.
func (es eventStore) orgIDsByGroups(ctx context.Context, als []alarms.Alarm) map[string]string {
	orgIDs := make(map[string]string)
	for _, alarm := range als {
		if _, ok := orgIDs[alarm.GroupID]; ok {
			continue
		}

		group, err := es.things.GetGroup(ctx, alarm.GroupID)
		if err != nil {
			orgIDs[alarm.GroupID] = ""
			continue
		}
		orgIDs[alarm.GroupID] = group.OrgID
	}

	return orgIDs
}
