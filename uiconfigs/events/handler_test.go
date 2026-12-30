// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package events_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/events"
	pkgmocks "github.com/MainfluxLabs/mainflux/pkg/mocks"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"github.com/MainfluxLabs/mainflux/uiconfigs"
	uievents "github.com/MainfluxLabs/mainflux/uiconfigs/events"
	"github.com/MainfluxLabs/mainflux/uiconfigs/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	userID       = "574106f7-030e-4881-8ab0-151195c29f94"
	token        = "user@example.com"
	thingID      = "5384fb1c-d0ae-4cbe-be52-c54223150fe0"
	groupID      = "c5a1e8f2-6b3d-4a9e-8f7c-2d1b0e9a8c7f"
	otherGroupID = "674106f7-030e-4881-8ab0-151195c29f95"
	profileID    = "774106f7-030e-4881-8ab0-151195c29f96"
)

func TestHandleThingGroupAndProfileUpdated(t *testing.T) {
	cases := []struct {
		desc       string
		newGroupID string
		config     uiconfigs.Config
	}{
		{
			desc:       "remove group after profile change in the same group",
			newGroupID: groupID,
			config:     uiconfigs.Config{},
		},
		{
			desc:       "remove previous group after move to another group",
			newGroupID: otherGroupID,
			config:     uiconfigs.Config{"key": "value"},
		},
	}

	for _, tc := range cases {
		users := []domain.User{{ID: userID, Email: token}}
		things := map[string]domain.Thing{
			token:   {ID: thingID, GroupID: groupID},
			thingID: {ID: thingID, GroupID: groupID},
		}
		ac := pkgmocks.NewAuthService("", users, nil)
		tcl := pkgmocks.NewThingsService(nil, things, nil)
		svc := uiconfigs.New(mocks.NewOrgConfigRepository(), mocks.NewThingConfigRepository(),
			mocks.NewGroupConfigRepository(), tcl, ac, uuid.NewMock(), logger.NewMock())
		handler := uievents.NewEventHandler(svc)

		thingConfig := uiconfigs.ThingConfig{
			ThingID: thingID,
			Config:  uiconfigs.Config{"key": "value"},
		}
		err := svc.UpdateThingConfig(context.Background(), token, thingConfig)
		require.Nil(t, err, fmt.Sprintf("%s: saving thing config failed: %s", tc.desc, err))

		moved := events.Event{
			Action: events.ThingGroupAndProfileUpdated{
				ID:        thingID,
				ProfileID: profileID,
				GroupID:   tc.newGroupID,
			},
			GroupID: groupID,
		}
		err = handler.Handle(context.Background(), moved)
		require.Nil(t, err, fmt.Sprintf("%s: handling move failed: %s", tc.desc, err))

		removed := events.Event{Action: events.GroupRemoved{ID: groupID}}
		err = handler.Handle(context.Background(), removed)
		require.Nil(t, err, fmt.Sprintf("%s: handling group removal failed: %s", tc.desc, err))

		res, err := svc.ViewThingConfig(context.Background(), token, thingID)
		require.Nil(t, err, fmt.Sprintf("%s: viewing thing config failed: %s", tc.desc, err))
		assert.Equal(t, tc.config, res.Config, fmt.Sprintf("%s: config mismatch", tc.desc))
	}
}
