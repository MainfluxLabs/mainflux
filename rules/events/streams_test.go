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
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"github.com/MainfluxLabs/mainflux/rules"
	rlevents "github.com/MainfluxLabs/mainflux/rules/events"
	rlmocks "github.com/MainfluxLabs/mainflux/rules/mocks"
	"github.com/MainfluxLabs/mainflux/users"
	r "github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	thingID         = "5384fb1c-d0ae-4cbe-be52-c54223150fe0"
	otherThingID    = "6384fb1c-d0ae-4cbe-be52-c54223150fe1"
	groupID         = "c5a1e8f2-6b3d-4a9e-8f7c-2d1b0e9a8c7f"
	orgID           = "f8d2c1b4-7a6e-4d3c-9b8a-5e4f3d2c1b0a"
	orphanThingID   = "a6e1c2f4-3b5d-4f7e-9c8a-1d2e3f4a5b6c"
	orphanGroupID   = "b7f2d3e5-4c6e-4a8f-8d9b-2e3f4a5b6c7d"
	runID           = "fe6b4e92-cc98-425e-b0aa-000000000001"
	ruleName        = "rule"
	scriptName      = "script"
	updatedName     = "updated"
	description     = "description"
	invalidToken    = "invalid"
	unknownID       = "unknown"
	orphanUserToken = "orphan@example.com"
)

var (
	user = users.User{
		ID:    "574106f7-030e-4881-8ab0-151195c29f94",
		Email: "user@example.com",
	}
	// orphanUser edits rules in a group whose org can't be looked up.
	orphanUser = users.User{
		ID:    "e0d1c2b3-a495-4867-8f9a-0b1c2d3e4f5a",
		Email: orphanUserToken,
	}
)

type testEnv struct {
	svc  rules.Service
	base rules.Service
	repo rules.Repository
	auth domain.AuthClient
}

