// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package sdk_test

import (
	"fmt"
	"net/http"
	"testing"

	sdk "github.com/MainfluxLabs/mainflux/pkg/sdk/go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const inviteeEmail = "invitee@example.com"

func createTestPlatformInvite(t *testing.T, mainfluxSDK sdk.SDK, token string) sdk.PlatformInvite {
	pi := sdk.PlatformInvite{InviteeEmail: inviteeEmail}
	id, err := mainfluxSDK.CreatePlatformInvite(pi, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	pi, err = mainfluxSDK.GetPlatformInvite(id)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	return pi
}

func TestCreatePlatformInvite(t *testing.T) {
	svc := newUserService()
	ts := newUserServer(svc)
	defer ts.Close()
	mainfluxSDK := newUsersSDK(ts.URL)

	ownerToken := login(t, svc, platformOwner)

	cases := []struct {
		desc   string
		invite sdk.PlatformInvite
		token  string
		err    error
	}{
		{
			desc:   "create platform invite",
			invite: sdk.PlatformInvite{InviteeEmail: inviteeEmail},
			token:  ownerToken,
			err:    nil,
		},
		{
			desc:   "create platform invite for registered user",
			invite: sdk.PlatformInvite{InviteeEmail: user.Email},
			token:  ownerToken,
			err:    createError(sdk.ErrFailedCreation, http.StatusConflict),
		},
		{
			desc:   "create platform invite without email",
			invite: sdk.PlatformInvite{},
			token:  ownerToken,
			err:    createError(sdk.ErrFailedCreation, http.StatusBadRequest),
		},
		{
			desc:   "create platform invite with empty token",
			invite: sdk.PlatformInvite{InviteeEmail: inviteeEmail},
			token:  emptyValue,
			err:    createError(sdk.ErrFailedCreation, http.StatusUnauthorized),
		},
		{
			desc:   "create platform invite with invalid token",
			invite: sdk.PlatformInvite{InviteeEmail: inviteeEmail},
			token:  wrongValue,
			err:    createError(sdk.ErrFailedCreation, http.StatusUnauthorized),
		},
	}

	for _, tc := range cases {
		id, err := mainfluxSDK.CreatePlatformInvite(tc.invite, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		if tc.err == nil {
			assert.NotEmpty(t, id, fmt.Sprintf("%s: expected non-empty invite ID", tc.desc))
		}
	}
}

func TestGetPlatformInvite(t *testing.T) {
	svc := newUserService()
	ts := newUserServer(svc)
	defer ts.Close()
	mainfluxSDK := newUsersSDK(ts.URL)

	ownerToken := login(t, svc, platformOwner)
	pi := createTestPlatformInvite(t, mainfluxSDK, ownerToken)

	cases := []struct {
		desc string
		id   string
		err  error
		res  sdk.PlatformInvite
	}{
		{
			desc: "get existing platform invite",
			id:   pi.ID,
			err:  nil,
			res:  pi,
		},
		{
			desc: "get non-existent platform invite",
			id:   wrongID,
			err:  createError(sdk.ErrFailedFetch, http.StatusNotFound),
			res:  sdk.PlatformInvite{},
		},
	}

	for _, tc := range cases {
		res, err := mainfluxSDK.GetPlatformInvite(tc.id)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, res, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, res))
	}
}

func TestListPlatformInvites(t *testing.T) {
	svc := newUserService()
	ts := newUserServer(svc)
	defer ts.Close()
	mainfluxSDK := newUsersSDK(ts.URL)

	ownerToken := login(t, svc, platformOwner)
	pi := createTestPlatformInvite(t, mainfluxSDK, ownerToken)

	cases := []struct {
		desc  string
		token string
		limit uint64
		err   error
		res   []sdk.PlatformInvite
	}{
		{
			desc:  "list platform invites",
			token: ownerToken,
			limit: limit,
			err:   nil,
			res:   []sdk.PlatformInvite{pi},
		},
		{
			desc:  "list platform invites with limit greater than max",
			token: ownerToken,
			limit: invalidLimit,
			err:   createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			res:   nil,
		},
		{
			desc:  "list platform invites with empty token",
			token: emptyValue,
			limit: limit,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   nil,
		},
		{
			desc:  "list platform invites with invalid token",
			token: wrongValue,
			limit: limit,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   nil,
		},
	}

	for _, tc := range cases {
		pm := sdk.PageMetadata{Offset: offset, Limit: tc.limit}
		page, err := mainfluxSDK.ListPlatformInvites(pm, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, page.Invites, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, page.Invites))
	}
}

func TestRevokePlatformInvite(t *testing.T) {
	svc := newUserService()
	ts := newUserServer(svc)
	defer ts.Close()
	mainfluxSDK := newUsersSDK(ts.URL)

	ownerToken := login(t, svc, platformOwner)
	pi := createTestPlatformInvite(t, mainfluxSDK, ownerToken)

	cases := []struct {
		desc  string
		id    string
		token string
		err   error
	}{
		{
			desc:  "revoke non-existent platform invite",
			id:    wrongID,
			token: ownerToken,
			err:   createError(sdk.ErrFailedRemoval, http.StatusNotFound),
		},
		{
			desc:  "revoke platform invite with empty token",
			id:    pi.ID,
			token: emptyValue,
			err:   createError(sdk.ErrFailedRemoval, http.StatusUnauthorized),
		},
		{
			desc:  "revoke platform invite with invalid token",
			id:    pi.ID,
			token: wrongValue,
			err:   createError(sdk.ErrFailedRemoval, http.StatusUnauthorized),
		},
		{
			desc:  "revoke existing platform invite",
			id:    pi.ID,
			token: ownerToken,
			err:   nil,
		},
	}

	for _, tc := range cases {
		err := mainfluxSDK.RevokePlatformInvite(tc.id, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
	}
}

func TestRegisterByInvite(t *testing.T) {
	svc := newUserService()
	ts := newUserServer(svc)
	defer ts.Close()
	mainfluxSDK := newUsersSDK(ts.URL)

	ownerToken := login(t, svc, platformOwner)
	pi := createTestPlatformInvite(t, mainfluxSDK, ownerToken)

	cases := []struct {
		desc     string
		user     sdk.User
		inviteID string
		err      error
	}{
		{
			desc:     "register by non-existent invite",
			user:     sdk.User{Email: inviteeEmail, Password: validPass},
			inviteID: wrongID,
			err:      createError(sdk.ErrFailedCreation, http.StatusForbidden),
		},
		{
			desc:     "register by invite without password",
			user:     sdk.User{Email: inviteeEmail},
			inviteID: pi.ID,
			err:      createError(sdk.ErrFailedCreation, http.StatusBadRequest),
		},
		{
			desc:     "register by invite",
			user:     sdk.User{Email: inviteeEmail, Password: validPass},
			inviteID: pi.ID,
			err:      nil,
		},
	}

	for _, tc := range cases {
		id, err := mainfluxSDK.RegisterByInvite(tc.user, tc.inviteID)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		if tc.err == nil {
			assert.NotEmpty(t, id, fmt.Sprintf("%s: expected non-empty user ID", tc.desc))
		}
	}
}
