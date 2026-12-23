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

	"github.com/MainfluxLabs/mainflux/auth"
	authapi "github.com/MainfluxLabs/mainflux/auth/api/http"
	"github.com/MainfluxLabs/mainflux/auth/jwt"
	authmocks "github.com/MainfluxLabs/mainflux/auth/mocks"
	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/mocks"
	sdk "github.com/MainfluxLabs/mainflux/pkg/sdk/go"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"github.com/MainfluxLabs/mainflux/users"
	"github.com/opentracing/opentracing-go/mocktracer"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	authSecret         = "secret"
	loginDuration      = 30 * time.Minute
	maxSessionDuration = 168 * time.Hour
	orgName            = "test_org"
)

func newAuthService() auth.Service {
	membsRepo := authmocks.NewOrgMembershipsRepository()
	orgsRepo := authmocks.NewOrgRepository(membsRepo)
	usersByIDs := map[string]users.User{user.ID: user, otherUser.ID: otherUser}
	usersByEmails := map[string]users.User{user.Email: user, otherUser.Email: otherUser}
	uc := authmocks.NewUsersService(usersByIDs, usersByEmails)
	tc := mocks.NewThingsService(nil, nil, nil)

	keysRepo := authmocks.NewKeyRepository()
	sessionsRepo := authmocks.NewSessionRepository()
	rolesRepo := authmocks.NewRolesRepository()
	invitesRepo := authmocks.NewInvitesRepository()
	emailer := authmocks.NewEmailer()
	tokenizer := jwt.New(authSecret)

	return auth.New(orgsRepo, tc, uc, keysRepo, sessionsRepo, rolesRepo, membsRepo, invitesRepo,
		emailer, nil, uuid.NewMock(), tokenizer, loginDuration, maxSessionDuration, inviteDuration)
}

func newAuthHTTPServer(svc auth.Service) *httptest.Server {
	ac := mocks.NewAuthService("", nil, nil)
	mux := authapi.MakeHandler(svc, ac, mocktracer.New(), logger.NewMock())
	return httptest.NewServer(mux)
}

func newAuthSDK(url string) sdk.SDK {
	return sdk.NewSDK(sdk.Config{
		AuthURL:         url,
		MsgContentType:  contentType,
		TLSVerification: false,
	})
}

func issueLoginKey(t *testing.T, svc auth.Service, u users.User) string {
	key := auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: u.ID, Subject: u.Email}
	_, secret, err := svc.Issue(context.Background(), "", key)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	return secret
}

func createTestOrg(t *testing.T, mainfluxSDK sdk.SDK, token string) sdk.Org {
	id, err := mainfluxSDK.CreateOrg(sdk.Org{Name: orgName}, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	o, err := mainfluxSDK.GetOrg(id, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	return o
}

func TestSearchOrgs(t *testing.T) {
	svc := newAuthService()
	ts := newAuthHTTPServer(svc)
	defer ts.Close()
	mainfluxSDK := newAuthSDK(ts.URL)

	userToken := issueLoginKey(t, svc, user)
	o := createTestOrg(t, mainfluxSDK, userToken)

	cases := []struct {
		desc  string
		pm    sdk.PageMetadata
		token string
		err   error
		res   []sdk.Org
	}{
		{
			desc:  "search orgs by name",
			pm:    sdk.PageMetadata{Offset: offset, Limit: limit, Name: orgName},
			token: userToken,
			err:   nil,
			res:   []sdk.Org{o},
		},
		{
			desc:  "search orgs by non-existent name",
			pm:    sdk.PageMetadata{Offset: offset, Limit: limit, Name: wrongValue},
			token: userToken,
			err:   nil,
			res:   []sdk.Org{},
		},
		{
			desc:  "search orgs with limit greater than max",
			pm:    sdk.PageMetadata{Offset: offset, Limit: invalidLimit},
			token: userToken,
			err:   createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			res:   nil,
		},
		{
			desc:  "search orgs with empty token",
			pm:    sdk.PageMetadata{Offset: offset, Limit: limit},
			token: emptyValue,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   nil,
		},
		{
			desc:  "search orgs with invalid token",
			pm:    sdk.PageMetadata{Offset: offset, Limit: limit},
			token: wrongValue,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   nil,
		},
	}

	for _, tc := range cases {
		page, err := mainfluxSDK.SearchOrgs(tc.pm, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, page.Orgs, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, page.Orgs))
	}
}

func TestDeleteOrgs(t *testing.T) {
	svc := newAuthService()
	ts := newAuthHTTPServer(svc)
	defer ts.Close()
	mainfluxSDK := newAuthSDK(ts.URL)

	userToken := issueLoginKey(t, svc, user)
	o := createTestOrg(t, mainfluxSDK, userToken)

	cases := []struct {
		desc  string
		ids   []string
		token string
		err   error
	}{
		{
			desc:  "delete orgs with empty token",
			ids:   []string{o.ID},
			token: emptyValue,
			err:   createError(sdk.ErrFailedRemoval, http.StatusUnauthorized),
		},
		{
			desc:  "delete orgs with invalid token",
			ids:   []string{o.ID},
			token: wrongValue,
			err:   createError(sdk.ErrFailedRemoval, http.StatusUnauthorized),
		},
		{
			desc:  "delete non-existent orgs",
			ids:   []string{wrongID},
			token: userToken,
			err:   createError(sdk.ErrFailedRemoval, http.StatusNotFound),
		},
		{
			desc:  "delete orgs with empty list",
			ids:   []string{},
			token: userToken,
			err:   createError(sdk.ErrFailedRemoval, http.StatusBadRequest),
		},
		{
			desc:  "delete existing orgs",
			ids:   []string{o.ID},
			token: userToken,
			err:   nil,
		},
	}

	for _, tc := range cases {
		err := mainfluxSDK.DeleteOrgs(tc.ids, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
	}
}

func TestListAPIKeys(t *testing.T) {
	svc := newAuthService()
	ts := newAuthHTTPServer(svc)
	defer ts.Close()
	mainfluxSDK := newAuthSDK(ts.URL)

	userToken := issueLoginKey(t, svc, user)
	key, err := mainfluxSDK.Issue(time.Hour, userToken)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	cases := []struct {
		desc  string
		token string
		limit uint64
		err   error
		res   []string
	}{
		{
			desc:  "list API keys",
			token: userToken,
			limit: limit,
			err:   nil,
			res:   []string{key.ID},
		},
		{
			desc:  "list API keys with limit greater than max",
			token: userToken,
			limit: invalidLimit,
			err:   createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			res:   []string{},
		},
		{
			desc:  "list API keys with empty token",
			token: emptyValue,
			limit: limit,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   []string{},
		},
		{
			desc:  "list API keys with invalid token",
			token: wrongValue,
			limit: limit,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   []string{},
		},
	}

	for _, tc := range cases {
		pm := sdk.PageMetadata{Offset: offset, Limit: tc.limit}
		page, err := mainfluxSDK.ListAPIKeys(pm, tc.token)
		ids := []string{}
		for _, k := range page.Keys {
			ids = append(ids, k.ID)
		}
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, ids, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, ids))
	}
}