func newEnv(t *testing.T) testEnv {
	t.Helper()
	ac := pkgmocks.NewAuthService("", []users.User{user, orphanUser}, nil)

	// The things mock authorizes by token and looks things and groups up by ID.
	ths := map[string]domain.Thing{
		thingID:       {ID: thingID, GroupID: groupID},
		otherThingID:  {ID: otherThingID, GroupID: groupID},
		orphanThingID: {ID: orphanThingID, GroupID: orphanGroupID},
	}
	groups := map[string]domain.Group{
		user.Email:      {ID: groupID},
		groupID:         {ID: groupID, OrgID: orgID},
		orphanUserToken: {ID: orphanGroupID},
	}
	tc := pkgmocks.NewThingsService(nil, ths, groups)

	pub, err := events.NewPublisher(events.PublisherConfig{
		URL:                  redisURL,
		Stream:               events.RulesStream,
		BufferSize:           events.DefBufferSize,
		DrainInitialInterval: 10 * time.Millisecond,
		DrainMaxBackoff:      100 * time.Millisecond,
		ShutdownDrainTimeout: 2 * time.Second,
	}, logger.NewMock())
	require.NoError(t, err)
	t.Cleanup(func() { _ = pub.Close() })

	repo := rlmocks.NewRuleRepository()
	svc := rules.New(repo, rlmocks.NewScriptCache(), tc, rlmocks.NewPublisher(), uuid.NewMock(), logger.NewMock())

	return testEnv{
		svc:  rlevents.NewEventStoreMiddleware(svc, tc, pub),
		base: svc,
		repo: repo,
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

// createRule creates a rule without publishing an event, so tests start from an empty stream.
func (env testEnv) createRule(t *testing.T, name string) rules.Rule {
	t.Helper()
	rule := rules.Rule{
		Name:        name,
		Description: description,
		Input:       rules.Input{Type: rules.InputTypeMessage, ThingIDs: []string{thingID}},
	}
	rls, err := env.base.CreateRules(context.Background(), user.Email, groupID, rule)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	return rls[0]
}

// createScript creates a script without publishing an event, so tests start from an empty stream.
func (env testEnv) createScript(t *testing.T, name string) rules.LuaScript {
	t.Helper()
	script := rules.LuaScript{
		Name:        name,
		Description: description,
		Script:      "return true",
	}
	scripts, err := env.base.CreateScripts(context.Background(), user.Email, groupID, script)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	return scripts[0]
}

func nextEvent(t *testing.T, desc, lastID string) (map[string]any, string) {
	t.Helper()
	streams := redisClient.XRead(context.Background(), &r.XReadArgs{
		Streams: []string{events.RulesStream, lastID},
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

// ruleEvent returns the expected fields of an event the actor performed in the given group and org.
func ruleEvent(operation string, actor users.User, groupID, orgID string, fields map[string]any) map[string]any {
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

func TestCreateRules(t *testing.T) {
	_ = redisClient.FlushAll(context.Background()).Err()
	env := newEnv(t)

	cases := []struct {
		desc    string
		actor   users.User
		token   string
		thingID string
		groupID string
		orgID   string
		err     error
	}{
		{
			desc:    "create rule with invalid token",
			token:   invalidToken,
			thingID: thingID,
			groupID: groupID,
			err:     errors.ErrAuthentication,
		},
		{
			desc:    "create rule",
			actor:   user,
			token:   user.Email,
			thingID: thingID,
			groupID: groupID,
			orgID:   orgID,
			err:     nil,
		},
		{
			desc:    "create rule in a group whose org can't be looked up",
			actor:   orphanUser,
			token:   orphanUserToken,
			thingID: orphanThingID,
			groupID: orphanGroupID,
			orgID:   "",
			err:     nil,
		},
	}

	lastID := "0"
	for _, tc := range cases {
		rule := rules.Rule{
			Name:        ruleName,
			Description: description,
			Input:       rules.Input{Type: rules.InputTypeMessage, ThingIDs: []string{tc.thingID}},
		}
		created, err := env.svc.CreateRules(env.identityCtx(tc.token), tc.token, tc.groupID, rule)
		msg := fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err)
		assert.True(t, errors.Contains(err, tc.err), msg)

		var expected map[string]any
		if tc.err == nil {
			expected = ruleEvent(events.RuleCreate, tc.actor, tc.groupID, tc.orgID, map[string]any{
				"id":          created[0].ID,
				"name":        ruleName,
				"description": description,
				"thing_ids":   tc.thingID,
			})
		}

		var event map[string]any
		event, lastID = nextEvent(t, tc.desc, lastID)
		msg = fmt.Sprintf("%s: expected %v got %v\n", tc.desc, expected, event)
		assert.Equal(t, expected, event, msg)
	}
}

func TestUpdateRule(t *testing.T) {
	_ = redisClient.FlushAll(context.Background()).Err()
	env := newEnv(t)
	rule := env.createRule(t, ruleName)

	cases := []struct {
		desc   string
		token  string
		ruleID string
		err    error
	}{
		{
			desc:   "update rule with invalid token",
			token:  invalidToken,
			ruleID: rule.ID,
			err:    errors.ErrAuthentication,
		},
		{
			desc:   "update unknown rule",
			token:  user.Email,
			ruleID: unknownID,
			err:    dbutil.ErrNotFound,
		},
		{
			desc:   "update rule",
			token:  user.Email,
			ruleID: rule.ID,
			err:    nil,
		},
	}

	lastID := "0"
	for _, tc := range cases {
		update := rules.Rule{ID: tc.ruleID, Name: updatedName, Description: description}
		err := env.svc.UpdateRule(env.identityCtx(tc.token), tc.token, update)
		msg := fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err)
		assert.True(t, errors.Contains(err, tc.err), msg)

		var expected map[string]any
		if tc.err == nil {
			expected = ruleEvent(events.RuleUpdate, user, groupID, orgID, map[string]any{
				"id":          tc.ruleID,
				"name":        updatedName,
				"description": description,
			})
		}

		var event map[string]any
		event, lastID = nextEvent(t, tc.desc, lastID)
		msg = fmt.Sprintf("%s: expected %v got %v\n", tc.desc, expected, event)
		assert.Equal(t, expected, event, msg)
	}
}

func TestAssignThings(t *testing.T) {
	_ = redisClient.FlushAll(context.Background()).Err()
	env := newEnv(t)
	rule := env.createRule(t, ruleName)

	cases := []struct {
		desc   string
		token  string
		ruleID string
		err    error
	}{
		{
			desc:   "assign things with invalid token",
			token:  invalidToken,
			ruleID: rule.ID,
			err:    errors.ErrAuthentication,
		},
		{
			desc:   "assign things to unknown rule",
			token:  user.Email,
			ruleID: unknownID,
			err:    dbutil.ErrNotFound,
		},
		{
			desc:   "assign things",
			token:  user.Email,
			ruleID: rule.ID,
			err:    nil,
		},
	}

	lastID := "0"
	for _, tc := range cases {
		err := env.svc.AssignThings(env.identityCtx(tc.token), tc.token, tc.ruleID, otherThingID)
		msg := fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err)
		assert.True(t, errors.Contains(err, tc.err), msg)

		var expected map[string]any
		if tc.err == nil {
			expected = ruleEvent(events.RuleAssignThings, user, groupID, orgID, map[string]any{
				"id":        tc.ruleID,
				"thing_ids": otherThingID,
			})
		}

		var event map[string]any
		event, lastID = nextEvent(t, tc.desc, lastID)
		msg = fmt.Sprintf("%s: expected %v got %v\n", tc.desc, expected, event)
		assert.Equal(t, expected, event, msg)
	}
}

func TestUnassignThings(t *testing.T) {
	_ = redisClient.FlushAll(context.Background()).Err()
	env := newEnv(t)
	rule := env.createRule(t, ruleName)

	cases := []struct {
		desc       string
		token      string
		ruleID     string
		thingIDs   []string
		err        error
		unassigned string
	}{
		{
			desc:     "unassign things with invalid token",
			token:    invalidToken,
			ruleID:   rule.ID,
			thingIDs: []string{thingID},
			err:      errors.ErrAuthentication,
		},
		{
			desc:     "unassign things from unknown rule",
			token:    user.Email,
			ruleID:   unknownID,
			thingIDs: []string{thingID},
			err:      dbutil.ErrNotFound,
		},
		{
			desc:     "unassign a thing that isn't assigned",
			token:    user.Email,
			ruleID:   rule.ID,
			thingIDs: []string{otherThingID},
			err:      nil,
		},
		{
			desc:       "unassign assigned and unassigned things",
			token:      user.Email,
			ruleID:     rule.ID,
			thingIDs:   []string{thingID, otherThingID},
			err:        nil,
			unassigned: thingID,
		},
	}

	lastID := "0"
	for _, tc := range cases {
		_, err := env.svc.UnassignThings(env.identityCtx(tc.token), tc.token, tc.ruleID, tc.thingIDs...)
		msg := fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err)
		assert.True(t, errors.Contains(err, tc.err), msg)

		var expected map[string]any
		if tc.unassigned != "" {
			expected = ruleEvent(events.RuleUnassignThings, user, groupID, orgID, map[string]any{
				"id":        tc.ruleID,
				"thing_ids": tc.unassigned,
			})
		}

		var event map[string]any
		event, lastID = nextEvent(t, tc.desc, lastID)
		msg = fmt.Sprintf("%s: expected %v got %v\n", tc.desc, expected, event)
		assert.Equal(t, expected, event, msg)
	}
}

func TestRemoveRules(t *testing.T) {
	_ = redisClient.FlushAll(context.Background()).Err()
	env := newEnv(t)
	first := env.createRule(t, ruleName)
	second := env.createRule(t, updatedName)
	third := env.createRule(t, "third-rule")

	cases := []struct {
		desc    string
		token   string
		ids     []string
		err     error
		removed []string
	}{
		{
			desc:    "remove rules with invalid token",
			token:   invalidToken,
			ids:     []string{first.ID},
			err:     errors.ErrAuthentication,
			removed: nil,
		},
		{
			desc:    "remove rules including an unknown one",
			token:   user.Email,
			ids:     []string{first.ID, unknownID},
			err:     dbutil.ErrNotFound,
			removed: nil,
		},
		{
			desc:    "remove rules with a duplicate ID",
			token:   user.Email,
			ids:     []string{third.ID, third.ID},
			err:     nil,
			removed: []string{third.ID},
		},
		{
			desc:    "remove rules",
			token:   user.Email,
			ids:     []string{first.ID, second.ID},
			err:     nil,
			removed: []string{first.ID, second.ID},
		},
	}

	lastID := "0"
	for _, tc := range cases {
		_, err := env.svc.RemoveRules(env.identityCtx(tc.token), tc.token, tc.ids...)
		msg := fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err)
		assert.True(t, errors.Contains(err, tc.err), msg)

		for _, id := range tc.removed {
			expected := ruleEvent(events.RuleRemove, user, groupID, orgID, map[string]any{"id": id})
			var event map[string]any
			event, lastID = nextEvent(t, tc.desc, lastID)
			msg = fmt.Sprintf("%s: expected %v got %v\n", tc.desc, expected, event)
			assert.Equal(t, expected, event, msg)
		}

		event, _ := nextEvent(t, tc.desc, lastID)
		assert.Nil(t, event, fmt.Sprintf("%s: unexpected event %v\n", tc.desc, event))
	}
}

func TestCreateScripts(t *testing.T) {
	_ = redisClient.FlushAll(context.Background()).Err()
	env := newEnv(t)

	cases := []struct {
		desc    string
		actor   users.User
		token   string
		groupID string
		orgID   string
		err     error
	}{
		{
			desc:    "create script with invalid token",
			token:   invalidToken,
			groupID: groupID,
			err:     errors.ErrAuthentication,
		},
		{
			desc:    "create script",
			actor:   user,
			token:   user.Email,
			groupID: groupID,
			orgID:   orgID,
			err:     nil,
		},
		{
			desc:    "create script in a group whose org can't be looked up",
			actor:   orphanUser,
			token:   orphanUserToken,
			groupID: orphanGroupID,
			orgID:   "",
			err:     nil,
		},
	}

	lastID := "0"
	for _, tc := range cases {
		script := rules.LuaScript{
			Name:        scriptName,
			Description: description,
			Script:      "return true",
		}
		created, err := env.svc.CreateScripts(env.identityCtx(tc.token), tc.token, tc.groupID, script)
		msg := fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err)
		assert.True(t, errors.Contains(err, tc.err), msg)

		var expected map[string]any
		if tc.err == nil {
			expected = ruleEvent(events.ScriptCreate, tc.actor, tc.groupID, tc.orgID, map[string]any{
				"id":          created[0].ID,
				"name":        scriptName,
				"description": description,
			})
		}

		var event map[string]any
		event, lastID = nextEvent(t, tc.desc, lastID)
		msg = fmt.Sprintf("%s: expected %v got %v\n", tc.desc, expected, event)
		assert.Equal(t, expected, event, msg)
	}
}

