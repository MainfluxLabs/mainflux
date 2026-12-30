// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package events_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	fsevents "github.com/MainfluxLabs/mainflux/filestore/events"
	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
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
		err        error
	}{
		{
			desc:       "remove group after profile change in the same group",
			newGroupID: groupID,
			err:        dbutil.ErrNotFound,
		},
		{
			desc:       "remove previous group after move to another group",
			newGroupID: otherGroupID,
			err:        nil,
		},
	}

	for _, tc := range cases {
		env := newEnv(t)
		handler := fsevents.NewEventHandler(env.svc)
		err := env.svc.SaveFile(context.Background(), strings.NewReader("content"), thingKey, fileInfo)
		require.Nil(t, err, fmt.Sprintf("%s: saving file failed: %s", tc.desc, err))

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

		file, err := env.svc.ViewFile(context.Background(), thingKey, fileInfo, nil)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %v got %v", tc.desc, tc.err, err))
		if err == nil {
			require.Nil(t, file.Close(), fmt.Sprintf("%s: closing file failed", tc.desc))
		}
	}
}
