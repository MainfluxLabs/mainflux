// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package postgres_test

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/MainfluxLabs/mainflux/consumers/commands"
	"github.com/MainfluxLabs/mainflux/consumers/commands/postgres"
	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	protocol = "http"
	subtopic = "engine"
)

var (
	idProvider = uuid.New()
	payload    = []byte(`{"command":"reboot"}`)
)

func newID(t *testing.T) string {
	t.Helper()

	id, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("generating id failed: %s", err))

	return id
}

func newCommand(t *testing.T, recipientType, recipientID, senderID string, created int64) commands.Command {
	t.Helper()

	senderType := commands.SenderSystem
	if senderID != "" {
		senderType = commands.SenderThing
	}

	return commands.Command{
		ID:            newID(t),
		RecipientType: recipientType,
		RecipientID:   recipientID,
		SenderType:    senderType,
		SenderID:      senderID,
		Subtopic:      subtopic,
		Protocol:      protocol,
		Payload:       payload,
		Created:       created,
		Status:        commands.StatusSent,
	}
}

func TestSaveCommand(t *testing.T) {
	repo := postgres.NewCommandRepository(dbutil.NewDatabase(db))

	thingID := newID(t)
	senderID := newID(t)

	cases := []struct {
		desc string
		cmd  commands.Command
		err  error
	}{
		{
			desc: "save command sent by thing",
			cmd:  newCommand(t, commands.RecipientThing, thingID, senderID, 1),
			err:  nil,
		},
		{
			desc: "save command sent by system",
			cmd:  newCommand(t, commands.RecipientThing, thingID, "", 2),
			err:  nil,
		},
		{
			desc: "save command without payload",
			cmd: func() commands.Command {
				cmd := newCommand(t, commands.RecipientGroup, newID(t), senderID, 3)
				cmd.Payload = nil
				return cmd
			}(),
			err: nil,
		},
		{
			desc: "save command with long subtopic",
			cmd: func() commands.Command {
				cmd := newCommand(t, commands.RecipientThing, thingID, senderID, 6)
				cmd.Subtopic = strings.Repeat("a", 300)
				return cmd
			}(),
			err: nil,
		},
		{
			desc: "save command with invalid recipient id",
			cmd:  newCommand(t, commands.RecipientThing, "invalid", senderID, 4),
			err:  dbutil.ErrMalformedEntity,
		},
		{
			desc: "save command with invalid sender id",
			cmd:  newCommand(t, commands.RecipientThing, thingID, "invalid", 5),
			err:  dbutil.ErrMalformedEntity,
		},
	}

	for _, tc := range cases {
		err := repo.Save(context.Background(), tc.cmd)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err))
	}
}

func TestSaveRedeliveredCommand(t *testing.T) {
	repo := postgres.NewCommandRepository(dbutil.NewDatabase(db))

	thingID := newID(t)
	cmd := newCommand(t, commands.RecipientThing, thingID, newID(t), 1)
	err := repo.Save(context.Background(), cmd)
	require.Nil(t, err, fmt.Sprintf("saving command failed: %s", err))

	redelivered := cmd
	redelivered.ID = newID(t)
	err = repo.Save(context.Background(), redelivered)
	assert.Nil(t, err, fmt.Sprintf("saving redelivered command: expected no error got %s", err))

	page, err := repo.RetrieveByRecipient(context.Background(), commands.RecipientThing, thingID, commands.PageMetadata{Limit: 10})
	require.Nil(t, err, fmt.Sprintf("retrieving commands failed: %s", err))
	assert.Equal(t, uint64(1), page.Total, "redelivered command must be stored once")
	assert.Equal(t, []commands.Command{cmd}, page.Commands, "expected the first delivery to be kept")
}

