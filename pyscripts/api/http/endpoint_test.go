// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package http_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MainfluxLabs/mainflux/auth"
	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
	"github.com/MainfluxLabs/mainflux/pkg/cron"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	pkgmocks "github.com/MainfluxLabs/mainflux/pkg/mocks"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"github.com/MainfluxLabs/mainflux/pyscripts"
	httpapi "github.com/MainfluxLabs/mainflux/pyscripts/api/http"
	psmocks "github.com/MainfluxLabs/mainflux/pyscripts/mocks"
	"github.com/MainfluxLabs/mainflux/users"
	"github.com/opentracing/opentracing-go/mocktracer"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	email         = "admin@example.com"
	token         = email
	emptyValue    = ""
	contentType   = "application/json"
	groupID       = "574106f7-030e-4881-8ab0-151195c29f94"
	wrongID       = "wrong-id"
	validSource   = "1 + 1"
	badSource     = "def (:"
	syntaxMsg     = "invalid syntax (script.py, line 1)"
	maxScriptSize = 1024

	maxScheduledScripts = 3
)

var (
	admin = users.User{
		ID:    "874106f7-030e-4881-8ab0-151195c29f97",
		Email: email,
		Role:  auth.PlatformOwner,
	}
	usersList = []users.User{admin}

	validScheduler      = map[string]any{"frequency": cron.MinutelyFreq, "minute": 5}
	invalidScheduler    = map[string]any{"frequency": cron.MinutelyFreq, "minute": 0}
	badTimeZoneSchedule = map[string]any{"frequency": cron.MinutelyFreq, "minute": 5, "time_zone": "Mars/Base"}
	noDaysSchedule      = map[string]any{"frequency": cron.WeeklyFreq, "week": map[string]any{"time": "08:00"}}
	errInvalidScheduler = "invalid scheduler"
)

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

	if tr.token != "" {
		req.Header.Set("Authorization", apiutil.BearerPrefix+tr.token)
	}

	if tr.contentType != "" {
		req.Header.Set("Content-Type", tr.contentType)
	}

	return tr.client.Do(req)
}

func newService() pyscripts.Service {
	things := pkgmocks.NewThingsService(
		nil,
		map[string]domain.Thing{token: {ID: "thing", GroupID: groupID}},
		map[string]domain.Group{token: {ID: groupID}},
	)
	repo := psmocks.NewScriptRepository()
	run := psmocks.NewRunner()
	run.Invalid[badSource] = syntaxMsg
	idp := uuid.NewMock()

	return pyscripts.New(repo, run, things, idp, logger.NewMock(), maxScriptSize, maxScheduledScripts)
}

func newHTTPServer(svc pyscripts.Service) *httptest.Server {
	ac := pkgmocks.NewAuthService(admin.ID, usersList, nil)
	mux := httpapi.MakeHandler(mocktracer.New(), svc, ac, logger.NewMock())
	return httptest.NewServer(mux)
}

func createScript(t *testing.T, svc pyscripts.Service, name string) pyscripts.Script {
	saved, err := svc.CreateScripts(context.Background(), token, groupID, pyscripts.Script{Name: name, Source: validSource})
	require.Nil(t, err, fmt.Sprintf("unexpected error creating fixture script: %s", err))
	return saved[0]
}

