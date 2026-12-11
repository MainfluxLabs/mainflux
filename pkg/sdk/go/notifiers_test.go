// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package sdk_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MainfluxLabs/mainflux/consumers/notifiers"
	httpapi "github.com/MainfluxLabs/mainflux/consumers/notifiers/api/http"
	ntmocks "github.com/MainfluxLabs/mainflux/consumers/notifiers/mocks"
	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/mocks"
	sdk "github.com/MainfluxLabs/mainflux/pkg/sdk/go"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"github.com/MainfluxLabs/mainflux/things"
	"github.com/opentracing/opentracing-go/mocktracer"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	notifierName = "notifier"
	smtpContact  = "user@example.com"
	smppContact  = "+381610120120"
)

func newNotifiersServer() *httptest.Server {
	ths := mocks.NewThingsService(nil, nil, map[string]things.Group{token: {ID: groupID}})
	ac := mocks.NewAuthService("", usersList, nil)
	svc := notifiers.New(uuid.NewMock(), ntmocks.NewNotifier(), ntmocks.NewNotifierRepository(), ths)
	return httptest.NewServer(httpapi.MakeHandler(mocktracer.New(), svc, ac, logger.NewMock()))
}

func newSMTPNotifiersSDK(url string) sdk.SDK {
	return sdk.NewSDK(sdk.Config{
		SMTPNotifierURL: url,
		MsgContentType:  contentType,
		TLSVerification: false,
	})
}

func createTestSMTPNotifier(t *testing.T, mainfluxSDK sdk.SDK) sdk.Notifier {
	nf := sdk.Notifier{Name: notifierName, Contacts: []string{smtpContact}, Metadata: metadata}

	nfs, err := mainfluxSDK.CreateSMTPNotifiers([]sdk.Notifier{nf}, groupID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	return nfs[0]
}

func TestCreateSMTPNotifiers(t *testing.T) {
	ts := newNotifiersServer()
	defer ts.Close()
	mainfluxSDK := newSMTPNotifiersSDK(ts.URL)

	nfs := []sdk.Notifier{{Name: notifierName, Contacts: []string{smtpContact}, Metadata: metadata}}
	createdNotifiers := append([]sdk.Notifier{}, nfs...)
	for i := range createdNotifiers {
		createdNotifiers[i].ID = fmt.Sprintf("%s%012d", uuid.Prefix, i+1)
		createdNotifiers[i].GroupID = groupID
	}

	cases := []struct {
		desc      string
		notifiers []sdk.Notifier
		token     string
		err       error
		res       []sdk.Notifier
	}{
		{
			desc:      "create new SMTP notifiers",
			notifiers: nfs,
			token:     token,
			err:       nil,
			res:       createdNotifiers,
		},
		{
			desc:      "create SMTP notifiers with empty list",
			notifiers: []sdk.Notifier{},
			token:     token,
			err:       createError(sdk.ErrFailedCreation, http.StatusBadRequest),
			res:       []sdk.Notifier{},
		},
		{
			desc:      "create SMTP notifiers with invalid request",
			notifiers: []sdk.Notifier{{Name: notifierName}},
			token:     token,
			err:       createError(sdk.ErrFailedCreation, http.StatusBadRequest),
			res:       []sdk.Notifier{},
		},
		{
			desc:      "create SMTP notifiers with empty token",
			notifiers: nfs,
			token:     emptyValue,
			err:       createError(sdk.ErrFailedCreation, http.StatusUnauthorized),
			res:       []sdk.Notifier{},
		},
		{
			desc:      "create SMTP notifiers with invalid token",
			notifiers: nfs,
			token:     wrongValue,
			err:       createError(sdk.ErrFailedCreation, http.StatusUnauthorized),
			res:       []sdk.Notifier{},
		},
	}

	for _, tc := range cases {
		res, err := mainfluxSDK.CreateSMTPNotifiers(tc.notifiers, groupID, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, res, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, res))
	}
}

