// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package events

import (
	"context"
	"io"

	"github.com/MainfluxLabs/mainflux/filestore"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/events"
)

type eventStore struct {
	filestore.Service
	things domain.ThingsClient
	pub    events.Publisher
}

// NewEventStoreMiddleware returns a filestore service that publishes an event
// for every successful state-changing operation.
func NewEventStoreMiddleware(svc filestore.Service, things domain.ThingsClient, pub events.Publisher) filestore.Service {
	return eventStore{
		Service: svc,
		things:  things,
		pub:     pub,
	}
}

func (es eventStore) SaveFile(ctx context.Context, file io.Reader, key string, fi filestore.FileInfo) error {
	if err := es.Service.SaveFile(ctx, file, key, fi); err != nil {
		return err
	}

	thingID, groupID, orgID := es.thingScope(ctx, key)
	es.pub.Publish(ctx, events.Event{
		Action: events.ThingFileCreated{
			ThingID:  thingID,
			Name:     fi.Name,
			Class:    fi.Class,
			Format:   fi.Format,
			Metadata: fi.Metadata,
		},
		GroupID: groupID,
		OrgID:   orgID,
	})

	return nil
}

func (es eventStore) UpdateFile(ctx context.Context, key string, fi filestore.FileInfo) error {
	if err := es.Service.UpdateFile(ctx, key, fi); err != nil {
		return err
	}

	thingID, groupID, orgID := es.thingScope(ctx, key)
	es.pub.Publish(ctx, events.Event{
		Action: events.ThingFileUpdated{
			ThingID:  thingID,
			Name:     fi.Name,
			Class:    fi.Class,
			Format:   fi.Format,
			Metadata: fi.Metadata,
		},
		GroupID: groupID,
		OrgID:   orgID,
	})

	return nil
}

func (es eventStore) RemoveFile(ctx context.Context, key string, fi filestore.FileInfo) error {
	if err := es.Service.RemoveFile(ctx, key, fi); err != nil {
		return err
	}

	thingID, groupID, orgID := es.thingScope(ctx, key)
	es.pub.Publish(ctx, events.Event{
		Action: events.ThingFileRemoved{
			ThingID: thingID,
			Name:    fi.Name,
			Class:   fi.Class,
			Format:  fi.Format,
		},
		GroupID: groupID,
		OrgID:   orgID,
	})

	return nil
}

func (es eventStore) SaveGroupFile(ctx context.Context, file io.Reader, token, groupID string, fi filestore.FileInfo) error {
	if err := es.Service.SaveGroupFile(ctx, file, token, groupID, fi); err != nil {
		return err
	}

	es.pub.Publish(ctx, events.Event{
		Action: events.GroupFileCreated{
			Name:     fi.Name,
			Class:    fi.Class,
			Format:   fi.Format,
			Metadata: fi.Metadata,
		},
		GroupID: groupID,
		OrgID:   es.orgIDByGroup(ctx, groupID),
	})

	return nil
}

func (es eventStore) UpdateGroupFile(ctx context.Context, token, groupID string, fi filestore.FileInfo) error {
	if err := es.Service.UpdateGroupFile(ctx, token, groupID, fi); err != nil {
		return err
	}

	es.pub.Publish(ctx, events.Event{
		Action: events.GroupFileUpdated{
			Name:     fi.Name,
			Class:    fi.Class,
			Format:   fi.Format,
			Metadata: fi.Metadata,
		},
		GroupID: groupID,
		OrgID:   es.orgIDByGroup(ctx, groupID),
	})

	return nil
}

func (es eventStore) RemoveGroupFile(ctx context.Context, token, groupID string, fi filestore.FileInfo) error {
	if err := es.Service.RemoveGroupFile(ctx, token, groupID, fi); err != nil {
		return err
	}

	es.pub.Publish(ctx, events.Event{
		Action: events.GroupFileRemoved{
			Name:   fi.Name,
			Class:  fi.Class,
			Format: fi.Format,
		},
		GroupID: groupID,
		OrgID:   es.orgIDByGroup(ctx, groupID),
	})

	return nil
}

// thingScope identifies the thing by its key and looks up its group and org; a failed lookup only leaves them out.
func (es eventStore) thingScope(ctx context.Context, key string) (thingID, groupID, orgID string) {
	thingID, err := es.things.Identify(ctx, domain.ThingKey{Type: domain.KeyTypeInternal, Value: key})
	if err != nil {
		return "", "", ""
	}

	groupID, err = es.things.GetGroupIDByThing(ctx, thingID)
	if err != nil {
		return thingID, "", ""
	}

	return thingID, groupID, es.orgIDByGroup(ctx, groupID)
}

// orgIDByGroup looks up the group's org; a failed lookup only leaves the org out.
func (es eventStore) orgIDByGroup(ctx context.Context, groupID string) string {
	group, err := es.things.GetGroup(ctx, groupID)
	if err != nil {
		return ""
	}

	return group.OrgID
}