func TestUpdateScript(t *testing.T) {
	_ = redisClient.FlushAll(context.Background()).Err()
	env := newEnv(t)
	script := env.createScript(t, scriptName)

	cases := []struct {
		desc     string
		token    string
		scriptID string
		err      error
	}{
		{
			desc:     "update script with invalid token",
			token:    invalidToken,
			scriptID: script.ID,
			err:      errors.ErrAuthentication,
		},
		{
			desc:     "update unknown script",
			token:    user.Email,
			scriptID: unknownID,
			err:      dbutil.ErrNotFound,
		},
		{
			desc:     "update script",
			token:    user.Email,
			scriptID: script.ID,
			err:      nil,
		},
	}

	lastID := "0"
	for _, tc := range cases {
		update := rules.LuaScript{ID: tc.scriptID, Name: updatedName, Description: description, Script: "return false"}
		err := env.svc.UpdateScript(env.identityCtx(tc.token), tc.token, update)
		msg := fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err)
		assert.True(t, errors.Contains(err, tc.err), msg)

		var expected map[string]any
		if tc.err == nil {
			expected = ruleEvent(events.ScriptUpdate, user, groupID, orgID, map[string]any{
				"id":          tc.scriptID,
				"name":        updatedName,
				"description": description,
			})
		}

		var event map[string]any
		event, lastID = nextEvent(t, tc.desc, lastID)
		msg = fmt.Sprintf("%s: expected %v got %v\n", tc.desc, expected, event)
		assert.Equal(t, expected, event, msg)
	}
}