func TestListSMTPNotifiersByGroup(t *testing.T) {
	ts := newNotifiersServer()
	defer ts.Close()
	mainfluxSDK := newSMTPNotifiersSDK(ts.URL)

	notifier := createTestSMTPNotifier(t, mainfluxSDK)

	cases := []struct {
		desc    string
		groupID string
		token   string
		limit   uint64
		err     error
		res     []sdk.Notifier
	}{
		{
			desc:    "list SMTP notifiers by group",
			groupID: groupID,
			token:   token,
			limit:   limit,
			err:     nil,
			res:     []sdk.Notifier{notifier},
		},
		{
			desc:    "list SMTP notifiers by group with limit greater than max",
			groupID: groupID,
			token:   token,
			limit:   invalidLimit,
			err:     createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			res:     nil,
		},
		{
			desc:    "list SMTP notifiers by group with empty token",
			groupID: groupID,
			token:   emptyValue,
			limit:   limit,
			err:     createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:     nil,
		},
		{
			desc:    "list SMTP notifiers by group with invalid token",
			groupID: groupID,
			token:   wrongValue,
			limit:   limit,
			err:     createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:     nil,
		},
	}

	for _, tc := range cases {
		pm := sdk.PageMetadata{Offset: offset, Limit: tc.limit}
		page, err := mainfluxSDK.ListSMTPNotifiersByGroup(tc.groupID, pm, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, page.Notifiers, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, page.Notifiers))
	}
}

func TestSearchSMTPNotifiersByGroup(t *testing.T) {
	ts := newNotifiersServer()
	defer ts.Close()
	mainfluxSDK := newSMTPNotifiersSDK(ts.URL)

	notifier := createTestSMTPNotifier(t, mainfluxSDK)

	cases := []struct {
		desc    string
		groupID string
		token   string
		limit   uint64
		err     error
		res     []sdk.Notifier
	}{
		{
			desc:    "search SMTP notifiers by group",
			groupID: groupID,
			token:   token,
			limit:   limit,
			err:     nil,
			res:     []sdk.Notifier{notifier},
		},
		{
			desc:    "search SMTP notifiers by group with limit greater than max",
			groupID: groupID,
			token:   token,
			limit:   invalidLimit,
			err:     createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			res:     nil,
		},
		{
			desc:    "search SMTP notifiers by group with empty token",
			groupID: groupID,
			token:   emptyValue,
			limit:   limit,
			err:     createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:     nil,
		},
		{
			desc:    "search SMTP notifiers by group with invalid token",
			groupID: groupID,
			token:   wrongValue,
			limit:   limit,
			err:     createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:     nil,
		},
	}

	for _, tc := range cases {
		pm := sdk.PageMetadata{Offset: offset, Limit: tc.limit}
		page, err := mainfluxSDK.SearchSMTPNotifiersByGroup(tc.groupID, pm, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, page.Notifiers, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, page.Notifiers))
	}
}

func TestGetSMTPNotifier(t *testing.T) {
	ts := newNotifiersServer()
	defer ts.Close()
	mainfluxSDK := newSMTPNotifiersSDK(ts.URL)

	notifier := createTestSMTPNotifier(t, mainfluxSDK)

	cases := []struct {
		desc  string
		id    string
		token string
		err   error
		res   sdk.Notifier
	}{
		{
			desc:  "get existing SMTP notifier",
			id:    notifier.ID,
			token: token,
			err:   nil,
			res:   notifier,
		},
		{
			desc:  "get non-existent SMTP notifier",
			id:    wrongID,
			token: token,
			err:   createError(sdk.ErrFailedFetch, http.StatusNotFound),
			res:   sdk.Notifier{},
		},
		{
			desc:  "get SMTP notifier with empty token",
			id:    notifier.ID,
			token: emptyValue,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   sdk.Notifier{},
		},
		{
			desc:  "get SMTP notifier with invalid token",
			id:    notifier.ID,
			token: wrongValue,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   sdk.Notifier{},
		},
	}

	for _, tc := range cases {
		res, err := mainfluxSDK.GetSMTPNotifier(tc.id, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, res, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, res))
	}
}

