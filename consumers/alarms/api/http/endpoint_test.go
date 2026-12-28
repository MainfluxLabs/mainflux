// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package http_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MainfluxLabs/mainflux/consumers/alarms"
	httpapi "github.com/MainfluxLabs/mainflux/consumers/alarms/api/http"
	alarmmocks "github.com/MainfluxLabs/mainflux/consumers/alarms/mocks"
	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	pkgmocks "github.com/MainfluxLabs/mainflux/pkg/mocks"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"github.com/MainfluxLabs/mainflux/things"
	"github.com/opentracing/opentracing-go/mocktracer"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	token       = "admin@example.com"
	wrongValue  = "wrong-value"
	emptyValue  = ""
	contentType = "application/json"
	thingID     = "5384fb1c-d0ae-4cbe-be52-c54223150fe0"
	groupID     = "574106f7-030e-4881-8ab0-151195c29f94"
	orgID       = "7e3d5e48-b0b4-4d7b-9d6a-c81f40e30e2c"
	ruleID      = "5384fb1c-d0ae-4cbe-be52-c54223150fe1"
	subtopic    = "sensors"
	protocol    = "mqtt"
	ruleSub     = "alarms.rule"
)

type alarmRes struct {
	ID       string           `json:"id"`
	ThingID  string           `json:"thing_id"`
	GroupID  string           `json:"group_id"`
	RuleID   string           `json:"rule_id"`
	Subtopic string           `json:"subtopic"`
	Protocol string           `json:"protocol"`
	Rule     *domain.RuleInfo `json:"rule,omitempty"`
	Level    int32            `json:"level"`
	Status   string           `json:"status"`
	Created  int64            `json:"created"`
}

type alarmsPageRes struct {
	Total  uint64     `json:"total"`
	Offset uint64     `json:"offset"`
	Limit  uint64     `json:"limit"`
	Alarms []alarmRes `json:"alarms"`
}

type alarmStatRes struct {
	Level  int32  `json:"level"`
	Status string `json:"status"`
	Count  uint64 `json:"count"`
}

type alarmStatsRes struct {
	Counts []alarmStatRes `json:"counts"`
}

func newService() alarms.Service {
	ths := pkgmocks.NewThingsService(
		nil,
		map[string]things.Thing{
			token:   {ID: thingID, GroupID: groupID},
			thingID: {ID: thingID, GroupID: groupID},
		},
		map[string]things.Group{
			token: {ID: groupID, OrgID: orgID},
		},
	)
	alarmRepo := alarmmocks.NewAlarmRepository()
	idp := uuid.NewMock()

	return alarms.New(ths, alarmRepo, idp)
}

func newHTTPServer(svc alarms.Service) *httptest.Server {
	log := logger.NewMock()
	ac := pkgmocks.NewAuthService("", nil, nil)
	mux := httpapi.MakeHandler(mocktracer.New(), svc, ac, log)
	return httptest.NewServer(mux)
}

func toJSON(data any) string {
	b, _ := json.Marshal(data)
	return string(b)
}

type testRequest struct {
	client      *http.Client
	method      string
	url         string
	contentType string
	token       string
	body        io.Reader
}

func (tr testRequest) make() (*http.Response, error) {
	req, err := http.NewRequest(tr.method, tr.url, tr.body)
	if err != nil {
		return nil, err
	}
	if tr.token != emptyValue {
		req.Header.Set("Authorization", apiutil.BearerPrefix+tr.token)
	}
	if tr.contentType != emptyValue {
		req.Header.Set("Content-Type", tr.contentType)
	}
	return tr.client.Do(req)
}

func saveAlarms(t *testing.T, svc alarms.Service, n int) []alarmRes {
	t.Helper()

	tt, th := 25.0, 80.0
	ri := domain.RuleInfo{
		Conditions: []domain.Condition{
			{Field: "temp", Comparator: ">", Threshold: &tt},
			{Field: "hum", Comparator: ">", Threshold: &th},
		},
		Operator: "AND",
	}
	ruleInfo, err := json.Marshal(ri)
	require.Nil(t, err)

	saved := make([]alarmRes, n)
	for i := range n {
		a := protomfx.Alarm{
			ThingId:  thingID,
			Subtopic: subtopic,
			Protocol: protocol,
			Created:  int64(1000000 + i),
			Level:    int32(i % 3),
			RuleId:   ruleID,
			RuleInfo: ruleInfo,
		}
		err := svc.ConsumeAlarm(ruleSub, a)
		require.Nil(t, err, fmt.Sprintf("unexpected error saving alarm %d: %s", i+1, err))

		saved[i] = alarmRes{
			ID:       fmt.Sprintf("%s%012d", uuid.Prefix, i+1),
			ThingID:  a.ThingId,
			GroupID:  groupID,
			RuleID:   a.RuleId,
			Subtopic: a.Subtopic,
			Protocol: a.Protocol,
			Rule:     &ri,
			Level:    a.Level,
			Status:   alarms.StatusActive,
			Created:  a.Created,
		}
	}

	return saved
}

