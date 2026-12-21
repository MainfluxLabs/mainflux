// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package sdk_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/MainfluxLabs/mainflux/audit"
	httpapi "github.com/MainfluxLabs/mainflux/audit/api/http"
	aumocks "github.com/MainfluxLabs/mainflux/audit/mocks"
	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/mocks"
	sdk "github.com/MainfluxLabs/mainflux/pkg/sdk/go"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"github.com/MainfluxLabs/mainflux/things"
	"github.com/opentracing/opentracing-go/mocktracer"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	eventOperation  = "thing.create"
	eventOccurredAt = 1700000000
)

func newAuditServer(repo audit.EventRepository) *httptest.Server {
	ths := mocks.NewThingsService(nil, nil, map[string]things.Group{token: {ID: groupID}})
	ac := mocks.NewAuthService("", usersList, orgsList)
	svc := audit.New(repo, ac, ths, uuid.NewMock())
	return httptest.NewServer(httpapi.MakeHandler(svc, ac, mocktracer.New(), logger.NewMock()))
}

func newAuditSDK(url string) sdk.SDK {
	return sdk.NewSDK(sdk.Config{
		AuditURL:        url,
		MsgContentType:  contentType,
		TLSVerification: false,
	})
}

func saveTestEvent(t *testing.T, repo audit.EventRepository) sdk.Event {
	event := audit.Event{
		ID:         fmt.Sprintf("%s%012d", uuid.Prefix, 1),
		OccurredAt: time.Unix(eventOccurredAt, 0).UTC(),
		Operation:  eventOperation,
		Actor:      domain.Identity{ID: user.ID, Email: user.Email},
		OrgID:      orgID,
		GroupID:    groupID,
		ActionData: map[string]any{"id": thingID},
	}

	err := repo.SaveEvent(context.Background(), event)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	return sdk.Event{
		ID:         event.ID,
		OccurredAt: event.OccurredAt,
		Operation:  event.Operation,
		Actor:      event.Actor,
		OrgID:      event.OrgID,
		GroupID:    event.GroupID,
		ActionData: event.ActionData,
	}
}

func TestListEvents(t *testing.T) {
	repo := aumocks.NewEventRepository()
	ts := newAuditServer(repo)
	defer ts.Close()
	mainfluxSDK := newAuditSDK(ts.URL)

	event := saveTestEvent(t, repo)

	cases := []struct {
		desc      string
		token     string
		limit     uint64
		operation string
		err       error
		res       []sdk.Event
	}{
		{
			desc:  "list events",
			token: platformOwnerEmail,
			limit: limit,
			err:   nil,
			res:   []sdk.Event{event},
		},
		{
			desc:  "list events with limit greater than max",
			token: platformOwnerEmail,
			limit: invalidLimit,
			err:   createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			res:   nil,
		},
		{
			desc:  "list events without platform admin role",
			token: token,
			limit: limit,
			err:   createError(sdk.ErrFailedFetch, http.StatusForbidden),
			res:   nil,
		},
		{
			desc:  "list events with empty token",
			token: emptyValue,
			limit: limit,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   nil,
		},
		{
			desc:  "list events with invalid token",
			token: wrongValue,
			limit: limit,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   nil,
		},
	}

	for _, tc := range cases {
		pm := sdk.PageMetadata{Offset: offset, Limit: tc.limit, Operation: tc.operation}
		page, err := mainfluxSDK.ListEvents(pm, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, page.Events, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, page.Events))
	}
}

func TestListEventsByOrg(t *testing.T) {
	repo := aumocks.NewEventRepository()
	ts := newAuditServer(repo)
	defer ts.Close()
	mainfluxSDK := newAuditSDK(ts.URL)

	event := saveTestEvent(t, repo)

	cases := []struct {
		desc  string
		orgID string
		token string
		limit uint64
		err   error
		res   []sdk.Event
	}{
		{
			desc:  "list events by org",
			orgID: orgID,
			token: token,
			limit: limit,
			err:   nil,
			res:   []sdk.Event{event},
		},
		{
			desc:  "list events by org with limit greater than max",
			orgID: orgID,
			token: token,
			limit: invalidLimit,
			err:   createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			res:   nil,
		},
		{
			desc:  "list events by org with empty token",
			orgID: orgID,
			token: emptyValue,
			limit: limit,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   nil,
		},
		{
			desc:  "list events by org with invalid token",
			orgID: orgID,
			token: wrongValue,
			limit: limit,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   nil,
		},
	}

	for _, tc := range cases {
		pm := sdk.PageMetadata{Offset: offset, Limit: tc.limit}
		page, err := mainfluxSDK.ListEventsByOrg(tc.orgID, pm, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, page.Events, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, page.Events))
	}
}

func TestListEventsByGroup(t *testing.T) {
	repo := aumocks.NewEventRepository()
	ts := newAuditServer(repo)
	defer ts.Close()
	mainfluxSDK := newAuditSDK(ts.URL)

	event := saveTestEvent(t, repo)

	cases := []struct {
		desc    string
		groupID string
		token   string
		limit   uint64
		err     error
		res     []sdk.Event
	}{
		{
			desc:    "list events by group",
			groupID: groupID,
			token:   token,
			limit:   limit,
			err:     nil,
			res:     []sdk.Event{event},
		},
		{
			desc:    "list events by group with limit greater than max",
			groupID: groupID,
			token:   token,
			limit:   invalidLimit,
			err:     createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			res:     nil,
		},
		{
			desc:    "list events by group with empty token",
			groupID: groupID,
			token:   emptyValue,
			limit:   limit,
			err:     createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:     nil,
		},
		{
			desc:    "list events by group with invalid token",
			groupID: groupID,
			token:   wrongValue,
			limit:   limit,
			err:     createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:     nil,
		},
	}

	for _, tc := range cases {
		pm := sdk.PageMetadata{Offset: offset, Limit: tc.limit}
		page, err := mainfluxSDK.ListEventsByGroup(tc.groupID, pm, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, page.Events, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, page.Events))
	}
}