func TestUpdateSMTPNotifier(t *testing.T) {
	ts := newNotifiersServer()
	defer ts.Close()
	mainfluxSDK := newSMTPNotifiersSDK(ts.URL)

	notifier := createTestSMTPNotifier(t, mainfluxSDK)
	updated := notifier
	updated.Name = "updated"

	cases := []struct {
		desc       string
		notifier   sdk.Notifier
		notifierID string
		token      string
		err        error
	}{
		{
			desc:       "update existing SMTP notifier",
			notifier:   updated,
			notifierID: notifier.ID,
			token:      token,
			err:        nil,
		},
		{
			desc:       "update non-existent SMTP notifier",
			notifier:   updated,
			notifierID: wrongID,
			token:      token,
			err:        createError(sdk.ErrFailedUpdate, http.StatusNotFound),
		},
		{
			desc:       "update SMTP notifier with invalid request",
			notifier:   sdk.Notifier{Name: notifierName},
			notifierID: notifier.ID,
			token:      token,
			err:        createError(sdk.ErrFailedUpdate, http.StatusBadRequest),
		},
		{
			desc:       "update SMTP notifier with empty token",
			notifier:   updated,
			notifierID: notifier.ID,
			token:      emptyValue,
			err:        createError(sdk.ErrFailedUpdate, http.StatusUnauthorized),
		},
		{
			desc:       "update SMTP notifier with invalid token",
			notifier:   updated,
			notifierID: notifier.ID,
			token:      wrongValue,
			err:        createError(sdk.ErrFailedUpdate, http.StatusUnauthorized),
		},
	}

	for _, tc := range cases {
		err := mainfluxSDK.UpdateSMTPNotifier(tc.notifier, tc.notifierID, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
	}
}

func TestDeleteSMTPNotifiers(t *testing.T) {
	ts := newNotifiersServer()
	defer ts.Close()
	mainfluxSDK := newSMTPNotifiersSDK(ts.URL)

	notifier := createTestSMTPNotifier(t, mainfluxSDK)

	cases := []struct {
		desc  string
		ids   []string
		token string
		err   error
	}{
		{
			desc:  "delete SMTP notifiers with empty token",
			ids:   []string{notifier.ID},
			token: emptyValue,
			err:   createError(sdk.ErrFailedRemoval, http.StatusUnauthorized),
		},
		{
			desc:  "delete SMTP notifiers with invalid token",
			ids:   []string{notifier.ID},
			token: wrongValue,
			err:   createError(sdk.ErrFailedRemoval, http.StatusUnauthorized),
		},
		{
			desc:  "delete non-existent SMTP notifiers",
			ids:   []string{wrongID},
			token: token,
			err:   createError(sdk.ErrFailedRemoval, http.StatusNotFound),
		},
		{
			desc:  "delete SMTP notifiers with empty list",
			ids:   []string{},
			token: token,
			err:   createError(sdk.ErrFailedRemoval, http.StatusBadRequest),
		},
		{
			desc:  "delete existing SMTP notifiers",
			ids:   []string{notifier.ID},
			token: token,
			err:   nil,
		},
	}

	for _, tc := range cases {
		err := mainfluxSDK.DeleteSMTPNotifiers(tc.ids, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
	}
}

func newSMPPNotifiersSDK(url string) sdk.SDK {
	return sdk.NewSDK(sdk.Config{
		SMPPNotifierURL: url,
		MsgContentType:  contentType,
		TLSVerification: false,
	})
}

func createTestSMPPNotifier(t *testing.T, mainfluxSDK sdk.SDK) sdk.Notifier {
	nf := sdk.Notifier{Name: notifierName, Contacts: []string{smppContact}, Metadata: metadata}

	nfs, err := mainfluxSDK.CreateSMPPNotifiers([]sdk.Notifier{nf}, groupID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	return nfs[0]
}

func TestCreateSMPPNotifiers(t *testing.T) {
	ts := newNotifiersServer()
	defer ts.Close()
	mainfluxSDK := newSMPPNotifiersSDK(ts.URL)

	nfs := []sdk.Notifier{{Name: notifierName, Contacts: []string{smppContact}, Metadata: metadata}}
	createdNotifiers := append([]sdk.Notifier{}, nfs...)
	for i := range createdNotifiers {
		createdNotifiers[i].ID = fmt.Sprintf("%s%012d", uuid.Prefix, i+1)
		createdNotifiers[i].GroupID = groupID
	}

	cases := []struct {
		desc      string
		notifiers []sdk.Notifier
		token     string
		err       error
		res       []sdk.Notifier
	}{
		{
			desc:      "create new SMPP notifiers",
			notifiers: nfs,
			token:     token,
			err:       nil,
			res:       createdNotifiers,
		},
		{
			desc:      "create SMPP notifiers with empty list",
			notifiers: []sdk.Notifier{},
			token:     token,
			err:       createError(sdk.ErrFailedCreation, http.StatusBadRequest),
			res:       []sdk.Notifier{},
		},
		{
			desc:      "create SMPP notifiers with invalid request",
			notifiers: []sdk.Notifier{{Name: notifierName}},
			token:     token,
			err:       createError(sdk.ErrFailedCreation, http.StatusBadRequest),
			res:       []sdk.Notifier{},
		},
		{
			desc:      "create SMPP notifiers with empty token",
			notifiers: nfs,
			token:     emptyValue,
			err:       createError(sdk.ErrFailedCreation, http.StatusUnauthorized),
			res:       []sdk.Notifier{},
		},
		{
			desc:      "create SMPP notifiers with invalid token",
			notifiers: nfs,
			token:     wrongValue,
			err:       createError(sdk.ErrFailedCreation, http.StatusUnauthorized),
			res:       []sdk.Notifier{},
		},
	}

	for _, tc := range cases {
		res, err := mainfluxSDK.CreateSMPPNotifiers(tc.notifiers, groupID, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, res, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, res))
	}
}

func TestListSMPPNotifiersByGroup(t *testing.T) {
	ts := newNotifiersServer()
	defer ts.Close()
	mainfluxSDK := newSMPPNotifiersSDK(ts.URL)

	notifier := createTestSMPPNotifier(t, mainfluxSDK)

	cases := []struct {
		desc    string
		groupID string
		token   string
		limit   uint64
		err     error
		res     []sdk.Notifier
	}{
		{
			desc:    "list SMPP notifiers by group",
			groupID: groupID,
			token:   token,
			limit:   limit,
			err:     nil,
			res:     []sdk.Notifier{notifier},
		},
		{
			desc:    "list SMPP notifiers by group with limit greater than max",
			groupID: groupID,
			token:   token,
			limit:   invalidLimit,
			err:     createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			res:     nil,
		},
		{
			desc:    "list SMPP notifiers by group with empty token",
			groupID: groupID,
			token:   emptyValue,
			limit:   limit,
			err:     createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:     nil,
		},
		{
			desc:    "list SMPP notifiers by group with invalid token",
			groupID: groupID,
			token:   wrongValue,
			limit:   limit,
			err:     createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:     nil,
		},
	}

	for _, tc := range cases {
		pm := sdk.PageMetadata{Offset: offset, Limit: tc.limit}
		page, err := mainfluxSDK.ListSMPPNotifiersByGroup(tc.groupID, pm, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, page.Notifiers, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, page.Notifiers))
	}
}

func TestSearchSMPPNotifiersByGroup(t *testing.T) {
	ts := newNotifiersServer()
	defer ts.Close()
	mainfluxSDK := newSMPPNotifiersSDK(ts.URL)

	notifier := createTestSMPPNotifier(t, mainfluxSDK)

	cases := []struct {
		desc    string
		groupID string
		token   string
		limit   uint64
		err     error
		res     []sdk.Notifier
	}{
		{
			desc:    "search SMPP notifiers by group",
			groupID: groupID,
			token:   token,
			limit:   limit,
			err:     nil,
			res:     []sdk.Notifier{notifier},
		},
		{
			desc:    "search SMPP notifiers by group with limit greater than max",
			groupID: groupID,
			token:   token,
			limit:   invalidLimit,
			err:     createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			res:     nil,
		},
		{
			desc:    "search SMPP notifiers by group with empty token",
			groupID: groupID,
			token:   emptyValue,
			limit:   limit,
			err:     createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:     nil,
		},
		{
			desc:    "search SMPP notifiers by group with invalid token",
			groupID: groupID,
			token:   wrongValue,
			limit:   limit,
			err:     createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:     nil,
		},
	}

	for _, tc := range cases {
		pm := sdk.PageMetadata{Offset: offset, Limit: tc.limit}
		page, err := mainfluxSDK.SearchSMPPNotifiersByGroup(tc.groupID, pm, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, page.Notifiers, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, page.Notifiers))
	}
}

