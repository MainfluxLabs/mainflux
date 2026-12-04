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
	"github.com/MainfluxLabs/mainflux/ota"
	otaevents "github.com/MainfluxLabs/mainflux/ota/events"
	otamocks "github.com/MainfluxLabs/mainflux/ota/mocks"
	"github.com/MainfluxLabs/mainflux/pkg/authn"
	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/pkg/events"
	pkgmocks "github.com/MainfluxLabs/mainflux/pkg/mocks"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"github.com/MainfluxLabs/mainflux/users"
	r "github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	thingKey        = "8384fb1c-d0ae-4cbe-be52-c54223150fe2"
	orgID           = "f8d2c1b4-7a6e-4d3c-9b8a-5e4f3d2c1b0a"
	orphanThingID   = "a6e1c2f4-3b5d-4f7e-9c8a-1d2e3f4a5b6c"
	orphanGroupID   = "b7f2d3e5-4c6e-4a8f-8d9b-2e3f4a5b6c7d"
	firmwareURL     = "https://localhost/fs/groupfiles"
	invalidToken    = "invalid"
	unknownUpdate   = "unknown-update"
	orphanUserToken = "orphan@example.com"
)

var (
	user = users.User{
		ID:    "d4c3b2a1-9e8f-4a7b-8c6d-5e4f3a2b1c0d",
		Email: "user@example.com",
	}
	// orphanUser manages updates in a group whose org can't be looked up.
	orphanUser = users.User{
		ID:    "e0d1c2b3-a495-4867-8f9a-0b1c2d3e4f5a",
		Email: orphanUserToken,
	}
)

type testEnv struct {
	svc  ota.Service
	base ota.Service
	auth domain.AuthClient
}

