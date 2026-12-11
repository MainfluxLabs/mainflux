// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package sdk_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MainfluxLabs/mainflux/consumers/alarms"
	httpapi "github.com/MainfluxLabs/mainflux/consumers/alarms/api/http"
	almocks "github.com/MainfluxLabs/mainflux/consumers/alarms/mocks"
	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/mocks"
	sdk "github.com/MainfluxLabs/mainflux/pkg/sdk/go"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"github.com/MainfluxLabs/mainflux/things"
	"github.com/opentracing/opentracing-go/mocktracer"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	alarmSubtopic = "sensors"
	alarmProtocol = "mqtt"
	alarmLevel    = 1
	alarmCreated  = 1700000000000000000
	jsonFormat    = "json"
	timeFormat    = ""
)

func newAlarmsServer(repo alarms.AlarmRepository) *httptest.Server {
	ths := mocks.NewThingsService(
		nil,
		map[string]things.Thing{
			token:   {ID: thingID, GroupID: groupID},
			thingID: {ID: thingID, GroupID: groupID},
		},
		map[string]things.Group{token: {ID: groupID, OrgID: orgID}},
	)
	ac := mocks.NewAuthService("", usersList, nil)
	svc := alarms.New(ths, repo, uuid.NewMock())
	return httptest.NewServer(httpapi.MakeHandler(mocktracer.New(), svc, ac, logger.NewMock()))
}

func newAlarmsSDK(url string) sdk.SDK {
	return sdk.NewSDK(sdk.Config{
		AlarmsURL:       url,
		MsgContentType:  contentType,
		TLSVerification: false,
	})
}

func saveTestAlarm(t *testing.T, repo alarms.AlarmRepository) alarms.Alarm {
	alarm := alarms.Alarm{
		ID:       fmt.Sprintf("%s%012d", uuid.Prefix, 1),
		ThingID:  thingID,
		GroupID:  groupID,
		Subtopic: alarmSubtopic,
		Protocol: alarmProtocol,
		Level:    alarmLevel,
		Status:   alarms.StatusActive,
		Created:  alarmCreated,
	}

	err := repo.Save(context.Background(), alarm)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	return alarm
}

func toSDKAlarm(alarm alarms.Alarm) sdk.Alarm {
	return sdk.Alarm{
		ID:       alarm.ID,
		ThingID:  alarm.ThingID,
		GroupID:  alarm.GroupID,
		Subtopic: alarm.Subtopic,
		Protocol: alarm.Protocol,
		Level:    alarm.Level,
		Status:   alarm.Status,
		Created:  alarm.Created,
	}
}

func TestListAlarmsByThing(t *testing.T) {
	repo := almocks.NewAlarmRepository()
	ts := newAlarmsServer(repo)
	defer ts.Close()
	mainfluxSDK := newAlarmsSDK(ts.URL)

	alarm := toSDKAlarm(saveTestAlarm(t, repo))

	cases := []struct {
		desc    string
		thingID string
		token   string
		limit   uint64
		status  string
		err     error
		res     []sdk.Alarm
	}{
		{
			desc:    "list alarms by thing",
			thingID: thingID,
			token:   token,
			limit:   limit,
			err:     nil,
			res:     []sdk.Alarm{alarm},
		},
		{
			desc:    "list alarms by thing filtered by status",
			thingID: thingID,
			token:   token,
			limit:   limit,
			status:  alarms.StatusCleared,
			err:     nil,
			res:     []sdk.Alarm{},
		},
		{
			desc:    "list alarms by thing with invalid status",
			thingID: thingID,
			token:   token,
			limit:   limit,
			status:  wrongValue,
			err:     createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			res:     nil,
		},
		{
			desc:    "list alarms by thing with limit greater than max",
			thingID: thingID,
			token:   token,
			limit:   invalidLimit,
			err:     createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			res:     nil,
		},
		{
			desc:    "list alarms by thing with empty token",
			thingID: thingID,
			token:   emptyValue,
			limit:   limit,
			err:     createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:     nil,
		},
		{
			desc:    "list alarms by thing with invalid token",
			thingID: thingID,
			token:   wrongValue,
			limit:   limit,
			err:     createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:     nil,
		},
	}

	for _, tc := range cases {
		pm := sdk.PageMetadata{Offset: offset, Limit: tc.limit, Status: tc.status}
		page, err := mainfluxSDK.ListAlarmsByThing(tc.thingID, pm, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, page.Alarms, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, page.Alarms))
	}
}