func TestGetSMPPNotifier(t *testing.T) {
	ts := newNotifiersServer()
	defer ts.Close()
	mainfluxSDK := newSMPPNotifiersSDK(ts.URL)

	notifier := createTestSMPPNotifier(t, mainfluxSDK)

	cases := []struct {
		desc  string
		id    string
		token string
		err   error
		res   sdk.Notifier
	}{
		{
			desc:  "get existing SMPP notifier",
			id:    notifier.ID,
			token: token,
			err:   nil,
			res:   notifier,
		},
		{
			desc:  "get non-existent SMPP notifier",
			id:    wrongID,
			token: token,
			err:   createError(sdk.ErrFailedFetch, http.StatusNotFound),
			res:   sdk.Notifier{},
		},
		{
			desc:  "get SMPP notifier with empty token",
			id:    notifier.ID,
			token: emptyValue,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   sdk.Notifier{},
		},
		{
			desc:  "get SMPP notifier with invalid token",
			id:    notifier.ID,
			token: wrongValue,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   sdk.Notifier{},
		},
	}

	for _, tc := range cases {
		res, err := mainfluxSDK.GetSMPPNotifier(tc.id, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, res, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, res))
	}
}

func TestUpdateSMPPNotifier(t *testing.T) {
	ts := newNotifiersServer()
	defer ts.Close()
	mainfluxSDK := newSMPPNotifiersSDK(ts.URL)

	notifier := createTestSMPPNotifier(t, mainfluxSDK)
	updated := notifier
	updated.Name = "updated"

	cases := []struct {
		desc       string
		notifier   sdk.Notifier
		notifierID string
		token      string
		err        error
	}{
		{
			desc:       "update existing SMPP notifier",
			notifier:   updated,
			notifierID: notifier.ID,
			token:      token,
			err:        nil,
		},
		{
			desc:       "update non-existent SMPP notifier",
			notifier:   updated,
			notifierID: wrongID,
			token:      token,
			err:        createError(sdk.ErrFailedUpdate, http.StatusNotFound),
		},
		{
			desc:       "update SMPP notifier with invalid request",
			notifier:   sdk.Notifier{Name: notifierName},
			notifierID: notifier.ID,
			token:      token,
			err:        createError(sdk.ErrFailedUpdate, http.StatusBadRequest),
		},
		{
			desc:       "update SMPP notifier with empty token",
			notifier:   updated,
			notifierID: notifier.ID,
			token:      emptyValue,
			err:        createError(sdk.ErrFailedUpdate, http.StatusUnauthorized),
		},
		{
			desc:       "update SMPP notifier with invalid token",
			notifier:   updated,
			notifierID: notifier.ID,
			token:      wrongValue,
			err:        createError(sdk.ErrFailedUpdate, http.StatusUnauthorized),
		},
	}

	for _, tc := range cases {
		err := mainfluxSDK.UpdateSMPPNotifier(tc.notifier, tc.notifierID, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
	}
}

func TestDeleteSMPPNotifiers(t *testing.T) {
	ts := newNotifiersServer()
	defer ts.Close()
	mainfluxSDK := newSMPPNotifiersSDK(ts.URL)

	notifier := createTestSMPPNotifier(t, mainfluxSDK)

	cases := []struct {
		desc  string
		ids   []string
		token string
		err   error
	}{
		{
			desc:  "delete SMPP notifiers with empty token",
			ids:   []string{notifier.ID},
			token: emptyValue,
			err:   createError(sdk.ErrFailedRemoval, http.StatusUnauthorized),
		},
		{
			desc:  "delete SMPP notifiers with invalid token",
			ids:   []string{notifier.ID},
			token: wrongValue,
			err:   createError(sdk.ErrFailedRemoval, http.StatusUnauthorized),
		},
		{
			desc:  "delete non-existent SMPP notifiers",
			ids:   []string{wrongID},
			token: token,
			err:   createError(sdk.ErrFailedRemoval, http.StatusNotFound),
		},
		{
			desc:  "delete SMPP notifiers with empty list",
			ids:   []string{},
			token: token,
			err:   createError(sdk.ErrFailedRemoval, http.StatusBadRequest),
		},
		{
			desc:  "delete existing SMPP notifiers",
			ids:   []string{notifier.ID},
			token: token,
			err:   nil,
		},
	}

	for _, tc := range cases {
		err := mainfluxSDK.DeleteSMPPNotifiers(tc.ids, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
	}
}
