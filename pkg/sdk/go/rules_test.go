// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package sdk_test

import (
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

func newRulesServer() *httptest.Server {
	ths := mocks.NewThingsServiceClient(
		nil,
		map[string]things.Thing{
			token:   {ID: thingID, GroupID: groupID},
			thingID: {ID: thingID, GroupID: groupID},
		},
		map[string]things.Group{token: {ID: groupID}},
	)
	ac := mocks.NewAuthService("", usersList, nil)
	svc := rules.New(rulesmocks.NewRuleRepository(), ths, rulesmocks.NewPublisher(),
		uuid.NewMock(), logger.NewMock())
	return httptest.NewServer(httpapi.MakeHandler(mocktracer.New(), svc, ac, logger.NewMock()))
}

func TestCreateRules(t *testing.T) {
	ts := newRulesServer()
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
				Type:       rules.ConditionTypeThreshold,
				Field:      "temperature",
				Comparator: rules.ComparatorGT,
				Threshold:  &threshold,
			},
			{
				Type:     rules.ConditionTypeScript,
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
	ts := newRulesServer()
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
