// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package events_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/MainfluxLabs/mainflux/consumers/alarms"
	alevents "github.com/MainfluxLabs/mainflux/consumers/alarms/events"
	almocks "github.com/MainfluxLabs/mainflux/consumers/alarms/mocks"
	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/authn"
	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/pkg/events"
	pkgmocks "github.com/MainfluxLabs/mainflux/pkg/mocks"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"github.com/MainfluxLabs/mainflux/users"
	r "github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	thingID         = "5384fb1c-d0ae-4cbe-be52-c54223150fe0"
	groupID         = "c5a1e8f2-6b3d-4a9e-8f7c-2d1b0e9a8c7f"
	orgID           = "f8d2c1b4-7a6e-4d3c-9b8a-5e4f3d2c1b0a"
	orphanThingID   = "a6e1c2f4-3b5d-4f7e-9c8a-1d2e3f4a5b6c"
	orphanGroupID   = "b7f2d3e5-4c6e-4a8f-8d9b-2e3f4a5b6c7d"
	ruleSubject     = "alarms.rule"
	invalidToken    = "invalid"
	unknownAlarm    = "unknown-alarm"
	orphanUserToken = "orphan@example.com"
)

var (
	user = users.User{
		ID:    "574106f7-030e-4881-8ab0-151195c29f94",
		Email: "user@example.com",
	}
	// orphanUser handles alarms in a group whose org can't be looked up.
	orphanUser = users.User{
		ID:    "e0d1c2b3-a495-4867-8f9a-0b1c2d3e4f5a",
		Email: orphanUserToken,
	}
)

type testEnv struct {
	svc  alarms.Service
	auth domain.AuthClient
}

func newEnv(t *testing.T) testEnv {
	t.Helper()
	ac := pkgmocks.NewAuthService("", []users.User{user, orphanUser}, nil)

	// The things mock authorizes by token and looks things and groups up by ID.
	ths := map[string]domain.Thing{
		user.Email:      {ID: thingID, GroupID: groupID},
		thingID:         {ID: thingID, GroupID: groupID},
		orphanUserToken: {ID: orphanThingID, GroupID: orphanGroupID},
		orphanThingID:   {ID: orphanThingID, GroupID: orphanGroupID},
	}
	groups := map[string]domain.Group{
		user.Email:      {ID: groupID},
		groupID:         {ID: groupID, OrgID: orgID},
		orphanUserToken: {ID: orphanGroupID},
	}
	tc := pkgmocks.NewThingsServiceClient(nil, ths, groups)

	pub, err := events.NewPublisher(events.PublisherConfig{
		URL:                  redisURL,
		Stream:               events.AlarmsStream,
		BufferSize:           events.DefBufferSize,
		DrainInitialInterval: 10 * time.Millisecond,
		DrainMaxBackoff:      100 * time.Millisecond,
		ShutdownDrainTimeout: 2 * time.Second,
	}, logger.NewMock())
	require.NoError(t, err)
	t.Cleanup(func() { _ = pub.Close() })

	svc := alarms.New(tc, almocks.NewAlarmRepository(), uuid.NewMock())

	return testEnv{
		svc:  alevents.NewEventStoreMiddleware(svc, tc, pub),
		auth: ac,
	}
}

// identityCtx returns a context carrying the token owner's identity, as the HTTP API sets it.
func (env testEnv) identityCtx(token string) context.Context {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	ctx := authn.HTTPTokenToContext(context.Background(), req)

	var identityCtx context.Context
	capture := func(ctx context.Context, _ any) (any, error) {
		identityCtx = ctx
		return nil, nil
	}
	_, _ = authn.IdentityMiddleware(env.auth, logger.NewMock())(capture)(ctx, nil)

	return identityCtx
}

// createAlarm raises an alarm for the thing, as a rule does, and returns it.
func (env testEnv) createAlarm(t *testing.T, token, thingID string) alarms.Alarm {
	t.Helper()
	created := time.Now().UnixNano()
	err := env.svc.ConsumeAlarm(ruleSubject, protomfx.Alarm{ThingId: thingID, Created: created})
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	page, err := env.svc.ListAlarmsByThing(context.Background(), token, thingID, alarms.PageMetadata{Limit: 100})
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	for _, alarm := range page.Alarms {
		if alarm.Created == created {
			return alarm
		}
	}
	require.FailNow(t, "created alarm not found")

	return alarms.Alarm{}
}

func nextEvent(t *testing.T, desc, lastID string) (map[string]any, string) {
	t.Helper()
	streams := redisClient.XRead(context.Background(), &r.XReadArgs{
		Streams: []string{events.AlarmsStream, lastID},
		Count:   1,
		Block:   time.Second,
	}).Val()

	if len(streams) == 0 || len(streams[0].Messages) == 0 {
		return nil, lastID
	}

	msg := streams[0].Messages[0]
	assert.NotEmpty(t, msg.Values["occurred_at"], desc)
	delete(msg.Values, "occurred_at")

	return msg.Values, msg.ID
}

