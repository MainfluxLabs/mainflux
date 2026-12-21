// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package sdk_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MainfluxLabs/mainflux/downlinks"
	httpapi "github.com/MainfluxLabs/mainflux/downlinks/api/http"
	dlmocks "github.com/MainfluxLabs/mainflux/downlinks/mocks"
	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/cron"
	"github.com/MainfluxLabs/mainflux/pkg/mocks"
	sdk "github.com/MainfluxLabs/mainflux/pkg/sdk/go"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"github.com/MainfluxLabs/mainflux/things"
	"github.com/opentracing/opentracing-go/mocktracer"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newDownlinksServer() *httptest.Server {
	ths := mocks.NewThingsService(
		nil,
		map[string]things.Thing{
			token:   {ID: thingID, GroupID: groupID},
			thingID: {ID: thingID, GroupID: groupID},
		},
		map[string]things.Group{token: {ID: groupID}},
	)
	ac := mocks.NewAuthService("", usersList, nil)
	svc := downlinks.New(ths, ac, mocks.NewPublisher(), dlmocks.NewDownlinkRepository(),
		uuid.NewMock(), logger.NewMock())
	return httptest.NewServer(httpapi.MakeHandler(mocktracer.New(), svc, ac, logger.NewMock()))
}

func TestCreateDownlinks(t *testing.T) {
	ts := newDownlinksServer()
	defer ts.Close()

	sdkConf := sdk.Config{
		DownlinksURL:    ts.URL,
		MsgContentType:  contentType,
		TLSVerification: false,
	}

	mainfluxSDK := sdk.NewSDK(sdkConf)

	dls := []sdk.Downlink{{
		Name:    "downlink",
		Url:     "https://example.com/data",
		Method:  http.MethodPost,
		Payload: "payload",
		Headers: map[string]string{"X-Header": "value"},
		Scheduler: cron.Scheduler{
			Frequency: cron.MinutelyFreq,
			Minute:    5,
			TimeZone:  "UTC",
		},
		TimeFilter: sdk.TimeFilter{
			StartParam: "start",
			EndParam:   "end",
			Format:     "unix",
			Forecast:   true,
			Interval:   "hour",
			Value:      1,
		},
		Metadata: metadata,
	}}
	createdDownlinks := append([]sdk.Downlink{}, dls...)
	for i := range createdDownlinks {
		createdDownlinks[i].ID = fmt.Sprintf("%s%012d", uuid.Prefix, i+1)
		createdDownlinks[i].GroupID = groupID
		createdDownlinks[i].ThingID = thingID
	}

	cases := []struct {
		desc      string
		downlinks []sdk.Downlink
		token     string
		err       error
		res       []sdk.Downlink
	}{
		{
			desc:      "create new downlinks",
			downlinks: dls,
			token:     token,
			err:       nil,
			res:       createdDownlinks,
		},
		{
			desc:      "create downlinks with empty list",
			downlinks: []sdk.Downlink{},
			token:     token,
			err:       createError(sdk.ErrFailedCreation, http.StatusBadRequest),
			res:       []sdk.Downlink{},
		},
		{
			desc:      "create downlinks with invalid request",
			downlinks: []sdk.Downlink{{Name: "downlink"}},
			token:     token,
			err:       createError(sdk.ErrFailedCreation, http.StatusBadRequest),
			res:       []sdk.Downlink{},
		},
		{
			desc:      "create downlinks with empty token",
			downlinks: dls,
			token:     emptyValue,
			err:       createError(sdk.ErrFailedCreation, http.StatusUnauthorized),
			res:       []sdk.Downlink{},
		},
		{
			desc:      "create downlinks with invalid token",
			downlinks: dls,
			token:     wrongValue,
			err:       createError(sdk.ErrFailedCreation, http.StatusUnauthorized),
			res:       []sdk.Downlink{},
		},
	}

	for _, tc := range cases {
		res, err := mainfluxSDK.CreateDownlinks(tc.downlinks, thingID, tc.token)
		assert.Equal(t, tc.err, err,
			fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, res, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, res))
	}
}