func TestListAlarmsByGroup(t *testing.T) {
	svc := newService()
	ts := newHTTPServer(svc)
	defer ts.Close()

	n := 10
	saveAlarms(t, svc, n)

	cases := []struct {
		desc   string
		auth   string
		url    string
		status int
		size   int
	}{
		{
			desc:   "list alarms by group",
			auth:   token,
			url:    fmt.Sprintf("%s/groups/%s/alarms?limit=%d&offset=0", ts.URL, groupID, n),
			status: http.StatusOK,
			size:   n,
		},
		{
			desc:   "list alarms by group with default limit",
			auth:   token,
			url:    fmt.Sprintf("%s/groups/%s/alarms", ts.URL, groupID),
			status: http.StatusOK,
			size:   n,
		},
		{
			desc:   "list alarms by group with limit",
			auth:   token,
			url:    fmt.Sprintf("%s/groups/%s/alarms?limit=5&offset=0", ts.URL, groupID),
			status: http.StatusOK,
			size:   5,
		},
		{
			desc:   "list alarms by group with offset",
			auth:   token,
			url:    fmt.Sprintf("%s/groups/%s/alarms?limit=%d&offset=%d", ts.URL, groupID, n, n-1),
			status: http.StatusOK,
			size:   1,
		},
		{
			desc:   "list alarms by group with limit exceeding max",
			auth:   token,
			url:    fmt.Sprintf("%s/groups/%s/alarms?limit=201", ts.URL, groupID),
			status: http.StatusBadRequest,
			size:   0,
		},
		{
			desc:   "list alarms by group with invalid limit",
			auth:   token,
			url:    fmt.Sprintf("%s/groups/%s/alarms?limit=invalid", ts.URL, groupID),
			status: http.StatusBadRequest,
			size:   0,
		},
		{
			desc:   "list alarms by group with invalid offset",
			auth:   token,
			url:    fmt.Sprintf("%s/groups/%s/alarms?offset=invalid", ts.URL, groupID),
			status: http.StatusBadRequest,
			size:   0,
		},
		{
			desc:   "list alarms by group with wrong group ID",
			auth:   token,
			url:    fmt.Sprintf("%s/groups/%s/alarms?limit=%d", ts.URL, wrongValue, n),
			status: http.StatusForbidden,
			size:   0,
		},
		{
			desc:   "list alarms by group with empty token",
			auth:   emptyValue,
			url:    fmt.Sprintf("%s/groups/%s/alarms?limit=%d", ts.URL, groupID, n),
			status: http.StatusUnauthorized,
			size:   0,
		},
		{
			desc:   "list alarms by group with wrong token",
			auth:   wrongValue,
			url:    fmt.Sprintf("%s/groups/%s/alarms?limit=%d", ts.URL, groupID, n),
			status: http.StatusUnauthorized,
			size:   0,
		},
		{
			desc:   "list alarms by group ordered by level descending",
			auth:   token,
			url:    fmt.Sprintf("%s/groups/%s/alarms?limit=%d&order=level&dir=desc", ts.URL, groupID, n),
			status: http.StatusOK,
			size:   n,
		},
		{
			desc:   "list alarms by group with level",
			auth:   token,
			url:    fmt.Sprintf("%s/groups/%s/alarms?limit=%d&level=1", ts.URL, groupID, n),
			status: http.StatusOK,
			size:   3,
		},
		{
			desc:   "list alarms by group with several levels",
			auth:   token,
			url:    fmt.Sprintf("%s/groups/%s/alarms?limit=%d&level=1,2", ts.URL, groupID, n),
			status: http.StatusOK,
			size:   6,
		},
		{
			desc:   "list alarms by group with level out of range",
			auth:   token,
			url:    fmt.Sprintf("%s/groups/%s/alarms?limit=%d&level=1,6", ts.URL, groupID, n),
			status: http.StatusBadRequest,
			size:   0,
		},
		{
			desc:   "list alarms by group with invalid level",
			auth:   token,
			url:    fmt.Sprintf("%s/groups/%s/alarms?limit=%d&level=1,invalid", ts.URL, groupID, n),
			status: http.StatusBadRequest,
			size:   0,
		},
		{
			desc:   "list alarms by group ordered by status ascending",
			auth:   token,
			url:    fmt.Sprintf("%s/groups/%s/alarms?limit=%d&order=status&dir=asc", ts.URL, groupID, n),
			status: http.StatusOK,
			size:   n,
		},
		{
			desc:   "list alarms by group with invalid order field",
			auth:   token,
			url:    fmt.Sprintf("%s/groups/%s/alarms?limit=%d&order=invalid", ts.URL, groupID, n),
			status: http.StatusBadRequest,
			size:   0,
		},
	}

	for _, tc := range cases {
		req := testRequest{
			client: ts.Client(),
			method: http.MethodGet,
			url:    tc.url,
			token:  tc.auth,
		}
		res, err := req.make()
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s\n", tc.desc, err))

		var page alarmsPageRes
		json.NewDecoder(res.Body).Decode(&page)
		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status %d got %d\n", tc.desc, tc.status, res.StatusCode))
		assert.Equal(t, tc.size, len(page.Alarms), fmt.Sprintf("%s: expected size %d got %d\n", tc.desc, tc.size, len(page.Alarms)))
	}
}