func TestRetrieveCommandsByRecipient(t *testing.T) {
	repo := postgres.NewCommandRepository(dbutil.NewDatabase(db))

	thingID := newID(t)
	groupID := newID(t)
	senderID := newID(t)

	n := 10
	var thingCmds []commands.Command
	for i := range n {
		cmd := newCommand(t, commands.RecipientThing, thingID, senderID, int64(i+1))
		err := repo.Save(context.Background(), cmd)
		require.Nil(t, err, fmt.Sprintf("saving command failed: %s", err))
		thingCmds = append(thingCmds, cmd)
	}

	systemCmd := newCommand(t, commands.RecipientThing, thingID, "", int64(n+1))
	systemCmd.Protocol = "certs"
	systemCmd.Subtopic = "cert"
	err := repo.Save(context.Background(), systemCmd)
	require.Nil(t, err, fmt.Sprintf("saving command failed: %s", err))

	// Same ID as the thing, so the recipient type alone must keep the two apart.
	groupCmd := newCommand(t, commands.RecipientGroup, thingID, senderID, int64(n+2))
	err = repo.Save(context.Background(), groupCmd)
	require.Nil(t, err, fmt.Sprintf("saving command failed: %s", err))

	otherGroupCmd := newCommand(t, commands.RecipientGroup, groupID, senderID, int64(n+3))
	err = repo.Save(context.Background(), otherGroupCmd)
	require.Nil(t, err, fmt.Sprintf("saving command failed: %s", err))

	// Commands sent at the same time must still page in a stable order, by ID.
	tiedThingID := newID(t)
	var tiedCmds []commands.Command
	for i := range 2 {
		cmd := newCommand(t, commands.RecipientThing, tiedThingID, senderID, 1)
		cmd.Payload = []byte(fmt.Sprintf(`{"command":"reboot","attempt":%d}`, i))
		err := repo.Save(context.Background(), cmd)
		require.Nil(t, err, fmt.Sprintf("saving command failed: %s", err))
		tiedCmds = append(tiedCmds, cmd)
	}
	sort.Slice(tiedCmds, func(i, j int) bool { return tiedCmds[i].ID < tiedCmds[j].ID })

	cases := []struct {
		desc          string
		recipientType string
		recipientID   string
		pm            commands.PageMetadata
		commands      []commands.Command
		total         uint64
	}{
		{
			desc:          "retrieve commands by thing newest first",
			recipientType: commands.RecipientThing,
			recipientID:   thingID,
			pm:            commands.PageMetadata{Limit: 3},
			commands:      []commands.Command{systemCmd, thingCmds[9], thingCmds[8]},
			total:         uint64(n + 1),
		},
		{
			desc:          "retrieve commands by thing oldest first with offset",
			recipientType: commands.RecipientThing,
			recipientID:   thingID,
			pm:            commands.PageMetadata{Offset: 2, Limit: 2, Dir: "asc"},
			commands:      []commands.Command{thingCmds[2], thingCmds[3]},
			total:         uint64(n + 1),
		},
		{
			desc:          "retrieve commands by thing filtered by protocol",
			recipientType: commands.RecipientThing,
			recipientID:   thingID,
			pm:            commands.PageMetadata{Limit: 10, Protocol: "certs"},
			commands:      []commands.Command{systemCmd},
			total:         1,
		},
		{
			desc:          "retrieve commands by thing filtered by sender",
			recipientType: commands.RecipientThing,
			recipientID:   thingID,
			pm:            commands.PageMetadata{Limit: 1, SenderID: senderID},
			commands:      []commands.Command{thingCmds[9]},
			total:         uint64(n),
		},
		{
			desc:          "retrieve commands by thing filtered by subtopic",
			recipientType: commands.RecipientThing,
			recipientID:   thingID,
			pm:            commands.PageMetadata{Limit: 10, Subtopic: "cert"},
			commands:      []commands.Command{systemCmd},
			total:         1,
		},
		{
			desc:          "retrieve commands by thing filtered by sender type",
			recipientType: commands.RecipientThing,
			recipientID:   thingID,
			pm:            commands.PageMetadata{Limit: 1, SenderType: commands.SenderThing},
			commands:      []commands.Command{thingCmds[9]},
			total:         uint64(n),
		},
		{
			desc:          "retrieve commands by thing filtered by time range",
			recipientType: commands.RecipientThing,
			recipientID:   thingID,
			pm:            commands.PageMetadata{Limit: 10, From: 3, To: 5},
			commands:      []commands.Command{thingCmds[3], thingCmds[2]},
			total:         2,
		},
		{
			desc:          "retrieve commands sent at the same time oldest first",
			recipientType: commands.RecipientThing,
			recipientID:   tiedThingID,
			pm:            commands.PageMetadata{Limit: 10, Dir: "asc"},
			commands:      []commands.Command{tiedCmds[0], tiedCmds[1]},
			total:         2,
		},
		{
			desc:          "retrieve commands sent at the same time newest first",
			recipientType: commands.RecipientThing,
			recipientID:   tiedThingID,
			pm:            commands.PageMetadata{Limit: 10},
			commands:      []commands.Command{tiedCmds[1], tiedCmds[0]},
			total:         2,
		},
		{
			desc:          "retrieve commands by group",
			recipientType: commands.RecipientGroup,
			recipientID:   thingID,
			pm:            commands.PageMetadata{Limit: 10},
			commands:      []commands.Command{groupCmd},
			total:         1,
		},
		{
			desc:          "retrieve commands by group without commands",
			recipientType: commands.RecipientGroup,
			recipientID:   newID(t),
			pm:            commands.PageMetadata{Limit: 10},
			commands:      nil,
			total:         0,
		},
	}

	for _, tc := range cases {
		page, err := repo.RetrieveByRecipient(context.Background(), tc.recipientType, tc.recipientID, tc.pm)
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error: %s", tc.desc, err))
		assert.Equal(t, tc.total, page.Total, fmt.Sprintf("%s: expected total %d got %d", tc.desc, tc.total, page.Total))
		assert.Equal(t, tc.commands, page.Commands, fmt.Sprintf("%s: expected %v got %v", tc.desc, tc.commands, page.Commands))
	}
}

