// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package events_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/MainfluxLabs/mainflux/filestore"
	fsevents "github.com/MainfluxLabs/mainflux/filestore/events"
	fsmocks "github.com/MainfluxLabs/mainflux/filestore/mocks"
	"github.com/MainfluxLabs/mainflux/filestore/store"
	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/authn"
	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/pkg/events"
	pkgmocks "github.com/MainfluxLabs/mainflux/pkg/mocks"
	"github.com/MainfluxLabs/mainflux/users"
	r "github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	thingID         = "5384fb1c-d0ae-4cbe-be52-c54223150fe0"
	thingKey        = "f2a1b3c4-d5e6-4f7a-8b9c-0d1e2f3a4b5c"
	groupID         = "c5a1e8f2-6b3d-4a9e-8f7c-2d1b0e9a8c7f"
	orgID           = "f8d2c1b4-7a6e-4d3c-9b8a-5e4f3d2c1b0a"
	orphanThingID   = "a6e1c2f4-3b5d-4f7e-9c8a-1d2e3f4a5b6c"
	orphanThingKey  = "d9c8b7a6-f5e4-4d3c-8b2a-1f0e9d8c7b6a"
	orphanGroupID   = "b7f2d3e5-4c6e-4a8f-8d9b-2e3f4a5b6c7d"
	invalidToken    = "invalid"
	orphanUserToken = "orphan@example.com"
	fileName        = "firmware.bin"
	fileClass       = "binaries"
	fileFormat      = "bin"
)

var (
	user = users.User{
		ID:    "574106f7-030e-4881-8ab0-151195c29f94",
		Email: "user@example.com",
	}
	// orphanUser edits files of a group whose org can't be looked up.
	orphanUser = users.User{
		ID:    "e0d1c2b3-a495-4867-8f9a-0b1c2d3e4f5a",
		Email: orphanUserToken,
	}
	metadata = map[string]any{"key": "value"}
	fileInfo = filestore.FileInfo{Name: fileName, Class: fileClass, Format: fileFormat, Metadata: metadata}
)

type testEnv struct {
	svc  filestore.Service
	auth domain.AuthClient
}

func newEnv(t *testing.T) testEnv {
	t.Helper()
	ac := pkgmocks.NewAuthService("", []users.User{user, orphanUser}, nil)

	// The things mock identifies things by key, authorizes users by token and looks things and groups up by ID.
	ths := map[string]domain.Thing{
		thingKey:       {ID: thingID, GroupID: groupID, Key: thingKey},
		thingID:        {ID: thingID, GroupID: groupID, Key: thingKey},
		orphanThingKey: {ID: orphanThingID, GroupID: orphanGroupID, Key: orphanThingKey},
		orphanThingID:  {ID: orphanThingID, GroupID: orphanGroupID, Key: orphanThingKey},
	}
	groups := map[string]domain.Group{
		user.Email:      {ID: groupID},
		groupID:         {ID: groupID, OrgID: orgID},
		orphanUserToken: {ID: orphanGroupID},
	}
	tc := pkgmocks.NewThingsServiceClient(nil, ths, groups)

	pub, err := events.NewPublisher(events.PublisherConfig{
		URL:                  redisURL,
		Stream:               events.FilestoreStream,
		BufferSize:           events.DefBufferSize,
		DrainInitialInterval: 10 * time.Millisecond,
		DrainMaxBackoff:      100 * time.Millisecond,
		ShutdownDrainTimeout: 2 * time.Second,
	}, logger.NewMock())
	require.NoError(t, err)
	t.Cleanup(func() { _ = pub.Close() })

	log, err := logger.New(io.Discard, "error")
	require.NoError(t, err)
	svc := filestore.New(tc, fsmocks.NewThingsRepository(), fsmocks.NewGroupsRepository(), store.NewLocal(t.TempDir()), log)

	return testEnv{
		svc:  fsevents.NewEventStoreMiddleware(svc, tc, pub),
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
		Streams: []string{events.FilestoreStream, lastID},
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

// thingFileEvent returns the expected fields of an event a thing performed on its file, which has no user actor.
func thingFileEvent(operation, thingID, groupID, orgID string, withMetadata bool) map[string]any {
	event := map[string]any{
		"operation":    operation,
		"evt_org_id":   orgID,
		"evt_group_id": groupID,
		"thing_id":     thingID,
		"name":         fileName,
		"class":        fileClass,
		"format":       fileFormat,
	}
	if withMetadata {
		event["metadata"] = `{"key":"value"}`
	}

	return event
}

// groupFileEvent returns the expected fields of an event the actor performed on a file of the given group and org.
func groupFileEvent(operation string, actor users.User, groupID, orgID string, withMetadata bool) map[string]any {
	event := map[string]any{
		"operation":               operation,
		"jwt_identity_user_id":    actor.ID,
		"jwt_identity_user_email": actor.Email,
		"evt_org_id":              orgID,
		"evt_group_id":            groupID,
		"name":                    fileName,
		"class":                   fileClass,
		"format":                  fileFormat,
	}
	if withMetadata {
		event["metadata"] = `{"key":"value"}`
	}

	return event
}

func TestThingFiles(t *testing.T) {
	_ = redisClient.FlushAll(context.Background()).Err()
	env := newEnv(t)
	ctx := context.Background()

	cases := []struct {
		desc     string
		op       func() error
		expected map[string]any
		err      error
	}{
		{
			desc:     "save file with invalid key",
			op:       func() error { return env.svc.SaveFile(ctx, strings.NewReader("data"), invalidToken, fileInfo) },
			expected: nil,
			err:      errors.ErrAuthorization,
		},
		{
			desc:     "save file",
			op:       func() error { return env.svc.SaveFile(ctx, strings.NewReader("data"), thingKey, fileInfo) },
			expected: thingFileEvent(events.ThingFileCreate, thingID, groupID, orgID, true),
			err:      nil,
		},
		{
			desc:     "save file of a thing whose group's org can't be looked up",
			op:       func() error { return env.svc.SaveFile(ctx, strings.NewReader("data"), orphanThingKey, fileInfo) },
			expected: thingFileEvent(events.ThingFileCreate, orphanThingID, orphanGroupID, "", true),
			err:      nil,
		},
		{
			desc:     "update file",
			op:       func() error { return env.svc.UpdateFile(ctx, thingKey, fileInfo) },
			expected: thingFileEvent(events.ThingFileUpdate, thingID, groupID, orgID, true),
			err:      nil,
		},
		{
			desc:     "remove file",
			op:       func() error { return env.svc.RemoveFile(ctx, thingKey, fileInfo) },
			expected: thingFileEvent(events.ThingFileRemove, thingID, groupID, orgID, false),
			err:      nil,
		},
		{
			desc:     "remove already removed file",
			op:       func() error { return env.svc.RemoveFile(ctx, thingKey, fileInfo) },
			expected: nil,
			err:      dbutil.ErrNotFound,
		},
	}

	lastID := "0"
	for _, tc := range cases {
		err := tc.op()
		msg := fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err)
		assert.True(t, errors.Contains(err, tc.err), msg)

		var event map[string]any
		event, lastID = nextEvent(t, tc.desc, lastID)
		msg = fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.expected, event)
		assert.Equal(t, tc.expected, event, msg)
	}
}