func TestListAlarmsByThing(t *testing.T) {
	svc := newService()
	ts := newHTTPServer(svc)
	defer ts.Close()

	n := 10
	saveAlarms(t, svc, n)

	cases := []struct {
		desc   string
		auth   string
		url    string
		status int
		size   int
	}{
		{
			desc:   "list alarms by thing",
			auth:   token,
			url:    fmt.Sprintf("%s/things/%s/alarms?limit=%d&offset=0", ts.URL, thingID, n),
			status: http.StatusOK,
			size:   n,
		},
		{
			desc:   "list alarms by thing with default limit",
			auth:   token,
			url:    fmt.Sprintf("%s/things/%s/alarms", ts.URL, thingID),
			status: http.StatusOK,
			size:   n,
		},
		{
			desc:   "list alarms by thing with limit",
			auth:   token,
			url:    fmt.Sprintf("%s/things/%s/alarms?limit=5&offset=0", ts.URL, thingID),
			status: http.StatusOK,
			size:   5,
		},
		{
			desc:   "list alarms by thing with offset",
			auth:   token,
			url:    fmt.Sprintf("%s/things/%s/alarms?limit=%d&offset=%d", ts.URL, thingID, n, n-1),
			status: http.StatusOK,
			size:   1,
		},
		{
			desc:   "list alarms by thing with limit exceeding max",
			auth:   token,
			url:    fmt.Sprintf("%s/things/%s/alarms?limit=201", ts.URL, thingID),
			status: http.StatusBadRequest,
			size:   0,
		},
		{
			desc:   "list alarms by thing with invalid limit",
			auth:   token,
			url:    fmt.Sprintf("%s/things/%s/alarms?limit=invalid", ts.URL, thingID),
			status: http.StatusBadRequest,
			size:   0,
		},
		{
			desc:   "list alarms by thing with wrong thing ID",
			auth:   token,
			url:    fmt.Sprintf("%s/things/%s/alarms?limit=%d", ts.URL, wrongValue, n),
			status: http.StatusForbidden,
			size:   0,
		},
		{
			desc:   "list alarms by thing with empty token",
			auth:   emptyValue,
			url:    fmt.Sprintf("%s/things/%s/alarms?limit=%d", ts.URL, thingID, n),
			status: http.StatusUnauthorized,
			size:   0,
		},
		{
			desc:   "list alarms by thing with wrong token",
			auth:   wrongValue,
			url:    fmt.Sprintf("%s/things/%s/alarms?limit=%d", ts.URL, thingID, n),
			status: http.StatusUnauthorized,
			size:   0,
		},
		{
			desc:   "list alarms by thing ordered by level descending",
			auth:   token,
			url:    fmt.Sprintf("%s/things/%s/alarms?limit=%d&order=level&dir=desc", ts.URL, thingID, n),
			status: http.StatusOK,
			size:   n,
		},
		{
			desc:   "list alarms by thing with level",
			auth:   token,
			url:    fmt.Sprintf("%s/things/%s/alarms?limit=%d&level=1", ts.URL, thingID, n),
			status: http.StatusOK,
			size:   3,
		},
		{
			desc:   "list alarms by thing with several levels",
			auth:   token,
			url:    fmt.Sprintf("%s/things/%s/alarms?limit=%d&level=1,2", ts.URL, thingID, n),
			status: http.StatusOK,
			size:   6,
		},
		{
			desc:   "list alarms by thing with level out of range",
			auth:   token,
			url:    fmt.Sprintf("%s/things/%s/alarms?limit=%d&level=1,6", ts.URL, thingID, n),
			status: http.StatusBadRequest,
			size:   0,
		},
		{
			desc:   "list alarms by thing with invalid level",
			auth:   token,
			url:    fmt.Sprintf("%s/things/%s/alarms?limit=%d&level=1,invalid", ts.URL, thingID, n),
			status: http.StatusBadRequest,
			size:   0,
		},
		{
			desc:   "list alarms by thing ordered by status ascending",
			auth:   token,
			url:    fmt.Sprintf("%s/things/%s/alarms?limit=%d&order=status&dir=asc", ts.URL, thingID, n),
			status: http.StatusOK,
			size:   n,
		},
		{
			desc:   "list alarms by thing with invalid order field",
			auth:   token,
			url:    fmt.Sprintf("%s/things/%s/alarms?limit=%d&order=invalid", ts.URL, thingID, n),
			status: http.StatusBadRequest,
			size:   0,
		},
	}

	for _, tc := range cases {
		req := testRequest{
			client: ts.Client(),
			method: http.MethodGet,
			url:    tc.url,
			token:  tc.auth,
		}
		res, err := req.make()
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s\n", tc.desc, err))

		var page alarmsPageRes
		json.NewDecoder(res.Body).Decode(&page)
		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status %d got %d\n", tc.desc, tc.status, res.StatusCode))
		assert.Equal(t, tc.size, len(page.Alarms), fmt.Sprintf("%s: expected size %d got %d\n", tc.desc, tc.size, len(page.Alarms)))
	}
}