func TestCreateScripts(t *testing.T) {
	svc := newService()
	ts := newHTTPServer(svc)
	defer ts.Close()

	valid := toJSON(map[string]any{"scripts": []map[string]any{{"name": "a", "source": validSource}}})

	cases := []struct {
		desc        string
		body        string
		groupID     string
		contentType string
		token       string
		status      int
		err         string
	}{
		{
			desc:        "create scripts with valid request",
			body:        valid,
			groupID:     groupID,
			contentType: contentType,
			token:       token,
			status:      http.StatusCreated,
		},
		{
			desc:        "create scripts without content type",
			body:        valid,
			groupID:     groupID,
			contentType: emptyValue,
			token:       token,
			status:      http.StatusUnsupportedMediaType,
		},
		{
			desc:        "create scripts with invalid JSON",
			body:        `}{`,
			groupID:     groupID,
			contentType: contentType,
			token:       token,
			status:      http.StatusBadRequest,
		},
		{
			desc:        "create scripts with empty list",
			body:        toJSON(map[string]any{"scripts": []map[string]any{}}),
			groupID:     groupID,
			contentType: contentType,
			token:       token,
			status:      http.StatusBadRequest,
		},
		{
			desc:        "create scripts with a missing name",
			body:        toJSON(map[string]any{"scripts": []map[string]any{{"source": validSource}}}),
			groupID:     groupID,
			contentType: contentType,
			token:       token,
			status:      http.StatusBadRequest,
		},
		{
			desc:        "create scripts with a NUL byte in the name",
			body:        toJSON(map[string]any{"scripts": []map[string]any{{"name": "a\x00b", "source": validSource}}}),
			groupID:     groupID,
			contentType: contentType,
			token:       token,
			status:      http.StatusBadRequest,
		},
		{
			desc:        "create scripts with a NUL byte in the description",
			body:        toJSON(map[string]any{"scripts": []map[string]any{{"name": "a", "description": "a\x00b", "source": validSource}}}),
			groupID:     groupID,
			contentType: contentType,
			token:       token,
			status:      http.StatusBadRequest,
		},
		{
			desc:        "create scripts with a syntax error",
			body:        toJSON(map[string]any{"scripts": []map[string]any{{"name": "a", "source": badSource}}}),
			groupID:     groupID,
			contentType: contentType,
			token:       token,
			status:      http.StatusBadRequest,
			err:         pyscripts.ErrScriptSyntax.Error() + " : " + syntaxMsg,
		},
		{
			desc:        "create scripts with valid scheduler",
			body:        toJSON(map[string]any{"scripts": []map[string]any{{"name": "s", "source": validSource, "scheduler": validScheduler}}}),
			groupID:     groupID,
			contentType: contentType,
			token:       token,
			status:      http.StatusCreated,
		},
		{
			desc:        "create scripts with invalid scheduler",
			body:        toJSON(map[string]any{"scripts": []map[string]any{{"name": "s", "source": validSource, "scheduler": invalidScheduler}}}),
			groupID:     groupID,
			contentType: contentType,
			token:       token,
			status:      http.StatusBadRequest,
			err:         errInvalidScheduler,
		},
		{
			desc:        "create scripts with invalid scheduler time zone",
			body:        toJSON(map[string]any{"scripts": []map[string]any{{"name": "s", "source": validSource, "scheduler": badTimeZoneSchedule}}}),
			groupID:     groupID,
			contentType: contentType,
			token:       token,
			status:      http.StatusBadRequest,
			err:         errInvalidScheduler,
		},
		{
			desc:        "create scripts with weekly scheduler without days",
			body:        toJSON(map[string]any{"scripts": []map[string]any{{"name": "s", "source": validSource, "scheduler": noDaysSchedule}}}),
			groupID:     groupID,
			contentType: contentType,
			token:       token,
			status:      http.StatusBadRequest,
			err:         errInvalidScheduler,
		},
		{
			desc: "create scheduled scripts over the group limit",
			body: toJSON(map[string]any{"scripts": []map[string]any{
				{"name": "s1", "source": validSource, "scheduler": validScheduler},
				{"name": "s2", "source": validSource, "scheduler": validScheduler},
				{"name": "s3", "source": validSource, "scheduler": validScheduler},
				{"name": "s4", "source": validSource, "scheduler": validScheduler},
			}}),
			groupID:     groupID,
			contentType: contentType,
			token:       token,
			status:      http.StatusBadRequest,
			err:         pyscripts.ErrScheduledLimit.Error(),
		},
		{
			desc:        "create scripts with empty token",
			body:        valid,
			groupID:     groupID,
			contentType: contentType,
			token:       emptyValue,
			status:      http.StatusUnauthorized,
		},
		{
			desc:        "create scripts for group the user cannot access",
			body:        valid,
			groupID:     wrongID,
			contentType: contentType,
			token:       token,
			status:      http.StatusForbidden,
		},
	}

	for _, tc := range cases {
		req := testRequest{
			client:      ts.Client(),
			method:      http.MethodPost,
			url:         fmt.Sprintf("%s/groups/%s/scripts", ts.URL, tc.groupID),
			contentType: tc.contentType,
			token:       tc.token,
			body:        strings.NewReader(tc.body),
		}
		res, err := req.make()
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status %d got %d", tc.desc, tc.status, res.StatusCode))
		if tc.err != "" {
			var body apiutil.ErrorRes
			require.Nil(t, json.NewDecoder(res.Body).Decode(&body), fmt.Sprintf("%s: unexpected error decoding the body", tc.desc))
			assert.Equal(t, tc.err, body.Err, fmt.Sprintf("%s: expected error %q got %q", tc.desc, tc.err, body.Err))
		}
		res.Body.Close()
	}
}

