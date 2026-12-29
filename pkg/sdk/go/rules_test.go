// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package sdk_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/mocks"
	sdk "github.com/MainfluxLabs/mainflux/pkg/sdk/go"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"github.com/MainfluxLabs/mainflux/rules"
	httpapi "github.com/MainfluxLabs/mainflux/rules/api/http"
	rulesmocks "github.com/MainfluxLabs/mainflux/rules/mocks"
	"github.com/MainfluxLabs/mainflux/things"
	"github.com/opentracing/opentracing-go/mocktracer"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newRulesServer(repo rules.Repository) *httptest.Server {
	ths := mocks.NewThingsService(
		nil,
		map[string]things.Thing{
			token:   {ID: thingID, GroupID: groupID},
			thingID: {ID: thingID, GroupID: groupID},
		},
		map[string]things.Group{token: {ID: groupID}},
	)
	ac := mocks.NewAuthService("", usersList, nil)
	svc := rules.New(repo, rulesmocks.NewScriptCache(), ths, rulesmocks.NewPublisher(),
		uuid.NewMock(), logger.NewMock())
	return httptest.NewServer(httpapi.MakeHandler(mocktracer.New(), svc, ac, logger.NewMock()))
}

func TestCreateRules(t *testing.T) {
	ts := newRulesServer(rulesmocks.NewRuleRepository())
	defer ts.Close()

	sdkConf := sdk.Config{
		RulesURL:        ts.URL,
		MsgContentType:  contentType,
		TLSVerification: false,
	}

	mainfluxSDK := sdk.NewSDK(sdkConf)

	threshold := 30.0
	script := sdk.Script{Name: "script", Script: "return true"}
	scripts, err := mainfluxSDK.CreateScripts([]sdk.Script{script}, groupID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	scriptID := scripts[0].ID
	rs := []sdk.Rule{{
		Name:        "rule",
		Description: "description",
		Input: sdk.RuleInput{
			Type:     rules.InputTypeMessage,
			ThingIDs: []string{thingID},
			Config:   map[string]any{"subtopic": "subtopic"},
		},
		Conditions: []domain.Condition{
			{
				Type:       domain.ConditionTypeThreshold,
				Field:      "temperature",
				Comparator: rules.ComparatorGT,
				Threshold:  &threshold,
			},
			{
				Type:     domain.ConditionTypeScript,
				ScriptID: scriptID,
			},
		},
		Operator: rules.OperatorAND,
		Actions: []sdk.RuleAction{
			{Type: rules.ActionTypeAlarm, Level: 1},
			{Type: rules.ActionTypeSMTP, ID: fmt.Sprintf("%s%012d", uuid.Prefix, 9)},
		},
	}}
	createdRules := append([]sdk.Rule{}, rs...)
	for i := range createdRules {
		createdRules[i].ID = fmt.Sprintf("%s%012d", uuid.Prefix, i+2)
		createdRules[i].GroupID = groupID
	}

	cases := []struct {
		desc  string
		rules []sdk.Rule
		token string
		err   error
		res   []sdk.Rule
	}{
		{
			desc:  "create new rules",
			rules: rs,
			token: token,
			err:   nil,
			res:   createdRules,
		},
		{
			desc:  "create rules with empty list",
			rules: []sdk.Rule{},
			token: token,
			err:   createError(sdk.ErrFailedCreation, http.StatusBadRequest),
			res:   []sdk.Rule{},
		},
		{
			desc:  "create rules with invalid request",
			rules: []sdk.Rule{{Name: "rule"}},
			token: token,
			err:   createError(sdk.ErrFailedCreation, http.StatusBadRequest),
			res:   []sdk.Rule{},
		},
		{
			desc:  "create rules with empty token",
			rules: rs,
			token: emptyValue,
			err:   createError(sdk.ErrFailedCreation, http.StatusUnauthorized),
			res:   []sdk.Rule{},
		},
		{
			desc:  "create rules with invalid token",
			rules: rs,
			token: wrongValue,
			err:   createError(sdk.ErrFailedCreation, http.StatusUnauthorized),
			res:   []sdk.Rule{},
		},
	}

	for _, tc := range cases {
		res, err := mainfluxSDK.CreateRules(tc.rules, groupID, tc.token)
		assert.Equal(t, tc.err, err,
			fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, res, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, res))
	}
}