func TestListAlarmsByOrg(t *testing.T) {
	svc := newService()
	ts := newHTTPServer(svc)
	defer ts.Close()

	n := 5
	saveAlarms(t, svc, n)

	cases := []struct {
		desc   string
		auth   string
		url    string
		status int
		size   int
	}{
		{
			desc:   "list alarms by org",
			auth:   token,
			url:    fmt.Sprintf("%s/orgs/%s/alarms?limit=%d&offset=0", ts.URL, orgID, n),
			status: http.StatusOK,
			size:   n,
		},
		{
			desc:   "list alarms by org with level",
			auth:   token,
			url:    fmt.Sprintf("%s/orgs/%s/alarms?limit=%d&level=1", ts.URL, orgID, n),
			status: http.StatusOK,
			size:   2,
		},
		{
			desc:   "list alarms by org with several levels",
			auth:   token,
			url:    fmt.Sprintf("%s/orgs/%s/alarms?limit=%d&level=1,2", ts.URL, orgID, n),
			status: http.StatusOK,
			size:   3,
		},
		{
			desc:   "list alarms by org with level out of range",
			auth:   token,
			url:    fmt.Sprintf("%s/orgs/%s/alarms?limit=%d&level=1,6", ts.URL, orgID, n),
			status: http.StatusBadRequest,
			size:   0,
		},
		{
			desc:   "list alarms by org with invalid level",
			auth:   token,
			url:    fmt.Sprintf("%s/orgs/%s/alarms?limit=%d&level=1,invalid", ts.URL, orgID, n),
			status: http.StatusBadRequest,
			size:   0,
		},
		{
			desc:   "list alarms by org with wrong org ID",
			auth:   token,
			url:    fmt.Sprintf("%s/orgs/%s/alarms?limit=%d", ts.URL, wrongValue, n),
			status: http.StatusOK,
			size:   0,
		},
		{
			desc:   "list alarms by org with limit exceeding max",
			auth:   token,
			url:    fmt.Sprintf("%s/orgs/%s/alarms?limit=201", ts.URL, orgID),
			status: http.StatusBadRequest,
			size:   0,
		},
		{
			desc:   "list alarms by org with empty token",
			auth:   emptyValue,
			url:    fmt.Sprintf("%s/orgs/%s/alarms?limit=%d", ts.URL, orgID, n),
			status: http.StatusUnauthorized,
			size:   0,
		},
	}

	for _, tc := range cases {
		req := testRequest{
			client: ts.Client(),
			method: http.MethodGet,
			url:    tc.url,
			token:  tc.auth,
		}
		res, err := req.make()
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s\n", tc.desc, err))

		var page alarmsPageRes
		json.NewDecoder(res.Body).Decode(&page)
		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status %d got %d\n", tc.desc, tc.status, res.StatusCode))
		assert.Equal(t, tc.size, len(page.Alarms), fmt.Sprintf("%s: expected size %d got %d\n", tc.desc, tc.size, len(page.Alarms)))
	}
}