func TestListAlarmsByGroup(t *testing.T) {
	repo := almocks.NewAlarmRepository()
	ts := newAlarmsServer(repo)
	defer ts.Close()
	mainfluxSDK := newAlarmsSDK(ts.URL)

	alarm := toSDKAlarm(saveTestAlarm(t, repo))

	cases := []struct {
		desc    string
		groupID string
		token   string
		limit   uint64
		err     error
		res     []sdk.Alarm
	}{
		{
			desc:    "list alarms by group",
			groupID: groupID,
			token:   token,
			limit:   limit,
			err:     nil,
			res:     []sdk.Alarm{alarm},
		},
		{
			desc:    "list alarms by group with limit greater than max",
			groupID: groupID,
			token:   token,
			limit:   invalidLimit,
			err:     createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			res:     nil,
		},
		{
			desc:    "list alarms by group with empty token",
			groupID: groupID,
			token:   emptyValue,
			limit:   limit,
			err:     createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:     nil,
		},
		{
			desc:    "list alarms by group with invalid token",
			groupID: groupID,
			token:   wrongValue,
			limit:   limit,
			err:     createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:     nil,
		},
	}

	for _, tc := range cases {
		pm := sdk.PageMetadata{Offset: offset, Limit: tc.limit}
		page, err := mainfluxSDK.ListAlarmsByGroup(tc.groupID, pm, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, page.Alarms, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, page.Alarms))
	}
}

func TestListAlarmsByOrg(t *testing.T) {
	repo := almocks.NewAlarmRepository()
	ts := newAlarmsServer(repo)
	defer ts.Close()
	mainfluxSDK := newAlarmsSDK(ts.URL)

	alarm := toSDKAlarm(saveTestAlarm(t, repo))

	cases := []struct {
		desc  string
		orgID string
		token string
		limit uint64
		err   error
		res   []sdk.Alarm
	}{
		{
			desc:  "list alarms by org",
			orgID: orgID,
			token: token,
			limit: limit,
			err:   nil,
			res:   []sdk.Alarm{alarm},
		},
		{
			desc:  "list alarms by org with limit greater than max",
			orgID: orgID,
			token: token,
			limit: invalidLimit,
			err:   createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			res:   nil,
		},
		{
			desc:  "list alarms by org with empty token",
			orgID: orgID,
			token: emptyValue,
			limit: limit,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   nil,
		},
	}

	for _, tc := range cases {
		pm := sdk.PageMetadata{Offset: offset, Limit: tc.limit}
		page, err := mainfluxSDK.ListAlarmsByOrg(tc.orgID, pm, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, page.Alarms, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, page.Alarms))
	}
}

func TestGetAlarm(t *testing.T) {
	repo := almocks.NewAlarmRepository()
	ts := newAlarmsServer(repo)
	defer ts.Close()
	mainfluxSDK := newAlarmsSDK(ts.URL)

	alarm := toSDKAlarm(saveTestAlarm(t, repo))

	cases := []struct {
		desc  string
		id    string
		token string
		err   error
		res   sdk.Alarm
	}{
		{
			desc:  "get existing alarm",
			id:    alarm.ID,
			token: token,
			err:   nil,
			res:   alarm,
		},
		{
			desc:  "get non-existent alarm",
			id:    wrongID,
			token: token,
			err:   createError(sdk.ErrFailedFetch, http.StatusNotFound),
			res:   sdk.Alarm{},
		},
		{
			desc:  "get alarm with empty token",
			id:    alarm.ID,
			token: emptyValue,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   sdk.Alarm{},
		},
		{
			desc:  "get alarm with invalid token",
			id:    alarm.ID,
			token: wrongValue,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   sdk.Alarm{},
		},
	}

	for _, tc := range cases {
		res, err := mainfluxSDK.GetAlarm(tc.id, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, res, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, res))
	}
}