func TestCreateScripts(t *testing.T) {
	ts := newRulesServer(rulesmocks.NewRuleRepository())
	defer ts.Close()

	sdkConf := sdk.Config{
		RulesURL:        ts.URL,
		MsgContentType:  contentType,
		TLSVerification: false,
	}

	mainfluxSDK := sdk.NewSDK(sdkConf)

	scripts := []sdk.Script{{
		Name:        "script",
		Description: "description",
		Script:      "return true",
	}}
	createdScripts := append([]sdk.Script{}, scripts...)
	for i := range createdScripts {
		createdScripts[i].ID = fmt.Sprintf("%s%012d", uuid.Prefix, i+1)
		createdScripts[i].GroupID = groupID
	}

	cases := []struct {
		desc    string
		scripts []sdk.Script
		token   string
		err     error
		res     []sdk.Script
	}{
		{
			desc:    "create new scripts",
			scripts: scripts,
			token:   token,
			err:     nil,
			res:     createdScripts,
		},
		{
			desc:    "create scripts with empty list",
			scripts: []sdk.Script{},
			token:   token,
			err:     createError(sdk.ErrFailedCreation, http.StatusBadRequest),
			res:     []sdk.Script{},
		},
		{
			desc:    "create scripts with invalid request",
			scripts: []sdk.Script{{Name: "script"}},
			token:   token,
			err:     createError(sdk.ErrFailedCreation, http.StatusBadRequest),
			res:     []sdk.Script{},
		},
		{
			desc:    "create scripts with empty token",
			scripts: scripts,
			token:   emptyValue,
			err:     createError(sdk.ErrFailedCreation, http.StatusUnauthorized),
			res:     []sdk.Script{},
		},
		{
			desc:    "create scripts with invalid token",
			scripts: scripts,
			token:   wrongValue,
			err:     createError(sdk.ErrFailedCreation, http.StatusUnauthorized),
			res:     []sdk.Script{},
		},
	}

	for _, tc := range cases {
		res, err := mainfluxSDK.CreateScripts(tc.scripts, groupID, tc.token)
		assert.Equal(t, tc.err, err,
			fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, res, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, res))
	}
}

func newRulesSDK(url string) sdk.SDK {
	return sdk.NewSDK(sdk.Config{
		RulesURL:        url,
		MsgContentType:  contentType,
		TLSVerification: false,
	})
}

func createTestRule(t *testing.T, mainfluxSDK sdk.SDK) sdk.Rule {
	threshold := 30.0
	r := sdk.Rule{
		Name: "rule",
		Input: sdk.RuleInput{
			Type:     rules.InputTypeMessage,
			ThingIDs: []string{thingID},
		},
		Conditions: []domain.Condition{{
			Type:       domain.ConditionTypeThreshold,
			Field:      "temperature",
			Comparator: rules.ComparatorGT,
			Threshold:  &threshold,
		}},
		Actions: []sdk.RuleAction{{Type: rules.ActionTypeAlarm, Level: 1}},
	}

	rs, err := mainfluxSDK.CreateRules([]sdk.Rule{r}, groupID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	return rs[0]
}

func createTestScript(t *testing.T, mainfluxSDK sdk.SDK) sdk.Script {
	sc := sdk.Script{Name: "script", Script: "return true"}
	scripts, err := mainfluxSDK.CreateScripts([]sdk.Script{sc}, groupID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	return scripts[0]
}

func TestGetRule(t *testing.T) {
	ts := newRulesServer(rulesmocks.NewRuleRepository())
	defer ts.Close()
	mainfluxSDK := newRulesSDK(ts.URL)

	rule := createTestRule(t, mainfluxSDK)

	cases := []struct {
		desc  string
		id    string
		token string
		err   error
		res   sdk.Rule
	}{
		{
			desc:  "get existing rule",
			id:    rule.ID,
			token: token,
			err:   nil,
			res:   rule,
		},
		{
			desc:  "get non-existent rule",
			id:    wrongID,
			token: token,
			err:   createError(sdk.ErrFailedFetch, http.StatusNotFound),
			res:   sdk.Rule{},
		},
		{
			desc:  "get rule with empty token",
			id:    rule.ID,
			token: emptyValue,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   sdk.Rule{},
		},
		{
			desc:  "get rule with invalid token",
			id:    rule.ID,
			token: wrongValue,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   sdk.Rule{},
		},
	}

	for _, tc := range cases {
		res, err := mainfluxSDK.GetRule(tc.id, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, res, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, res))
	}
}

func TestListRulesByThing(t *testing.T) {
	ts := newRulesServer(rulesmocks.NewRuleRepository())
	defer ts.Close()
	mainfluxSDK := newRulesSDK(ts.URL)

	rule := createTestRule(t, mainfluxSDK)

	cases := []struct {
		desc      string
		thingID   string
		token     string
		limit     uint64
		inputType string
		err       error
		res       []sdk.Rule
	}{
		{
			desc:    "list rules by thing",
			thingID: thingID,
			token:   token,
			limit:   limit,
			err:     nil,
			res:     []sdk.Rule{rule},
		},
		{
			desc:    "list rules by thing with limit greater than max",
			thingID: thingID,
			token:   token,
			limit:   invalidLimit,
			err:     createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			res:     nil,
		},
		{
			desc:    "list rules by thing with empty token",
			thingID: thingID,
			token:   emptyValue,
			limit:   limit,
			err:     createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:     nil,
		},
		{
			desc:    "list rules by thing with invalid token",
			thingID: thingID,
			token:   wrongValue,
			limit:   limit,
			err:     createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:     nil,
		},
	}

	for _, tc := range cases {
		pm := sdk.PageMetadata{Offset: offset, Limit: tc.limit, InputType: tc.inputType}
		page, err := mainfluxSDK.ListRulesByThing(tc.thingID, pm, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, page.Rules, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, page.Rules))
	}
}

