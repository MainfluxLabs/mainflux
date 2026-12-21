// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package commands_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/MainfluxLabs/mainflux/consumers/commands"
	cmdmocks "github.com/MainfluxLabs/mainflux/consumers/commands/mocks"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/pkg/messaging/nats"
	"github.com/MainfluxLabs/mainflux/pkg/mocks"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	token        = "admin@example.com"
	wrongValue   = "wrong-value"
	thingID      = "5384fb1c-d0ae-4cbe-be52-c54223150fe0"
	otherThingID = "6384fb1c-d0ae-4cbe-be52-c54223150fe1"
	senderID     = "7384fb1c-d0ae-4cbe-be52-c54223150fe3"
	userID       = "8384fb1c-d0ae-4cbe-be52-c54223150fe4"
	groupID      = "574106f7-030e-4881-8ab0-151195c29f94"
	otherGroupID = "674106f7-030e-4881-8ab0-151195c29f95"
	subtopic     = "engine"
	protocol     = "http"
)

var payload = []byte(`{"command":"reboot"}`)

func newService() commands.Service {
	svc, _ := newServiceWithRepo()
	return svc
}

func newServiceWithRepo() (commands.Service, commands.CommandRepository) {
	things := map[string]domain.Thing{token: {ID: thingID, GroupID: groupID}}
	groups := map[string]domain.Group{token: {ID: groupID}}
	tc := mocks.NewThingsService(nil, things, groups)
	repo := cmdmocks.NewCommandRepository()

	return commands.New(tc, repo, uuid.NewMock()), repo
}

func count(t *testing.T, repo commands.CommandRepository, recipientType, recipientID string) uint64 {
	t.Helper()

	page, err := repo.RetrieveByRecipient(context.Background(), recipientType, recipientID, commands.PageMetadata{})
	require.Nil(t, err, fmt.Sprintf("retrieving commands failed: %s", err))

	return page.Total
}

func consume(t *testing.T, svc commands.Service, subject string, cmd protomfx.Command) {
	t.Helper()

	err := svc.ConsumeCommand(subject, cmd)
	require.Nil(t, err, fmt.Sprintf("consuming command failed: %s", err))
}

