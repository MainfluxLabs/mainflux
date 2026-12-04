// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package events

import (
	"context"

	"github.com/MainfluxLabs/mainflux/ota"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/events"
)

type eventStore struct {
	ota.Service
	things domain.ThingsClient
	pub    events.Publisher
}

// NewEventStoreMiddleware returns an OTA service that publishes an event
// for every successful state-changing operation.
func NewEventStoreMiddleware(svc ota.Service, things domain.ThingsClient, pub events.Publisher) ota.Service {
	return eventStore{
		Service: svc,
		things:  things,
		pub:     pub,
	}
}

func (es eventStore) CreateUpdate(ctx context.Context, token, groupID string, u ota.Update, thingIDs ...string) (ota.Update, error) {
	update, err := es.Service.CreateUpdate(ctx, token, groupID, u, thingIDs...)
	if err != nil {
		return update, err
	}

	es.pub.Publish(ctx, events.Event{
		Action: events.OTAUpdateCreated{
			ID:       update.ID,
			FileName: update.FileName,
			Version:  update.Version,
			ThingIDs: thingIDs,
		},
		GroupID: groupID,
		OrgID:   es.orgIDByGroup(ctx, groupID),
	})

	return update, nil
}

func (es eventStore) RetryFailed(ctx context.Context, token, updateID string) ([]string, error) {
	update, err := es.Service.ViewUpdate(ctx, token, updateID)
	if err != nil {
		return nil, err
	}

	retried, err := es.Service.RetryFailed(ctx, token, updateID)
	if err != nil {
		return retried, err
	}

	if len(retried) == 0 {
		return retried, nil
	}

	es.pub.Publish(ctx, events.Event{
		Action: events.OTAUpdateFailedRetried{
			ID:       updateID,
			ThingIDs: retried,
		},
		GroupID: update.GroupID,
		OrgID:   es.orgIDByGroup(ctx, update.GroupID),
	})

	return retried, nil
}

func (es eventStore) RemoveUpdate(ctx context.Context, token, id string) error {
	update, err := es.Service.ViewUpdate(ctx, token, id)
	if err != nil {
		return err
	}

	if err := es.Service.RemoveUpdate(ctx, token, id); err != nil {
		return err
	}

	es.pub.Publish(ctx, events.Event{
		Action:  events.OTAUpdateRemoved{ID: id},
		GroupID: update.GroupID,
		OrgID:   es.orgIDByGroup(ctx, update.GroupID),
	})

	return nil
}

// orgIDByGroup looks up the group's org; a failed lookup only leaves the org out.
func (es eventStore) orgIDByGroup(ctx context.Context, groupID string) string {
	group, err := es.things.GetGroup(ctx, groupID)
	if err != nil {
		return ""
	}

	return group.OrgID
}
