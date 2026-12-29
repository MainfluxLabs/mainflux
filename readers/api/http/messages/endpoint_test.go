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

	// Area queries around the stored positions at 45.07, 7.68.
	locationArea            = areaQuery("45,7", "46,7", "46,8", "45,8")
	smallArea               = areaQuery("45.06965,7.67975", "45.07015,7.68025", "45.0701,7.67995", "45.06995,7.6798")
	emptyArea               = areaQuery("0,0", "1,0", "1,1", "0,1")
	tooFewPointsArea        = areaQuery("45,7", "46,7")
	tooManyPointsArea       = areaQuery(curvePoints(domain.MaxAreaPoints + 1)...)
	latitudeOutOfRangeArea  = areaQuery("45,7", "91,7", "46,8")
	longitudeOutOfRangeArea = areaQuery("45,7", "46,7", "46,181")
	nonNumericArea          = areaQuery("north,7", "46,7", "46,8")
	crossingEdgesArea       = areaQuery("45,7", "46,8", "45,8", "46,7")
	repeatedFirstPointArea  = areaQuery("45,7", "46,7", "45,7")
	pointsOnLineArea        = areaQuery("45,7", "46,8", "47,9")
)

// areaQuery returns an area query parameter for each point.
func areaQuery(points ...string) string {
	params := make([]string, 0, len(points))
	for _, point := range points {
		params = append(params, "area="+point)
	}

	return strings.Join(params, "&")
}