func TestRemoveCommands(t *testing.T) {
	repo := postgres.NewCommandRepository(dbutil.NewDatabase(db))

	cases := []struct {
		desc      string
		pm        commands.PageMetadata
		remaining uint64
	}{
		{
			desc:      "remove commands by recipient",
			remaining: 0,
		},
		{
			desc:      "remove commands filtered by protocol",
			pm:        commands.PageMetadata{Protocol: "certs"},
			remaining: 3,
		},
		{
			desc:      "remove commands filtered by subtopic",
			pm:        commands.PageMetadata{Subtopic: "cert"},
			remaining: 3,
		},
		{
			desc:      "remove commands filtered by time range",
			pm:        commands.PageMetadata{From: 2, To: 4},
			remaining: 2,
		},
	}

	for _, tc := range cases {
		thingID := newID(t)
		groupID := newID(t)
		for i := range 3 {
			err := repo.Save(context.Background(), newCommand(t, commands.RecipientThing, thingID, "", int64(i+1)))
			require.Nil(t, err, fmt.Sprintf("%s: saving command failed: %s", tc.desc, err))
		}
		certsCmd := newCommand(t, commands.RecipientThing, thingID, "", 4)
		certsCmd.Protocol = "certs"
		certsCmd.Subtopic = "cert"
		err := repo.Save(context.Background(), certsCmd)
		require.Nil(t, err, fmt.Sprintf("%s: saving command failed: %s", tc.desc, err))
		err = repo.Save(context.Background(), newCommand(t, commands.RecipientGroup, groupID, "", 5))
		require.Nil(t, err, fmt.Sprintf("%s: saving command failed: %s", tc.desc, err))

		err = repo.Remove(context.Background(), commands.RecipientThing, thingID, tc.pm)
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error: %s", tc.desc, err))

		page, err := repo.RetrieveByRecipient(context.Background(), commands.RecipientThing, thingID, commands.PageMetadata{})
		require.Nil(t, err, fmt.Sprintf("%s: retrieving commands failed: %s", tc.desc, err))
		assert.Equal(t, tc.remaining, page.Total, fmt.Sprintf("%s: expected %d remaining commands got %d", tc.desc, tc.remaining, page.Total))

		page, err = repo.RetrieveByRecipient(context.Background(), commands.RecipientGroup, groupID, commands.PageMetadata{})
		require.Nil(t, err, fmt.Sprintf("%s: retrieving commands failed: %s", tc.desc, err))
		assert.Equal(t, uint64(1), page.Total, fmt.Sprintf("%s: expected group command to remain", tc.desc))
	}
}