func TestListScriptsByGroup(t *testing.T) {
	svc := newService()
	ts := newHTTPServer(svc)
	defer ts.Close()

	createScript(t, svc, "a")

	cases := []struct {
		desc    string
		groupID string
		token   string
		status  int
	}{
		{
			desc:    "list scripts with valid request",
			groupID: groupID,
			token:   token,
			status:  http.StatusOK,
		},
		{
			desc:    "list scripts with empty token",
			groupID: groupID,
			token:   emptyValue,
			status:  http.StatusUnauthorized,
		},
		{
			desc:    "list scripts for group the user cannot access",
			groupID: wrongID,
			token:   token,
			status:  http.StatusForbidden,
		},
	}

	for _, tc := range cases {
		req := testRequest{
			client: ts.Client(),
			method: http.MethodGet,
			url:    fmt.Sprintf("%s/groups/%s/scripts", ts.URL, tc.groupID),
			token:  tc.token,
		}
		res, err := req.make()
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status %d got %d", tc.desc, tc.status, res.StatusCode))
		res.Body.Close()
	}
}

func TestViewScript(t *testing.T) {
	svc := newService()
	ts := newHTTPServer(svc)
	defer ts.Close()

	s := createScript(t, svc, "a")
	scheduled, err := svc.CreateScripts(context.Background(), token, groupID, pyscripts.Script{
		Name:      "b",
		Source:    validSource,
		Scheduler: cron.Scheduler{Frequency: cron.MinutelyFreq, Minute: 5, TimeZone: "UTC"},
	})
	require.Nil(t, err, fmt.Sprintf("unexpected error creating fixture script: %s", err))

	cases := []struct {
		desc      string
		id        string
		token     string
		status    int
		scheduled bool
	}{
		{
			desc:   "view script with valid request",
			id:     s.ID,
			token:  token,
			status: http.StatusOK,
		},
		{
			desc:      "view script with scheduler",
			id:        scheduled[0].ID,
			token:     token,
			status:    http.StatusOK,
			scheduled: true,
		},
		{
			desc:   "view non-existent script",
			id:     wrongID,
			token:  token,
			status: http.StatusNotFound,
		},
		{
			desc:   "view script with empty token",
			id:     s.ID,
			token:  emptyValue,
			status: http.StatusUnauthorized,
		},
	}

	for _, tc := range cases {
		req := testRequest{
			client: ts.Client(),
			method: http.MethodGet,
			url:    fmt.Sprintf("%s/scripts/%s", ts.URL, tc.id),
			token:  tc.token,
		}
		res, err := req.make()
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status %d got %d", tc.desc, tc.status, res.StatusCode))
		if tc.status == http.StatusOK {
			var body map[string]any
			require.Nil(t, json.NewDecoder(res.Body).Decode(&body), fmt.Sprintf("%s: unexpected error decoding the body", tc.desc))
			_, ok := body["scheduler"]
			assert.Equal(t, tc.scheduled, ok, fmt.Sprintf("%s: expected scheduler present %t", tc.desc, tc.scheduled))
		}
		res.Body.Close()
	}
}