func newEnv(t *testing.T) testEnv {
	t.Helper()
	ac := pkgmocks.NewAuthService("", []users.User{user, orphanUser}, nil)

	// The things mock authorizes by token and looks things up by ID or key and groups by ID.
	ths := map[string]domain.Thing{
		thingID:       {ID: thingID, GroupID: groupID},
		thingKey:      {ID: thingID, GroupID: groupID},
		orphanThingID: {ID: orphanThingID, GroupID: orphanGroupID},
	}
	groups := map[string]domain.Group{
		user.Email:      {ID: groupID},
		groupID:         {ID: groupID, OrgID: orgID},
		orphanUserToken: {ID: orphanGroupID},
	}
	tc := pkgmocks.NewThingsServiceClient(nil, ths, groups)

	pub, err := events.NewPublisher(events.PublisherConfig{
		URL:                  redisURL,
		Stream:               events.OTAStream,
		BufferSize:           events.DefBufferSize,
		DrainInitialInterval: 10 * time.Millisecond,
		DrainMaxBackoff:      100 * time.Millisecond,
		ShutdownDrainTimeout: 2 * time.Second,
	}, logger.NewMock())
	require.NoError(t, err)
	t.Cleanup(func() { _ = pub.Close() })

	svc := ota.New(tc, otamocks.NewUpdateRepository(), otamocks.NewCommandPublisher(), uuid.NewMock(), firmwareURL, logger.NewMock())

	return testEnv{
		svc:  otaevents.NewEventStoreMiddleware(svc, tc, pub),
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

// createUpdate creates an update of the thing without publishing an event.
func (env testEnv) createUpdate(t *testing.T, token, groupID, thingID string) ota.Update {
	t.Helper()
	u, err := env.base.CreateUpdate(context.Background(), token, groupID, firmware, thingID)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	return u
}

func nextEvent(t *testing.T, desc, lastID string) (map[string]any, string) {
	t.Helper()
	streams := redisClient.XRead(context.Background(), &r.XReadArgs{
		Streams: []string{events.OTAStream, lastID},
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

// updateEvent returns the expected fields of an event the actor performed on an update in the given group and org.
func updateEvent(operation string, actor users.User, groupID, orgID string, fields map[string]any) map[string]any {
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

func TestCreateUpdate(t *testing.T) {
	_ = redisClient.FlushAll(context.Background()).Err()
	env := newEnv(t)

	cases := []struct {
		desc      string
		actor     users.User
		token     string
		groupID   string
		thingID   string
		orgID     string
		err       error
		published bool
	}{
		{
			desc:      "create update with invalid token",
			token:     invalidToken,
			groupID:   groupID,
			thingID:   thingID,
			err:       errors.ErrAuthentication,
			published: false,
		},
		{
			desc:      "create update of a thing from another group",
			token:     user.Email,
			groupID:   groupID,
			thingID:   orphanThingID,
			err:       errors.ErrAuthorization,
			published: false,
		},
		{
			desc:      "create update",
			actor:     user,
			token:     user.Email,
			groupID:   groupID,
			thingID:   thingID,
			orgID:     orgID,
			err:       nil,
			published: true,
		},
		{
			desc:      "create update in a group whose org can't be looked up",
			actor:     orphanUser,
			token:     orphanUserToken,
			groupID:   orphanGroupID,
			thingID:   orphanThingID,
			orgID:     "",
			err:       nil,
			published: true,
		},
	}

	lastID := "0"
	for _, tc := range cases {
		u, err := env.svc.CreateUpdate(env.identityCtx(tc.token), tc.token, tc.groupID, firmware, tc.thingID)
		msg := fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err)
		assert.True(t, errors.Contains(err, tc.err), msg)

		var expected map[string]any
		if tc.published {
			expected = updateEvent(events.OTAUpdateCreate, tc.actor, tc.groupID, tc.orgID, map[string]any{
				"id":        u.ID,
				"file_name": firmware.FileName,
				"version":   firmware.Version,
				"thing_ids": tc.thingID,
			})
		}

		var event map[string]any
		event, lastID = nextEvent(t, tc.desc, lastID)
		msg = fmt.Sprintf("%s: expected %v got %v\n", tc.desc, expected, event)
		assert.Equal(t, expected, event, msg)
	}
}

func TestRetryFailed(t *testing.T) {
	_ = redisClient.FlushAll(context.Background()).Err()
	env := newEnv(t)
	u := env.createUpdate(t, user.Email, groupID, thingID)
	orphanUpdate := env.createUpdate(t, orphanUserToken, orphanGroupID, orphanThingID)

	key := domain.ThingKey{Type: domain.KeyTypeInternal, Value: thingKey}
	err := env.base.ReportStatus(context.Background(), key, ota.StatusReport{UpdateID: u.ID, Status: ota.StatusFailed})
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	orphanKey := domain.ThingKey{Type: domain.KeyTypeInternal, Value: orphanThingID}
	err = env.base.ReportStatus(context.Background(), orphanKey, ota.StatusReport{UpdateID: orphanUpdate.ID, Status: ota.StatusFailed})
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	cases := []struct {
		desc      string
		actor     users.User
		token     string
		id        string
		groupID   string
		orgID     string
		thingID   string
		err       error
		published bool
	}{
		{
			desc:      "retry failed things with invalid token",
			token:     invalidToken,
			id:        u.ID,
			err:       errors.ErrAuthentication,
			published: false,
		},
		{
			desc:      "retry failed things of unknown update",
			token:     user.Email,
			id:        unknownUpdate,
			err:       dbutil.ErrNotFound,
			published: false,
		},
		{
			desc:      "retry failed things",
			actor:     user,
			token:     user.Email,
			id:        u.ID,
			groupID:   groupID,
			orgID:     orgID,
			thingID:   thingID,
			err:       nil,
			published: true,
		},
		{
			desc:      "retry an update without failed things",
			actor:     user,
			token:     user.Email,
			id:        u.ID,
			err:       nil,
			published: false,
		},
		{
			desc:      "retry failed things of an update in a group whose org can't be looked up",
			actor:     orphanUser,
			token:     orphanUserToken,
			id:        orphanUpdate.ID,
			groupID:   orphanGroupID,
			orgID:     "",
			thingID:   orphanThingID,
			err:       nil,
			published: true,
		},
	}

	lastID := "0"
	for _, tc := range cases {
		_, err := env.svc.RetryFailed(env.identityCtx(tc.token), tc.token, tc.id)
		msg := fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err)
		assert.True(t, errors.Contains(err, tc.err), msg)

		var expected map[string]any
		if tc.published {
			expected = updateEvent(events.OTAUpdateRetryFailed, tc.actor, tc.groupID, tc.orgID, map[string]any{
				"id":        tc.id,
				"thing_ids": tc.thingID,
			})
		}

		var event map[string]any
		event, lastID = nextEvent(t, tc.desc, lastID)
		msg = fmt.Sprintf("%s: expected %v got %v\n", tc.desc, expected, event)
		assert.Equal(t, expected, event, msg)
	}
}

func TestRemoveUpdate(t *testing.T) {
	_ = redisClient.FlushAll(context.Background()).Err()
	env := newEnv(t)
	u := env.createUpdate(t, user.Email, groupID, thingID)
	orphanUpdate := env.createUpdate(t, orphanUserToken, orphanGroupID, orphanThingID)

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
			desc:      "remove update with invalid token",
			token:     invalidToken,
			id:        u.ID,
			err:       errors.ErrAuthentication,
			published: false,
		},
		{
			desc:      "remove update from another group",
			token:     user.Email,
			id:        orphanUpdate.ID,
			err:       errors.ErrAuthorization,
			published: false,
		},
		{
			desc:      "remove update",
			actor:     user,
			token:     user.Email,
			id:        u.ID,
			groupID:   groupID,
			orgID:     orgID,
			err:       nil,
			published: true,
		},
		{
			desc:      "remove already removed update",
			token:     user.Email,
			id:        u.ID,
			err:       dbutil.ErrNotFound,
			published: false,
		},
		{
			desc:      "remove update in a group whose org can't be looked up",
			actor:     orphanUser,
			token:     orphanUserToken,
			id:        orphanUpdate.ID,
			groupID:   orphanGroupID,
			orgID:     "",
			err:       nil,
			published: true,
		},
	}

	lastID := "0"
	for _, tc := range cases {
		err := env.svc.RemoveUpdate(env.identityCtx(tc.token), tc.token, tc.id)
		msg := fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err)
		assert.True(t, errors.Contains(err, tc.err), msg)

		var expected map[string]any
		if tc.published {
			expected = updateEvent(events.OTAUpdateRemove, tc.actor, tc.groupID, tc.orgID, map[string]any{
				"id": tc.id,
			})
		}

		var event map[string]any
		event, lastID = nextEvent(t, tc.desc, lastID)
		msg = fmt.Sprintf("%s: expected %v got %v\n", tc.desc, expected, event)
		assert.Equal(t, expected, event, msg)
	}
}