func newDownlinksSDK(url string) sdk.SDK {
	return sdk.NewSDK(sdk.Config{
		DownlinksURL:    url,
		MsgContentType:  contentType,
		TLSVerification: false,
	})
}

func createTestDownlink(t *testing.T, mainfluxSDK sdk.SDK) sdk.Downlink {
	dl := sdk.Downlink{
		Name:   "downlink",
		Url:    "https://example.com/data",
		Method: http.MethodGet,
		Scheduler: cron.Scheduler{
			Frequency: cron.MinutelyFreq,
			Minute:    5,
			TimeZone:  "UTC",
		},
	}

	dls, err := mainfluxSDK.CreateDownlinks([]sdk.Downlink{dl}, thingID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	return dls[0]
}

func TestListDownlinksByThing(t *testing.T) {
	ts := newDownlinksServer()
	defer ts.Close()
	mainfluxSDK := newDownlinksSDK(ts.URL)

	downlink := createTestDownlink(t, mainfluxSDK)

	cases := []struct {
		desc    string
		thingID string
		token   string
		limit   uint64
		err     error
		res     []sdk.Downlink
	}{
		{
			desc:    "list downlinks by thing",
			thingID: thingID,
			token:   token,
			limit:   limit,
			err:     nil,
			res:     []sdk.Downlink{downlink},
		},
		{
			desc:    "list downlinks by thing with limit greater than max",
			thingID: thingID,
			token:   token,
			limit:   invalidLimit,
			err:     createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			res:     nil,
		},
		{
			desc:    "list downlinks by thing with empty token",
			thingID: thingID,
			token:   emptyValue,
			limit:   limit,
			err:     createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:     nil,
		},
		{
			desc:    "list downlinks by thing with invalid token",
			thingID: thingID,
			token:   wrongValue,
			limit:   limit,
			err:     createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:     nil,
		},
	}

	for _, tc := range cases {
		pm := sdk.PageMetadata{Offset: offset, Limit: tc.limit}
		page, err := mainfluxSDK.ListDownlinksByThing(tc.thingID, pm, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, page.Downlinks, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, page.Downlinks))
	}
}

func TestListDownlinksByGroup(t *testing.T) {
	ts := newDownlinksServer()
	defer ts.Close()
	mainfluxSDK := newDownlinksSDK(ts.URL)

	downlink := createTestDownlink(t, mainfluxSDK)

	cases := []struct {
		desc    string
		groupID string
		token   string
		limit   uint64
		err     error
		res     []sdk.Downlink
	}{
		{
			desc:    "list downlinks by group",
			groupID: groupID,
			token:   token,
			limit:   limit,
			err:     nil,
			res:     []sdk.Downlink{downlink},
		},
		{
			desc:    "list downlinks by group with limit greater than max",
			groupID: groupID,
			token:   token,
			limit:   invalidLimit,
			err:     createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			res:     nil,
		},
		{
			desc:    "list downlinks by group with empty token",
			groupID: groupID,
			token:   emptyValue,
			limit:   limit,
			err:     createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:     nil,
		},
		{
			desc:    "list downlinks by group with invalid token",
			groupID: groupID,
			token:   wrongValue,
			limit:   limit,
			err:     createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:     nil,
		},
	}

	for _, tc := range cases {
		pm := sdk.PageMetadata{Offset: offset, Limit: tc.limit}
		page, err := mainfluxSDK.ListDownlinksByGroup(tc.groupID, pm, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, page.Downlinks, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, page.Downlinks))
	}
}