func TestRemoveScripts(t *testing.T) {
	_ = redisClient.FlushAll(context.Background()).Err()
	env := newEnv(t)
	first := env.createScript(t, scriptName)
	second := env.createScript(t, updatedName)
	third := env.createScript(t, "third-script")

	cases := []struct {
		desc    string
		token   string
		ids     []string
		err     error
		removed []string
	}{
		{
			desc:    "remove scripts with invalid token",
			token:   invalidToken,
			ids:     []string{first.ID},
			err:     errors.ErrAuthentication,
			removed: nil,
		},
		{
			desc:    "remove scripts including an unknown one",
			token:   user.Email,
			ids:     []string{first.ID, unknownID},
			err:     dbutil.ErrNotFound,
			removed: nil,
		},
		{
			desc:    "remove scripts with a duplicate ID",
			token:   user.Email,
			ids:     []string{third.ID, third.ID},
			err:     nil,
			removed: []string{third.ID},
		},
		{
			desc:    "remove scripts",
			token:   user.Email,
			ids:     []string{first.ID, second.ID},
			err:     nil,
			removed: []string{first.ID, second.ID},
		},
	}

	lastID := "0"
	for _, tc := range cases {
		_, err := env.svc.RemoveScripts(env.identityCtx(tc.token), tc.token, tc.ids...)
		msg := fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err)
		assert.True(t, errors.Contains(err, tc.err), msg)

		for _, id := range tc.removed {
			expected := ruleEvent(events.ScriptRemove, user, groupID, orgID, map[string]any{"id": id})
			var event map[string]any
			event, lastID = nextEvent(t, tc.desc, lastID)
			msg = fmt.Sprintf("%s: expected %v got %v\n", tc.desc, expected, event)
			assert.Equal(t, expected, event, msg)
		}

		event, _ := nextEvent(t, tc.desc, lastID)
		assert.Nil(t, event, fmt.Sprintf("%s: unexpected event %v\n", tc.desc, event))
	}
}