func TestRemoveCommandsByGroup(t *testing.T) {
	repo := postgres.NewCommandRepository(dbutil.NewDatabase(db))

	groupID := newID(t)
	otherGroupID := newID(t)
	thingIDs := []string{newID(t), newID(t)}
	otherThingID := newID(t)
	emptyGroupID := newID(t)

	saved := []commands.Command{
		newCommand(t, commands.RecipientGroup, groupID, "", 1),
		newCommand(t, commands.RecipientGroup, otherGroupID, "", 2),
		newCommand(t, commands.RecipientThing, thingIDs[0], "", 3),
		newCommand(t, commands.RecipientThing, thingIDs[1], "", 4),
		newCommand(t, commands.RecipientThing, otherThingID, thingIDs[0], 5),
		newCommand(t, commands.RecipientGroup, emptyGroupID, "", 6),
	}
	for _, cmd := range saved {
		err := repo.Save(context.Background(), cmd)
		require.Nil(t, err, fmt.Sprintf("saving command failed: %s", err))
	}

	err := repo.RemoveByGroup(context.Background(), groupID, thingIDs)
	assert.Nil(t, err, fmt.Sprintf("remove commands by group: unexpected error: %s", err))

	err = repo.RemoveByGroup(context.Background(), emptyGroupID, nil)
	assert.Nil(t, err, fmt.Sprintf("remove commands by group without things: unexpected error: %s", err))

	cases := []struct {
		desc          string
		recipientType string
		recipientID   string
		remaining     uint64
	}{
		{
			desc:          "commands sent to the removed group",
			recipientType: commands.RecipientGroup,
			recipientID:   groupID,
			remaining:     0,
		},
		{
			desc:          "commands sent to the first thing of the removed group",
			recipientType: commands.RecipientThing,
			recipientID:   thingIDs[0],
			remaining:     0,
		},
		{
			desc:          "commands sent to the second thing of the removed group",
			recipientType: commands.RecipientThing,
			recipientID:   thingIDs[1],
			remaining:     0,
		},
		{
			desc:          "commands sent to the removed group without things",
			recipientType: commands.RecipientGroup,
			recipientID:   emptyGroupID,
			remaining:     0,
		},
		{
			desc:          "commands sent to another group",
			recipientType: commands.RecipientGroup,
			recipientID:   otherGroupID,
			remaining:     1,
		},
		{
			desc:          "commands sent by a thing of the removed group to another thing",
			recipientType: commands.RecipientThing,
			recipientID:   otherThingID,
			remaining:     1,
		},
	}

	for _, tc := range cases {
		page, err := repo.RetrieveByRecipient(context.Background(), tc.recipientType, tc.recipientID, commands.PageMetadata{})
		require.Nil(t, err, fmt.Sprintf("%s: retrieving commands failed: %s", tc.desc, err))
		assert.Equal(t, tc.remaining, page.Total, fmt.Sprintf("%s: expected %d remaining commands got %d", tc.desc, tc.remaining, page.Total))
	}
}