// curvePoints returns points along a curve, so the edges between them never cross.
func curvePoints(count int) []string {
	points := make([]string, 0, count)
	for i := range count {
		offset := float64(i) / float64(count)
		point := domain.Point{
			Lat: 45 + offset,
			Lon: 7 + offset*offset,
		}
		points = append(points, point.String())
	}

	return points
}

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
	lat := 45.07
	lon := 7.68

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
			msg.Lat = &lat
			msg.Lon = &lon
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

	thSvc := mocks.NewThingsService(nil, map[string]things.Thing{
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
			desc:   "read page with an empty aggregation field",
			url:    fmt.Sprintf("%s/senml?agg_type=max&agg_interval=hour&agg_value=1&agg_field=", ts.URL),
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
		{
			desc:   "read page with area",
			url:    fmt.Sprintf("%s/senml?%s", ts.URL, locationArea),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: senmlPageRes{
				Total:    uint64(len(valueMsgs)),
				Messages: valueMsgs[0:10],
			},
		},
		{
			desc:   "read page with small area",
			url:    fmt.Sprintf("%s/senml?%s", ts.URL, smallArea),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: senmlPageRes{
				Total:    uint64(len(valueMsgs)),
				Messages: valueMsgs[0:10],
			},
		},
		{
			desc:   "read page with area without messages",
			url:    fmt.Sprintf("%s/senml?%s", ts.URL, emptyArea),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: senmlPageRes{
				Total:    0,
				Messages: nil,
			},
		},
		{
			desc:   "read page with area with too few points",
			url:    fmt.Sprintf("%s/senml?%s", ts.URL, tooFewPointsArea),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read page with area latitude out of range",
			url:    fmt.Sprintf("%s/senml?%s", ts.URL, latitudeOutOfRangeArea),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read page with area with crossing edges",
			url:    fmt.Sprintf("%s/senml?%s", ts.URL, crossingEdgesArea),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read page with area with too many points",
			url:    fmt.Sprintf("%s/senml?%s", ts.URL, tooManyPointsArea),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read page with area longitude out of range",
			url:    fmt.Sprintf("%s/senml?%s", ts.URL, longitudeOutOfRangeArea),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read page with area with repeated first point",
			url:    fmt.Sprintf("%s/senml?%s", ts.URL, repeatedFirstPointArea),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read page with area with points on one line",
			url:    fmt.Sprintf("%s/senml?%s", ts.URL, pointsOnLineArea),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read page with non-numeric area point",
			url:    fmt.Sprintf("%s/senml?%s", ts.URL, nonNumericArea),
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
	lat := 45.07
	lon := 7.68

	var messages, locatedMsgs []mfjson.Message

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
		if count == 0 {
			msg.Lat = &lat
			msg.Lon = &lon
			locatedMsgs = append(locatedMsgs, msg)
		}
		messages = append(messages, msg)
	}

	authSvc := newAuthService()

	platformOwnerToken, err := authSvc.Issue(context.Background(), platformOwner.ID, platformOwner.Email, 0)
	require.Nil(t, err, fmt.Sprintf("issue token got unexpected error: %s", err))

	thSvc := mocks.NewThingsService(nil, map[string]things.Thing{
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
			desc:   "read JSON messages with an empty aggregation field",
			url:    fmt.Sprintf("%s/json?agg_type=max&agg_interval=hour&agg_value=1&agg_field=", ts.URL),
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
		{
			desc:   "read JSON messages with area",
			url:    fmt.Sprintf("%s/json?%s", ts.URL, locationArea),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: jsonPageRes{
				Total:    uint64(len(locatedMsgs)),
				Messages: locatedMsgs[0:10],
			},
		},
		{
			desc:   "read JSON messages with area without messages",
			url:    fmt.Sprintf("%s/json?%s", ts.URL, emptyArea),
			token:  platformOwnerToken,
			status: http.StatusOK,
			res: jsonPageRes{
				Total:    0,
				Messages: nil,
			},
		},
		{
			desc:   "read JSON messages with area with too few points",
			url:    fmt.Sprintf("%s/json?%s", ts.URL, tooFewPointsArea),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read JSON messages with area latitude out of range",
			url:    fmt.Sprintf("%s/json?%s", ts.URL, latitudeOutOfRangeArea),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read JSON messages with area with crossing edges",
			url:    fmt.Sprintf("%s/json?%s", ts.URL, crossingEdgesArea),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read JSON messages with area with too many points",
			url:    fmt.Sprintf("%s/json?%s", ts.URL, tooManyPointsArea),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read JSON messages with area longitude out of range",
			url:    fmt.Sprintf("%s/json?%s", ts.URL, longitudeOutOfRangeArea),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read JSON messages with area with repeated first point",
			url:    fmt.Sprintf("%s/json?%s", ts.URL, repeatedFirstPointArea),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read JSON messages with area with points on one line",
			url:    fmt.Sprintf("%s/json?%s", ts.URL, pointsOnLineArea),
			token:  platformOwnerToken,
			status: http.StatusBadRequest,
		},
		{
			desc:   "read JSON messages with non-numeric area point",
			url:    fmt.Sprintf("%s/json?%s", ts.URL, nonNumericArea),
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

	thSvc := mocks.NewThingsService(nil, map[string]things.Thing{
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

	thSvc := mocks.NewThingsService(nil, map[string]things.Thing{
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

func TestDeleteMessagesByArea(t *testing.T) {
	thingID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))

	authSvc := newAuthService()
	platformOwnerToken, err := authSvc.Issue(context.Background(), platformOwner.ID, platformOwner.Email, 0)
	require.Nil(t, err, fmt.Sprintf("issue token got unexpected error: %s", err))

	thSvc := mocks.NewThingsService(nil, map[string]things.Thing{
		platformOwnerToken: {ID: thingID},
	}, nil)

	lat, lon := 45.07, 7.68
	outsideLat, outsideLon := 50.0, 10.0
	jsonMessages := []mfjson.Message{
		{
			ThingID: thingID,
			Lat:     &lat,
			Lon:     &lon,
		},
		{
			ThingID: thingID,
			Lat:     &outsideLat,
			Lon:     &outsideLon,
		},
		{
			ThingID: thingID,
		},
	}
	senmlMessages := []senml.Message{
		{
			ThingID: thingID,
			Lat:     &lat,
			Lon:     &lon,
		},
		{
			ThingID: thingID,
			Lat:     &outsideLat,
			Lon:     &outsideLon,
		},
		{
			ThingID: thingID,
		},
	}

	cases := []struct {
		desc      string
		format    string
		path      string
		area      string
		status    int
		remaining uint64
	}{
		{
			desc:      "delete json messages with area",
			format:    "json",
			path:      fmt.Sprintf("/json/%s", thingID),
			area:      locationArea,
			status:    http.StatusNoContent,
			remaining: 2,
		},
		{
			desc:      "delete json messages with area with crossing edges",
			format:    "json",
			path:      fmt.Sprintf("/json/%s", thingID),
			area:      crossingEdgesArea,
			status:    http.StatusBadRequest,
			remaining: 3,
		},
		{
			desc:      "delete json messages with area with non-numeric point",
			format:    "json",
			path:      fmt.Sprintf("/json/%s", thingID),
			area:      nonNumericArea,
			status:    http.StatusBadRequest,
			remaining: 3,
		},
		{
			desc:      "delete all json messages with area",
			format:    "json",
			path:      "/json",
			area:      locationArea,
			status:    http.StatusNoContent,
			remaining: 2,
		},
		{
			desc:      "delete all json messages with area with crossing edges",
			format:    "json",
			path:      "/json",
			area:      crossingEdgesArea,
			status:    http.StatusBadRequest,
			remaining: 3,
		},
		{
			desc:      "delete all json messages with area with non-numeric point",
			format:    "json",
			path:      "/json",
			area:      nonNumericArea,
			status:    http.StatusBadRequest,
			remaining: 3,
		},
		{
			desc:      "delete senml messages with area",
			format:    "senml",
			path:      fmt.Sprintf("/senml/%s", thingID),
			area:      locationArea,
			status:    http.StatusNoContent,
			remaining: 2,
		},
		{
			desc:      "delete senml messages with area with crossing edges",
			format:    "senml",
			path:      fmt.Sprintf("/senml/%s", thingID),
			area:      crossingEdgesArea,
			status:    http.StatusBadRequest,
			remaining: 3,
		},
		{
			desc:      "delete senml messages with area with non-numeric point",
			format:    "senml",
			path:      fmt.Sprintf("/senml/%s", thingID),
			area:      nonNumericArea,
			status:    http.StatusBadRequest,
			remaining: 3,
		},
		{
			desc:      "delete all senml messages with area",
			format:    "senml",
			path:      "/senml",
			area:      locationArea,
			status:    http.StatusNoContent,
			remaining: 2,
		},
		{
			desc:      "delete all senml messages with area with crossing edges",
			format:    "senml",
			path:      "/senml",
			area:      crossingEdgesArea,
			status:    http.StatusBadRequest,
			remaining: 3,
		},
		{
			desc:      "delete all senml messages with area with non-numeric point",
			format:    "senml",
			path:      "/senml",
			area:      nonNumericArea,
			status:    http.StatusBadRequest,
			remaining: 3,
		},
	}

	for _, tc := range cases {
		ts := newServer(jsonMessages, senmlMessages, thSvc, authSvc)
		defer ts.Close()

		req := testRequest{
			client: ts.Client(),
			method: http.MethodDelete,
			url:    fmt.Sprintf("%s%s?%s", ts.URL, tc.path, tc.area),
			token:  platformOwnerToken,
		}

		res, err := req.make()
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		defer res.Body.Close()
		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected %d got %d", tc.desc, tc.status, res.StatusCode))

		listReq := testRequest{
			client: ts.Client(),
			method: http.MethodGet,
			url:    fmt.Sprintf("%s/%s", ts.URL, tc.format),
			token:  platformOwnerToken,
		}

		listRes, err := listReq.make()
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		defer listRes.Body.Close()

		var page struct {
			Total uint64 `json:"total"`
		}
		err = json.NewDecoder(listRes.Body).Decode(&page)
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		assert.Equal(t, tc.remaining, page.Total, fmt.Sprintf("%s: expected %d remaining got %d", tc.desc, tc.remaining, page.Total))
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
	Total uint64 `json:"total"`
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
			ThingsClient: mocks.NewThingsService(nil, map[string]domain.Thing{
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

func TestSearchJSONMessagesByArea(t *testing.T) {
	lat := 45.07
	lon := 7.68
	locatedMsg := mfjson.Message{
		Payload: []byte(`{"temperature": 20}`),
		Lat:     &lat,
		Lon:     &lon,
	}
	unlocatedMsg := mfjson.Message{
		Payload: []byte(`{"temperature": 20}`),
	}

	authSvc := newAuthService()
	platformOwnerToken, err := authSvc.Issue(context.Background(), platformOwner.ID, platformOwner.Email, 0)
	require.Nil(t, err, fmt.Sprintf("issue token got unexpected error: %s", err))

	thSvc := mocks.NewThingsService(nil, nil, nil)
	ts := newServer([]mfjson.Message{locatedMsg, unlocatedMsg}, nil, thSvc, authSvc)
	defer ts.Close()

	cases := []struct {
		desc   string
		area   string
		status int
		total  uint64
	}{
		{
			desc:   "search messages in area",
			area:   `[{"lat": 45, "lon": 7}, {"lat": 46, "lon": 7}, {"lat": 46, "lon": 8}, {"lat": 45, "lon": 8}]`,
			status: http.StatusOK,
			total:  1,
		},
		{
			desc:   "search messages in area without messages",
			area:   `[{"lat": 0, "lon": 0}, {"lat": 1, "lon": 0}, {"lat": 1, "lon": 1}]`,
			status: http.StatusOK,
			total:  0,
		},
		{
			desc:   "search messages in area without points",
			area:   `[]`,
			status: http.StatusBadRequest,
		},
		{
			desc:   "search messages in area with missing longitude",
			area:   `[{"lat": 45, "lng": 7}, {"lat": 46, "lng": 7}, {"lat": 46, "lng": 8}]`,
			status: http.StatusBadRequest,
		},
		{
			desc:   "search messages in area with crossing edges",
			area:   `[{"lat": 45, "lon": 7}, {"lat": 46, "lon": 8}, {"lat": 45, "lon": 8}, {"lat": 46, "lon": 7}]`,
			status: http.StatusBadRequest,
		},
	}

	for _, tc := range cases {
		url := fmt.Sprintf("%s/json/search", ts.URL)
		body := fmt.Sprintf(`[{"limit": 10, "area": %s}]`, tc.area)
		req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
		require.Nil(t, err, fmt.Sprintf("%s: got unexpected error: %s", tc.desc, err))
		req.Header.Set("Authorization", apiutil.BearerPrefix+platformOwnerToken)
		req.Header.Set("Content-Type", apiutil.ContentTypeJSON)

		res, err := ts.Client().Do(req)
		require.Nil(t, err, fmt.Sprintf("%s: got unexpected error: %s", tc.desc, err))
		defer res.Body.Close()

		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected %d got %d", tc.desc, tc.status, res.StatusCode))
		if tc.status != http.StatusOK {
			continue
		}

		var items []searchItemRes
		err = json.NewDecoder(res.Body).Decode(&items)
		require.Nil(t, err, fmt.Sprintf("%s: got unexpected error: %s", tc.desc, err))
		require.Len(t, items, 1, fmt.Sprintf("%s: expected one result", tc.desc))
		assert.Empty(t, items[0].Error, fmt.Sprintf("%s: expected no error", tc.desc))
		assert.Equal(t, tc.total, items[0].Total, fmt.Sprintf("%s: expected total %d got %d", tc.desc, tc.total, items[0].Total))
	}
}

func TestExportMessagesByArea(t *testing.T) {
	authSvc := newAuthService()
	platformOwnerToken, err := authSvc.Issue(context.Background(), platformOwner.ID, platformOwner.Email, 0)
	require.Nil(t, err, fmt.Sprintf("issue token got unexpected error: %s", err))

	thSvc := mocks.NewThingsService(nil, nil, nil)
	ts := newServer(nil, nil, thSvc, authSvc)
	defer ts.Close()

	cases := []struct {
		desc   string
		url    string
		status int
	}{
		{
			desc:   "export senml messages with area",
			url:    fmt.Sprintf("%s/senml/export?%s", ts.URL, locationArea),
			status: http.StatusOK,
		},
		{
			desc:   "export senml messages with area with crossing edges",
			url:    fmt.Sprintf("%s/senml/export?%s", ts.URL, crossingEdgesArea),
			status: http.StatusBadRequest,
		},
		{
			desc:   "export json messages with area",
			url:    fmt.Sprintf("%s/json/export?%s", ts.URL, locationArea),
			status: http.StatusOK,
		},
		{
			desc:   "export json messages with area with crossing edges",
			url:    fmt.Sprintf("%s/json/export?%s", ts.URL, crossingEdgesArea),
			status: http.StatusBadRequest,
		},
	}

	for _, tc := range cases {
		req := testRequest{
			client: ts.Client(),
			method: http.MethodGet,
			url:    tc.url,
			token:  platformOwnerToken,
		}

		res, err := req.make()
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		defer res.Body.Close()
		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected %d got %d", tc.desc, tc.status, res.StatusCode))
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

type messageStatsRes struct {
	Counts []messageStatRes `json:"counts"`
}

type messageStatRes struct {
	Time     int64  `json:"time"`
	Protocol string `json:"protocol"`
	ThingID  string `json:"thing_id"`
	SenML    uint64 `json:"senml"`
	JSON     uint64 `json:"json"`
}

type messageStatsFixture struct {
	server        *httptest.Server
	token         string
	groupID       string
	otherGroupID  string
	orgID         string
	emptyOrgID    string
	from          int64
	to            int64
	expectedStats messageStatsRes
	emptyStats    messageStatsRes
}

func newMessageStatsFixture(t *testing.T) messageStatsFixture {
	firstThingID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))
	secondThingID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))
	outsideThingID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))
	groupID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))
	otherGroupID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))
	orgID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))
	emptyOrgID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))

	authSvc := newAuthService()

	token, err := authSvc.Issue(context.Background(), platformOwner.ID, platformOwner.Email, 0)
	require.Nil(t, err, fmt.Sprintf("issue token got unexpected error: %s", err))

	// The group access check matches groups by token.
	thSvc := mocks.NewThingsService(nil, map[string]domain.Thing{
		firstThingID:   {ID: firstThingID, GroupID: groupID},
		secondThingID:  {ID: secondThingID, GroupID: groupID},
		outsideThingID: {ID: outsideThingID, GroupID: otherGroupID},
	}, map[string]domain.Group{
		token: {ID: groupID, OrgID: orgID},
	})

	from := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC).UnixNano()
	to := from + int64(2*time.Hour)
	secondBucket := from + int64(time.Hour)

	senmlMessages := []senml.Message{
		{ThingID: firstThingID, Protocol: mqttProt, Time: from + int64(time.Minute)},
		{ThingID: firstThingID, Protocol: mqttProt, Time: from + int64(2*time.Minute)},
		{ThingID: firstThingID, Protocol: httpProt, Time: from + int64(3*time.Minute)},
		{ThingID: firstThingID, Protocol: mqttProt, Time: from - int64(time.Minute)},
		{ThingID: secondThingID, Protocol: mqttProt, Time: secondBucket + int64(5*time.Minute)},
		{ThingID: outsideThingID, Protocol: mqttProt, Time: from + int64(time.Minute)},
	}
	jsonMessages := []mfjson.Message{
		{ThingID: firstThingID, Protocol: mqttProt, Created: from + int64(10*time.Minute)},
		{ThingID: secondThingID, Protocol: "", Created: secondBucket + int64(10*time.Minute)},
		{ThingID: secondThingID, Protocol: httpProt, Created: to + int64(time.Hour)},
	}

	return messageStatsFixture{
		server:       newServer(jsonMessages, senmlMessages, thSvc, authSvc),
		token:        token,
		groupID:      groupID,
		otherGroupID: otherGroupID,
		orgID:        orgID,
		emptyOrgID:   emptyOrgID,
		from:         from,
		to:           to,
		expectedStats: messageStatsRes{
			Counts: []messageStatRes{
				{Time: from, Protocol: httpProt, ThingID: firstThingID, SenML: 1, JSON: 0},
				{Time: from, Protocol: mqttProt, ThingID: firstThingID, SenML: 2, JSON: 1},
				{Time: secondBucket, Protocol: "", ThingID: secondThingID, SenML: 0, JSON: 1},
				{Time: secondBucket, Protocol: mqttProt, ThingID: secondThingID, SenML: 1, JSON: 0},
			},
		},
		emptyStats: messageStatsRes{
			Counts: []messageStatRes{},
		},
	}
}

