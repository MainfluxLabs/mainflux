// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package events_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/MainfluxLabs/mainflux/consumers/commands"
	cmdevents "github.com/MainfluxLabs/mainflux/consumers/commands/events"
	cmdmocks "github.com/MainfluxLabs/mainflux/consumers/commands/mocks"
	"github.com/MainfluxLabs/mainflux/pkg/events"
	"github.com/MainfluxLabs/mainflux/pkg/messaging/nats"
	"github.com/MainfluxLabs/mainflux/pkg/mocks"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	thingID      = "5384fb1c-d0ae-4cbe-be52-c54223150fe0"
	otherThingID = "6384fb1c-d0ae-4cbe-be52-c54223150fe1"
	groupID      = "574106f7-030e-4881-8ab0-151195c29f94"
)

func TestHandle(t *testing.T) {
	cases := []struct {
		desc            string
		action          events.EventAction
		thingCount      uint64
		otherThingCount uint64
		groupCount      uint64
	}{
		{
			desc:            "handle thing removed",
			action:          events.ThingRemoved{ID: thingID},
			thingCount:      0,
			otherThingCount: 1,
			groupCount:      1,
		},
		{
			desc:            "handle group removed",
			action:          events.GroupRemoved{ID: groupID, ThingIDs: []string{thingID}},
			thingCount:      0,
			otherThingCount: 1,
			groupCount:      0,
		},
		{
			desc:            "handle unrelated event",
			action:          events.ThingCreated{ID: thingID, GroupID: groupID},
			thingCount:      1,
			otherThingCount: 1,
			groupCount:      1,
		},
	}

	for _, tc := range cases {
		repo := cmdmocks.NewCommandRepository()
		svc := commands.New(mocks.NewThingsService(nil, nil, nil), repo, uuid.NewMock())
		handler := cmdevents.NewEventHandler(svc)

		consume(t, svc, nats.GetThingCommandsSubject(thingID, ""), 1)
		consume(t, svc, nats.GetThingCommandsSubject(otherThingID, ""), 2)
		consume(t, svc, nats.GetGroupCommandsSubject(groupID, ""), 3)

		err := handler.Handle(context.Background(), events.Event{Action: tc.action})
		require.Nil(t, err, fmt.Sprintf("%s: handling event failed: %s", tc.desc, err))

		thingCount := count(t, repo, commands.RecipientThing, thingID)
		assert.Equal(t, tc.thingCount, thingCount, fmt.Sprintf("%s: expected %d thing commands got %d", tc.desc, tc.thingCount, thingCount))
		otherThingCount := count(t, repo, commands.RecipientThing, otherThingID)
		assert.Equal(t, tc.otherThingCount, otherThingCount, fmt.Sprintf("%s: expected %d other thing commands got %d", tc.desc, tc.otherThingCount, otherThingCount))
		groupCount := count(t, repo, commands.RecipientGroup, groupID)
		assert.Equal(t, tc.groupCount, groupCount, fmt.Sprintf("%s: expected %d group commands got %d", tc.desc, tc.groupCount, groupCount))
	}
}

func consume(t *testing.T, svc commands.Service, subject string, created int64) {
	t.Helper()

	err := svc.ConsumeCommand(subject, protomfx.Command{Created: created})
	require.Nil(t, err, fmt.Sprintf("consuming command failed: %s", err))
}

func count(t *testing.T, repo commands.CommandRepository, recipientType, recipientID string) uint64 {
	t.Helper()

	page, err := repo.RetrieveByRecipient(context.Background(), recipientType, recipientID, commands.PageMetadata{})
	require.Nil(t, err, fmt.Sprintf("retrieving commands failed: %s", err))

	return page.Total
}