func TestUpdateScript(t *testing.T) {
	svc := newService()
	ts := newHTTPServer(svc)
	defer ts.Close()

	s := createScript(t, svc, "a")
	valid := toJSON(map[string]any{"name": "renamed", "source": "2 + 2"})

	cases := []struct {
		desc        string
		id          string
		body        string
		contentType string
		token       string
		status      int
		err         string
	}{
		{
			desc:        "update script with valid request",
			id:          s.ID,
			body:        valid,
			contentType: contentType,
			token:       token,
			status:      http.StatusOK,
		},
		{
			desc:        "update script without content type",
			id:          s.ID,
			body:        valid,
			contentType: emptyValue,
			token:       token,
			status:      http.StatusUnsupportedMediaType,
		},
		{
			desc:        "update script with a NUL byte in the name",
			id:          s.ID,
			body:        toJSON(map[string]any{"name": "a\x00b", "source": "2 + 2"}),
			contentType: contentType,
			token:       token,
			status:      http.StatusBadRequest,
		},
		{
			desc:        "update script with valid scheduler",
			id:          s.ID,
			body:        toJSON(map[string]any{"name": "renamed", "source": "2 + 2", "scheduler": validScheduler}),
			contentType: contentType,
			token:       token,
			status:      http.StatusOK,
		},
		{
			desc:        "update script with invalid scheduler",
			id:          s.ID,
			body:        toJSON(map[string]any{"name": "renamed", "source": "2 + 2", "scheduler": invalidScheduler}),
			contentType: contentType,
			token:       token,
			status:      http.StatusBadRequest,
			err:         errInvalidScheduler,
		},
		{
			desc:        "update script with a syntax error",
			id:          s.ID,
			body:        toJSON(map[string]any{"name": "a", "source": badSource}),
			contentType: contentType,
			token:       token,
			status:      http.StatusBadRequest,
			err:         pyscripts.ErrScriptSyntax.Error() + " : " + syntaxMsg,
		},
		{
			desc:        "update non-existent script",
			id:          wrongID,
			body:        valid,
			contentType: contentType,
			token:       token,
			status:      http.StatusNotFound,
		},
		{
			desc:        "update script with empty token",
			id:          s.ID,
			body:        valid,
			contentType: contentType,
			token:       emptyValue,
			status:      http.StatusUnauthorized,
		},
	}

	for _, tc := range cases {
		req := testRequest{
			client:      ts.Client(),
			method:      http.MethodPut,
			url:         fmt.Sprintf("%s/scripts/%s", ts.URL, tc.id),
			contentType: tc.contentType,
			token:       tc.token,
			body:        strings.NewReader(tc.body),
		}
		res, err := req.make()
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status %d got %d", tc.desc, tc.status, res.StatusCode))
		if tc.err != "" {
			var body apiutil.ErrorRes
			require.Nil(t, json.NewDecoder(res.Body).Decode(&body), fmt.Sprintf("%s: unexpected error decoding the body", tc.desc))
			assert.Equal(t, tc.err, body.Err, fmt.Sprintf("%s: expected error %q got %q", tc.desc, tc.err, body.Err))
		}
		res.Body.Close()
	}
}

func TestRemoveScripts(t *testing.T) {
	svc := newService()
	ts := newHTTPServer(svc)
	defer ts.Close()

	s := createScript(t, svc, "a")

	cases := []struct {
		desc        string
		body        string
		contentType string
		token       string
		status      int
	}{
		{
			desc:        "remove scripts with empty token",
			body:        toJSON(map[string]any{"script_ids": []string{s.ID}}),
			contentType: contentType,
			token:       emptyValue,
			status:      http.StatusUnauthorized,
		},
		{
			desc:        "remove scripts with empty list",
			body:        toJSON(map[string]any{"script_ids": []string{}}),
			contentType: contentType,
			token:       token,
			status:      http.StatusBadRequest,
		},
		{
			desc:        "remove scripts with valid request",
			body:        toJSON(map[string]any{"script_ids": []string{s.ID}}),
			contentType: contentType,
			token:       token,
			status:      http.StatusNoContent,
		},
	}

	for _, tc := range cases {
		req := testRequest{
			client:      ts.Client(),
			method:      http.MethodPatch,
			url:         fmt.Sprintf("%s/scripts", ts.URL),
			contentType: tc.contentType,
			token:       tc.token,
			body:        strings.NewReader(tc.body),
		}
		res, err := req.make()
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status %d got %d", tc.desc, tc.status, res.StatusCode))
		res.Body.Close()
	}
}