func TestViewAlarmStatsByGroup(t *testing.T) {
	svc := newService()
	ts := newHTTPServer(svc)
	defer ts.Close()

	saveAlarms(t, svc, 5)
	counts := []alarmStatRes{
		{Level: 0, Status: alarms.StatusActive, Count: 2},
		{Level: 1, Status: alarms.StatusActive, Count: 2},
		{Level: 2, Status: alarms.StatusActive, Count: 1},
	}

	cases := []struct {
		desc   string
		auth   string
		url    string
		status int
		counts []alarmStatRes
	}{
		{
			desc:   "get alarm stats by group",
			auth:   token,
			url:    fmt.Sprintf("%s/groups/%s/alarms/stats", ts.URL, groupID),
			status: http.StatusOK,
			counts: counts,
		},
		{
			desc:   "get alarm stats by group with wrong group ID",
			auth:   token,
			url:    fmt.Sprintf("%s/groups/%s/alarms/stats", ts.URL, wrongValue),
			status: http.StatusForbidden,
			counts: nil,
		},
		{
			desc:   "get alarm stats by group with empty token",
			auth:   emptyValue,
			url:    fmt.Sprintf("%s/groups/%s/alarms/stats", ts.URL, groupID),
			status: http.StatusUnauthorized,
			counts: nil,
		},
		{
			desc:   "get alarm stats by group with wrong token",
			auth:   wrongValue,
			url:    fmt.Sprintf("%s/groups/%s/alarms/stats", ts.URL, groupID),
			status: http.StatusUnauthorized,
			counts: nil,
		},
	}

	for _, tc := range cases {
		req := testRequest{
			client: ts.Client(),
			method: http.MethodGet,
			url:    tc.url,
			token:  tc.auth,
		}
		res, err := req.make()
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s\n", tc.desc, err))

		var body alarmStatsRes
		json.NewDecoder(res.Body).Decode(&body)
		statusMsg := fmt.Sprintf(
			"%s: expected status %d got %d\n",
			tc.desc,
			tc.status,
			res.StatusCode,
		)
		assert.Equal(t, tc.status, res.StatusCode, statusMsg)
		assert.Equal(t, tc.counts, body.Counts, fmt.Sprintf("%s: counts mismatch\n", tc.desc))
	}
}

func TestViewAlarmStatsByOrg(t *testing.T) {
	svc := newService()
	ts := newHTTPServer(svc)
	defer ts.Close()

	saveAlarms(t, svc, 5)
	counts := []alarmStatRes{
		{Level: 0, Status: alarms.StatusActive, Count: 2},
		{Level: 1, Status: alarms.StatusActive, Count: 2},
		{Level: 2, Status: alarms.StatusActive, Count: 1},
	}

	cases := []struct {
		desc   string
		auth   string
		url    string
		status int
		counts []alarmStatRes
	}{
		{
			desc:   "get alarm stats by org",
			auth:   token,
			url:    fmt.Sprintf("%s/orgs/%s/alarms/stats", ts.URL, orgID),
			status: http.StatusOK,
			counts: counts,
		},
		{
			desc:   "get alarm stats by org with wrong org ID",
			auth:   token,
			url:    fmt.Sprintf("%s/orgs/%s/alarms/stats", ts.URL, wrongValue),
			status: http.StatusOK,
			counts: []alarmStatRes{},
		},
		{
			desc:   "get alarm stats by org with empty token",
			auth:   emptyValue,
			url:    fmt.Sprintf("%s/orgs/%s/alarms/stats", ts.URL, orgID),
			status: http.StatusUnauthorized,
			counts: nil,
		},
	}

	for _, tc := range cases {
		req := testRequest{
			client: ts.Client(),
			method: http.MethodGet,
			url:    tc.url,
			token:  tc.auth,
		}
		res, err := req.make()
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s\n", tc.desc, err))

		var body alarmStatsRes
		json.NewDecoder(res.Body).Decode(&body)
		statusMsg := fmt.Sprintf(
			"%s: expected status %d got %d\n",
			tc.desc,
			tc.status,
			res.StatusCode,
		)
		assert.Equal(t, tc.status, res.StatusCode, statusMsg)
		assert.Equal(t, tc.counts, body.Counts, fmt.Sprintf("%s: counts mismatch\n", tc.desc))
	}
}

