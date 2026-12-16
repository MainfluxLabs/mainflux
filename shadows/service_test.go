// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package shadows_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/pkg/messaging/nats"
	pkgmocks "github.com/MainfluxLabs/mainflux/pkg/mocks"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	"github.com/MainfluxLabs/mainflux/shadows"
	shmocks "github.com/MainfluxLabs/mainflux/shadows/mocks"
	"github.com/MainfluxLabs/mainflux/things"
	"github.com/MainfluxLabs/mainflux/users"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	email   = "admin@example.com"
	token   = email
	userID  = "874106f7-030e-4881-8ab0-151195c29f97"
	thingID = "5384fb1c-d0ae-4cbe-be52-c54223150fe0"
	groupID = "574106f7-030e-4881-8ab0-151195c29f94"
	wrongID = "wrong-id"
)

var desiredState = shadows.State{"led": "on"}

func newService() shadows.Service {
	svc, _ := newServiceWithPublisher()
	return svc
}

func newServiceWithPublisher() (shadows.Service, *shmocks.CommandPublisher) {
	thingsSvc := pkgmocks.NewThingsService(
		nil,
		map[string]things.Thing{token: {ID: thingID, GroupID: groupID}},
		map[string]things.Group{token: {ID: groupID}},
	)
	ac := pkgmocks.NewAuthService("", []users.User{{ID: userID, Email: email}}, nil)
	repo := shmocks.NewShadowRepository()
	pub := shmocks.NewCommandPublisher()
	log := logger.NewMock()

	return shadows.New(thingsSvc, ac, repo, pub, log), pub
}

func TestUpdateDesiredState(t *testing.T) {
	svc := newService()

	cases := []struct {
		desc    string
		token   string
		thingID string
		desired shadows.State
		delta   shadows.State
		err     error
	}{
		{
			desc:    "update desired state with valid token",
			token:   token,
			thingID: thingID,
			desired: desiredState,
			delta:   desiredState,
			err:     nil,
		},
		{
			desc:    "update desired state with empty token",
			token:   "",
			thingID: thingID,
			desired: desiredState,
			err:     errors.ErrAuthorization,
		},
		{
			desc:    "update desired state for wrong thing ID",
			token:   token,
			thingID: wrongID,
			desired: desiredState,
			err:     errors.ErrAuthorization,
		},
	}

	for _, tc := range cases {
		sh, err := svc.UpdateDesiredState(context.Background(), tc.token, tc.thingID, tc.desired)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err))
		if tc.err == nil {
			assert.Equal(t, tc.desired, sh.Desired, fmt.Sprintf("%s: expected desired %v got %v", tc.desc, tc.desired, sh.Desired))
			// With nothing reported yet, every desired key is part of the delta.
			assert.Equal(t, tc.delta, sh.Delta, fmt.Sprintf("%s: expected delta %v got %v", tc.desc, tc.delta, sh.Delta))
		}
	}
}

func TestDeltaCommandUserID(t *testing.T) {
	svc, pub := newServiceWithPublisher()
	subject := nats.GetThingCommandsSubject(thingID, "shadow")

	_, err := svc.UpdateDesiredState(context.Background(), token, thingID, shadows.State{"led": "on", "temp": "20"})
	require.Nil(t, err, fmt.Sprintf("unexpected error setting desired state: %s", err))

	// The thing reports one of the two values, so the platform re-publishes the rest of the delta.
	err = svc.ConsumeMessage("", protomfx.Message{
		ThingId: thingID,
		Records: []*protomfx.Record{{Payload: toPayload(shadows.State{"led": "on"})}},
	})
	require.Nil(t, err, fmt.Sprintf("unexpected error reporting state: %s", err))

	cmds := pub.Commands(subject)
	require.Len(t, cmds, 2, "expected the user's delta and the re-published delta")
	assert.Equal(t, userID, cmds[0].UserId, "delta sent by a desired state update must carry the user id")
	assert.Empty(t, cmds[1].UserId, "re-published delta must not carry a user id")
}

func TestViewShadow(t *testing.T) {
	svc := newService()

	_, err := svc.UpdateDesiredState(context.Background(), token, thingID, shadows.State{"led": "on", "temp": "20"})
	require.Nil(t, err, fmt.Sprintf("unexpected error setting desired state: %s", err))

	// The thing reports one of the two desired values, the other stays pending in the delta
	err = svc.ConsumeMessage("", protomfx.Message{
		ThingId: thingID,
		Records: []*protomfx.Record{{Payload: toPayload(shadows.State{"led": "on"})}},
	})
	require.Nil(t, err, fmt.Sprintf("unexpected error reporting state: %s", err))

	cases := []struct {
		desc     string
		token    string
		thingID  string
		desired  shadows.State
		reported shadows.State
		delta    shadows.State
		err      error
	}{
		{
			desc:     "view shadow with valid token",
			token:    token,
			thingID:  thingID,
			desired:  shadows.State{"led": "on", "temp": "20"},
			reported: shadows.State{"led": "on"},
			delta:    shadows.State{"temp": "20"},
			err:      nil,
		},
		{
			desc:    "view shadow with empty token",
			token:   "",
			thingID: thingID,
			err:     errors.ErrAuthorization,
		},
		{
			desc:    "view shadow for wrong thing ID",
			token:   token,
			thingID: wrongID,
			err:     errors.ErrAuthorization,
		},
	}

	for _, tc := range cases {
		sh, err := svc.ViewShadow(context.Background(), tc.token, tc.thingID)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err))
		if tc.err == nil {
			assert.Equal(t, tc.desired, sh.Desired, fmt.Sprintf("%s: expected desired %v got %v", tc.desc, tc.desired, sh.Desired))
			assert.Equal(t, tc.reported, sh.Reported, fmt.Sprintf("%s: expected reported %v got %v", tc.desc, tc.reported, sh.Reported))
			assert.Equal(t, tc.delta, sh.Delta, fmt.Sprintf("%s: expected delta %v got %v", tc.desc, tc.delta, sh.Delta))
		}
	}
}