func TestRunScript(t *testing.T) {
	svc := newService()
	ts := newHTTPServer(svc)
	defer ts.Close()

	s := createScript(t, svc, "a")
	valid := toJSON(map[string]any{"payload": map[string]any{"x": 1}, "thing_id": "thing-1"})

	cases := []struct {
		desc        string
		id          string
		body        string
		contentType string
		token       string
		status      int
	}{
		{
			desc:        "run script with valid request",
			id:          s.ID,
			body:        valid,
			contentType: contentType,
			token:       token,
			status:      http.StatusOK,
		},
		{
			desc:        "run script without content type",
			id:          s.ID,
			body:        valid,
			contentType: emptyValue,
			token:       token,
			status:      http.StatusUnsupportedMediaType,
		},
		{
			desc:        "run script with oversized payload",
			id:          s.ID,
			body:        toJSON(map[string]any{"payload": map[string]any{"blob": strings.Repeat("a", (1<<20)+1)}}),
			contentType: contentType,
			token:       token,
			status:      http.StatusBadRequest,
		},
		{
			desc:        "run non-existent script",
			id:          wrongID,
			body:        valid,
			contentType: contentType,
			token:       token,
			status:      http.StatusNotFound,
		},
		{
			desc:        "run script with empty token",
			id:          s.ID,
			body:        valid,
			contentType: contentType,
			token:       emptyValue,
			status:      http.StatusUnauthorized,
		},
	}

	for _, tc := range cases {
		req := testRequest{
			client:      ts.Client(),
			method:      http.MethodPost,
			url:         fmt.Sprintf("%s/scripts/%s/run", ts.URL, tc.id),
			contentType: tc.contentType,
			token:       tc.token,
			body:        strings.NewReader(tc.body),
		}
		res, err := req.make()
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status %d got %d", tc.desc, tc.status, res.StatusCode))
		res.Body.Close()
	}
}

func TestRunScriptRateLimited(t *testing.T) {
	svc := newService()
	ts := newHTTPServer(svc)
	defer ts.Close()

	s := createScript(t, svc, "a")
	body := toJSON(map[string]any{"payload": map[string]any{"x": 1}})

	var statuses []int
	var lastBody string
	for range 15 {
		req := testRequest{
			client:      ts.Client(),
			method:      http.MethodPost,
			url:         fmt.Sprintf("%s/scripts/%s/run", ts.URL, s.ID),
			contentType: contentType,
			token:       token,
			body:        strings.NewReader(body),
		}
		res, err := req.make()
		require.Nil(t, err, fmt.Sprintf("unexpected error %s", err))
		b, err := io.ReadAll(res.Body)
		require.Nil(t, err, fmt.Sprintf("unexpected error %s", err))
		res.Body.Close()
		statuses = append(statuses, res.StatusCode)
		lastBody = strings.TrimSpace(string(b))
	}

	assert.Equal(t, http.StatusOK, statuses[0], fmt.Sprintf("expected the first run to succeed, got statuses %v", statuses))
	assert.Equal(t, http.StatusTooManyRequests, statuses[len(statuses)-1], fmt.Sprintf("expected runs beyond the group burst to be rejected, got statuses %v", statuses))
	assert.Equal(t, `{"error":"too many requests, retry later"}`, lastBody, fmt.Sprintf("expected a rate limit message that does not blame the group, got %s", lastBody))
}