func TestRemoveRuns(t *testing.T) {
	_ = redisClient.FlushAll(context.Background()).Err()
	env := newEnv(t)
	rule := env.createRule(t, ruleName)
	run := rules.RuleRun{
		ID:         runID,
		RuleID:     rule.ID,
		ThingID:    thingID,
		StartedAt:  time.Now(),
		FinishedAt: time.Now(),
		Status:     rules.RuleRunStatusSuccess,
	}
	_, err := env.repo.SaveRuns(context.Background(), run)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	cases := []struct {
		desc    string
		token   string
		ids     []string
		err     error
		removed []string
	}{
		{
			desc:    "remove runs with invalid token",
			token:   invalidToken,
			ids:     []string{runID},
			err:     errors.ErrAuthentication,
			removed: nil,
		},
		{
			desc:    "remove runs including an unknown one",
			token:   user.Email,
			ids:     []string{runID, unknownID},
			err:     dbutil.ErrNotFound,
			removed: nil,
		},
		{
			desc:    "remove runs with a duplicate ID",
			token:   user.Email,
			ids:     []string{runID, runID},
			err:     nil,
			removed: []string{runID},
		},
	}

	lastID := "0"
	for _, tc := range cases {
		_, err := env.svc.RemoveRuns(env.identityCtx(tc.token), tc.token, tc.ids...)
		msg := fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err)
		assert.True(t, errors.Contains(err, tc.err), msg)

		for _, id := range tc.removed {
			expected := ruleEvent(events.RuleRunRemove, user, groupID, orgID, map[string]any{"id": id})
			var event map[string]any
			event, lastID = nextEvent(t, tc.desc, lastID)
			msg = fmt.Sprintf("%s: expected %v got %v\n", tc.desc, expected, event)
			assert.Equal(t, expected, event, msg)
		}

		event, _ := nextEvent(t, tc.desc, lastID)
		assert.Nil(t, event, fmt.Sprintf("%s: unexpected event %v\n", tc.desc, event))
	}
}