func TestViewMessageStatsByGroup(t *testing.T) {
	fixture := newMessageStatsFixture(t)
	defer fixture.server.Close()

	groupURL := fmt.Sprintf("%s/groups/%s/messages/stats", fixture.server.URL, fixture.groupID)
	otherGroupURL := fmt.Sprintf(
		"%s/groups/%s/messages/stats",
		fixture.server.URL,
		fixture.otherGroupID,
	)
	from := fixture.from
	to := fixture.to
	validQuery := fmt.Sprintf("from=%d&to=%d&agg_interval=hour", from, to)

	cases := []struct {
		desc   string
		url    string
		token  string
		status int
		stats  *messageStatsRes
	}{
		{
			desc:   "get message stats by group",
			url:    fmt.Sprintf("%s?%s", groupURL, validQuery),
			token:  fixture.token,
			status: http.StatusOK,
			stats:  &fixture.expectedStats,
		},
		{
			desc:   "get message stats by group without access",
			url:    fmt.Sprintf("%s?%s", otherGroupURL, validQuery),
			token:  fixture.token,
			status: http.StatusForbidden,
		},
		{
			desc:   "get message stats by group with invalid token",
			url:    fmt.Sprintf("%s?%s", groupURL, validQuery),
			token:  invalid,
			status: http.StatusUnauthorized,
		},
		{
			desc:   "get message stats by group with empty token",
			url:    fmt.Sprintf("%s?%s", groupURL, validQuery),
			token:  "",
			status: http.StatusUnauthorized,
		},
		{
			desc:   "get message stats by group without from",
			url:    fmt.Sprintf("%s?to=%d&agg_interval=hour", groupURL, to),
			token:  fixture.token,
			status: http.StatusBadRequest,
		},
		{
			desc:   "get message stats by group with to before from",
			url:    fmt.Sprintf("%s?from=%d&to=%d&agg_interval=hour", groupURL, to, from),
			token:  fixture.token,
			status: http.StatusBadRequest,
		},
		{
			desc:   "get message stats by group without aggregation interval",
			url:    fmt.Sprintf("%s?from=%d&to=%d", groupURL, from, to),
			token:  fixture.token,
			status: http.StatusBadRequest,
		},
		{
			desc:   "get message stats by group with zero aggregation value",
			url:    fmt.Sprintf("%s?%s&agg_value=0", groupURL, validQuery),
			token:  fixture.token,
			status: http.StatusBadRequest,
		},
		{
			desc:   "get message stats by group with too many buckets",
			url:    fmt.Sprintf("%s?from=%d&to=%d&agg_interval=second", groupURL, from, to),
			token:  fixture.token,
			status: http.StatusBadRequest,
		},
	}

	for _, tc := range cases {
		req := testRequest{
			client: fixture.server.Client(),
			method: http.MethodGet,
			url:    tc.url,
			token:  tc.token,
		}

		res, err := req.make()
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		statusMsg := fmt.Sprintf("%s: expected %d got %d", tc.desc, tc.status, res.StatusCode)
		assert.Equal(t, tc.status, res.StatusCode, statusMsg)

		if tc.stats != nil {
			var stats messageStatsRes
			err := json.NewDecoder(res.Body).Decode(&stats)
			require.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
			statsMsg := fmt.Sprintf("%s: expected %v got %v", tc.desc, *tc.stats, stats)
			assert.Equal(t, *tc.stats, stats, statsMsg)
		}
		res.Body.Close()
	}
}

