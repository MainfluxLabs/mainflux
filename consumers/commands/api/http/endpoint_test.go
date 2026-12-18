// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package http_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MainfluxLabs/mainflux/consumers/commands"
	httpapi "github.com/MainfluxLabs/mainflux/consumers/commands/api/http"
	cmdmocks "github.com/MainfluxLabs/mainflux/consumers/commands/mocks"
	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/messaging/nats"
	"github.com/MainfluxLabs/mainflux/pkg/mocks"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"github.com/opentracing/opentracing-go/mocktracer"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	token        = "admin@example.com"
	wrongValue   = "wrong-value"
	thingID      = "5384fb1c-d0ae-4cbe-be52-c54223150fe0"
	otherThingID = "6384fb1c-d0ae-4cbe-be52-c54223150fe1"
	senderID     = "7384fb1c-d0ae-4cbe-be52-c54223150fe3"
	groupID      = "574106f7-030e-4881-8ab0-151195c29f94"
	otherGroupID = "674106f7-030e-4881-8ab0-151195c29f95"
	protocol     = "http"
)

func newService() commands.Service {
	things := map[string]domain.Thing{token: {ID: thingID, GroupID: groupID}}
	groups := map[string]domain.Group{token: {ID: groupID}}
	tc := mocks.NewThingsService(nil, things, groups)

	return commands.New(tc, cmdmocks.NewCommandRepository(), uuid.NewMock())
}

func newHTTPServer(svc commands.Service) *httptest.Server {
	ac := mocks.NewAuthService("", nil, nil)
	mux := httpapi.MakeHandler(mocktracer.New(), svc, ac, logger.NewMock())
	return httptest.NewServer(mux)
}

func consume(t *testing.T, svc commands.Service, subject string, cmd protomfx.Command) {
	t.Helper()

	err := svc.ConsumeCommand(subject, cmd)
	require.Nil(t, err, fmt.Sprintf("consuming command failed: %s", err))
}

type testRequest struct {
	client *http.Client
	method string
	url    string
	token  string
}

func (tr testRequest) make() (*http.Response, error) {
	req, err := http.NewRequest(tr.method, tr.url, nil)
	if err != nil {
		return nil, err
	}

	if tr.token != "" {
		req.Header.Set("Authorization", apiutil.BearerPrefix+tr.token)
	}

	return tr.client.Do(req)
}

type commandsPageRes struct {
	Total    uint64            `json:"total"`
	Commands []json.RawMessage `json:"commands"`
}