func TestConsumeCommand(t *testing.T) {
	svc := newService()

	cases := []struct {
		desc     string
		subject  string
		cmd      protomfx.Command
		groupCmd bool
		command  commands.Command
		err      error
	}{
		{
			desc:    "consume thing command sent by thing",
			subject: nats.GetThingCommandsSubject(thingID, ""),
			cmd:     protomfx.Command{ThingId: senderID, RecipientId: thingID, Protocol: protocol, Payload: payload, Created: 1},
			command: commands.Command{
				RecipientType: commands.RecipientThing,
				RecipientID:   thingID,
				SenderType:    commands.SenderThing,
				SenderID:      senderID,
				Protocol:      protocol,
				Payload:       payload,
				Created:       1,
				Status:        commands.StatusSent,
			},
		},
		{
			desc:    "consume thing command sent by user",
			subject: nats.GetThingCommandsSubject(thingID, ""),
			cmd:     protomfx.Command{UserId: userID, RecipientId: thingID, Protocol: protocol, Payload: payload, Created: 4},
			command: commands.Command{
				RecipientType: commands.RecipientThing,
				RecipientID:   thingID,
				SenderType:    commands.SenderUser,
				SenderID:      userID,
				Protocol:      protocol,
				Payload:       payload,
				Created:       4,
				Status:        commands.StatusSent,
			},
		},
		{
			desc:     "consume group command sent by user",
			subject:  nats.GetGroupCommandsSubject(groupID, ""),
			cmd:      protomfx.Command{UserId: userID, Protocol: protocol, Payload: payload, Created: 5},
			groupCmd: true,
			command: commands.Command{
				RecipientType: commands.RecipientGroup,
				RecipientID:   groupID,
				SenderType:    commands.SenderUser,
				SenderID:      userID,
				Protocol:      protocol,
				Payload:       payload,
				Created:       5,
				Status:        commands.StatusSent,
			},
		},
		{
			desc:    "consume thing command with subtopic sent by system",
			subject: nats.GetThingCommandsSubject(thingID, subtopic),
			cmd:     protomfx.Command{RecipientId: thingID, Subtopic: subtopic, Protocol: "shadows", Payload: payload, Created: 2},
			command: commands.Command{
				RecipientType: commands.RecipientThing,
				RecipientID:   thingID,
				SenderType:    commands.SenderSystem,
				Subtopic:      subtopic,
				Protocol:      "shadows",
				Payload:       payload,
				Created:       2,
				Status:        commands.StatusSent,
			},
		},
		{
			desc:    "consume thing command sent by certs without its payload",
			subject: nats.GetThingCommandsSubject(thingID, subtopic),
			cmd:     protomfx.Command{RecipientId: thingID, Subtopic: subtopic, Protocol: "certs", Payload: payload, Created: 6},
			command: commands.Command{
				RecipientType: commands.RecipientThing,
				RecipientID:   thingID,
				SenderType:    commands.SenderSystem,
				Subtopic:      subtopic,
				Protocol:      "certs",
				Created:       6,
				Status:        commands.StatusSent,
			},
		},
		{
			desc:     "consume group command sent by thing",
			subject:  nats.GetGroupCommandsSubject(groupID, subtopic),
			cmd:      protomfx.Command{ThingId: senderID, Subtopic: subtopic, Protocol: protocol, Payload: payload, Created: 3},
			groupCmd: true,
			command: commands.Command{
				RecipientType: commands.RecipientGroup,
				RecipientID:   groupID,
				SenderType:    commands.SenderThing,
				SenderID:      senderID,
				Subtopic:      subtopic,
				Protocol:      protocol,
				Payload:       payload,
				Created:       3,
				Status:        commands.StatusSent,
			},
		},
		{
			desc:    "consume command from messages subject",
			subject: nats.GetMessagesSubject(thingID, ""),
			cmd:     protomfx.Command{ThingId: senderID, Protocol: protocol, Payload: payload},
			err:     commands.ErrInvalidSubject,
		},
	}

	for _, tc := range cases {
		err := svc.ConsumeCommand(tc.subject, tc.cmd)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err))
		if tc.err != nil {
			continue
		}

		list := svc.ListCommandsByThing
		if tc.groupCmd {
			list = svc.ListCommandsByGroup
		}
		page, err := list(context.Background(), token, tc.command.RecipientID, commands.PageMetadata{From: tc.command.Created, To: tc.command.Created + 1})
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error listing commands: %s", tc.desc, err))
		require.Len(t, page.Commands, 1, fmt.Sprintf("%s: expected one stored command", tc.desc))

		stored := page.Commands[0]
		assert.NotEmpty(t, stored.ID, fmt.Sprintf("%s: expected command id", tc.desc))
		tc.command.ID = stored.ID
		assert.Equal(t, tc.command, stored, fmt.Sprintf("%s: expected %v got %v", tc.desc, tc.command, stored))
	}
}

func TestListCommandsByThing(t *testing.T) {
	svc := newService()

	n := uint64(5)
	for i := range n {
		cmd := protomfx.Command{ThingId: senderID, Protocol: protocol, Payload: payload, Created: int64(i + 1)}
		consume(t, svc, nats.GetThingCommandsSubject(thingID, ""), cmd)
	}
	consume(t, svc, nats.GetThingCommandsSubject(thingID, ""), protomfx.Command{Protocol: "certs", Created: 10})
	consume(t, svc, nats.GetGroupCommandsSubject(groupID, ""), protomfx.Command{ThingId: senderID, Created: 11})

	cases := []struct {
		desc  string
		token string
		id    string
		pm    commands.PageMetadata
		size  int
		total uint64
		err   error
	}{
		{
			desc:  "list commands by thing",
			token: token,
			id:    thingID,
			pm:    commands.PageMetadata{Limit: 10},
			size:  6,
			total: 6,
		},
		{
			desc:  "list commands by thing with limit and offset",
			token: token,
			id:    thingID,
			pm:    commands.PageMetadata{Offset: 1, Limit: 2},
			size:  2,
			total: 6,
		},
		{
			desc:  "list commands by thing filtered by protocol",
			token: token,
			id:    thingID,
			pm:    commands.PageMetadata{Limit: 10, Protocol: "certs"},
			size:  1,
			total: 1,
		},
		{
			desc:  "list commands by thing filtered by sender",
			token: token,
			id:    thingID,
			pm:    commands.PageMetadata{Limit: 10, SenderID: senderID},
			size:  int(n),
			total: n,
		},
		{
			desc:  "list commands by thing filtered by time range",
			token: token,
			id:    thingID,
			pm:    commands.PageMetadata{Limit: 10, From: 2, To: 4},
			size:  2,
			total: 2,
		},
		{
			desc:  "list commands by thing with wrong credentials",
			token: wrongValue,
			id:    thingID,
			err:   errors.ErrAuthentication,
		},
		{
			desc:  "list commands by thing the user cannot access",
			token: token,
			id:    otherThingID,
			err:   errors.ErrAuthorization,
		},
	}

	for _, tc := range cases {
		page, err := svc.ListCommandsByThing(context.Background(), tc.token, tc.id, tc.pm)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err))
		assert.Len(t, page.Commands, tc.size, fmt.Sprintf("%s: expected %d commands got %d", tc.desc, tc.size, len(page.Commands)))
		assert.Equal(t, tc.total, page.Total, fmt.Sprintf("%s: expected total %d got %d", tc.desc, tc.total, page.Total))
	}
}

