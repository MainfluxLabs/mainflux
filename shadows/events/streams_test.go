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

	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/authn"
	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/pkg/events"
	pkgmocks "github.com/MainfluxLabs/mainflux/pkg/mocks"
	"github.com/MainfluxLabs/mainflux/shadows"
	shevents "github.com/MainfluxLabs/mainflux/shadows/events"
	shmocks "github.com/MainfluxLabs/mainflux/shadows/mocks"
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
	strayThingID    = "c8a3e4f6-5d7f-4b9a-8e0c-3f4a5b6c7d8e"
	invalidToken    = "invalid"
	orphanUserToken = "orphan@example.com"
	strayUserToken  = "stray@example.com"
)

var (
	user = users.User{
		ID:    "574106f7-030e-4881-8ab0-151195c29f94",
		Email: "user@example.com",
	}
	// orphanUser edits a shadow of a thing whose group's org can't be looked up.
	orphanUser = users.User{
		ID:    "e0d1c2b3-a495-4867-8f9a-0b1c2d3e4f5a",
		Email: orphanUserToken,
	}
	// strayUser edits a shadow of a thing whose group can't be looked up.
	strayUser = users.User{
		ID:    "f1e2d3c4-b5a6-4978-9a0b-1c2d3e4f5a6b",
		Email: strayUserToken,
	}
	desired = shadows.State{"led": "on"}
)

type testEnv struct {
	svc  shadows.Service
	base shadows.Service
	auth domain.AuthClient
}

func newEnv(t *testing.T) testEnv {
	t.Helper()
	ac := pkgmocks.NewAuthService("", []users.User{user, orphanUser, strayUser}, nil)

	// The things mock authorizes by token and looks things and groups up by ID.
	ths := map[string]domain.Thing{
		user.Email:      {ID: thingID, GroupID: groupID},
		thingID:         {ID: thingID, GroupID: groupID},
		orphanUserToken: {ID: orphanThingID, GroupID: orphanGroupID},
		orphanThingID:   {ID: orphanThingID, GroupID: orphanGroupID},
		strayUserToken:  {ID: strayThingID},
	}
	groups := map[string]domain.Group{
		groupID: {ID: groupID, OrgID: orgID},
	}
	tc := pkgmocks.NewThingsServiceClient(nil, ths, groups)

	pub, err := events.NewPublisher(events.PublisherConfig{
		URL:                  redisURL,
		Stream:               events.ShadowsStream,
		BufferSize:           events.DefBufferSize,
		DrainInitialInterval: 10 * time.Millisecond,
		DrainMaxBackoff:      100 * time.Millisecond,
		ShutdownDrainTimeout: 2 * time.Second,
	}, logger.NewMock())
	require.NoError(t, err)
	t.Cleanup(func() { _ = pub.Close() })

	svc := shadows.New(tc, shmocks.NewShadowRepository(), shmocks.NewCommandPublisher(), logger.NewMock())

	return testEnv{
		svc:  shevents.NewEventStoreMiddleware(svc, tc, pub),
		base: svc,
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

func nextEvent(t *testing.T, desc, lastID string) (map[string]any, string) {
	t.Helper()
	streams := redisClient.XRead(context.Background(), &r.XReadArgs{
		Streams: []string{events.ShadowsStream, lastID},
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

// shadowEvent returns the expected fields of an event the actor performed on a shadow in the given group and org.
func shadowEvent(operation string, actor users.User, groupID, orgID string, fields map[string]any) map[string]any {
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

func TestUpdateDesiredState(t *testing.T) {
	_ = redisClient.FlushAll(context.Background()).Err()
	env := newEnv(t)

	cases := []struct {
		desc      string
		actor     users.User
		token     string
		thingID   string
		groupID   string
		orgID     string
		err       error
		published bool
	}{
		{
			desc:      "update desired state with invalid token",
			token:     invalidToken,
			thingID:   thingID,
			err:       errors.ErrAuthentication,
			published: false,
		},
		{
			desc:      "update desired state",
			actor:     user,
			token:     user.Email,
			thingID:   thingID,
			groupID:   groupID,
			orgID:     orgID,
			err:       nil,
			published: true,
		},
		{
			desc:      "update desired state of a thing whose group's org can't be looked up",
			actor:     orphanUser,
			token:     orphanUserToken,
			thingID:   orphanThingID,
			groupID:   orphanGroupID,
			orgID:     "",
			err:       nil,
			published: true,
		},
		{
			desc:      "update desired state of a thing whose group can't be looked up",
			actor:     strayUser,
			token:     strayUserToken,
			thingID:   strayThingID,
			groupID:   "",
			orgID:     "",
			err:       nil,
			published: true,
		},
	}

	lastID := "0"
	for _, tc := range cases {
		_, err := env.svc.UpdateDesiredState(env.identityCtx(tc.token), tc.token, tc.thingID, desired)
		msg := fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err)
		assert.True(t, errors.Contains(err, tc.err), msg)

		var expected map[string]any
		if tc.published {
			expected = shadowEvent(events.ShadowUpdateDesiredState, tc.actor, tc.groupID, tc.orgID, map[string]any{
				"thing_id": tc.thingID,
				"desired":  `{"led":"on"}`,
			})
		}

		var event map[string]any
		event, lastID = nextEvent(t, tc.desc, lastID)
		msg = fmt.Sprintf("%s: expected %v got %v\n", tc.desc, expected, event)
		assert.Equal(t, expected, event, msg)
	}
}

func TestRemoveShadow(t *testing.T) {
	_ = redisClient.FlushAll(context.Background()).Err()
	env := newEnv(t)

	// The shadow is created without the middleware so that no event precedes the cases.
	_, err := env.base.UpdateDesiredState(context.Background(), user.Email, thingID, desired)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	cases := []struct {
		desc      string
		token     string
		err       error
		published bool
	}{
		{
			desc:      "remove shadow with invalid token",
			token:     invalidToken,
			err:       errors.ErrAuthentication,
			published: false,
		},
		{
			desc:      "remove shadow",
			token:     user.Email,
			err:       nil,
			published: true,
		},
		{
			desc:      "remove already removed shadow",
			token:     user.Email,
			err:       dbutil.ErrNotFound,
			published: false,
		},
	}

	lastID := "0"
	for _, tc := range cases {
		err := env.svc.RemoveShadow(env.identityCtx(tc.token), tc.token, thingID)
		msg := fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err)
		assert.True(t, errors.Contains(err, tc.err), msg)

		var expected map[string]any
		if tc.published {
			expected = shadowEvent(events.ShadowRemove, user, groupID, orgID, map[string]any{"thing_id": thingID})
		}

		var event map[string]any
		event, lastID = nextEvent(t, tc.desc, lastID)
		msg = fmt.Sprintf("%s: expected %v got %v\n", tc.desc, expected, event)
		assert.Equal(t, expected, event, msg)
	}
}
