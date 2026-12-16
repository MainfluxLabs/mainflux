// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

// Package ws contains the domain concept definitions needed to support
// Mainflux ws adapter service functionality

package ws

import (
	"context"

	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/messaging"
	"github.com/MainfluxLabs/mainflux/pkg/messaging/nats"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
)

// Service specifies web socket service API.
type Service interface {
	// Publish publishes the message sent by the thing identified by the key.
	Publish(ctx context.Context, key domain.ThingKey, msg protomfx.Message) error

	// Subscribe subscribes the client to the thing's own messages with the specified subtopic.
	Subscribe(ctx context.Context, key domain.ThingKey, subtopic string, client *Client) error

	// Unsubscribe removes the client's subscription to the thing's own messages with the specified subtopic.
	Unsubscribe(ctx context.Context, key domain.ThingKey, subtopic string, client *Client) error

	// SendCommandToThing publishes a command to the specified thing, authorized by user token.
	SendCommandToThing(ctx context.Context, token, recipientID string, cmd protomfx.Command) error

	// SendCommandToThingByKey publishes a command to the specified thing, authorized by thing key (M2M).
	SendCommandToThingByKey(ctx context.Context, key domain.ThingKey, recipientID string, cmd protomfx.Command) error

	// SendCommandToGroup publishes a command to the specified group, authorized by user token.
	SendCommandToGroup(ctx context.Context, token, groupID string, cmd protomfx.Command) error

	// SendCommandToGroupByKey publishes a command to the specified group, authorized by thing key (M2M).
	SendCommandToGroupByKey(ctx context.Context, key domain.ThingKey, groupID string, cmd protomfx.Command) error
}

// PubSub specifies the minimal publish/subscribe capability the WS adapter needs.
type PubSub interface {
	messaging.CommandPublisher
	messaging.MessageDispatcher
	messaging.Subscriber
}

var _ Service = (*adapterService)(nil)

type adapterService struct {
	things domain.ThingsClient
	auth   domain.AuthClient
	pubsub PubSub
}

// New instantiates the WS adapter implementation
func New(things domain.ThingsClient, auth domain.AuthClient, pubsub PubSub) Service {
	return &adapterService{
		things: things,
		auth:   auth,
		pubsub: pubsub,
	}
}

func (svc *adapterService) Publish(ctx context.Context, key domain.ThingKey, msg protomfx.Message) error {
	pc, err := svc.things.GetPubConfigByKey(ctx, domain.ThingKey{Value: key.Value, Type: key.Type})
	if err != nil {
		return err
	}

	if len(msg.Records) == 0 || len(msg.Records[0].Payload) == 0 {
		return messaging.ErrPublishMessage
	}

	if err := messaging.FormatMessage(pc, &msg); err != nil {
		return err
	}

	return svc.pubsub.Dispatch(msg, pc.ProfileConfig)
}

func (svc *adapterService) Subscribe(ctx context.Context, key domain.ThingKey, subtopic string, c *Client) error {
	thingID, err := svc.things.Identify(ctx, domain.ThingKey{Value: key.Value, Type: key.Type})
	if err != nil {
		return err
	}

	return svc.pubsub.Subscribe(c.ID(), nats.GetMessagesSubject(thingID, subtopic), c)
}

func (svc *adapterService) Unsubscribe(ctx context.Context, key domain.ThingKey, subtopic string, c *Client) error {
	thingID, err := svc.things.Identify(ctx, domain.ThingKey{Value: key.Value, Type: key.Type})
	if err != nil {
		return err
	}

	return svc.pubsub.Unsubscribe(c.ID(), nats.GetMessagesSubject(thingID, subtopic))
}

func (svc *adapterService) SendCommandToThing(ctx context.Context, token, recipientID string, cmd protomfx.Command) error {
	identity, err := svc.auth.Identify(ctx, token)
	if err != nil {
		return err
	}

	if err := svc.things.CanUserAccessThing(ctx, domain.UserAccessReq{Token: token, ID: recipientID, Action: domain.GroupEditor}); err != nil {
		return err
	}

	cmd.UserId = identity.ID
	cmd.RecipientId = recipientID
	return svc.pubsub.PublishCommand(nats.GetThingCommandsSubject(recipientID, cmd.Subtopic), cmd)
}

func (svc *adapterService) SendCommandToThingByKey(ctx context.Context, key domain.ThingKey, recipientID string, cmd protomfx.Command) error {
	thingID, err := svc.things.Identify(ctx, domain.ThingKey{Value: key.Value, Type: key.Type})
	if err != nil {
		return err
	}

	if err := svc.things.CanThingCommand(ctx, domain.ThingCommandReq{ThingID: thingID, RecipientID: recipientID}); err != nil {
		return err
	}

	cmd.ThingId = thingID
	cmd.RecipientId = recipientID
	return svc.pubsub.PublishCommand(nats.GetThingCommandsSubject(recipientID, cmd.Subtopic), cmd)
}

func (svc *adapterService) SendCommandToGroup(ctx context.Context, token, groupID string, cmd protomfx.Command) error {
	identity, err := svc.auth.Identify(ctx, token)
	if err != nil {
		return err
	}

	if err := svc.things.CanUserAccessGroup(ctx, domain.UserAccessReq{Token: token, ID: groupID, Action: domain.GroupEditor}); err != nil {
		return err
	}

	cmd.UserId = identity.ID
	return svc.pubsub.PublishCommand(nats.GetGroupCommandsSubject(groupID, cmd.Subtopic), cmd)
}

func (svc *adapterService) SendCommandToGroupByKey(ctx context.Context, key domain.ThingKey, groupID string, cmd protomfx.Command) error {
	thingID, err := svc.things.Identify(ctx, domain.ThingKey{Value: key.Value, Type: key.Type})
	if err != nil {
		return err
	}

	if err := svc.things.CanThingGroupCommand(ctx, domain.ThingGroupCommandReq{ThingID: thingID, GroupID: groupID}); err != nil {
		return err
	}

	cmd.ThingId = thingID
	return svc.pubsub.PublishCommand(nats.GetGroupCommandsSubject(groupID, cmd.Subtopic), cmd)
}