func TestListCommandsByGroup(t *testing.T) {
	svc := newService()

	consume(t, svc, nats.GetGroupCommandsSubject(groupID, ""), protomfx.Command{ThingId: senderID, Created: 1})
	consume(t, svc, nats.GetGroupCommandsSubject(groupID, subtopic), protomfx.Command{ThingId: senderID, Created: 2})
	consume(t, svc, nats.GetThingCommandsSubject(thingID, ""), protomfx.Command{ThingId: senderID, Created: 3})

	cases := []struct {
		desc  string
		token string
		id    string
		size  int
		total uint64
		err   error
	}{
		{
			desc:  "list commands by group",
			token: token,
			id:    groupID,
			size:  2,
			total: 2,
		},
		{
			desc:  "list commands by group with wrong credentials",
			token: wrongValue,
			id:    groupID,
			err:   errors.ErrAuthentication,
		},
		{
			desc:  "list commands by group the user cannot access",
			token: token,
			id:    otherGroupID,
			err:   errors.ErrAuthorization,
		},
	}

	for _, tc := range cases {
		page, err := svc.ListCommandsByGroup(context.Background(), tc.token, tc.id, commands.PageMetadata{Limit: 10})
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err))
		assert.Len(t, page.Commands, tc.size, fmt.Sprintf("%s: expected %d commands got %d", tc.desc, tc.size, len(page.Commands)))
		assert.Equal(t, tc.total, page.Total, fmt.Sprintf("%s: expected total %d got %d", tc.desc, tc.total, page.Total))
	}
}

func TestRemoveThingCommands(t *testing.T) {
	cases := []struct {
		desc      string
		token     string
		id        string
		pm        commands.PageMetadata
		remaining uint64
		err       error
	}{
		{
			desc:      "remove thing commands",
			token:     token,
			id:        thingID,
			remaining: 0,
		},
		{
			desc:      "remove thing commands filtered by protocol",
			token:     token,
			id:        thingID,
			pm:        commands.PageMetadata{Protocol: "certs"},
			remaining: 3,
		},
		{
			desc:      "remove thing commands filtered by subtopic",
			token:     token,
			id:        thingID,
			pm:        commands.PageMetadata{Subtopic: subtopic},
			remaining: 3,
		},
		{
			desc:      "remove thing commands filtered by time range",
			token:     token,
			id:        thingID,
			pm:        commands.PageMetadata{From: 2, To: 4},
			remaining: 2,
		},
		{
			desc:      "remove thing commands with wrong credentials",
			token:     wrongValue,
			id:        thingID,
			remaining: 4,
			err:       errors.ErrAuthentication,
		},
		{
			desc:      "remove thing commands the user cannot access",
			token:     token,
			id:        otherThingID,
			remaining: 4,
			err:       errors.ErrAuthorization,
		},
	}

	for _, tc := range cases {
		svc, repo := newServiceWithRepo()
		for i := range 3 {
			cmd := protomfx.Command{ThingId: senderID, Protocol: protocol, Payload: payload, Created: int64(i + 1)}
			consume(t, svc, nats.GetThingCommandsSubject(thingID, ""), cmd)
		}
		consume(t, svc, nats.GetThingCommandsSubject(thingID, subtopic), protomfx.Command{Subtopic: subtopic, Protocol: "certs", Created: 4})
		consume(t, svc, nats.GetGroupCommandsSubject(groupID, ""), protomfx.Command{ThingId: senderID, Created: 5})

		err := svc.RemoveThingCommands(context.Background(), tc.token, tc.id, tc.pm)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err))

		remaining := count(t, repo, commands.RecipientThing, thingID)
		assert.Equal(t, tc.remaining, remaining, fmt.Sprintf("%s: expected %d remaining commands got %d", tc.desc, tc.remaining, remaining))
		groupRemaining := count(t, repo, commands.RecipientGroup, groupID)
		assert.Equal(t, uint64(1), groupRemaining, fmt.Sprintf("%s: expected group command to remain", tc.desc))
	}
}

