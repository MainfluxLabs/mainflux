// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package events

import (
	"context"

	forwarder "github.com/MainfluxLabs/mainflux/kafka-forwarder"
	"github.com/MainfluxLabs/mainflux/pkg/events"
)

type eventHandler struct {
	svc forwarder.Service
}

// NewEventHandler returns new event store handler.
func NewEventHandler(svc forwarder.Service) events.EventHandler {
	return &eventHandler{svc: svc}
}

func (h *eventHandler) Handle(ctx context.Context, event events.Event) error {
	switch e := event.Action.(type) {
	case events.ThingGroupAndProfileUpdated:
		h.svc.RemoveThing(ctx, e.ID)
	case events.ThingRemoved:
		h.svc.RemoveThing(ctx, e.ID)
	case events.GroupRemoved:
		h.svc.RemoveGroup(ctx, e.ID, e.ThingIDs)
	}
	return nil
}
