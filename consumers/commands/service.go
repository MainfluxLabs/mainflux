// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"context"

	"github.com/MainfluxLabs/mainflux/consumers"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/pkg/messaging/nats"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
)

// ErrInvalidSubject indicates a consumed command whose subject is not a thing or group commands subject.
var ErrInvalidSubject = errors.New("invalid commands subject")

// Service specifies an API that must be fulfilled by the domain service
// implementation, and all of its decorators (e.g. logging & metrics).
// All methods that accept a token parameter use it to identify and authorize
// the user performing the operation.
type Service interface {
	// ListCommandsByThing retrieves a page of commands sent to the given thing.
	ListCommandsByThing(ctx context.Context, token, thingID string, pm PageMetadata) (CommandsPage, error)

	// ListCommandsByGroup retrieves a page of commands sent to the given group.
	ListCommandsByGroup(ctx context.Context, token, groupID string, pm PageMetadata) (CommandsPage, error)

	// RemoveThingCommands removes the commands sent to the given thing that match the page metadata filters.
	RemoveThingCommands(ctx context.Context, token, thingID string, pm PageMetadata) error

	// RemoveGroupCommands removes the commands sent to the given group that match the page metadata filters.
	RemoveGroupCommands(ctx context.Context, token, groupID string, pm PageMetadata) error

	// RemoveCommandsByThing removes all commands sent to the given thing.
	RemoveCommandsByThing(ctx context.Context, thingID string) error

	// RemoveCommandsByGroup removes all commands sent to the given group and to the given things of the group.
	RemoveCommandsByGroup(ctx context.Context, groupID string, thingIDs []string) error

	consumers.CommandConsumer
}

type commandsService struct {
	things     domain.ThingsClient
	commands   CommandRepository
	idProvider uuid.IDProvider
}

var _ Service = (*commandsService)(nil)

// New instantiates the commands service implementation.
func New(things domain.ThingsClient, commands CommandRepository, idp uuid.IDProvider) Service {
	return &commandsService{
		things:     things,
		commands:   commands,
		idProvider: idp,
	}
}

func (cs *commandsService) ListCommandsByThing(ctx context.Context, token, thingID string, pm PageMetadata) (CommandsPage, error) {
	ar := domain.UserAccessReq{
		Token:  token,
		ID:     thingID,
		Action: domain.GroupViewer,
	}
	if err := cs.things.CanUserAccessThing(ctx, ar); err != nil {
		return CommandsPage{}, err
	}

	return cs.commands.RetrieveByRecipient(ctx, RecipientThing, thingID, pm)
}

func (cs *commandsService) ListCommandsByGroup(ctx context.Context, token, groupID string, pm PageMetadata) (CommandsPage, error) {
	ar := domain.UserAccessReq{
		Token:  token,
		ID:     groupID,
		Action: domain.GroupViewer,
	}
	if err := cs.things.CanUserAccessGroup(ctx, ar); err != nil {
		return CommandsPage{}, err
	}

	return cs.commands.RetrieveByRecipient(ctx, RecipientGroup, groupID, pm)
}

func (cs *commandsService) RemoveThingCommands(ctx context.Context, token, thingID string, pm PageMetadata) error {
	ar := domain.UserAccessReq{
		Token:  token,
		ID:     thingID,
		Action: domain.GroupAdmin,
	}
	if err := cs.things.CanUserAccessThing(ctx, ar); err != nil {
		return err
	}

	return cs.commands.Remove(ctx, RecipientThing, thingID, pm)
}

func (cs *commandsService) RemoveGroupCommands(ctx context.Context, token, groupID string, pm PageMetadata) error {
	ar := domain.UserAccessReq{
		Token:  token,
		ID:     groupID,
		Action: domain.GroupAdmin,
	}
	if err := cs.things.CanUserAccessGroup(ctx, ar); err != nil {
		return err
	}

	return cs.commands.Remove(ctx, RecipientGroup, groupID, pm)
}

func (cs *commandsService) RemoveCommandsByThing(ctx context.Context, thingID string) error {
	return cs.commands.Remove(ctx, RecipientThing, thingID, PageMetadata{})
}

func (cs *commandsService) RemoveCommandsByGroup(ctx context.Context, groupID string, thingIDs []string) error {
	return cs.commands.RemoveByGroup(ctx, groupID, thingIDs)
}

func (cs *commandsService) ConsumeCommand(subject string, cmd protomfx.Command) error {
	thingID, groupID, ok := nats.ParseCommandsSubject(subject)
	if !ok {
		return errors.Wrap(ErrInvalidSubject, errors.New(subject))
	}

	id, err := cs.idProvider.ID()
	if err != nil {
		return err
	}

	c := Command{
		ID:            id,
		RecipientType: RecipientThing,
		RecipientID:   thingID,
		SenderType:    SenderSystem,
		Subtopic:      cmd.Subtopic,
		Protocol:      cmd.Protocol,
		Payload:       cmd.Payload,
		Created:       cmd.Created,
		Status:        StatusSent,
	}

	if groupID != "" {
		c.RecipientType = RecipientGroup
		c.RecipientID = groupID
	}

	// Certs command payloads hold thing credentials, so they are not stored.
	if cmd.Protocol == "certs" {
		c.Payload = nil
	}

	switch {
	case cmd.UserId != "":
		c.SenderType = SenderUser
		c.SenderID = cmd.UserId
	case cmd.ThingId != "":
		c.SenderType = SenderThing
		c.SenderID = cmd.ThingId
	}

	return cs.commands.Save(context.Background(), c)
}