func TestListCommandsByThing(t *testing.T) {
	svc := newService()
	ts := newHTTPServer(svc)
	defer ts.Close()

	for i := range 3 {
		cmd := protomfx.Command{ThingId: senderID, Protocol: protocol, Payload: []byte(`{"n":1}`), Created: int64(i + 1)}
		consume(t, svc, nats.GetThingCommandsSubject(thingID, ""), cmd)
	}
	consume(t, svc, nats.GetThingCommandsSubject(thingID, "cert"), protomfx.Command{Subtopic: "cert", Protocol: "certs", Created: 4})

	cases := []struct {
		desc   string
		id     string
		query  string
		token  string
		status int
		size   int
		total  uint64
	}{
		{
			desc:   "list commands by thing",
			id:     thingID,
			token:  token,
			status: http.StatusOK,
			size:   4,
			total:  4,
		},
		{
			desc:   "list commands by thing with limit and offset",
			id:     thingID,
			query:  "?offset=1&limit=2",
			token:  token,
			status: http.StatusOK,
			size:   2,
			total:  4,
		},
		{
			desc:   "list commands by thing filtered by protocol",
			id:     thingID,
			query:  "?protocol=certs",
			token:  token,
			status: http.StatusOK,
			size:   1,
			total:  1,
		},
		{
			desc:   "list commands by thing filtered by sender",
			id:     thingID,
			query:  "?sender_id=" + senderID,
			token:  token,
			status: http.StatusOK,
			size:   3,
			total:  3,
		},
		{
			desc:   "list commands by thing filtered by subtopic",
			id:     thingID,
			query:  "?subtopic=cert",
			token:  token,
			status: http.StatusOK,
			size:   1,
			total:  1,
		},
		{
			desc:   "list commands by thing filtered by sender type",
			id:     thingID,
			query:  "?sender_type=thing",
			token:  token,
			status: http.StatusOK,
			size:   3,
			total:  3,
		},
		{
			desc:   "list commands by thing filtered by time range",
			id:     thingID,
			query:  "?from=2&to=4",
			token:  token,
			status: http.StatusOK,
			size:   2,
			total:  2,
		},
		{
			desc:   "list commands by thing in ascending order",
			id:     thingID,
			query:  "?dir=asc",
			token:  token,
			status: http.StatusOK,
			size:   4,
			total:  4,
		},
		{
			desc:   "list commands by thing with invalid sender id",
			id:     thingID,
			query:  "?sender_id=invalid",
			token:  token,
			status: http.StatusBadRequest,
		},
		{
			desc:   "list commands by thing with invalid sender type",
			id:     thingID,
			query:  "?sender_type=invalid",
			token:  token,
			status: http.StatusBadRequest,
		},
		{
			desc:   "list commands by thing with invalid limit",
			id:     thingID,
			query:  "?limit=1000",
			token:  token,
			status: http.StatusBadRequest,
		},
		{
			desc:   "list commands by thing with invalid dir",
			id:     thingID,
			query:  "?dir=wrong",
			token:  token,
			status: http.StatusBadRequest,
		},
		{
			desc:   "list commands by thing with invalid from",
			id:     thingID,
			query:  "?from=wrong",
			token:  token,
			status: http.StatusBadRequest,
		},
		{
			desc:   "list commands by thing with invalid token",
			id:     thingID,
			token:  wrongValue,
			status: http.StatusUnauthorized,
		},
		{
			desc:   "list commands by thing with empty token",
			id:     thingID,
			token:  "",
			status: http.StatusUnauthorized,
		},
		{
			desc:   "list commands by thing the user cannot access",
			id:     otherThingID,
			token:  token,
			status: http.StatusForbidden,
		},
	}

	for _, tc := range cases {
		req := testRequest{
			client: ts.Client(),
			method: http.MethodGet,
			url:    fmt.Sprintf("%s/things/%s/commands%s", ts.URL, tc.id, tc.query),
			token:  tc.token,
		}
		res, err := req.make()
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status code %d got %d", tc.desc, tc.status, res.StatusCode))
		if tc.status == http.StatusOK {
			var body commandsPageRes
			require.Nil(t, json.NewDecoder(res.Body).Decode(&body), fmt.Sprintf("%s: invalid response body", tc.desc))
			assert.Len(t, body.Commands, tc.size, fmt.Sprintf("%s: size mismatch", tc.desc))
			assert.Equal(t, tc.total, body.Total, fmt.Sprintf("%s: expected total %d got %d", tc.desc, tc.total, body.Total))
		}
		res.Body.Close()
	}
}

func TestListCommandsByGroup(t *testing.T) {
	svc := newService()
	ts := newHTTPServer(svc)
	defer ts.Close()

	consume(t, svc, nats.GetGroupCommandsSubject(groupID, ""), protomfx.Command{ThingId: senderID, Created: 1})
	consume(t, svc, nats.GetThingCommandsSubject(thingID, ""), protomfx.Command{ThingId: senderID, Created: 2})

	cases := []struct {
		desc   string
		id     string
		token  string
		status int
		size   int
	}{
		{
			desc:   "list commands by group",
			id:     groupID,
			token:  token,
			status: http.StatusOK,
			size:   1,
		},
		{
			desc:   "list commands by group with invalid token",
			id:     groupID,
			token:  wrongValue,
			status: http.StatusUnauthorized,
		},
		{
			desc:   "list commands by group the user cannot access",
			id:     otherGroupID,
			token:  token,
			status: http.StatusForbidden,
		},
	}

	for _, tc := range cases {
		req := testRequest{
			client: ts.Client(),
			method: http.MethodGet,
			url:    fmt.Sprintf("%s/groups/%s/commands", ts.URL, tc.id),
			token:  tc.token,
		}
		res, err := req.make()
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status code %d got %d", tc.desc, tc.status, res.StatusCode))
		if tc.status == http.StatusOK {
			var body commandsPageRes
			require.Nil(t, json.NewDecoder(res.Body).Decode(&body), fmt.Sprintf("%s: invalid response body", tc.desc))
			assert.Len(t, body.Commands, tc.size, fmt.Sprintf("%s: size mismatch", tc.desc))
		}
		res.Body.Close()
	}
}