func TestViewAlarm(t *testing.T) {
	svc := newService()
	ts := newHTTPServer(svc)
	defer ts.Close()

	saved := saveAlarms(t, svc, 1)
	expected := saved[0]

	cases := []struct {
		desc   string
		auth   string
		id     string
		status int
	}{
		{
			desc:   "view existing alarm",
			auth:   token,
			id:     expected.ID,
			status: http.StatusOK,
		},
		{
			desc:   "view alarm with empty token",
			auth:   emptyValue,
			id:     expected.ID,
			status: http.StatusUnauthorized,
		},
		{
			desc:   "view alarm with wrong token",
			auth:   wrongValue,
			id:     expected.ID,
			status: http.StatusUnauthorized,
		},
		{
			desc:   "view alarm with empty ID",
			auth:   token,
			id:     emptyValue,
			status: http.StatusBadRequest,
		},
		{
			desc:   "view non-existing alarm",
			auth:   token,
			id:     wrongValue,
			status: http.StatusNotFound,
		},
	}

	for _, tc := range cases {
		req := testRequest{
			client: ts.Client(),
			method: http.MethodGet,
			url:    fmt.Sprintf("%s/alarms/%s", ts.URL, tc.id),
			token:  tc.auth,
		}
		res, err := req.make()
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s\n", tc.desc, err))
		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status %d got %d\n", tc.desc, tc.status, res.StatusCode))
		if tc.status == http.StatusOK {
			var got alarmRes
			json.NewDecoder(res.Body).Decode(&got)
			assert.Equal(t, expected, got, fmt.Sprintf("%s: expected alarm %+v got %+v\n", tc.desc, expected, got))
		}
	}
}

func TestRemoveAlarms(t *testing.T) {
	svc := newService()
	ts := newHTTPServer(svc)
	defer ts.Close()

	saved := saveAlarms(t, svc, 1)
	alarmID := saved[0].ID

	cases := []struct {
		desc        string
		auth        string
		contentType string
		ids         []string
		status      int
	}{
		{
			desc:        "remove alarms with empty token",
			auth:        emptyValue,
			contentType: contentType,
			ids:         []string{alarmID},
			status:      http.StatusUnauthorized,
		},
		{
			desc:        "remove existing alarms",
			auth:        token,
			contentType: contentType,
			ids:         []string{alarmID},
			status:      http.StatusNoContent,
		},
		{
			desc:        "remove non-existing alarms",
			auth:        token,
			contentType: contentType,
			ids:         []string{wrongValue},
			status:      http.StatusNotFound,
		},
		{
			desc:        "remove alarms with empty list",
			auth:        token,
			contentType: contentType,
			ids:         []string{},
			status:      http.StatusBadRequest,
		},
		{
			desc:        "remove alarms without content type",
			auth:        token,
			contentType: emptyValue,
			ids:         []string{alarmID},
			status:      http.StatusUnsupportedMediaType,
		},
	}

	for _, tc := range cases {
		body := toJSON(struct {
			AlarmIDs []string `json:"alarm_ids"`
		}{tc.ids})

		req := testRequest{
			client:      ts.Client(),
			method:      http.MethodPatch,
			url:         fmt.Sprintf("%s/alarms", ts.URL),
			token:       tc.auth,
			contentType: tc.contentType,
			body:        strings.NewReader(body),
		}
		res, err := req.make()
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s\n", tc.desc, err))
		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status %d got %d\n", tc.desc, tc.status, res.StatusCode))
	}
}