func TestGroupFiles(t *testing.T) {
	_ = redisClient.FlushAll(context.Background()).Err()
	env := newEnv(t)
	userCtx := env.identityCtx(user.Email)
	orphanCtx := env.identityCtx(orphanUserToken)

	cases := []struct {
		desc     string
		op       func() error
		expected map[string]any
		err      error
	}{
		{
			desc: "save group file with invalid token",
			op: func() error {
				return env.svc.SaveGroupFile(env.identityCtx(invalidToken), strings.NewReader("data"), invalidToken, groupID, fileInfo)
			},
			expected: nil,
			err:      errors.ErrAuthentication,
		},
		{
			desc: "save group file",
			op: func() error {
				return env.svc.SaveGroupFile(userCtx, strings.NewReader("data"), user.Email, groupID, fileInfo)
			},
			expected: groupFileEvent(events.GroupFileCreate, user, groupID, orgID, true),
			err:      nil,
		},
		{
			desc: "save file of a group whose org can't be looked up",
			op: func() error {
				return env.svc.SaveGroupFile(orphanCtx, strings.NewReader("data"), orphanUserToken, orphanGroupID, fileInfo)
			},
			expected: groupFileEvent(events.GroupFileCreate, orphanUser, orphanGroupID, "", true),
			err:      nil,
		},
		{
			desc:     "update group file",
			op:       func() error { return env.svc.UpdateGroupFile(userCtx, user.Email, groupID, fileInfo) },
			expected: groupFileEvent(events.GroupFileUpdate, user, groupID, orgID, true),
			err:      nil,
		},
		{
			desc:     "remove group file",
			op:       func() error { return env.svc.RemoveGroupFile(userCtx, user.Email, groupID, fileInfo) },
			expected: groupFileEvent(events.GroupFileRemove, user, groupID, orgID, false),
			err:      nil,
		},
		{
			desc:     "remove already removed group file",
			op:       func() error { return env.svc.RemoveGroupFile(userCtx, user.Email, groupID, fileInfo) },
			expected: nil,
			err:      dbutil.ErrNotFound,
		},
	}

	lastID := "0"
	for _, tc := range cases {
		err := tc.op()
		msg := fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err)
		assert.True(t, errors.Contains(err, tc.err), msg)

		var event map[string]any
		event, lastID = nextEvent(t, tc.desc, lastID)
		msg = fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.expected, event)
		assert.Equal(t, tc.expected, event, msg)
	}
}
