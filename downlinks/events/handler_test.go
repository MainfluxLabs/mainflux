// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package events_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/MainfluxLabs/mainflux/downlinks"
	dlevents "github.com/MainfluxLabs/mainflux/downlinks/events"
	"github.com/MainfluxLabs/mainflux/pkg/events"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	otherGroupID = "674106f7-030e-4881-8ab0-151195c29f95"
	profileID    = "774106f7-030e-4881-8ab0-151195c29f96"
)

func TestHandleThingGroupAndProfileUpdated(t *testing.T) {
	cases := []struct {
		desc       string
		newGroupID string
		size       int
	}{
		{
			desc:       "remove group after profile change in the same group",
			newGroupID: groupID,
			size:       0,
		},
		{
			desc:       "remove previous group after move to another group",
			newGroupID: otherGroupID,
			size:       1,
		},
	}

	for _, tc := range cases {
		env := newEnv(t)
		handler := dlevents.NewEventHandler(env.svc)
		env.createDownlink(t, user.Email, thingID, downlinkName)

		moved := events.Event{
			Action: events.ThingGroupAndProfileUpdated{
				ID:        thingID,
				ProfileID: profileID,
				GroupID:   tc.newGroupID,
			},
			GroupID: groupID,
		}
		err := handler.Handle(context.Background(), moved)
		require.Nil(t, err, fmt.Sprintf("%s: handling move failed: %s", tc.desc, err))

		removed := events.Event{Action: events.GroupRemoved{ID: groupID}}
		err = handler.Handle(context.Background(), removed)
		require.Nil(t, err, fmt.Sprintf("%s: handling group removal failed: %s", tc.desc, err))

		page, err := env.svc.ListDownlinksByThing(context.Background(), user.Email, thingID, downlinks.PageMetadata{})
		require.Nil(t, err, fmt.Sprintf("%s: listing by thing failed: %s", tc.desc, err))
		require.Len(t, page.Downlinks, tc.size, fmt.Sprintf("%s: size mismatch", tc.desc))
		for _, item := range page.Downlinks {
			assert.Equal(t, tc.newGroupID, item.GroupID, fmt.Sprintf("%s: group ID mismatch", tc.desc))
		}
	}
}