// alarmEvent returns the expected fields of an event the actor performed on an alarm in the given group and org.
func alarmEvent(operation string, actor users.User, groupID, orgID string, fields map[string]any) map[string]any {
	event := map[string]any{
		"operation":               operation,
		"jwt_identity_user_id":    actor.ID,
		"jwt_identity_user_email": actor.Email,
		"evt_org_id":              orgID,
		"evt_group_id":            groupID,
	}
	for k, v := range fields {
		event[k] = v
	}

	return event
}

func TestUpdateAlarmStatus(t *testing.T) {
	_ = redisClient.FlushAll(context.Background()).Err()
	env := newEnv(t)
	alarm := env.createAlarm(t, user.Email, thingID)
	orphanAlarm := env.createAlarm(t, orphanUserToken, orphanThingID)

	cases := []struct {
		desc      string
		actor     users.User
		token     string
		id        string
		groupID   string
		orgID     string
		err       error
		published bool
	}{
		{
			desc:      "update alarm status with invalid token",
			token:     invalidToken,
			id:        alarm.ID,
			err:       errors.ErrAuthentication,
			published: false,
		},
		{
			desc:      "update status of unknown alarm",
			token:     user.Email,
			id:        unknownAlarm,
			err:       dbutil.ErrNotFound,
			published: false,
		},
		{
			desc:      "update alarm status",
			actor:     user,
			token:     user.Email,
			id:        alarm.ID,
			groupID:   groupID,
			orgID:     orgID,
			err:       nil,
			published: true,
		},
		{
			desc:      "update status of an alarm in a group whose org can't be looked up",
			actor:     orphanUser,
			token:     orphanUserToken,
			id:        orphanAlarm.ID,
			groupID:   orphanGroupID,
			orgID:     "",
			err:       nil,
			published: true,
		},
	}

	lastID := "0"
	for _, tc := range cases {
		err := env.svc.UpdateAlarmStatus(env.identityCtx(tc.token), tc.token, tc.id, alarms.StatusCleared)
		msg := fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err)
		assert.True(t, errors.Contains(err, tc.err), msg)

		var expected map[string]any
		if tc.published {
			expected = alarmEvent(events.AlarmUpdateStatus, tc.actor, tc.groupID, tc.orgID, map[string]any{
				"id":     tc.id,
				"status": alarms.StatusCleared,
			})
		}

		var event map[string]any
		event, lastID = nextEvent(t, tc.desc, lastID)
		msg = fmt.Sprintf("%s: expected %v got %v\n", tc.desc, expected, event)
		assert.Equal(t, expected, event, msg)
	}
}

func TestRemoveAlarms(t *testing.T) {
	_ = redisClient.FlushAll(context.Background()).Err()
	env := newEnv(t)
	first := env.createAlarm(t, user.Email, thingID)
	second := env.createAlarm(t, user.Email, thingID)
	third := env.createAlarm(t, user.Email, thingID)

	cases := []struct {
		desc    string
		token   string
		ids     []string
		err     error
		removed []string
	}{
		{
			desc:    "remove alarms with invalid token",
			token:   invalidToken,
			ids:     []string{first.ID},
			err:     errors.ErrAuthentication,
			removed: nil,
		},
		{
			desc:    "remove alarms including an unknown one",
			token:   user.Email,
			ids:     []string{first.ID, unknownAlarm},
			err:     dbutil.ErrNotFound,
			removed: nil,
		},
		{
			desc:    "remove alarms with a duplicate ID",
			token:   user.Email,
			ids:     []string{third.ID, third.ID},
			err:     nil,
			removed: []string{third.ID},
		},
		{
			desc:    "remove alarms",
			token:   user.Email,
			ids:     []string{first.ID, second.ID},
			err:     nil,
			removed: []string{first.ID, second.ID},
		},
	}

	lastID := "0"
	for _, tc := range cases {
		_, err := env.svc.RemoveAlarms(env.identityCtx(tc.token), tc.token, tc.ids...)
		msg := fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err)
		assert.True(t, errors.Contains(err, tc.err), msg)

		for _, id := range tc.removed {
			expected := alarmEvent(events.AlarmRemove, user, groupID, orgID, map[string]any{"id": id})
			var event map[string]any
			event, lastID = nextEvent(t, tc.desc, lastID)
			msg = fmt.Sprintf("%s: expected %v got %v\n", tc.desc, expected, event)
			assert.Equal(t, expected, event, msg)
		}

		event, _ := nextEvent(t, tc.desc, lastID)
		assert.Nil(t, event, fmt.Sprintf("%s: unexpected event %v\n", tc.desc, event))
	}
}