func TestExportAlarmsByThing(t *testing.T) {
	svc := newService()
	ts := newHTTPServer(svc)
	defer ts.Close()

	saveAlarms(t, svc, 3)

	cases := []struct {
		desc   string
		auth   string
		url    string
		status int
	}{
		{
			desc:   "export alarms as JSON",
			auth:   token,
			url:    fmt.Sprintf("%s/things/%s/alarms/export?convert=json&limit=10", ts.URL, thingID),
			status: http.StatusOK,
		},
		{
			desc:   "export alarms as CSV",
			auth:   token,
			url:    fmt.Sprintf("%s/things/%s/alarms/export?convert=csv&limit=10", ts.URL, thingID),
			status: http.StatusOK,
		},
		{
			desc:   "export alarms with invalid format",
			auth:   token,
			url:    fmt.Sprintf("%s/things/%s/alarms/export?convert=xml&limit=10", ts.URL, thingID),
			status: http.StatusBadRequest,
		},
		{
			desc:   "export alarms with empty token",
			auth:   emptyValue,
			url:    fmt.Sprintf("%s/things/%s/alarms/export?convert=json&limit=10", ts.URL, thingID),
			status: http.StatusUnauthorized,
		},
		{
			desc:   "export alarms with wrong token",
			auth:   wrongValue,
			url:    fmt.Sprintf("%s/things/%s/alarms/export?convert=json&limit=10", ts.URL, thingID),
			status: http.StatusUnauthorized,
		},
		{
			desc:   "export alarms with wrong thing ID",
			auth:   token,
			url:    fmt.Sprintf("%s/things/%s/alarms/export?convert=json&limit=10", ts.URL, wrongValue),
			status: http.StatusForbidden,
		},
	}

	for _, tc := range cases {
		req := testRequest{
			client: ts.Client(),
			method: http.MethodGet,
			url:    tc.url,
			token:  tc.auth,
		}
		res, err := req.make()
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s\n", tc.desc, err))
		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status %d got %d\n", tc.desc, tc.status, res.StatusCode))
	}
}

func TestUpdateAlarmStatus(t *testing.T) {
	svc := newService()
	ts := newHTTPServer(svc)
	defer ts.Close()

	saved := saveAlarms(t, svc, 1)
	alarmID := saved[0].ID

	cases := []struct {
		desc        string
		auth        string
		id          string
		contentType string
		status      string
		httpStatus  int
	}{
		{
			desc:        "update alarm status to noted",
			auth:        token,
			id:          alarmID,
			contentType: contentType,
			status:      alarms.StatusNoted,
			httpStatus:  http.StatusOK,
		},
		{
			desc:        "update alarm status to cleared",
			auth:        token,
			id:          alarmID,
			contentType: contentType,
			status:      alarms.StatusCleared,
			httpStatus:  http.StatusOK,
		},
		{
			desc:        "update alarm status with invalid status",
			auth:        token,
			id:          alarmID,
			contentType: contentType,
			status:      "invalid",
			httpStatus:  http.StatusBadRequest,
		},
		{
			desc:        "update alarm status to active",
			auth:        token,
			id:          alarmID,
			contentType: contentType,
			status:      alarms.StatusActive,
			httpStatus:  http.StatusBadRequest,
		},
		{
			desc:        "update alarm status with empty token",
			auth:        emptyValue,
			id:          alarmID,
			contentType: contentType,
			status:      alarms.StatusNoted,
			httpStatus:  http.StatusUnauthorized,
		},
		{
			desc:        "update alarm status without content type",
			auth:        token,
			id:          alarmID,
			contentType: emptyValue,
			status:      alarms.StatusNoted,
			httpStatus:  http.StatusUnsupportedMediaType,
		},
		{
			desc:        "update status of non-existing alarm",
			auth:        token,
			id:          wrongValue,
			contentType: contentType,
			status:      alarms.StatusNoted,
			httpStatus:  http.StatusNotFound,
		},
	}

	for _, tc := range cases {
		body := toJSON(struct {
			Status string `json:"status"`
		}{tc.status})

		req := testRequest{
			client:      ts.Client(),
			method:      http.MethodPatch,
			url:         fmt.Sprintf("%s/alarms/%s", ts.URL, tc.id),
			token:       tc.auth,
			contentType: tc.contentType,
			body:        strings.NewReader(body),
		}
		res, err := req.make()
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s\n", tc.desc, err))
		assert.Equal(t, tc.httpStatus, res.StatusCode, fmt.Sprintf("%s: expected status %d got %d\n", tc.desc, tc.httpStatus, res.StatusCode))
	}
}
