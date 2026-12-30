// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package events

import (
	"context"

	"github.com/MainfluxLabs/mainflux/pkg/events"
	"github.com/MainfluxLabs/mainflux/uiconfigs"
)

type eventHandler struct {
	svc uiconfigs.Service
}

// NewEventHandler returns new event store handler.
func NewEventHandler(svc uiconfigs.Service) events.EventHandler {
	return &eventHandler{svc: svc}
}

func (h *eventHandler) Handle(ctx context.Context, event events.Event) error {
	switch e := event.Action.(type) {
	case events.ThingRemoved:
		return h.svc.RemoveThingConfig(ctx, e.ID)
	case events.ThingGroupAndProfileUpdated:
		// The envelope holds the previous group; a profile-only change keeps it unchanged.
		if e.GroupID == event.GroupID {
			return nil
		}
		return h.svc.UpdateThingConfigGroup(ctx, e.ID, e.GroupID)
	case events.OrgRemoved:
		return h.svc.RemoveOrgConfig(ctx, e.ID)
	case events.GroupRemoved:
		if err := h.svc.RemoveGroupConfig(ctx, e.ID); err != nil {
			return err
		}
		return h.svc.RemoveThingConfigByGroup(ctx, e.ID)
	}
	return nil
}
