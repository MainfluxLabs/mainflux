// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package events

import (
	"context"

	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/events"
	"github.com/MainfluxLabs/mainflux/shadows"
)

type eventStore struct {
	shadows.Service
	things domain.ThingsClient
	pub    events.Publisher
}

// NewEventStoreMiddleware returns a shadows service that publishes an event
// for every successful state-changing operation.
func NewEventStoreMiddleware(svc shadows.Service, things domain.ThingsClient, pub events.Publisher) shadows.Service {
	return eventStore{
		Service: svc,
		things:  things,
		pub:     pub,
	}
}

func (es eventStore) UpdateDesiredState(ctx context.Context, token, thingID string, desired shadows.State) (shadows.Shadow, error) {
	shadow, err := es.Service.UpdateDesiredState(ctx, token, thingID, desired)
	if err != nil {
		return shadow, err
	}

	groupID, orgID := es.thingScope(ctx, thingID)
	es.pub.Publish(ctx, events.Event{
		Action: events.ShadowDesiredStateUpdated{
			ThingID: thingID,
			Desired: shadow.Desired,
		},
		GroupID: groupID,
		OrgID:   orgID,
	})

	return shadow, nil
}

func (es eventStore) RemoveShadow(ctx context.Context, token, thingID string) error {
	if err := es.Service.RemoveShadow(ctx, token, thingID); err != nil {
		return err
	}

	groupID, orgID := es.thingScope(ctx, thingID)
	es.pub.Publish(ctx, events.Event{
		Action:  events.ShadowRemoved{ThingID: thingID},
		GroupID: groupID,
		OrgID:   orgID,
	})

	return nil
}

// thingScope looks up the thing's group and org; a failed lookup only leaves them out.
func (es eventStore) thingScope(ctx context.Context, thingID string) (groupID, orgID string) {
	groupID, err := es.things.GetGroupIDByThing(ctx, thingID)
	if err != nil {
		return "", ""
	}

	group, err := es.things.GetGroup(ctx, groupID)
	if err != nil {
		return groupID, ""
	}

	return groupID, group.OrgID
}