func TestRemoveShadow(t *testing.T) {
	svc := newService()

	_, err := svc.UpdateDesiredState(context.Background(), token, thingID, desiredState)
	require.Nil(t, err, fmt.Sprintf("unexpected error setting desired state: %s", err))

	cases := []struct {
		desc    string
		token   string
		thingID string
		err     error
	}{
		{
			desc:    "remove shadow with empty token",
			token:   "",
			thingID: thingID,
			err:     errors.ErrAuthorization,
		},
		{
			desc:    "remove shadow for wrong thing ID",
			token:   token,
			thingID: wrongID,
			err:     errors.ErrAuthorization,
		},
		{
			desc:    "remove shadow with valid token",
			token:   token,
			thingID: thingID,
			err:     nil,
		},
		{
			desc:    "remove already removed shadow",
			token:   token,
			thingID: thingID,
			err:     dbutil.ErrNotFound,
		},
	}

	for _, tc := range cases {
		err := svc.RemoveShadow(context.Background(), tc.token, tc.thingID)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err))
	}
}

func TestRemoveByThing(t *testing.T) {
	svc := newService()

	_, err := svc.UpdateDesiredState(context.Background(), token, thingID, desiredState)
	require.Nil(t, err, fmt.Sprintf("unexpected error setting desired state: %s", err))

	cases := []struct {
		desc    string
		thingID string
		err     error
	}{
		{
			desc:    "remove by thing with valid thing ID",
			thingID: thingID,
			err:     nil,
		},
		{
			desc:    "remove by thing with unknown thing ID",
			thingID: wrongID,
			err:     nil,
		},
	}

	for _, tc := range cases {
		err := svc.RemoveByThing(context.Background(), tc.thingID)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err))
	}
}

func toPayload(s shadows.State) []byte {
	b, _ := json.Marshal(s)
	return b
}

func TestConsumeMessage(t *testing.T) {
	svc := newService()

	_, err := svc.UpdateDesiredState(context.Background(), token, thingID, desiredState)
	require.Nil(t, err, fmt.Sprintf("unexpected error setting desired state: %s", err))

	cases := []struct {
		desc     string
		records  []*protomfx.Record
		reported shadows.State
		delta    shadows.State
	}{
		{
			desc:     "consume message with empty payload is ignored",
			records:  []*protomfx.Record{{Payload: []byte{}}},
			reported: nil,
			delta:    shadows.State{"led": "on"},
		},
		{
			desc:     "consume message matching desired state clears the delta",
			records:  []*protomfx.Record{{Payload: toPayload(shadows.State{"led": "on"})}},
			reported: shadows.State{"led": "on"},
			delta:    nil,
		},
		{
			desc:     "consume message diverging from desired state repopulates the delta",
			records:  []*protomfx.Record{{Payload: toPayload(shadows.State{"led": "off"})}},
			reported: shadows.State{"led": "off"},
			delta:    shadows.State{"led": "on"},
		},
		{
			desc:     "consume message with extra key merges into reported state",
			records:  []*protomfx.Record{{Payload: toPayload(shadows.State{"temp": "20"})}},
			reported: shadows.State{"led": "off", "temp": "20"},
			delta:    shadows.State{"led": "on"},
		},
		{
			desc: "consume message with multiple records merges all records into reported state",
			records: []*protomfx.Record{
				{Payload: toPayload(shadows.State{"temp": "21"}), Time: 1},
				{Payload: toPayload(shadows.State{"humidity": "40"}), Time: 2},
			},
			reported: shadows.State{"led": "off", "temp": "21", "humidity": "40"},
			delta:    shadows.State{"led": "on"},
		},
		{
			desc: "consume message with repeated key keeps the latest record value",
			records: []*protomfx.Record{
				{Payload: toPayload(shadows.State{"led": "on"}), Time: 2},
				{Payload: toPayload(shadows.State{"led": "off"}), Time: 1},
			},
			reported: shadows.State{"led": "on", "temp": "21", "humidity": "40"},
			delta:    nil,
		},
		{
			desc: "consume message skips a record that is not a JSON object",
			records: []*protomfx.Record{
				{Payload: []byte(`"text"`), Time: 1},
				{Payload: toPayload(shadows.State{"temp": "22"}), Time: 2},
			},
			reported: shadows.State{"led": "on", "temp": "22", "humidity": "40"},
			delta:    nil,
		},
	}

	for _, tc := range cases {
		msg := protomfx.Message{
			ThingId: thingID,
			Records: tc.records,
		}

		err := svc.ConsumeMessage("", msg)
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error: %s", tc.desc, err))

		sh, err := svc.ViewShadow(context.Background(), token, thingID)
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error viewing shadow: %s", tc.desc, err))
		assert.Equal(t, tc.reported, sh.Reported, fmt.Sprintf("%s: expected reported %v got %v", tc.desc, tc.reported, sh.Reported))
		assert.Equal(t, tc.delta, sh.Delta, fmt.Sprintf("%s: expected delta %v got %v", tc.desc, tc.delta, sh.Delta))
	}
}