func TestRunScriptLargeInteger(t *testing.T) {
	things := pkgmocks.NewThingsService(
		nil,
		map[string]domain.Thing{token: {ID: "thing", GroupID: groupID}},
		map[string]domain.Group{token: {ID: groupID}},
	)
	run := psmocks.NewRunner()
	svc := pyscripts.New(psmocks.NewScriptRepository(), run, things, uuid.NewMock(), logger.NewMock(), maxScriptSize, maxScheduledScripts)
	ts := newHTTPServer(svc)
	defer ts.Close()

	s := createScript(t, svc, "a")

	req := testRequest{
		client:      ts.Client(),
		method:      http.MethodPost,
		url:         fmt.Sprintf("%s/scripts/%s/run", ts.URL, s.ID),
		contentType: contentType,
		token:       token,
		body:        strings.NewReader(`{"payload":{"id":9007199254740993}}`),
	}
	res, err := req.make()
	require.Nil(t, err, fmt.Sprintf("unexpected error %s", err))
	res.Body.Close()

	assert.Equal(t, http.StatusOK, res.StatusCode, fmt.Sprintf("expected status %d got %d", http.StatusOK, res.StatusCode))
	assert.Equal(t, json.Number("9007199254740993"), run.Input.Payload["id"], "expected an integer above 2^53 to reach the script unchanged")
}

func TestListRunsByScript(t *testing.T) {
	svc := newService()
	ts := newHTTPServer(svc)
	defer ts.Close()

	s := createScript(t, svc, "a")
	_, err := svc.RunScript(context.Background(), token, s.ID, pyscripts.Input{})
	require.Nil(t, err, fmt.Sprintf("unexpected run error: %s", err))

	cases := []struct {
		desc   string
		id     string
		token  string
		status int
	}{
		{
			desc:   "list runs with valid request",
			id:     s.ID,
			token:  token,
			status: http.StatusOK,
		},
		{
			desc:   "list runs for non-existent script",
			id:     wrongID,
			token:  token,
			status: http.StatusNotFound,
		},
		{
			desc:   "list runs with empty token",
			id:     s.ID,
			token:  emptyValue,
			status: http.StatusUnauthorized,
		},
	}

	for _, tc := range cases {
		req := testRequest{
			client: ts.Client(),
			method: http.MethodGet,
			url:    fmt.Sprintf("%s/scripts/%s/runs", ts.URL, tc.id),
			token:  tc.token,
		}
		res, err := req.make()
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status %d got %d", tc.desc, tc.status, res.StatusCode))
		res.Body.Close()
	}
}

func TestRemoveRuns(t *testing.T) {
	svc := newService()
	ts := newHTTPServer(svc)
	defer ts.Close()

	s := createScript(t, svc, "a")
	run, err := svc.RunScript(context.Background(), token, s.ID, pyscripts.Input{})
	require.Nil(t, err, fmt.Sprintf("unexpected run error: %s", err))

	cases := []struct {
		desc        string
		body        string
		contentType string
		token       string
		status      int
	}{
		{
			desc:        "remove runs with empty token",
			body:        toJSON(map[string]any{"run_ids": []string{run.ID}}),
			contentType: contentType,
			token:       emptyValue,
			status:      http.StatusUnauthorized,
		},
		{
			desc:        "remove runs with empty list",
			body:        toJSON(map[string]any{"run_ids": []string{}}),
			contentType: contentType,
			token:       token,
			status:      http.StatusBadRequest,
		},
		{
			desc:        "remove runs with valid request",
			body:        toJSON(map[string]any{"run_ids": []string{run.ID}}),
			contentType: contentType,
			token:       token,
			status:      http.StatusNoContent,
		},
	}

	for _, tc := range cases {
		req := testRequest{
			client:      ts.Client(),
			method:      http.MethodPatch,
			url:         fmt.Sprintf("%s/runs", ts.URL),
			contentType: tc.contentType,
			token:       tc.token,
			body:        strings.NewReader(tc.body),
		}
		res, err := req.make()
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status %d got %d", tc.desc, tc.status, res.StatusCode))
		res.Body.Close()
	}
}