func TestListInvitesByOrg(t *testing.T) {
	svc := newAuthService()
	ts := newAuthHTTPServer(svc)
	defer ts.Close()
	mainfluxSDK := newAuthSDK(ts.URL)

	userToken := issueLoginKey(t, svc, user)
	o := createTestOrg(t, mainfluxSDK, userToken)

	oi := auth.OrgInvite{OrgID: o.ID, InviteeEmail: otherUser.Email, InviteeRole: auth.Viewer}
	created, err := svc.CreateOrgInvite(context.Background(), userToken, oi, "/view-invite")
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	inv, err := mainfluxSDK.GetInvite(created.ID, userToken)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	cases := []struct {
		desc  string
		orgID string
		token string
		limit uint64
		err   error
		res   []sdk.Invite
	}{
		{
			desc:  "list invites by org",
			orgID: o.ID,
			token: userToken,
			limit: limit,
			err:   nil,
			res:   []sdk.Invite{inv},
		},
		{
			desc:  "list invites by org with limit greater than max",
			orgID: o.ID,
			token: userToken,
			limit: invalidLimit,
			err:   createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			res:   nil,
		},
		{
			desc:  "list invites by org with empty token",
			orgID: o.ID,
			token: emptyValue,
			limit: limit,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   nil,
		},
		{
			desc:  "list invites by org with invalid token",
			orgID: o.ID,
			token: wrongValue,
			limit: limit,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   nil,
		},
	}

	for _, tc := range cases {
		pm := sdk.PageMetadata{Offset: offset, Limit: tc.limit}
		page, err := mainfluxSDK.ListInvitesByOrg(tc.orgID, pm, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, page.Invites, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, page.Invites))
	}
}

func TestLogout(t *testing.T) {
	svc := newAuthService()
	ts := newAuthHTTPServer(svc)
	defer ts.Close()
	mainfluxSDK := newAuthSDK(ts.URL)

	userToken := issueLoginKey(t, svc, user)

	cases := []struct {
		desc  string
		token string
		err   error
	}{
		{
			desc:  "logout with empty token",
			token: emptyValue,
			err:   createError(sdk.ErrFailedRemoval, http.StatusUnauthorized),
		},
		{
			desc:  "logout with invalid token",
			token: wrongValue,
			err:   createError(sdk.ErrFailedRemoval, http.StatusUnauthorized),
		},
		{
			desc:  "logout",
			token: userToken,
			err:   nil,
		},
		{
			desc:  "logout with terminated session",
			token: userToken,
			err:   createError(sdk.ErrFailedRemoval, http.StatusUnauthorized),
		},
	}

	for _, tc := range cases {
		err := mainfluxSDK.Logout(tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
	}
}

func TestLogoutAll(t *testing.T) {
	svc := newAuthService()
	ts := newAuthHTTPServer(svc)
	defer ts.Close()
	mainfluxSDK := newAuthSDK(ts.URL)

	userToken := issueLoginKey(t, svc, user)
	otherSessionToken := issueLoginKey(t, svc, user)

	cases := []struct {
		desc  string
		token string
		err   error
	}{
		{
			desc:  "logout all with empty token",
			token: emptyValue,
			err:   createError(sdk.ErrFailedRemoval, http.StatusUnauthorized),
		},
		{
			desc:  "logout all with invalid token",
			token: wrongValue,
			err:   createError(sdk.ErrFailedRemoval, http.StatusUnauthorized),
		},
		{
			desc:  "logout all",
			token: userToken,
			err:   nil,
		},
		{
			desc:  "logout all with terminated session",
			token: otherSessionToken,
			err:   createError(sdk.ErrFailedRemoval, http.StatusUnauthorized),
		},
	}

	for _, tc := range cases {
		err := mainfluxSDK.LogoutAll(tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
	}
}