func TestListRulesByGroup(t *testing.T) {
	ts := newRulesServer(rulesmocks.NewRuleRepository())
	defer ts.Close()
	mainfluxSDK := newRulesSDK(ts.URL)

	rule := createTestRule(t, mainfluxSDK)

	cases := []struct {
		desc      string
		groupID   string
		token     string
		limit     uint64
		inputType string
		err       error
		res       []sdk.Rule
	}{
		{
			desc:    "list rules by group",
			groupID: groupID,
			token:   token,
			limit:   limit,
			err:     nil,
			res:     []sdk.Rule{rule},
		},
		{
			desc:    "list rules by group with limit greater than max",
			groupID: groupID,
			token:   token,
			limit:   invalidLimit,
			err:     createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			res:     nil,
		},
		{
			desc:    "list rules by group with empty token",
			groupID: groupID,
			token:   emptyValue,
			limit:   limit,
			err:     createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:     nil,
		},
		{
			desc:    "list rules by group with invalid token",
			groupID: groupID,
			token:   wrongValue,
			limit:   limit,
			err:     createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:     nil,
		},
	}

	for _, tc := range cases {
		pm := sdk.PageMetadata{Offset: offset, Limit: tc.limit, InputType: tc.inputType}
		page, err := mainfluxSDK.ListRulesByGroup(tc.groupID, pm, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, page.Rules, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, page.Rules))
	}
}

func TestListThingIDsByRule(t *testing.T) {
	ts := newRulesServer(rulesmocks.NewRuleRepository())
	defer ts.Close()
	mainfluxSDK := newRulesSDK(ts.URL)

	rule := createTestRule(t, mainfluxSDK)

	cases := []struct {
		desc   string
		ruleID string
		token  string
		err    error
		res    []string
	}{
		{
			desc:   "list thing IDs by rule",
			ruleID: rule.ID,
			token:  token,
			err:    nil,
			res:    []string{thingID},
		},
		{
			desc:   "list thing IDs by non-existent rule",
			ruleID: wrongID,
			token:  token,
			err:    createError(sdk.ErrFailedFetch, http.StatusNotFound),
			res:    []string{},
		},
		{
			desc:   "list thing IDs by rule with empty token",
			ruleID: rule.ID,
			token:  emptyValue,
			err:    createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:    []string{},
		},
		{
			desc:   "list thing IDs by rule with invalid token",
			ruleID: rule.ID,
			token:  wrongValue,
			err:    createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:    []string{},
		},
	}

	for _, tc := range cases {
		res, err := mainfluxSDK.ListThingIDsByRule(tc.ruleID, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, res, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, res))
	}
}