func TestCommandPayload(t *testing.T) {
	svc := newService()
	ts := newHTTPServer(svc)
	defer ts.Close()

	consume(t, svc, nats.GetThingCommandsSubject(thingID, ""), protomfx.Command{Payload: []byte(`{"command":"reboot"}`), Created: 1})
	consume(t, svc, nats.GetThingCommandsSubject(thingID, ""), protomfx.Command{Payload: []byte("reboot"), Created: 2})
	consume(t, svc, nats.GetThingCommandsSubject(thingID, ""), protomfx.Command{Payload: []byte{0xe9, 0x06, 0xff}, Created: 3})
	consume(t, svc, nats.GetThingCommandsSubject(thingID, ""), protomfx.Command{Payload: []byte("{\"name\":\"caf\xe9\"}"), Created: 4})

	req := testRequest{
		client: ts.Client(),
		method: http.MethodGet,
		url:    fmt.Sprintf("%s/things/%s/commands?dir=asc", ts.URL, thingID),
		token:  token,
	}
	res, err := req.make()
	require.Nil(t, err, fmt.Sprintf("unexpected error %s", err))
	defer res.Body.Close()

	var body struct {
		Commands []struct {
			Payload         json.RawMessage `json:"payload"`
			PayloadEncoding string          `json:"payload_encoding"`
		} `json:"commands"`
	}
	require.Nil(t, json.NewDecoder(res.Body).Decode(&body), "invalid response body")
	require.Len(t, body.Commands, 4, "expected four commands")

	assert.JSONEq(t, `{"command":"reboot"}`, string(body.Commands[0].Payload), "expected JSON payload returned as JSON")
	assert.Equal(t, "json", body.Commands[0].PayloadEncoding, "expected json payload encoding")
	assert.JSONEq(t, `"reboot"`, string(body.Commands[1].Payload), "expected text payload returned as string")
	assert.Equal(t, "text", body.Commands[1].PayloadEncoding, "expected text payload encoding")
	assert.JSONEq(t, `"6Qb/"`, string(body.Commands[2].Payload), "expected binary payload returned as base64")
	assert.Equal(t, "base64", body.Commands[2].PayloadEncoding, "expected base64 payload encoding")
	assert.JSONEq(t, `"eyJuYW1lIjoiY2Fm6SJ9"`, string(body.Commands[3].Payload), "expected JSON payload with invalid UTF-8 returned as base64")
	assert.Equal(t, "base64", body.Commands[3].PayloadEncoding, "expected base64 payload encoding")
}

func TestRemoveThingCommands(t *testing.T) {
	cases := []struct {
		desc      string
		id        string
		query     string
		token     string
		status    int
		remaining uint64
	}{
		{
			desc:      "remove thing commands",
			id:        thingID,
			token:     token,
			status:    http.StatusNoContent,
			remaining: 0,
		},
		{
			desc:      "remove thing commands filtered by protocol",
			id:        thingID,
			query:     "?protocol=certs",
			token:     token,
			status:    http.StatusNoContent,
			remaining: 3,
		},
		{
			desc:      "remove thing commands filtered by subtopic",
			id:        thingID,
			query:     "?subtopic=cert",
			token:     token,
			status:    http.StatusNoContent,
			remaining: 3,
		},
		{
			desc:      "remove thing commands filtered by time range",
			id:        thingID,
			query:     "?from=2&to=4",
			token:     token,
			status:    http.StatusNoContent,
			remaining: 2,
		},
		{
			desc:      "remove thing commands filtered by sender",
			id:        thingID,
			query:     "?sender_id=" + senderID,
			token:     token,
			status:    http.StatusNoContent,
			remaining: 1,
		},
		{
			desc:      "remove thing commands filtered by another sender",
			id:        thingID,
			query:     "?sender_id=" + otherThingID,
			token:     token,
			status:    http.StatusNoContent,
			remaining: 4,
		},
		{
			desc:      "remove thing commands filtered by sender type",
			id:        thingID,
			query:     "?sender_type=thing",
			token:     token,
			status:    http.StatusNoContent,
			remaining: 1,
		},
		{
			desc:      "remove thing commands with invalid sender id",
			id:        thingID,
			query:     "?sender_id=invalid",
			token:     token,
			status:    http.StatusBadRequest,
			remaining: 4,
		},
		{
			desc:      "remove thing commands with invalid sender type",
			id:        thingID,
			query:     "?sender_type=invalid",
			token:     token,
			status:    http.StatusBadRequest,
			remaining: 4,
		},
		{
			desc:      "remove thing commands with invalid from",
			id:        thingID,
			query:     "?from=wrong",
			token:     token,
			status:    http.StatusBadRequest,
			remaining: 4,
		},
		{
			desc:      "remove thing commands with invalid token",
			id:        thingID,
			token:     wrongValue,
			status:    http.StatusUnauthorized,
			remaining: 4,
		},
		{
			desc:      "remove thing commands with empty token",
			id:        thingID,
			token:     "",
			status:    http.StatusUnauthorized,
			remaining: 4,
		},
		{
			desc:      "remove thing commands the user cannot access",
			id:        otherThingID,
			token:     token,
			status:    http.StatusForbidden,
			remaining: 4,
		},
	}

	for _, tc := range cases {
		svc := newService()
		ts := newHTTPServer(svc)

		for i := range 3 {
			cmd := protomfx.Command{ThingId: senderID, Protocol: protocol, Payload: []byte(`{"n":1}`), Created: int64(i + 1)}
			consume(t, svc, nats.GetThingCommandsSubject(thingID, ""), cmd)
		}
		consume(t, svc, nats.GetThingCommandsSubject(thingID, "cert"), protomfx.Command{Subtopic: "cert", Protocol: "certs", Created: 4})

		req := testRequest{
			client: ts.Client(),
			method: http.MethodDelete,
			url:    fmt.Sprintf("%s/things/%s/commands%s", ts.URL, tc.id, tc.query),
			token:  tc.token,
		}
		res, err := req.make()
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status code %d got %d", tc.desc, tc.status, res.StatusCode))
		res.Body.Close()
		ts.Close()

		page, err := svc.ListCommandsByThing(context.Background(), token, thingID, commands.PageMetadata{})
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error listing commands: %s", tc.desc, err))
		assert.Equal(t, tc.remaining, page.Total, fmt.Sprintf("%s: expected %d remaining commands got %d", tc.desc, tc.remaining, page.Total))
	}
}