func TestViewMessageStatsByOrg(t *testing.T) {
	fixture := newMessageStatsFixture(t)
	defer fixture.server.Close()

	orgURL := fmt.Sprintf("%s/orgs/%s/messages/stats", fixture.server.URL, fixture.orgID)
	emptyOrgURL := fmt.Sprintf("%s/orgs/%s/messages/stats", fixture.server.URL, fixture.emptyOrgID)
	from := fixture.from
	to := fixture.to
	validQuery := fmt.Sprintf("from=%d&to=%d&agg_interval=hour", from, to)

	cases := []struct {
		desc   string
		url    string
		token  string
		status int
		stats  *messageStatsRes
	}{
		{
			desc:   "get message stats by org",
			url:    fmt.Sprintf("%s?%s", orgURL, validQuery),
			token:  fixture.token,
			status: http.StatusOK,
			stats:  &fixture.expectedStats,
		},
		{
			desc:   "get message stats by org without groups",
			url:    fmt.Sprintf("%s?%s", emptyOrgURL, validQuery),
			token:  fixture.token,
			status: http.StatusOK,
			stats:  &fixture.emptyStats,
		},
		{
			desc:   "get message stats by org with empty token",
			url:    fmt.Sprintf("%s?%s", orgURL, validQuery),
			token:  "",
			status: http.StatusUnauthorized,
		},
		{
			desc:   "get message stats by org without from",
			url:    fmt.Sprintf("%s?to=%d&agg_interval=hour", orgURL, to),
			token:  fixture.token,
			status: http.StatusBadRequest,
		},
		{
			desc:   "get message stats by org with to before from",
			url:    fmt.Sprintf("%s?from=%d&to=%d&agg_interval=hour", orgURL, to, from),
			token:  fixture.token,
			status: http.StatusBadRequest,
		},
		{
			desc:   "get message stats by org without aggregation interval",
			url:    fmt.Sprintf("%s?from=%d&to=%d", orgURL, from, to),
			token:  fixture.token,
			status: http.StatusBadRequest,
		},
		{
			desc:   "get message stats by org with zero aggregation value",
			url:    fmt.Sprintf("%s?%s&agg_value=0", orgURL, validQuery),
			token:  fixture.token,
			status: http.StatusBadRequest,
		},
		{
			desc:   "get message stats by org with too many buckets",
			url:    fmt.Sprintf("%s?from=%d&to=%d&agg_interval=second", orgURL, from, to),
			token:  fixture.token,
			status: http.StatusBadRequest,
		},
	}

	for _, tc := range cases {
		req := testRequest{
			client: fixture.server.Client(),
			method: http.MethodGet,
			url:    tc.url,
			token:  tc.token,
		}

		res, err := req.make()
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		statusMsg := fmt.Sprintf("%s: expected %d got %d", tc.desc, tc.status, res.StatusCode)
		assert.Equal(t, tc.status, res.StatusCode, statusMsg)

		if tc.stats != nil {
			var stats messageStatsRes
			err := json.NewDecoder(res.Body).Decode(&stats)
			require.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
			statsMsg := fmt.Sprintf("%s: expected %v got %v", tc.desc, *tc.stats, stats)
			assert.Equal(t, *tc.stats, stats, statsMsg)
		}
		res.Body.Close()
	}
}
