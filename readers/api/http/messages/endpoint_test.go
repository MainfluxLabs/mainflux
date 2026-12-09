// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package messages_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/mocks"
	mfreaders "github.com/MainfluxLabs/mainflux/pkg/readers"
	mfjson "github.com/MainfluxLabs/mainflux/pkg/transformers/json"
	"github.com/MainfluxLabs/mainflux/pkg/transformers/senml"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"github.com/MainfluxLabs/mainflux/readers"
	httpapi "github.com/MainfluxLabs/mainflux/readers/api/http"
	rmocks "github.com/MainfluxLabs/mainflux/readers/mocks"
	"github.com/MainfluxLabs/mainflux/things"
	"github.com/MainfluxLabs/mainflux/users"
	"github.com/opentracing/opentracing-go/mocktracer"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	svcName            = "test-service"
	userEmail          = "test@example.com"
	platformOwnerEmail = "admin@example.com"
	invalid            = "invalid"
	numOfMessages      = 101
	valueFields        = 5
	subtopic           = "topic"
	mqttProt           = "mqtt"
	httpProt           = "http"
	msgName            = "temperature"
	validPass          = "password"
	platformOwnerID    = "1"
)

var (
	v   float64 = 5
	vs          = "value"
	vb          = true
	vd          = "dataValue"
	sum float64 = 42

	idProvider = uuid.New()

	user          = users.User{Email: userEmail, Password: validPass}
	platformOwner = users.User{ID: platformOwnerID, Email: platformOwnerEmail, Password: validPass, Status: "enabled"}
	usersList     = []users.User{user, platformOwner}
)

func newServer(jsonMessages []mfjson.Message, senmlMessaages []senml.Message, tc domain.ThingsClient, ac domain.AuthClient) *httptest.Server {
	logger := logger.NewMock()

	jsonRepo := rmocks.NewJSONRepository("", fromJSON(jsonMessages))
	senmlRepo := rmocks.NewSenMLRepository("", fromSenml(senmlMessaages))
	svc := readers.New(ac, tc, jsonRepo, senmlRepo)

	mux := httpapi.MakeHandler(svc, ac, mocktracer.New(), svcName, logger)

	id, _ := idProvider.ID()
	user.ID = id

	return httptest.NewServer(mux)
}

type testRequest struct {
	client *http.Client
	method string
	url    string
	token  string
	key    string
}

func (tr testRequest) make() (*http.Response, error) {
	req, err := http.NewRequest(tr.method, tr.url, nil)
	if err != nil {
		return nil, err
	}
	if tr.token != "" {
		req.Header.Set("Authorization", apiutil.BearerPrefix+tr.token)
	}
	if tr.key != "" {
		req.Header.Set("Authorization", apiutil.ThingKeyPrefixInternal+tr.key)
	}

	return tr.client.Do(req)
}
func newAuthService() domain.AuthClient {
	return mocks.NewAuthService(platformOwner.ID, usersList, nil)
}

