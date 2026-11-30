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
)

func newDownlinksServer() *httptest.Server {
	ths := mocks.NewThingsServiceClient(
		nil,
		map[string]things.Thing{
			token:   {ID: thingID, GroupID: groupID},
			thingID: {ID: thingID, GroupID: groupID},
		},
		map[string]things.Group{token: {ID: groupID}},
	)
	ac := mocks.NewAuthService("", usersList, nil)
	svc := downlinks.New(ths, ac, mocks.NewPublisher(), dlmocks.NewDownlinkRepository(), uuid.NewMock(), logger.NewMock())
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

	downlinks := []sdk.Downlink{{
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
	createdDownlinks := append([]sdk.Downlink{}, downlinks...)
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
			downlinks: downlinks,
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
			downlinks: downlinks,
			token:     emptyValue,
			err:       createError(sdk.ErrFailedCreation, http.StatusUnauthorized),
			res:       []sdk.Downlink{},
		},
		{
			desc:      "create downlinks with invalid token",
			downlinks: downlinks,
			token:     wrongValue,
			err:       createError(sdk.ErrFailedCreation, http.StatusUnauthorized),
			res:       []sdk.Downlink{},
		},
	}

	for _, tc := range cases {
		res, err := mainfluxSDK.CreateDownlinks(tc.downlinks, thingID, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, res, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, res))
	}
}
