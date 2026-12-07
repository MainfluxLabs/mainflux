// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

// Package http contains the domain concept definitions needed to support
// Mainflux http adapter service functionality.
package http

import (
	"context"

	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/messaging"
	"github.com/MainfluxLabs/mainflux/pkg/messaging/nats"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
)

// Service specifies coap service API.
type Service interface {
	// Publish Message
	Publish(ctx context.Context, key domain.ThingKey, msg protomfx.Message) error
	// SendCommandToThing publishes a command to the specified thing.
	SendCommandToThing(ctx context.Context, token, recipientID string, cmd protomfx.Command) error
	// SendCommandToThingByKey publishes a command to the specified thing, authorized by thing key (M2M).
	SendCommandToThingByKey(ctx context.Context, key domain.ThingKey, recipientID string, cmd protomfx.Command) error
	// SendCommandToGroup publishes a command to things that belong to a specified group, authorized by user token.
	SendCommandToGroup(ctx context.Context, token, groupID string, cmd protomfx.Command) error
	// SendCommandToGroupByKey publishes a command to a group, authorized by thing key (M2M).
	SendCommandToGroupByKey(ctx context.Context, key domain.ThingKey, groupID string, cmd protomfx.Command) error
}

// Publisher specifies the minimal publishing capability the HTTP adapter needs.
type Publisher interface {
	messaging.CommandPublisher
	messaging.MessageDispatcher
}

var _ Service = (*adapterService)(nil)

type adapterService struct {
	publisher Publisher
	things    domain.ThingsClient
	auth      domain.AuthClient
}

// New instantiates the HTTP adapter implementation.
func New(publisher Publisher, things domain.ThingsClient, auth domain.AuthClient) Service {
	return &adapterService{
		publisher: publisher,
		things:    things,
		auth:      auth,
	}
}

func (as *adapterService) Publish(ctx context.Context, key domain.ThingKey, msg protomfx.Message) error {
	pc, err := as.things.GetPubConfigByKey(ctx, key)
	if err != nil {
		return err
	}

	if err := messaging.FormatMessage(pc, &msg); err != nil {
		return err
	}

	return as.publisher.Dispatch(msg, pc.ProfileConfig)
}

func (as *adapterService) SendCommandToThing(ctx context.Context, token, recipientID string, cmd protomfx.Command) error {
	identity, err := as.auth.Identify(ctx, token)
	if err != nil {
		return err
	}

	if err := as.things.CanUserAccessThing(ctx, domain.UserAccessReq{Token: token, ID: recipientID, Action: domain.GroupEditor}); err != nil {
		return err
	}

	cmd.UserId = identity.ID
	cmd.RecipientId = recipientID
	if err := as.publisher.PublishCommand(nats.GetThingCommandsSubject(recipientID, cmd.Subtopic), cmd); err != nil {
		return err
	}

	return nil
}

func (as *adapterService) SendCommandToGroup(ctx context.Context, token, groupID string, cmd protomfx.Command) error {
	identity, err := as.auth.Identify(ctx, token)
	if err != nil {
		return err
	}

	if err := as.things.CanUserAccessGroup(ctx, domain.UserAccessReq{Token: token, ID: groupID, Action: domain.GroupEditor}); err != nil {
		return err
	}

	cmd.UserId = identity.ID

	if err := as.publisher.PublishCommand(nats.GetGroupCommandsSubject(groupID, cmd.Subtopic), cmd); err != nil {
		return err
	}

	return nil
}

func (as *adapterService) SendCommandToThingByKey(ctx context.Context, key domain.ThingKey, recipientID string, cmd protomfx.Command) error {
	thingID, err := as.things.Identify(ctx, key)
	if err != nil {
		return err
	}

	if err := as.things.CanThingCommand(ctx, domain.ThingCommandReq{ThingID: thingID, RecipientID: recipientID}); err != nil {
		return err
	}

	cmd.ThingId = thingID
	cmd.RecipientId = recipientID
	return as.publisher.PublishCommand(nats.GetThingCommandsSubject(recipientID, cmd.Subtopic), cmd)
}

func (as *adapterService) SendCommandToGroupByKey(ctx context.Context, key domain.ThingKey, groupID string, cmd protomfx.Command) error {
	thingID, err := as.things.Identify(ctx, key)
	if err != nil {
		return err
	}

	if err := as.things.CanThingGroupCommand(ctx, domain.ThingGroupCommandReq{ThingID: thingID, GroupID: groupID}); err != nil {
		return err
	}

	cmd.ThingId = thingID
	return as.publisher.PublishCommand(nats.GetGroupCommandsSubject(groupID, cmd.Subtopic), cmd)
}