func TestRemoveGroupCommands(t *testing.T) {
	cases := []struct {
		desc      string
		id        string
		query     string
		token     string
		status    int
		remaining uint64
	}{
		{
			desc:      "remove group commands",
			id:        groupID,
			token:     token,
			status:    http.StatusNoContent,
			remaining: 0,
		},
		{
			desc:      "remove group commands filtered by time range",
			id:        groupID,
			query:     "?from=2",
			token:     token,
			status:    http.StatusNoContent,
			remaining: 1,
		},
		{
			desc:      "remove group commands filtered by another sender",
			id:        groupID,
			query:     "?sender_id=" + otherThingID,
			token:     token,
			status:    http.StatusNoContent,
			remaining: 2,
		},
		{
			desc:      "remove group commands filtered by sender type",
			id:        groupID,
			query:     "?sender_type=user",
			token:     token,
			status:    http.StatusNoContent,
			remaining: 2,
		},
		{
			desc:      "remove group commands with invalid sender type",
			id:        groupID,
			query:     "?sender_type=invalid",
			token:     token,
			status:    http.StatusBadRequest,
			remaining: 2,
		},
		{
			desc:      "remove group commands with invalid token",
			id:        groupID,
			token:     wrongValue,
			status:    http.StatusUnauthorized,
			remaining: 2,
		},
		{
			desc:      "remove group commands the user cannot access",
			id:        otherGroupID,
			token:     token,
			status:    http.StatusForbidden,
			remaining: 2,
		},
	}

	for _, tc := range cases {
		svc := newService()
		ts := newHTTPServer(svc)

		consume(t, svc, nats.GetGroupCommandsSubject(groupID, ""), protomfx.Command{ThingId: senderID, Created: 1})
		consume(t, svc, nats.GetGroupCommandsSubject(groupID, ""), protomfx.Command{ThingId: senderID, Created: 2})

		req := testRequest{
			client: ts.Client(),
			method: http.MethodDelete,
			url:    fmt.Sprintf("%s/groups/%s/commands%s", ts.URL, tc.id, tc.query),
			token:  tc.token,
		}
		res, err := req.make()
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status code %d got %d", tc.desc, tc.status, res.StatusCode))
		res.Body.Close()
		ts.Close()

		page, err := svc.ListCommandsByGroup(context.Background(), token, groupID, commands.PageMetadata{})
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error listing commands: %s", tc.desc, err))
		assert.Equal(t, tc.remaining, page.Total, fmt.Sprintf("%s: expected %d remaining commands got %d", tc.desc, tc.remaining, page.Total))
	}
}