func TestRemoveGroupCommands(t *testing.T) {
	cases := []struct {
		desc      string
		token     string
		id        string
		pm        commands.PageMetadata
		remaining uint64
		err       error
	}{
		{
			desc:      "remove group commands",
			token:     token,
			id:        groupID,
			remaining: 0,
		},
		{
			desc:      "remove group commands filtered by time range",
			token:     token,
			id:        groupID,
			pm:        commands.PageMetadata{From: 2},
			remaining: 1,
		},
		{
			desc:      "remove group commands with wrong credentials",
			token:     wrongValue,
			id:        groupID,
			remaining: 2,
			err:       errors.ErrAuthentication,
		},
		{
			desc:      "remove group commands the user cannot access",
			token:     token,
			id:        otherGroupID,
			remaining: 2,
			err:       errors.ErrAuthorization,
		},
	}

	for _, tc := range cases {
		svc, repo := newServiceWithRepo()
		consume(t, svc, nats.GetGroupCommandsSubject(groupID, ""), protomfx.Command{ThingId: senderID, Created: 1})
		consume(t, svc, nats.GetGroupCommandsSubject(groupID, subtopic), protomfx.Command{ThingId: senderID, Created: 2})
		consume(t, svc, nats.GetThingCommandsSubject(thingID, ""), protomfx.Command{ThingId: senderID, Created: 3})

		err := svc.RemoveGroupCommands(context.Background(), tc.token, tc.id, tc.pm)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err))

		remaining := count(t, repo, commands.RecipientGroup, groupID)
		assert.Equal(t, tc.remaining, remaining, fmt.Sprintf("%s: expected %d remaining commands got %d", tc.desc, tc.remaining, remaining))
		thingRemaining := count(t, repo, commands.RecipientThing, thingID)
		assert.Equal(t, uint64(1), thingRemaining, fmt.Sprintf("%s: expected thing command to remain", tc.desc))
	}
}

func TestRemoveCommandsByThing(t *testing.T) {
	svc, repo := newServiceWithRepo()
	consume(t, svc, nats.GetThingCommandsSubject(thingID, ""), protomfx.Command{ThingId: senderID, Created: 1})
	consume(t, svc, nats.GetThingCommandsSubject(thingID, subtopic), protomfx.Command{Subtopic: subtopic, Created: 2})
	consume(t, svc, nats.GetThingCommandsSubject(otherThingID, ""), protomfx.Command{ThingId: thingID, Created: 3})
	consume(t, svc, nats.GetGroupCommandsSubject(groupID, ""), protomfx.Command{ThingId: thingID, Created: 4})

	err := svc.RemoveCommandsByThing(context.Background(), thingID)
	require.Nil(t, err, fmt.Sprintf("removing commands by thing failed: %s", err))

	assert.Equal(t, uint64(0), count(t, repo, commands.RecipientThing, thingID), "expected commands sent to the thing to be removed")
	assert.Equal(t, uint64(1), count(t, repo, commands.RecipientThing, otherThingID), "expected commands sent by the thing to remain")
	assert.Equal(t, uint64(1), count(t, repo, commands.RecipientGroup, groupID), "expected group commands to remain")
}

func TestRemoveCommandsByGroup(t *testing.T) {
	svc, repo := newServiceWithRepo()
	consume(t, svc, nats.GetGroupCommandsSubject(groupID, ""), protomfx.Command{ThingId: senderID, Created: 1})
	consume(t, svc, nats.GetGroupCommandsSubject(otherGroupID, ""), protomfx.Command{ThingId: senderID, Created: 2})
	consume(t, svc, nats.GetThingCommandsSubject(thingID, ""), protomfx.Command{ThingId: senderID, Created: 3})
	consume(t, svc, nats.GetThingCommandsSubject(otherThingID, ""), protomfx.Command{ThingId: thingID, Created: 4})

	err := svc.RemoveCommandsByGroup(context.Background(), groupID, []string{thingID})
	require.Nil(t, err, fmt.Sprintf("removing commands by group failed: %s", err))

	assert.Equal(t, uint64(0), count(t, repo, commands.RecipientGroup, groupID), "expected commands sent to the group to be removed")
	assert.Equal(t, uint64(0), count(t, repo, commands.RecipientThing, thingID), "expected commands sent to the group's things to be removed")
	assert.Equal(t, uint64(1), count(t, repo, commands.RecipientGroup, otherGroupID), "expected commands of another group to remain")
	assert.Equal(t, uint64(1), count(t, repo, commands.RecipientThing, otherThingID), "expected commands of another thing to remain")
}