func TestGetDownlink(t *testing.T) {
	ts := newDownlinksServer()
	defer ts.Close()
	mainfluxSDK := newDownlinksSDK(ts.URL)

	downlink := createTestDownlink(t, mainfluxSDK)

	cases := []struct {
		desc  string
		id    string
		token string
		err   error
		res   sdk.Downlink
	}{
		{
			desc:  "get existing downlink",
			id:    downlink.ID,
			token: token,
			err:   nil,
			res:   downlink,
		},
		{
			desc:  "get non-existent downlink",
			id:    wrongID,
			token: token,
			err:   createError(sdk.ErrFailedFetch, http.StatusNotFound),
			res:   sdk.Downlink{},
		},
		{
			desc:  "get downlink with empty token",
			id:    downlink.ID,
			token: emptyValue,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   sdk.Downlink{},
		},
		{
			desc:  "get downlink with invalid token",
			id:    downlink.ID,
			token: wrongValue,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   sdk.Downlink{},
		},
	}

	for _, tc := range cases {
		res, err := mainfluxSDK.GetDownlink(tc.id, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, res, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, res))
	}
}

func TestUpdateDownlink(t *testing.T) {
	ts := newDownlinksServer()
	defer ts.Close()
	mainfluxSDK := newDownlinksSDK(ts.URL)

	downlink := createTestDownlink(t, mainfluxSDK)
	updated := downlink
	updated.Name = "updated"

	cases := []struct {
		desc       string
		downlink   sdk.Downlink
		downlinkID string
		token      string
		err        error
	}{
		{
			desc:       "update existing downlink",
			downlink:   updated,
			downlinkID: downlink.ID,
			token:      token,
			err:        nil,
		},
		{
			desc:       "update non-existent downlink",
			downlink:   updated,
			downlinkID: wrongID,
			token:      token,
			err:        createError(sdk.ErrFailedUpdate, http.StatusNotFound),
		},
		{
			desc:       "update downlink with invalid request",
			downlink:   sdk.Downlink{Name: "downlink"},
			downlinkID: downlink.ID,
			token:      token,
			err:        createError(sdk.ErrFailedUpdate, http.StatusBadRequest),
		},
		{
			desc:       "update downlink with empty token",
			downlink:   updated,
			downlinkID: downlink.ID,
			token:      emptyValue,
			err:        createError(sdk.ErrFailedUpdate, http.StatusUnauthorized),
		},
		{
			desc:       "update downlink with invalid token",
			downlink:   updated,
			downlinkID: downlink.ID,
			token:      wrongValue,
			err:        createError(sdk.ErrFailedUpdate, http.StatusUnauthorized),
		},
	}

	for _, tc := range cases {
		err := mainfluxSDK.UpdateDownlink(tc.downlink, tc.downlinkID, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
	}
}

func TestDeleteDownlinks(t *testing.T) {
	ts := newDownlinksServer()
	defer ts.Close()
	mainfluxSDK := newDownlinksSDK(ts.URL)

	downlink := createTestDownlink(t, mainfluxSDK)

	cases := []struct {
		desc  string
		ids   []string
		token string
		err   error
	}{
		{
			desc:  "delete downlinks with empty token",
			ids:   []string{downlink.ID},
			token: emptyValue,
			err:   createError(sdk.ErrFailedRemoval, http.StatusUnauthorized),
		},
		{
			desc:  "delete downlinks with invalid token",
			ids:   []string{downlink.ID},
			token: wrongValue,
			err:   createError(sdk.ErrFailedRemoval, http.StatusUnauthorized),
		},
		{
			desc:  "delete non-existent downlinks",
			ids:   []string{wrongID},
			token: token,
			err:   createError(sdk.ErrFailedRemoval, http.StatusNotFound),
		},
		{
			desc:  "delete downlinks with empty list",
			ids:   []string{},
			token: token,
			err:   createError(sdk.ErrFailedRemoval, http.StatusBadRequest),
		},
		{
			desc:  "delete existing downlinks",
			ids:   []string{downlink.ID},
			token: token,
			err:   nil,
		},
	}

	for _, tc := range cases {
		err := mainfluxSDK.DeleteDownlinks(tc.ids, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
	}
}