func TestUpdateRule(t *testing.T) {
	ts := newRulesServer(rulesmocks.NewRuleRepository())
	defer ts.Close()
	mainfluxSDK := newRulesSDK(ts.URL)

	rule := createTestRule(t, mainfluxSDK)
	updated := rule
	updated.Name = "updated"

	cases := []struct {
		desc   string
		rule   sdk.Rule
		ruleID string
		token  string
		err    error
	}{
		{
			desc:   "update existing rule",
			rule:   updated,
			ruleID: rule.ID,
			token:  token,
			err:    nil,
		},
		{
			desc:   "update non-existent rule",
			rule:   updated,
			ruleID: wrongID,
			token:  token,
			err:    createError(sdk.ErrFailedUpdate, http.StatusNotFound),
		},
		{
			desc:   "update rule with invalid request",
			rule:   sdk.Rule{Name: "rule"},
			ruleID: rule.ID,
			token:  token,
			err:    createError(sdk.ErrFailedUpdate, http.StatusBadRequest),
		},
		{
			desc:   "update rule with empty token",
			rule:   updated,
			ruleID: rule.ID,
			token:  emptyValue,
			err:    createError(sdk.ErrFailedUpdate, http.StatusUnauthorized),
		},
		{
			desc:   "update rule with invalid token",
			rule:   updated,
			ruleID: rule.ID,
			token:  wrongValue,
			err:    createError(sdk.ErrFailedUpdate, http.StatusUnauthorized),
		},
	}

	for _, tc := range cases {
		err := mainfluxSDK.UpdateRule(tc.rule, tc.ruleID, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
	}
}

func TestAssignThingsToRule(t *testing.T) {
	ts := newRulesServer(rulesmocks.NewRuleRepository())
	defer ts.Close()
	mainfluxSDK := newRulesSDK(ts.URL)

	rule := createTestRule(t, mainfluxSDK)
	err := mainfluxSDK.UnassignThingsFromRule([]string{thingID}, rule.ID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	cases := []struct {
		desc     string
		thingIDs []string
		ruleID   string
		token    string
		err      error
	}{
		{
			desc:     "assign things to rule",
			thingIDs: []string{thingID},
			ruleID:   rule.ID,
			token:    token,
			err:      nil,
		},
		{
			desc:     "assign already assigned things to rule",
			thingIDs: []string{thingID},
			ruleID:   rule.ID,
			token:    token,
			err:      createError(sdk.ErrFailedUpdate, http.StatusConflict),
		},
		{
			desc:     "assign things to non-existent rule",
			thingIDs: []string{thingID},
			ruleID:   wrongID,
			token:    token,
			err:      createError(sdk.ErrFailedUpdate, http.StatusNotFound),
		},
		{
			desc:     "assign empty list of things to rule",
			thingIDs: []string{},
			ruleID:   rule.ID,
			token:    token,
			err:      createError(sdk.ErrFailedUpdate, http.StatusBadRequest),
		},
		{
			desc:     "assign things to rule with empty token",
			thingIDs: []string{thingID},
			ruleID:   rule.ID,
			token:    emptyValue,
			err:      createError(sdk.ErrFailedUpdate, http.StatusUnauthorized),
		},
		{
			desc:     "assign things to rule with invalid token",
			thingIDs: []string{thingID},
			ruleID:   rule.ID,
			token:    wrongValue,
			err:      createError(sdk.ErrFailedUpdate, http.StatusUnauthorized),
		},
	}

	for _, tc := range cases {
		err := mainfluxSDK.AssignThingsToRule(tc.thingIDs, tc.ruleID, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
	}
}

func TestUnassignThingsFromRule(t *testing.T) {
	ts := newRulesServer(rulesmocks.NewRuleRepository())
	defer ts.Close()
	mainfluxSDK := newRulesSDK(ts.URL)

	rule := createTestRule(t, mainfluxSDK)

	cases := []struct {
		desc     string
		thingIDs []string
		ruleID   string
		token    string
		err      error
	}{
		{
			desc:     "unassign things from rule",
			thingIDs: []string{thingID},
			ruleID:   rule.ID,
			token:    token,
			err:      nil,
		},
		{
			desc:     "unassign things from non-existent rule",
			thingIDs: []string{thingID},
			ruleID:   wrongID,
			token:    token,
			err:      createError(sdk.ErrFailedRemoval, http.StatusNotFound),
		},
		{
			desc:     "unassign empty list of things from rule",
			thingIDs: []string{},
			ruleID:   rule.ID,
			token:    token,
			err:      createError(sdk.ErrFailedRemoval, http.StatusBadRequest),
		},
		{
			desc:     "unassign things from rule with empty token",
			thingIDs: []string{thingID},
			ruleID:   rule.ID,
			token:    emptyValue,
			err:      createError(sdk.ErrFailedRemoval, http.StatusUnauthorized),
		},
		{
			desc:     "unassign things from rule with invalid token",
			thingIDs: []string{thingID},
			ruleID:   rule.ID,
			token:    wrongValue,
			err:      createError(sdk.ErrFailedRemoval, http.StatusUnauthorized),
		},
	}

	for _, tc := range cases {
		err := mainfluxSDK.UnassignThingsFromRule(tc.thingIDs, tc.ruleID, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
	}
}

func TestDeleteRules(t *testing.T) {
	ts := newRulesServer(rulesmocks.NewRuleRepository())
	defer ts.Close()
	mainfluxSDK := newRulesSDK(ts.URL)

	rule := createTestRule(t, mainfluxSDK)

	cases := []struct {
		desc  string
		ids   []string
		token string
		err   error
	}{
		{
			desc:  "delete rules with empty token",
			ids:   []string{rule.ID},
			token: emptyValue,
			err:   createError(sdk.ErrFailedRemoval, http.StatusUnauthorized),
		},
		{
			desc:  "delete rules with invalid token",
			ids:   []string{rule.ID},
			token: wrongValue,
			err:   createError(sdk.ErrFailedRemoval, http.StatusUnauthorized),
		},
		{
			desc:  "delete non-existent rules",
			ids:   []string{wrongID},
			token: token,
			err:   createError(sdk.ErrFailedRemoval, http.StatusNotFound),
		},
		{
			desc:  "delete rules with empty list",
			ids:   []string{},
			token: token,
			err:   createError(sdk.ErrFailedRemoval, http.StatusBadRequest),
		},
		{
			desc:  "delete existing rules",
			ids:   []string{rule.ID},
			token: token,
			err:   nil,
		},
	}

	for _, tc := range cases {
		err := mainfluxSDK.DeleteRules(tc.ids, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
	}
}

func TestListRuleRunsByRule(t *testing.T) {
	repo := rulesmocks.NewRuleRepository()
	ts := newRulesServer(repo)
	defer ts.Close()
	mainfluxSDK := newRulesSDK(ts.URL)

	rule := createTestRule(t, mainfluxSDK)
	run := rules.RuleRun{
		ID:      fmt.Sprintf("%s%012d", uuid.Prefix, 1),
		RuleID:  rule.ID,
		ThingID: thingID,
		Status:  rules.RuleRunStatusSuccess,
	}
	_, err := repo.SaveRuns(context.Background(), run)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	cases := []struct {
		desc   string
		ruleID string
		token  string
		status string
		err    error
		res    []sdk.RuleRun
	}{
		{
			desc:   "list rule runs by rule",
			ruleID: rule.ID,
			token:  token,
			err:    nil,
			res:    []sdk.RuleRun{{ID: run.ID, RuleID: run.RuleID, ThingID: run.ThingID, Status: run.Status}},
		},
		{
			desc:   "list rule runs by rule with invalid status",
			ruleID: rule.ID,
			token:  token,
			status: wrongValue,
			err:    createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			res:    nil,
		},
		{
			desc:   "list rule runs by non-existent rule",
			ruleID: wrongID,
			token:  token,
			err:    createError(sdk.ErrFailedFetch, http.StatusNotFound),
			res:    nil,
		},
		{
			desc:   "list rule runs by rule with empty token",
			ruleID: rule.ID,
			token:  emptyValue,
			err:    createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:    nil,
		},
		{
			desc:   "list rule runs by rule with invalid token",
			ruleID: rule.ID,
			token:  wrongValue,
			err:    createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:    nil,
		},
	}

	for _, tc := range cases {
		pm := sdk.PageMetadata{Offset: offset, Limit: limit, Status: tc.status}
		page, err := mainfluxSDK.ListRuleRunsByRule(tc.ruleID, pm, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, page.Runs, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, page.Runs))
	}
}

func TestListRuleRunsByThing(t *testing.T) {
	repo := rulesmocks.NewRuleRepository()
	ts := newRulesServer(repo)
	defer ts.Close()
	mainfluxSDK := newRulesSDK(ts.URL)

	rule := createTestRule(t, mainfluxSDK)
	run := rules.RuleRun{
		ID:      fmt.Sprintf("%s%012d", uuid.Prefix, 1),
		RuleID:  rule.ID,
		ThingID: thingID,
		Status:  rules.RuleRunStatusSuccess,
	}
	_, err := repo.SaveRuns(context.Background(), run)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	cases := []struct {
		desc    string
		thingID string
		token   string
		status  string
		err     error
		res     []sdk.RuleRun
	}{
		{
			desc:    "list rule runs by thing",
			thingID: thingID,
			token:   token,
			err:     nil,
			res:     []sdk.RuleRun{{ID: run.ID, RuleID: run.RuleID, ThingID: run.ThingID, Status: run.Status}},
		},
		{
			desc:    "list rule runs by thing with invalid status",
			thingID: thingID,
			token:   token,
			status:  wrongValue,
			err:     createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			res:     nil,
		},
		{
			desc:    "list rule runs by thing with empty token",
			thingID: thingID,
			token:   emptyValue,
			err:     createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:     nil,
		},
		{
			desc:    "list rule runs by thing with invalid token",
			thingID: thingID,
			token:   wrongValue,
			err:     createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:     nil,
		},
	}

	for _, tc := range cases {
		pm := sdk.PageMetadata{Offset: offset, Limit: limit, Status: tc.status}
		page, err := mainfluxSDK.ListRuleRunsByThing(tc.thingID, pm, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, page.Runs, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, page.Runs))
	}
}

func TestDeleteRuleRuns(t *testing.T) {
	repo := rulesmocks.NewRuleRepository()
	ts := newRulesServer(repo)
	defer ts.Close()
	mainfluxSDK := newRulesSDK(ts.URL)

	rule := createTestRule(t, mainfluxSDK)
	run := rules.RuleRun{
		ID:      fmt.Sprintf("%s%012d", uuid.Prefix, 1),
		RuleID:  rule.ID,
		ThingID: thingID,
		Status:  rules.RuleRunStatusSuccess,
	}
	_, err := repo.SaveRuns(context.Background(), run)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	cases := []struct {
		desc  string
		ids   []string
		token string
		err   error
	}{
		{
			desc:  "delete rule runs with empty token",
			ids:   []string{run.ID},
			token: emptyValue,
			err:   createError(sdk.ErrFailedRemoval, http.StatusUnauthorized),
		},
		{
			desc:  "delete rule runs with invalid token",
			ids:   []string{run.ID},
			token: wrongValue,
			err:   createError(sdk.ErrFailedRemoval, http.StatusUnauthorized),
		},
		{
			desc:  "delete non-existent rule runs",
			ids:   []string{wrongID},
			token: token,
			err:   createError(sdk.ErrFailedRemoval, http.StatusNotFound),
		},
		{
			desc:  "delete rule runs with empty list",
			ids:   []string{},
			token: token,
			err:   createError(sdk.ErrFailedRemoval, http.StatusBadRequest),
		},
		{
			desc:  "delete existing rule runs",
			ids:   []string{run.ID},
			token: token,
			err:   nil,
		},
	}

	for _, tc := range cases {
		err := mainfluxSDK.DeleteRuleRuns(tc.ids, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
	}
}

func TestListScriptsByGroup(t *testing.T) {
	ts := newRulesServer(rulesmocks.NewRuleRepository())
	defer ts.Close()
	mainfluxSDK := newRulesSDK(ts.URL)

	script := createTestScript(t, mainfluxSDK)

	cases := []struct {
		desc    string
		groupID string
		token   string
		limit   uint64
		err     error
		res     []sdk.Script
	}{
		{
			desc:    "list scripts by group",
			groupID: groupID,
			token:   token,
			limit:   limit,
			err:     nil,
			res:     []sdk.Script{script},
		},
		{
			desc:    "list scripts by group with limit greater than max",
			groupID: groupID,
			token:   token,
			limit:   invalidLimit,
			err:     createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			res:     nil,
		},
		{
			desc:    "list scripts by group with empty token",
			groupID: groupID,
			token:   emptyValue,
			limit:   limit,
			err:     createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:     nil,
		},
		{
			desc:    "list scripts by group with invalid token",
			groupID: groupID,
			token:   wrongValue,
			limit:   limit,
			err:     createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:     nil,
		},
	}

	for _, tc := range cases {
		pm := sdk.PageMetadata{Offset: offset, Limit: tc.limit}
		page, err := mainfluxSDK.ListScriptsByGroup(tc.groupID, pm, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, page.Scripts, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, page.Scripts))
	}
}

func TestGetScript(t *testing.T) {
	ts := newRulesServer(rulesmocks.NewRuleRepository())
	defer ts.Close()
	mainfluxSDK := newRulesSDK(ts.URL)

	script := createTestScript(t, mainfluxSDK)

	cases := []struct {
		desc  string
		id    string
		token string
		err   error
		res   sdk.Script
	}{
		{
			desc:  "get existing script",
			id:    script.ID,
			token: token,
			err:   nil,
			res:   script,
		},
		{
			desc:  "get non-existent script",
			id:    wrongID,
			token: token,
			err:   createError(sdk.ErrFailedFetch, http.StatusNotFound),
			res:   sdk.Script{},
		},
		{
			desc:  "get script with empty token",
			id:    script.ID,
			token: emptyValue,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   sdk.Script{},
		},
		{
			desc:  "get script with invalid token",
			id:    script.ID,
			token: wrongValue,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   sdk.Script{},
		},
	}

	for _, tc := range cases {
		res, err := mainfluxSDK.GetScript(tc.id, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, res, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, res))
	}
}

func TestUpdateScript(t *testing.T) {
	ts := newRulesServer(rulesmocks.NewRuleRepository())
	defer ts.Close()
	mainfluxSDK := newRulesSDK(ts.URL)

	script := createTestScript(t, mainfluxSDK)
	updated := script
	updated.Name = "updated"

	cases := []struct {
		desc     string
		script   sdk.Script
		scriptID string
		token    string
		err      error
	}{
		{
			desc:     "update existing script",
			script:   updated,
			scriptID: script.ID,
			token:    token,
			err:      nil,
		},
		{
			desc:     "update non-existent script",
			script:   updated,
			scriptID: wrongID,
			token:    token,
			err:      createError(sdk.ErrFailedUpdate, http.StatusNotFound),
		},
		{
			desc:     "update script with invalid request",
			script:   sdk.Script{Name: "script"},
			scriptID: script.ID,
			token:    token,
			err:      createError(sdk.ErrFailedUpdate, http.StatusBadRequest),
		},
		{
			desc:     "update script with empty token",
			script:   updated,
			scriptID: script.ID,
			token:    emptyValue,
			err:      createError(sdk.ErrFailedUpdate, http.StatusUnauthorized),
		},
		{
			desc:     "update script with invalid token",
			script:   updated,
			scriptID: script.ID,
			token:    wrongValue,
			err:      createError(sdk.ErrFailedUpdate, http.StatusUnauthorized),
		},
	}

	for _, tc := range cases {
		err := mainfluxSDK.UpdateScript(tc.script, tc.scriptID, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
	}
}

func TestDeleteScripts(t *testing.T) {
	ts := newRulesServer(rulesmocks.NewRuleRepository())
	defer ts.Close()
	mainfluxSDK := newRulesSDK(ts.URL)

	script := createTestScript(t, mainfluxSDK)

	cases := []struct {
		desc  string
		ids   []string
		token string
		err   error
	}{
		{
			desc:  "delete scripts with empty token",
			ids:   []string{script.ID},
			token: emptyValue,
			err:   createError(sdk.ErrFailedRemoval, http.StatusUnauthorized),
		},
		{
			desc:  "delete scripts with invalid token",
			ids:   []string{script.ID},
			token: wrongValue,
			err:   createError(sdk.ErrFailedRemoval, http.StatusUnauthorized),
		},
		{
			desc:  "delete non-existent scripts",
			ids:   []string{wrongID},
			token: token,
			err:   createError(sdk.ErrFailedRemoval, http.StatusNotFound),
		},
		{
			desc:  "delete scripts with empty list",
			ids:   []string{},
			token: token,
			err:   createError(sdk.ErrFailedRemoval, http.StatusBadRequest),
		},
		{
			desc:  "delete existing scripts",
			ids:   []string{script.ID},
			token: token,
			err:   nil,
		},
	}

	for _, tc := range cases {
		err := mainfluxSDK.DeleteScripts(tc.ids, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
	}
}