func TestListSenMLMessages(t *testing.T) {
	thingID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))

	now := time.Now().Unix()

	var (
		messages   []senml.Message
		queryMsgs  []senml.Message
		valueMsgs  []senml.Message
		boolMsgs   []senml.Message
		stringMsgs []senml.Message
		dataMsgs   []senml.Message
	)

	for i := 0; i < numOfMessages; i++ {
		// Mix possible values as well as value sum.
		msg := senml.Message{
			ThingID:  thingID,
			Protocol: mqttProt,
			Time:     int64(now - int64(i)),
			Name:     "name",
		}

		count := i % valueFields
		switch count {
		case 0:
			msg.Value = &v
			valueMsgs = append(valueMsgs, msg)
		case 1:
			msg.BoolValue = &vb
			boolMsgs = append(boolMsgs, msg)
		case 2:
			msg.StringValue = &vs
			stringMsgs = append(stringMsgs, msg)
		case 3:
			msg.DataValue = &vd
			dataMsgs = append(dataMsgs, msg)
		case 4:
			msg.Sum = &sum
			msg.Subtopic = subtopic
			msg.Protocol = httpProt
			msg.Name = msgName
			queryMsgs = append(queryMsgs, msg)
		}

		messages = append(messages, msg)
	}

	authSvc := newAuthService()

	platformOwnerToken, err := authSvc.Issue(context.Background(), platformOwner.ID, platformOwner.Email, 0)
	require.Nil(t, err, fmt.Sprintf("issue token got unexpected error: %s", err))

	thSvc := mocks.NewThingsServiceClient(nil, map[string]things.Thing{
		platformOwnerToken: {ID: thingID},
	}, nil)

	ts := newServer(nil, messages, thSvc, authSvc)
	defer ts.Close()

	cases := []struct {
		desc   string
		req    string
		url    string
		token  string
		key    string
		status int
		res    senmlPageRes
	}{
		{
			desc:   "read page with valid offset and limit",
			url:    fmt.Sprintf("%s/senml?offset=0&limit=10", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: senmlPageRes{
				Total:    uint64(len(messages)),
				Messages: messages[0:10],
			},
		},
		{
			desc:   "read page with valid offset and limit",
			url:    fmt.Sprintf("%s/senml?offset=0&limit=10", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: senmlPageRes{
				Total:    uint64(len(messages)),
				Messages: messages[0:10],
			},
		},
		{
			desc:   "read page with negative offset",
			url:    fmt.Sprintf("%s/senml?offset=-1&limit=10", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read page with negative limit",
			url:    fmt.Sprintf("%s/senml?offset=0&limit=-10", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read page with zero limit",
			url:    fmt.Sprintf("%s/senml?offset=0&limit=0", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read page with non-integer offset",
			url:    fmt.Sprintf("%s/senml?offset=abc&limit=10", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read page with non-integer limit",
			url:    fmt.Sprintf("%s/senml?offset=0&limit=abc", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read page with invalid token",
			url:    fmt.Sprintf("%s/senml?offset=0&limit=10", ts.URL),
			token:  invalid,
			status: http.StatusUnauthorized,
		},
		{
			desc:   "read page with multiple offset",
			url:    fmt.Sprintf("%s/senml?offset=0&offset=1&limit=10", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read page with multiple limit",
			url:    fmt.Sprintf("%s/senml?offset=0&limit=20&limit=10", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read page with empty token",
			url:    fmt.Sprintf("%s/senml?offset=0&limit=10", ts.URL),
			token:  "",
			status: http.StatusUnauthorized,
		},
		{
			desc:   "read page with default offset",
			url:    fmt.Sprintf("%s/senml?limit=10", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: senmlPageRes{
				Total:    uint64(len(messages)),
				Messages: messages[0:10],
			},
		},
		{
			desc:   "read page with default limit",
			url:    fmt.Sprintf("%s/senml?offset=0", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: senmlPageRes{
				Total:    uint64(len(messages)),
				Messages: messages[0:10],
			},
		},
		{
			desc:   "read page with senml format",
			url:    fmt.Sprintf("%s/senml?format=messages", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: senmlPageRes{
				Total:    uint64(len(messages)),
				Messages: messages[0:10],
			},
		},
		{
			desc:   "read page with subtopic",
			url:    fmt.Sprintf("%s/senml?subtopic=%s&protocol=%s", ts.URL, subtopic, httpProt),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: senmlPageRes{
				Total:    uint64(len(queryMsgs)),
				Messages: queryMsgs[0:10],
			},
		},
		{
			desc:   "read page with value and greater-than comparator",
			url:    fmt.Sprintf("%s/senml?v=%f&comparator=%s", ts.URL, v-1, mfreaders.GreaterThanKey),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: senmlPageRes{
				Total:    uint64(len(valueMsgs)),
				Messages: valueMsgs[0:10],
			},
		},
		{
			desc:   "read page with value and greater-than-or-equal comparator",
			url:    fmt.Sprintf("%s/senml?v=%f&comparator=%s", ts.URL, v-1, mfreaders.GreaterThanEqualKey),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: senmlPageRes{
				Total:    uint64(len(valueMsgs)),
				Messages: valueMsgs[0:10],
			},
		},
		{
			desc:   "read page with subtopic and protocol",
			url:    fmt.Sprintf("%s/senml?subtopic=%s&protocol=%s", ts.URL, subtopic, httpProt),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: senmlPageRes{
				Total:    uint64(len(queryMsgs)),
				Messages: queryMsgs[0:10],
			},
		},
		{
			desc:   "read page with protocol",
			url:    fmt.Sprintf("%s/senml?protocol=http", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: senmlPageRes{
				Total:    uint64(len(queryMsgs)),
				Messages: queryMsgs[0:10],
			},
		},
		{
			desc:   "read page with name",
			url:    fmt.Sprintf("%s/senml?name=%s", ts.URL, msgName),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: senmlPageRes{
				Total:    uint64(len(queryMsgs)),
				Messages: queryMsgs[0:10],
			},
		},
		{
			desc:   "read page with value",
			url:    fmt.Sprintf("%s/senml?v=%f", ts.URL, v),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: senmlPageRes{
				Total:    uint64(len(valueMsgs)),
				Messages: valueMsgs[0:10],
			},
		},
		{
			desc:   "read page with value and equal comparator",
			url:    fmt.Sprintf("%s/senml?v=%f&comparator=%s", ts.URL, v, mfreaders.EqualKey),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: senmlPageRes{
				Total:    uint64(len(valueMsgs)),
				Messages: valueMsgs[0:10],
			},
		},
		{
			desc:   "read page with value and lower-than comparator",
			url:    fmt.Sprintf("%s/senml?v=%f&comparator=%s", ts.URL, v+1, mfreaders.LowerThanKey),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: senmlPageRes{
				Total:    uint64(len(valueMsgs)),
				Messages: valueMsgs[0:10],
			},
		},
		{
			desc:   "read page with value and lower-than-or-equal comparator",
			url:    fmt.Sprintf("%s/senml?v=%f&comparator=%s", ts.URL, v+1, mfreaders.LowerThanEqualKey),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: senmlPageRes{
				Total:    uint64(len(valueMsgs)),
				Messages: valueMsgs[0:10],
			},
		},
		{
			desc:   "read page with non-float value",
			url:    fmt.Sprintf("%s/senml?v=ab01", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read page with value and wrong comparator",
			url:    fmt.Sprintf("%s/senml?v=%f&comparator=wrong", ts.URL, v-1),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read page with boolean value",
			url:    fmt.Sprintf("%s/senml?vb=true", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: senmlPageRes{
				Total:    uint64(len(boolMsgs)),
				Messages: boolMsgs[0:10],
			},
		},
		{
			desc:   "read page with non-boolean value",
			url:    fmt.Sprintf("%s/senml?vb=yes", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read page with string value",
			url:    fmt.Sprintf("%s/senml?vs=%s", ts.URL, vs),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: senmlPageRes{
				Total:    uint64(len(stringMsgs)),
				Messages: stringMsgs[0:10],
			},
		},
		{
			desc:   "read page with data value",
			url:    fmt.Sprintf("%s/senml?vd=%s", ts.URL, vd),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: senmlPageRes{
				Total:    uint64(len(dataMsgs)),
				Messages: dataMsgs[0:10],
			},
		},
		{
			desc:   "read page with non-float from",
			url:    fmt.Sprintf("%s/senml?from=ABCD", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},

		{
			desc:   "read page with non-float",
			url:    fmt.Sprintf("%s/senml?to=ABCD", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read page with from/to ",
			url:    fmt.Sprintf("%s/senml?from=%d&to=%d", ts.URL, messages[19].Time, messages[4].Time),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: senmlPageRes{
				Total:    uint64(len(messages[5:20])),
				Messages: messages[5:15],
			},
		},
		{
			desc:   "read page messages with thing ID filter",
			url:    fmt.Sprintf("%s/senml?thing_id=%s", ts.URL, thingID),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: senmlPageRes{
				Total:    uint64(len(messages)),
				Messages: messages[0:10],
			},
		},
	}

	for _, tc := range cases {
		req := testRequest{
			client: ts.Client(),
			method: http.MethodGet,
			url:    tc.url,
			token:  tc.token,
			key:    tc.key,
		}

		res, err := req.make()
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))

		var page senmlPageRes
		json.NewDecoder(res.Body).Decode(&page)
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected %d got %d", tc.desc, tc.status, res.StatusCode))
		assert.Equal(t, tc.res.Total, page.Total, fmt.Sprintf("%s: expected %d got %d", tc.desc, tc.res.Total, page.Total))
		assert.ElementsMatch(t, tc.res.Messages, page.Messages, fmt.Sprintf("%s: expected body %v got %v", tc.desc, tc.res.Messages, page.Messages))
	}
}

func TestListJSONMessages(t *testing.T) {
	thingID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))

	now := time.Now().Unix()

	var messages []mfjson.Message

	for i := 0; i < numOfMessages; i++ {
		msg := mfjson.Message{
			ThingID:  thingID,
			Protocol: mqttProt,
			Created:  int64(now - int64(i)),
		}

		// Mix different value types
		payload := make(map[string]any)
		count := i % valueFields
		switch count {
		case 0:
			payload["value"] = v
		case 1:
			payload["bool_value"] = vb
		case 2:
			payload["string_value"] = vs
		case 3:
			payload["data_value"] = vd
		case 4:
			msg.Subtopic = subtopic
			msg.Protocol = httpProt
			payload["name"] = msgName
		}

		msg.Payload, _ = json.Marshal(payload)
		messages = append(messages, msg)
	}

	authSvc := newAuthService()

	platformOwnerToken, err := authSvc.Issue(context.Background(), platformOwner.ID, platformOwner.Email, 0)
	require.Nil(t, err, fmt.Sprintf("issue token got unexpected error: %s", err))

	thSvc := mocks.NewThingsServiceClient(nil, map[string]things.Thing{
		platformOwnerToken: {ID: thingID},
	}, nil)

	ts := newServer(messages, nil, thSvc, authSvc)
	defer ts.Close()

	cases := []struct {
		desc   string
		url    string
		token  string
		key    string
		status int
		res    jsonPageRes
	}{
		{
			desc:   "read JSON messages with valid offset and limit",
			url:    fmt.Sprintf("%s/json?offset=0&limit=10", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: jsonPageRes{
				Total:    uint64(len(messages)),
				Messages: messages[0:10],
			},
		},
		{
			desc:   "read JSON messages with large limit",
			url:    fmt.Sprintf("%s/json?offset=0&limit=100", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: jsonPageRes{
				Total:    uint64(len(messages)),
				Messages: messages[0:100],
			},
		},
		{
			desc:   "read JSON messages with offset",
			url:    fmt.Sprintf("%s/json?offset=50&limit=20", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: jsonPageRes{
				Total:    uint64(len(messages)),
				Messages: messages[50:70],
			},
		},
		{
			desc:   "read JSON messages with negative offset",
			url:    fmt.Sprintf("%s/json?offset=-1&limit=10", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read JSON messages with negative limit",
			url:    fmt.Sprintf("%s/json?offset=0&limit=-10", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read JSON messages with zero limit",
			url:    fmt.Sprintf("%s/json?offset=0&limit=0", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read JSON messages with non-integer offset",
			url:    fmt.Sprintf("%s/json?offset=abc&limit=10", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read JSON messages with non-integer limit",
			url:    fmt.Sprintf("%s/json?offset=0&limit=xyz", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read JSON messages with invalid token",
			url:    fmt.Sprintf("%s/json?offset=0&limit=10", ts.URL),
			token:  invalid,
			status: http.StatusUnauthorized,
		},
		{
			desc:   "read JSON messages with empty token",
			url:    fmt.Sprintf("%s/json?offset=0&limit=10", ts.URL),
			token:  "",
			status: http.StatusUnauthorized,
		},
		{
			desc:   "read JSON messages with multiple offset parameters",
			url:    fmt.Sprintf("%s/json?offset=0&offset=1&limit=10", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read JSON messages with multiple limit parameters",
			url:    fmt.Sprintf("%s/json?offset=0&limit=20&limit=10", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read JSON messages with from time filter",
			url:    fmt.Sprintf("%s/json?from=%d", ts.URL, messages[50].Created),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: jsonPageRes{
				Total:    uint64(len(messages[0:51])),
				Messages: messages[0:10],
			},
		},
		{
			desc:   "read JSON messages with to time filter",
			url:    fmt.Sprintf("%s/json?to=%d", ts.URL, messages[20].Created),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: jsonPageRes{
				Total:    uint64(len(messages[21:])),
				Messages: messages[21:31],
			},
		},
		{
			desc:   "read JSON messages with from/to time range",
			url:    fmt.Sprintf("%s/json?from=%d&to=%d", ts.URL, messages[50].Created, messages[20].Created),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: jsonPageRes{
				Total:    uint64(len(messages[21:51])),
				Messages: messages[21:31],
			},
		},
		{
			desc:   "read JSON messages with non-numeric from",
			url:    fmt.Sprintf("%s/json?from=yesterday", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read JSON messages with non-numeric to",
			url:    fmt.Sprintf("%s/json?to=tomorrow", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read JSON messages with format parameter",
			url:    fmt.Sprintf("%s/json?format=json", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: jsonPageRes{
				Total:    uint64(len(messages)),
				Messages: messages[0:10],
			},
		},
		{
			desc:   "read JSON messages with default parameters",
			url:    fmt.Sprintf("%s/json", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: jsonPageRes{
				Total:    uint64(len(messages)),
				Messages: messages[0:10],
			},
		},
		{
			desc:   "read JSON messages with thing ID filter",
			url:    fmt.Sprintf("%s/json?thing_id=%s", ts.URL, thingID),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: jsonPageRes{
				Total:    uint64(len(messages)),
				Messages: messages[0:10],
			},
		},
		{
			desc:   "read JSON messages with key-value pairs",
			url:    fmt.Sprintf("%s/json?key_val=code:VO110&key_val=items[*].value", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: jsonPageRes{
				Total:    uint64(len(messages)),
				Messages: messages[0:10],
			},
		},
		{
			desc:   "read JSON messages with key-value pairs and comparator",
			url:    fmt.Sprintf("%s/json?key_val=code:VO&key_val=items&comparator=%s", ts.URL, mfreaders.StartsWithKey),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: jsonPageRes{
				Total:    uint64(len(messages)),
				Messages: messages[0:10],
			},
		},
		{
			desc:   "read JSON messages with key-value pair with percent sign in value",
			url:    fmt.Sprintf("%s/json?key_val=code:VO%%25", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: jsonPageRes{
				Total:    uint64(len(messages)),
				Messages: messages[0:10],
			},
		},
		{
			desc:   "read JSON messages with key-value pair with invalid key",
			url:    fmt.Sprintf("%s/json?key_val=items..value:VO110", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read JSON messages with key-value pair without key",
			url:    fmt.Sprintf("%s/json?key_val=:VO110", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: jsonPageRes{
				Total:    uint64(len(messages)),
				Messages: messages[0:10],
			},
		},
		{
			desc:   "read JSON messages with key-value pair without key and value",
			url:    fmt.Sprintf("%s/json?key_val=:", ts.URL),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read JSON messages with key-value pairs without value and with comparator",
			url:    fmt.Sprintf("%s/json?key_val=code&comparator=%s", ts.URL, mfreaders.ContainsKey),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read JSON messages with key-value pair and invalid comparator",
			url:    fmt.Sprintf("%s/json?key_val=code:VO110&comparator=%s", ts.URL, mfreaders.GreaterThanKey),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read JSON messages with too many key-value pairs",
			url:    fmt.Sprintf("%s/json?%s", ts.URL, strings.Repeat("key_val=code&", 11)),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
	}

	for _, tc := range cases {
		req := testRequest{
			client: ts.Client(),
			method: http.MethodGet,
			url:    tc.url,
			token:  tc.token,
			key:    tc.key,
		}

		res, err := req.make()
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))

		var page jsonPageRes
		err = json.NewDecoder(res.Body).Decode(&page)
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error decoding response %s", tc.desc, err))
		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status %d got %d", tc.desc, tc.status, res.StatusCode))
		assert.Equal(t, tc.res.Total, page.Total, fmt.Sprintf("%s: expected total %d got %d", tc.desc, tc.res.Total, page.Total))
		assert.ElementsMatch(t, tc.res.Messages, page.Messages, fmt.Sprintf("%s: expected messages %v got %v", tc.desc, tc.res.Messages, page.Messages))
	}
}

type jsonPageRes struct {
	readers.JSONMessagesPage
	Total    uint64           `json:"total"`
	Messages []mfjson.Message `json:"messages,omitempty"`
}

type senmlPageRes struct {
	readers.SenMLMessagesPage
	Total    uint64          `json:"total"`
	Messages []senml.Message `json:"messages,omitempty"`
}

func TestDeleteSenMLMessages(t *testing.T) {
	thingID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))

	authSvc := newAuthService()

	platformOwnerToken, err := authSvc.Issue(context.Background(), platformOwner.ID, platformOwner.Email, 0)
	require.Nil(t, err, fmt.Sprintf("issue token got unexpected error: %s", err))

	thSvc := mocks.NewThingsServiceClient(nil, map[string]things.Thing{
		platformOwnerToken: {ID: thingID},
	}, nil)

	ts := newServer(nil, nil, thSvc, authSvc)
	defer ts.Close()

	cases := []struct {
		desc   string
		url    string
		token  string
		status int
	}{
		{
			desc:   "delete senml messages as platform owner",
			url:    fmt.Sprintf("%s/senml/%s", ts.URL, thingID),
			token:  platformOwnerToken,
			status: http.StatusNoContent,
		},
		{
			desc:   "delete senml messages with invalid token",
			url:    fmt.Sprintf("%s/senml/%s", ts.URL, thingID),
			token:  invalid,
			status: http.StatusUnauthorized,
		},
		{
			desc:   "delete senml messages with empty token",
			url:    fmt.Sprintf("%s/senml/%s", ts.URL, thingID),
			token:  "",
			status: http.StatusUnauthorized,
		},
		{
			desc:   "delete senml messages with wrong thing ID",
			url:    fmt.Sprintf("%s/senml/%s", ts.URL, invalid),
			token:  platformOwnerToken,
			status: http.StatusForbidden,
		},
	}

	for _, tc := range cases {
		req := testRequest{
			client: ts.Client(),
			method: http.MethodDelete,
			url:    tc.url,
			token:  tc.token,
		}

		res, err := req.make()
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected %d got %d", tc.desc, tc.status, res.StatusCode))
	}
}

func TestDeleteJSONMessages(t *testing.T) {
	thingID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))

	authSvc := newAuthService()

	platformOwnerToken, err := authSvc.Issue(context.Background(), platformOwner.ID, platformOwner.Email, 0)
	require.Nil(t, err, fmt.Sprintf("issue token got unexpected error: %s", err))

	thSvc := mocks.NewThingsServiceClient(nil, map[string]things.Thing{
		platformOwnerToken: {ID: thingID},
	}, nil)

	ts := newServer(nil, nil, thSvc, authSvc)
	defer ts.Close()

	cases := []struct {
		desc   string
		url    string
		token  string
		status int
	}{
		{
			desc:   "delete json messages as platform owner",
			url:    fmt.Sprintf("%s/json/%s", ts.URL, thingID),
			token:  platformOwnerToken,
			status: http.StatusNoContent,
		},
		{
			desc:   "delete json messages with invalid token",
			url:    fmt.Sprintf("%s/json/%s", ts.URL, thingID),
			token:  invalid,
			status: http.StatusUnauthorized,
		},
		{
			desc:   "delete json messages with empty token",
			url:    fmt.Sprintf("%s/json/%s", ts.URL, thingID),
			token:  "",
			status: http.StatusUnauthorized,
		},
		{
			desc:   "delete json messages with wrong thing ID",
			url:    fmt.Sprintf("%s/json/%s", ts.URL, invalid),
			token:  platformOwnerToken,
			status: http.StatusForbidden,
		},
	}

	for _, tc := range cases {
		req := testRequest{
			client: ts.Client(),
			method: http.MethodDelete,
			url:    tc.url,
			token:  tc.token,
		}

		res, err := req.make()
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected %d got %d", tc.desc, tc.status, res.StatusCode))
	}
}

type accessCountingThings struct {
	domain.ThingsClient
	accessChecks atomic.Int64
}

func (act *accessCountingThings) CanUserAccessThing(ctx context.Context, req domain.UserAccessReq) error {
	act.accessChecks.Add(1)
	return act.ThingsClient.CanUserAccessThing(ctx, req)
}

func (act *accessCountingThings) CanUserAccessThings(ctx context.Context, req domain.UserAccessThingsReq) error {
	act.accessChecks.Add(1)
	return act.ThingsClient.CanUserAccessThings(ctx, req)
}

type searchItemRes struct {
	Error string `json:"error"`
}

func TestSearchJSONMessages(t *testing.T) {
	thingID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))
	otherThingID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))
	groupID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))

	authSvc := newAuthService()

	platformOwnerToken, err := authSvc.Issue(context.Background(), platformOwner.ID, platformOwner.Email, 0)
	require.Nil(t, err, fmt.Sprintf("issue token got unexpected error: %s", err))

	cases := []struct {
		desc         string
		thingIDs     []string
		errs         []bool
		accessChecks int64
	}{
		{
			desc:         "search messages of accessible things",
			thingIDs:     []string{thingID, otherThingID, thingID},
			errs:         []bool{false, false, false},
			accessChecks: 1,
		},
		{
			desc:         "search messages of accessible and inaccessible things",
			thingIDs:     []string{thingID, thingID, invalid, invalid},
			errs:         []bool{false, false, true, true},
			accessChecks: 3,
		},
	}

	for _, tc := range cases {
		// The single access check matches things by token.
		// The batch access check matches things by ID.
		thSvc := &accessCountingThings{
			ThingsClient: mocks.NewThingsServiceClient(nil, map[string]domain.Thing{
				platformOwnerToken: {ID: thingID},
				thingID:            {ID: thingID, GroupID: groupID},
				otherThingID:       {ID: otherThingID, GroupID: groupID},
			}, map[string]domain.Group{
				platformOwnerToken: {ID: groupID},
			}),
		}

		ts := newServer(nil, nil, thSvc, authSvc)

		var queries []readers.JSONPageMetadata
		for _, id := range tc.thingIDs {
			queries = append(queries, readers.JSONPageMetadata{
				MessagesPageMetadata: readers.MessagesPageMetadata{ThingID: id, Limit: 1},
			})
		}
		body, err := json.Marshal(queries)
		require.Nil(t, err, fmt.Sprintf("%s: got unexpected error: %s", tc.desc, err))

		url := fmt.Sprintf("%s/json/search", ts.URL)
		req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(string(body)))
		require.Nil(t, err, fmt.Sprintf("%s: got unexpected error: %s", tc.desc, err))
		req.Header.Set("Authorization", apiutil.BearerPrefix+platformOwnerToken)
		req.Header.Set("Content-Type", apiutil.ContentTypeJSON)

		res, err := ts.Client().Do(req)
		require.Nil(t, err, fmt.Sprintf("%s: got unexpected error: %s", tc.desc, err))

		var items []searchItemRes
		err = json.NewDecoder(res.Body).Decode(&items)
		res.Body.Close()
		ts.Close()
		require.Nil(t, err, fmt.Sprintf("%s: got unexpected error: %s", tc.desc, err))
		require.Len(t, items, len(tc.thingIDs))

		accessChecks := thSvc.accessChecks.Load()
		assert.Equal(t, tc.accessChecks, accessChecks, fmt.Sprintf(
			"%s: expected %d access checks got %d\n",
			tc.desc, tc.accessChecks, accessChecks))
		for i, expErr := range tc.errs {
			assert.Equal(t, expErr, items[i].Error != "", fmt.Sprintf(
				"%s: item %d: expected error %t got %q\n",
				tc.desc, i, expErr, items[i].Error))
		}
	}
}

func fromSenml(in []senml.Message) []readers.Message {
	var ret []readers.Message
	for _, m := range in {
		ret = append(ret, m)
	}
	return ret
}

func fromJSON(in []mfjson.Message) []readers.Message {
	var ret []readers.Message
	for _, m := range in {
		ret = append(ret, m)
	}
	return ret
}