func TestUpdateAlarmStatus(t *testing.T) {
	repo := almocks.NewAlarmRepository()
	ts := newAlarmsServer(repo)
	defer ts.Close()
	mainfluxSDK := newAlarmsSDK(ts.URL)

	alarm := saveTestAlarm(t, repo)

	cases := []struct {
		desc    string
		status  string
		alarmID string
		token   string
		err     error
	}{
		{
			desc:    "update existing alarm status",
			status:  alarms.StatusNoted,
			alarmID: alarm.ID,
			token:   token,
			err:     nil,
		},
		{
			desc:    "update non-existent alarm status",
			status:  alarms.StatusNoted,
			alarmID: wrongID,
			token:   token,
			err:     createError(sdk.ErrFailedUpdate, http.StatusNotFound),
		},
		{
			desc:    "update alarm status with invalid status",
			status:  wrongValue,
			alarmID: alarm.ID,
			token:   token,
			err:     createError(sdk.ErrFailedUpdate, http.StatusBadRequest),
		},
		{
			desc:    "update alarm status with empty token",
			status:  alarms.StatusNoted,
			alarmID: alarm.ID,
			token:   emptyValue,
			err:     createError(sdk.ErrFailedUpdate, http.StatusUnauthorized),
		},
		{
			desc:    "update alarm status with invalid token",
			status:  alarms.StatusNoted,
			alarmID: alarm.ID,
			token:   wrongValue,
			err:     createError(sdk.ErrFailedUpdate, http.StatusUnauthorized),
		},
	}

	for _, tc := range cases {
		err := mainfluxSDK.UpdateAlarmStatus(tc.status, tc.alarmID, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
	}
}

func TestDeleteAlarms(t *testing.T) {
	repo := almocks.NewAlarmRepository()
	ts := newAlarmsServer(repo)
	defer ts.Close()
	mainfluxSDK := newAlarmsSDK(ts.URL)

	alarm := saveTestAlarm(t, repo)

	cases := []struct {
		desc  string
		ids   []string
		token string
		err   error
	}{
		{
			desc:  "delete alarms with empty token",
			ids:   []string{alarm.ID},
			token: emptyValue,
			err:   createError(sdk.ErrFailedRemoval, http.StatusUnauthorized),
		},
		{
			desc:  "delete alarms with invalid token",
			ids:   []string{alarm.ID},
			token: wrongValue,
			err:   createError(sdk.ErrFailedRemoval, http.StatusUnauthorized),
		},
		{
			desc:  "delete non-existent alarms",
			ids:   []string{wrongID},
			token: token,
			err:   createError(sdk.ErrFailedRemoval, http.StatusNotFound),
		},
		{
			desc:  "delete alarms with empty list",
			ids:   []string{},
			token: token,
			err:   createError(sdk.ErrFailedRemoval, http.StatusBadRequest),
		},
		{
			desc:  "delete existing alarms",
			ids:   []string{alarm.ID},
			token: token,
			err:   nil,
		},
	}

	for _, tc := range cases {
		err := mainfluxSDK.DeleteAlarms(tc.ids, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
	}
}

func TestExportAlarmsByThing(t *testing.T) {
	repo := almocks.NewAlarmRepository()
	ts := newAlarmsServer(repo)
	defer ts.Close()
	mainfluxSDK := newAlarmsSDK(ts.URL)

	alarm := saveTestAlarm(t, repo)
	page := alarms.AlarmsPage{Total: 1, Alarms: []alarms.Alarm{alarm}}
	file, err := httpapi.ConvertToJSONFile(page, timeFormat)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	cases := []struct {
		desc    string
		thingID string
		convert string
		token   string
		err     error
		res     []byte
	}{
		{
			desc:    "export alarms by thing",
			thingID: thingID,
			convert: jsonFormat,
			token:   token,
			err:     nil,
			res:     file,
		},
		{
			desc:    "export alarms by thing with invalid format",
			thingID: thingID,
			convert: wrongValue,
			token:   token,
			err:     createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			res:     nil,
		},
		{
			desc:    "export alarms by thing with empty token",
			thingID: thingID,
			convert: jsonFormat,
			token:   emptyValue,
			err:     createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:     nil,
		},
		{
			desc:    "export alarms by thing with invalid token",
			thingID: thingID,
			convert: jsonFormat,
			token:   wrongValue,
			err:     createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:     nil,
		},
	}

	for _, tc := range cases {
		pm := sdk.PageMetadata{Offset: offset, Limit: limit}
		res, err := mainfluxSDK.ExportAlarmsByThing(tc.thingID, pm, tc.convert, timeFormat, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, res, fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.res, res))
	}
}
