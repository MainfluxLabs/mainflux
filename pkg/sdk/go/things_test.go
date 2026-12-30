// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package sdk_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MainfluxLabs/mainflux/auth"
	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/mocks"
	sdk "github.com/MainfluxLabs/mainflux/pkg/sdk/go"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"github.com/MainfluxLabs/mainflux/things"
	httpapi "github.com/MainfluxLabs/mainflux/things/api/http"
	thmocks "github.com/MainfluxLabs/mainflux/things/mocks"
	"github.com/opentracing/opentracing-go/mocktracer"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	contentType        = "application/senml+json"
	email              = "user@example.com"
	platformOwnerEmail = "admin@example.com"
	otherEmail         = "other_user@example.com"
	token              = email
	wrongValue         = "wrong_value"
	orgID              = "374106f7-030e-4881-8ab0-151195c29f92"
	thingKey           = "1d7c83ea-f47c-4326-820b-55d5d4930b62"
	wrongID            = "999"
	badKey             = "999"
	emptyValue         = ""
	thingTypeDevice    = "device"
	thingTypeSensor    = "sensor"
)

var (
	metadata  = map[string]any{"meta": "data"}
	metadata2 = map[string]any{"meta": "data2"}
	th1       = sdk.Thing{GroupID: groupID, ID: "fe6b4e92-cc98-425e-b0aa-000000000001", Name: "test1", Type: thingTypeDevice, Key: thingKey, Metadata: metadata}
	th2       = sdk.Thing{GroupID: groupID, ID: "fe6b4e92-cc98-425e-b0aa-000000000002", Name: "test2", Type: thingTypeSensor, Metadata: metadata}
	profile   = sdk.Profile{ID: "fe6b4e92-cc98-425e-b0aa-000000000003", Name: "test1"}
	group     = sdk.Group{OrgID: orgID, Name: "test_group", Metadata: metadata}
	orgs      = []auth.Org{{ID: orgID, OwnerID: user.ID}}
)

func newThingsService() things.Service {
	auth := mocks.NewAuthService("", usersList, orgs)
	thingsRepo := thmocks.NewThingRepository()
	profilesRepo := thmocks.NewProfileRepository(thingsRepo)
	groupMembershipsRepo := thmocks.NewGroupMembershipsRepository()
	groupsRepo := thmocks.NewGroupRepository(groupMembershipsRepo)
	profileCache := thmocks.NewProfileCache()
	thingCache := thmocks.NewThingCache()
	groupCache := thmocks.NewGroupCache()
	idProvider := uuid.NewMock()
	emailerMock := thmocks.NewEmailer()

	return things.New(auth, nil, thingsRepo, profilesRepo, groupsRepo, groupMembershipsRepo, profileCache, thingCache, groupCache, idProvider, emailerMock)
}

func newThingsServer(svc things.Service) *httptest.Server {
	logger := logger.NewMock()
	mux := httpapi.MakeHandler(svc, mocks.NewAuthService("", usersList, orgs), mocktracer.New(), logger)
	return httptest.NewServer(mux)
}

func newAuthServer(svc things.Service) *httptest.Server {
	logger := logger.NewMock()
	mux := httpapi.MakeHandler(svc, mocks.NewAuthService("", usersList, orgs), mocktracer.New(), logger)
	return httptest.NewServer(mux)
}

func TestCreateThing(t *testing.T) {
	svc := newThingsService()
	ts := newThingsServer(svc)
	defer ts.Close()

	sdkConf := sdk.Config{
		ThingsURL:       ts.URL,
		MsgContentType:  contentType,
		TLSVerification: false,
	}

	mainfluxSDK := sdk.NewSDK(sdkConf)

	grID, err := mainfluxSDK.CreateGroup(group, orgID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	prID, err := mainfluxSDK.CreateProfile(profile, grID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	th1.ProfileID = prID

	cases := []struct {
		desc     string
		thing    sdk.Thing
		groupID  string
		token    string
		err      error
		location string
	}{
		{
			desc:     "create new thing",
			thing:    th1,
			groupID:  grID,
			token:    token,
			err:      nil,
			location: th1.ID,
		},
		{
			desc:     "create new thing with empty token",
			thing:    th1,
			groupID:  grID,
			token:    emptyValue,
			err:      createError(sdk.ErrFailedCreation, http.StatusUnauthorized),
			location: emptyValue,
		},
		{
			desc:     "create new thing with invalid token",
			thing:    th1,
			groupID:  grID,
			token:    wrongValue,
			err:      createError(sdk.ErrFailedCreation, http.StatusUnauthorized),
			location: emptyValue,
		},
	}
	for _, tc := range cases {
		loc, err := mainfluxSDK.CreateThing(tc.thing, prID, tc.token)

		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.location, loc, fmt.Sprintf("%s: expected location %s got %s", tc.desc, tc.location, loc))
	}
}

func TestCreateThings(t *testing.T) {
	svc := newThingsService()
	ts := newThingsServer(svc)
	defer ts.Close()

	sdkConf := sdk.Config{
		ThingsURL:       ts.URL,
		MsgContentType:  contentType,
		TLSVerification: false,
	}

	mainfluxSDK := sdk.NewSDK(sdkConf)

	grID, err := mainfluxSDK.CreateGroup(group, orgID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	prs, err := mainfluxSDK.CreateProfiles([]sdk.Profile{profile}, grID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	prID := prs[0].ID

	th1.ProfileID = prID
	th2.ProfileID = prID
	ths := []sdk.Thing{
		th1,
		th2,
	}
	thsExtID := []sdk.Thing{
		{GroupID: grID, ID: th1.ID, ProfileID: prID, Name: "1", Type: things.ThingTypeDevice, Key: "1", Metadata: metadata},
		{GroupID: grID, ID: th2.ID, ProfileID: prID, Name: "2", Type: things.ThingTypeSensor, Key: "2", Metadata: metadata},
	}
	thsWrongExtID := []sdk.Thing{
		{ID: "b0aa-000000000001", Name: "1", Type: things.ThingTypeDevice, Key: "1", Metadata: metadata},
		{ID: "b0aa-000000000002", Name: "2", Type: things.ThingTypeSensor, Key: "2", Metadata: metadata2},
	}

	cases := []struct {
		desc   string
		things []sdk.Thing
		token  string
		err    error
		res    []sdk.Thing
	}{
		{
			desc:   "create new things",
			things: ths,
			token:  token,
			err:    nil,
			res:    ths,
		},
		{
			desc:   "create new things with empty things",
			things: []sdk.Thing{},
			token:  token,
			err:    createError(sdk.ErrFailedCreation, http.StatusBadRequest),
			res:    []sdk.Thing{},
		},
		{
			desc:   "create new thing with empty token",
			things: ths,
			token:  emptyValue,
			err:    createError(sdk.ErrFailedCreation, http.StatusUnauthorized),
			res:    []sdk.Thing{},
		},
		{
			desc:   "create new thing with invalid token",
			things: ths,
			token:  wrongValue,
			err:    createError(sdk.ErrFailedCreation, http.StatusUnauthorized),
			res:    []sdk.Thing{},
		},
		{
			desc:   "create new things with external UUID",
			things: thsExtID,
			token:  token,
			err:    nil,
			res:    ths,
		},
		{
			desc:   "create new things with wrong external UUID",
			things: thsWrongExtID,
			token:  token,
			err:    createError(sdk.ErrFailedCreation, http.StatusBadRequest),
			res:    []sdk.Thing{},
		},
	}
	for _, tc := range cases {
		res, err := mainfluxSDK.CreateThings(tc.things, prID, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))

		for idx := range tc.res {
			assert.Equal(t, tc.res[idx].ID, res[idx].ID, fmt.Sprintf("%s: expected response ID %s got %s", tc.desc, tc.res[idx].ID, res[idx].ID))
		}
	}
}

func TestCreateThingsWithExternalKey(t *testing.T) {
	svc := newThingsService()
	ts := newThingsServer(svc)
	defer ts.Close()

	sdkConf := sdk.Config{
		ThingsURL:       ts.URL,
		MsgContentType:  contentType,
		TLSVerification: false,
	}

	mainfluxSDK := sdk.NewSDK(sdkConf)

	grID, err := mainfluxSDK.CreateGroup(group, orgID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	prID, err := mainfluxSDK.CreateProfile(profile, grID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	thing := sdk.Thing{Name: "test", Type: thingTypeDevice, ExternalKey: "external-key"}
	res, err := mainfluxSDK.CreateThings([]sdk.Thing{thing}, prID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	require.Len(t, res, 1)
	assert.Equal(t, thing.ExternalKey, res[0].ExternalKey,
		fmt.Sprintf("expected external key %s got %s\n", thing.ExternalKey, res[0].ExternalKey))

	key := domain.ThingKey{Type: domain.KeyTypeExternal, Value: thing.ExternalKey}
	id, err := mainfluxSDK.IdentifyThing(key)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	assert.Equal(t, res[0].ID, id, fmt.Sprintf("expected thing ID %s got %s\n", res[0].ID, id))
}

func TestThing(t *testing.T) {
	svc := newThingsService()
	ts := newThingsServer(svc)
	defer ts.Close()

	sdkConf := sdk.Config{
		ThingsURL:       ts.URL,
		MsgContentType:  contentType,
		TLSVerification: false,
	}

	mainfluxSDK := sdk.NewSDK(sdkConf)

	grID, err := mainfluxSDK.CreateGroup(group, orgID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	prID, err := mainfluxSDK.CreateProfile(profile, grID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	th1.ProfileID = prID
	th1.Key = fmt.Sprintf("%s%012d", uuid.Prefix, 2)
	th1.GroupID = grID
	id, err := mainfluxSDK.CreateThing(th1, prID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	cases := []struct {
		desc     string
		thID     string
		token    string
		err      error
		response sdk.Thing
	}{
		{
			desc:     "get existing thing",
			thID:     id,
			token:    token,
			err:      nil,
			response: th1,
		},
		{
			desc:     "get non-existent thing",
			thID:     "43",
			token:    token,
			err:      createError(sdk.ErrFailedFetch, http.StatusNotFound),
			response: sdk.Thing{},
		},
		{
			desc:     "get thing with invalid token",
			thID:     id,
			token:    wrongValue,
			err:      createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			response: sdk.Thing{},
		},
	}

	for _, tc := range cases {
		respTh, err := mainfluxSDK.GetThing(tc.thID, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.response, respTh, fmt.Sprintf("%s: expected response thing %v, got %v", tc.desc, tc.response, respTh))
	}
}

func TestMetadataByKey(t *testing.T) {
	svc := newThingsService()
	ts := newThingsServer(svc)
	defer ts.Close()

	sdkConf := sdk.Config{
		ThingsURL:       ts.URL,
		MsgContentType:  contentType,
		TLSVerification: false,
	}
	mainfluxSDK := sdk.NewSDK(sdkConf)

	grID, err := mainfluxSDK.CreateGroup(group, orgID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	prID, err := mainfluxSDK.CreateProfile(profile, grID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	th1.ProfileID = prID
	th1.GroupID = grID
	th1.Key = fmt.Sprintf("%s%012d", uuid.Prefix, 1)
	_, err = mainfluxSDK.CreateThing(th1, prID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	otherKey := fmt.Sprintf("%s%012d", uuid.Prefix, 2)

	res := sdk.Metadata{
		"metadata": th1.Metadata,
	}

	cases := []struct {
		desc     string
		key      string
		err      error
		response sdk.Metadata
	}{
		{
			desc:     "get thing metadata",
			key:      th1.Key,
			err:      nil,
			response: res,
		},
		{
			desc:     "get metadata from a non-existing thing",
			key:      otherKey,
			err:      createError(sdk.ErrFailedFetch, http.StatusNotFound),
			response: sdk.Metadata{},
		},
		{
			desc:     "get thing metadata with empty key",
			key:      "",
			err:      createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			response: sdk.Metadata{},
		},
	}

	for _, tc := range cases {
		resMeta, err := mainfluxSDK.GetThingMetadataByKey(things.ThingKey{Type: things.KeyTypeInternal, Value: tc.key})
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.response, resMeta, fmt.Sprintf("%s: expected response thing %s, got %s", tc.desc, tc.response, resMeta))
	}
}

func TestThings(t *testing.T) {
	svc := newThingsService()
	ts := newThingsServer(svc)
	defer ts.Close()
	sdkConf := sdk.Config{
		ThingsURL:       ts.URL,
		MsgContentType:  contentType,
		TLSVerification: false,
	}

	mainfluxSDK := sdk.NewSDK(sdkConf)
	grID, err := mainfluxSDK.CreateGroup(group, orgID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	prID, err := mainfluxSDK.CreateProfile(profile, grID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	var ths []sdk.Thing
	for i := 1; i < 101; i++ {
		id := fmt.Sprintf("%s%012d", prPrefix, i)
		name := fmt.Sprintf("test-%d", i)
		key := fmt.Sprintf("%s%012d", uuid.Prefix, i)

		th := sdk.Thing{GroupID: grID, ID: id, ProfileID: prID, Name: name, Type: things.ThingTypeDevice, Key: key, Metadata: metadata}
		_, err := mainfluxSDK.CreateThing(th, prID, token)
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

		ths = append(ths, th)
	}

	cases := []struct {
		desc     string
		token    string
		offset   uint64
		limit    uint64
		dir      string
		err      error
		response []sdk.Thing
		name     string
		metadata map[string]any
	}{
		{
			desc:     "get a list of things",
			token:    token,
			offset:   offset,
			limit:    limit,
			dir:      ascDir,
			err:      nil,
			response: ths[0:limit],
			metadata: make(map[string]any),
		},
		{
			desc:     "get a list of things with invalid token",
			token:    wrongValue,
			offset:   offset,
			limit:    limit,
			err:      createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			response: nil,
			metadata: make(map[string]any),
		},
		{
			desc:     "get a list of things with empty token",
			token:    emptyValue,
			offset:   offset,
			limit:    limit,
			err:      createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			response: nil,
			metadata: make(map[string]any),
		},
		{
			desc:     "get a list of things with zero limit",
			token:    token,
			offset:   0,
			limit:    0,
			err:      createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			response: nil,
			metadata: make(map[string]any),
		},
		{
			desc:     "get a list of things with limit greater than max",
			token:    token,
			offset:   offset,
			limit:    invalidLimit,
			err:      createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			response: nil,
			metadata: make(map[string]any),
		},
		{
			desc:     "get a list of things with offset greater than max",
			token:    token,
			offset:   110,
			limit:    limit,
			err:      nil,
			response: []sdk.Thing{},
			metadata: make(map[string]any),
		},
	}
	for _, tc := range cases {
		filter := sdk.PageMetadata{
			Name:     tc.name,
			Total:    total,
			Offset:   tc.offset,
			Limit:    tc.limit,
			Dir:      tc.dir,
			Metadata: tc.metadata,
		}
		page, err := mainfluxSDK.ListThings(filter, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.response, page.Things, fmt.Sprintf("%s: expected response profile %v, got %v", tc.desc, tc.response, page.Things))
	}
}

func TestThingsByProfile(t *testing.T) {
	svc := newThingsService()
	ts := newThingsServer(svc)
	defer ts.Close()
	sdkConf := sdk.Config{
		ThingsURL:       ts.URL,
		MsgContentType:  contentType,
		TLSVerification: false,
	}

	mainfluxSDK := sdk.NewSDK(sdkConf)

	grID, err := mainfluxSDK.CreateGroup(group, orgID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	pr := sdk.Profile{Name: "test_profile"}
	prID, err := mainfluxSDK.CreateProfile(pr, grID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	var n = 10
	var ths []sdk.Thing
	for i := 1; i < n+1; i++ {
		id := fmt.Sprintf("%s%012d", prPrefix, i)
		name := fmt.Sprintf("test-%d", i)
		th := sdk.Thing{
			ID:        id,
			Name:      name,
			Type:      things.ThingTypeDevice,
			GroupID:   grID,
			ProfileID: prID,
			Metadata:  metadata,
			Key:       fmt.Sprintf("%s%012d", uuid.Prefix, 2*i+1),
		}
		_, err := mainfluxSDK.CreateThing(th, prID, token)
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

		ths = append(ths, th)
	}

	cases := []struct {
		desc     string
		profile  string
		token    string
		offset   uint64
		limit    uint64
		dir      string
		err      error
		response []sdk.Thing
	}{
		{
			desc:     "get a list of things by profile",
			profile:  prID,
			token:    token,
			offset:   offset,
			limit:    limit,
			dir:      ascDir,
			err:      nil,
			response: ths[0:limit],
		},
		{
			desc:     "get a list of things by profile with invalid token",
			profile:  prID,
			token:    wrongValue,
			offset:   offset,
			limit:    limit,
			dir:      ascDir,
			err:      createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			response: nil,
		},
		{
			desc:     "get a list of things by profile with empty token",
			profile:  prID,
			token:    emptyValue,
			offset:   offset,
			limit:    limit,
			err:      createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			response: nil,
		},
		{
			desc:     "get a list of things by profile with zero limit",
			profile:  prID,
			token:    token,
			offset:   offset,
			limit:    0,
			err:      createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			response: nil,
		},
		{
			desc:     "get a list of things by profile with limit greater than max",
			profile:  prID,
			token:    token,
			offset:   offset,
			limit:    invalidLimit,
			err:      createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			response: nil,
		},
		{
			desc:     "get a list of things by profile with offset greater than max",
			profile:  prID,
			token:    token,
			offset:   110,
			limit:    limit,
			dir:      ascDir,
			err:      nil,
			response: []sdk.Thing{},
		},
		{
			desc:     "get a list of things by profile with invalid args (zero limit) and invalid token",
			profile:  prID,
			token:    wrongValue,
			offset:   offset,
			limit:    0,
			err:      createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			response: nil,
		},
	}
	for _, tc := range cases {
		filter := sdk.PageMetadata{
			Total:  total,
			Offset: tc.offset,
			Limit:  tc.limit,
			Dir:    tc.dir,
		}
		page, err := mainfluxSDK.ListThingsByProfile(tc.profile, filter, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.response, page.Things, fmt.Sprintf("%s: expected response profile %v, got %v", tc.desc, tc.response, page.Things))
	}
}

func TestUpdateThing(t *testing.T) {
	svc := newThingsService()
	ts := newThingsServer(svc)
	defer ts.Close()
	sdkConf := sdk.Config{
		ThingsURL:       ts.URL,
		MsgContentType:  contentType,
		TLSVerification: false,
	}

	mainfluxSDK := sdk.NewSDK(sdkConf)

	grID, err := mainfluxSDK.CreateGroup(group, orgID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	prID, err := mainfluxSDK.CreateProfile(profile, grID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	lat, lon := 45.25, 19.82
	location := &domain.Location{Lat: &lat, Lon: &lon}

	th1.ProfileID = prID
	locatedThing := th1
	locatedThing.DefaultLocation = location
	id, err := mainfluxSDK.CreateThing(locatedThing, prID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	th1.Name = "test2"

	cases := []struct {
		desc     string
		thing    sdk.Thing
		token    string
		err      error
		location *domain.Location
	}{
		{
			desc: "update existing thing",
			thing: sdk.Thing{
				ID:        id,
				ProfileID: prID,
				Name:      "test_app",
				Type:      things.ThingTypeDevice,
				Key:       thingKey,
				Metadata:  metadata2,
			},
			token:    token,
			err:      nil,
			location: location,
		},
		{
			desc: "update existing thing with empty default location",
			thing: sdk.Thing{
				ID:              id,
				Name:            "test_app",
				Type:            things.ThingTypeDevice,
				Key:             thingKey,
				DefaultLocation: &domain.Location{},
			},
			token:    token,
			err:      nil,
			location: nil,
		},
		{
			desc: "update non-existing thing",
			thing: sdk.Thing{
				ID:        "0",
				ProfileID: prID,
				Name:      "test_device",
				Type:      things.ThingTypeDevice,
				Key:       thingKey,
				Metadata:  metadata,
			},
			token: token,
			err:   createError(sdk.ErrFailedUpdate, http.StatusNotFound),
		},
		{
			desc: "update profile with invalid id",
			thing: sdk.Thing{
				ID:        emptyValue,
				ProfileID: prID,
				Name:      "test_device",
				Type:      things.ThingTypeDevice,
				Key:       thingKey,
				Metadata:  metadata,
			},
			token: token,
			err:   createError(sdk.ErrFailedUpdate, http.StatusBadRequest),
		},
		{
			desc: "update profile with invalid token",
			thing: sdk.Thing{
				ID:        id,
				ProfileID: prID,
				Name:      "test_app",
				Type:      things.ThingTypeDevice,
				Key:       thingKey,
				Metadata:  metadata2,
			},
			token: wrongValue,
			err:   createError(sdk.ErrFailedUpdate, http.StatusUnauthorized),
		},
		{
			desc: "update profile with empty token",
			thing: sdk.Thing{
				ID:        id,
				ProfileID: prID,
				Name:      "test_app",
				Type:      things.ThingTypeDevice,
				Key:       thingKey,
				Metadata:  metadata2,
			},
			token: emptyValue,
			err:   createError(sdk.ErrFailedUpdate, http.StatusUnauthorized),
		},
	}

	for _, tc := range cases {
		err := mainfluxSDK.UpdateThing(tc.thing, tc.thing.ID, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		if tc.err != nil {
			continue
		}

		thing, err := mainfluxSDK.GetThing(tc.thing.ID, tc.token)
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error: %s", tc.desc, err))
		assert.Equal(t, tc.location, thing.DefaultLocation, fmt.Sprintf(
			"%s: unexpected default location", tc.desc))
	}
}

func TestDeleteThing(t *testing.T) {
	svc := newThingsService()
	ts := newThingsServer(svc)
	defer ts.Close()
	sdkConf := sdk.Config{
		ThingsURL:       ts.URL,
		MsgContentType:  contentType,
		TLSVerification: false,
	}

	mainfluxSDK := sdk.NewSDK(sdkConf)

	grID, err := mainfluxSDK.CreateGroup(group, orgID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	prID, err := mainfluxSDK.CreateProfile(profile, grID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	th1.ProfileID = prID
	id, err := mainfluxSDK.CreateThing(th1, prID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	cases := []struct {
		desc    string
		thingID string
		token   string
		err     error
	}{
		{
			desc:    "delete thing with invalid token",
			thingID: id,
			token:   wrongValue,
			err:     createError(sdk.ErrFailedRemoval, http.StatusUnauthorized),
		},
		{
			desc:    "delete non-existing thing",
			thingID: "2",
			token:   token,
			err:     createError(sdk.ErrFailedRemoval, http.StatusNotFound),
		},
		{
			desc:    "delete thing with invalid id",
			thingID: emptyValue,
			token:   token,
			err:     createError(sdk.ErrFailedRemoval, http.StatusBadRequest),
		},
		{
			desc:    "delete thing with empty token",
			thingID: id,
			token:   emptyValue,
			err:     createError(sdk.ErrFailedRemoval, http.StatusUnauthorized),
		},
		{
			desc:    "delete existing thing",
			thingID: id,
			token:   token,
			err:     nil,
		},
		{
			desc:    "delete deleted thing",
			thingID: id,
			token:   token,
			err:     createError(sdk.ErrFailedRemoval, http.StatusNotFound),
		},
	}

	for _, tc := range cases {
		err := mainfluxSDK.DeleteThing(tc.thingID, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
	}
}

func TestDeleteThings(t *testing.T) {
	svc := newThingsService()
	ts := newThingsServer(svc)
	defer ts.Close()
	sdkConf := sdk.Config{
		ThingsURL:       ts.URL,
		MsgContentType:  contentType,
		TLSVerification: false,
	}

	mainfluxSDK := sdk.NewSDK(sdkConf)

	grID, err := mainfluxSDK.CreateGroup(group, orgID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	prID, err := mainfluxSDK.CreateProfile(profile, grID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	th1.ProfileID = prID
	id1, err := mainfluxSDK.CreateThing(th1, prID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	thIDs := []string{id1}

	cases := []struct {
		desc     string
		thingIDs []string
		token    string
		err      error
	}{
		{
			desc:     "delete things with invalid token",
			thingIDs: thIDs,
			token:    wrongValue,
			err:      createError(sdk.ErrFailedRemoval, http.StatusUnauthorized),
		},
		{
			desc:     "delete non-existing things",
			thingIDs: []string{wrongID},
			token:    token,
			err:      createError(sdk.ErrFailedRemoval, http.StatusNotFound),
		},
		{
			desc:     "delete things with invalid id",
			thingIDs: []string{emptyValue},
			token:    token,
			err:      createError(sdk.ErrFailedRemoval, http.StatusBadRequest),
		},
		{
			desc:     "delete things with empty token",
			thingIDs: thIDs,
			token:    emptyValue,
			err:      createError(sdk.ErrFailedRemoval, http.StatusUnauthorized),
		},
		{
			desc:     "delete existing things",
			thingIDs: thIDs,
			token:    token,
			err:      nil,
		},
		{
			desc:     "delete deleted things",
			thingIDs: thIDs,
			token:    token,
			err:      createError(sdk.ErrFailedRemoval, http.StatusNotFound),
		},
	}

	for _, tc := range cases {
		err := mainfluxSDK.DeleteThings(tc.thingIDs, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
	}
}

func TestIdentifyThing(t *testing.T) {
	svc := newThingsService()
	ts := newThingsServer(svc)
	as := newAuthServer(svc)
	defer ts.Close()
	defer as.Close()
	sdkConf := sdk.Config{
		ThingsURL:       ts.URL,
		MsgContentType:  contentType,
		TLSVerification: false,
	}
	authSdkConf := sdk.Config{
		ThingsURL:       as.URL,
		MsgContentType:  contentType,
		TLSVerification: false,
	}

	mainfluxSDK := sdk.NewSDK(sdkConf)
	mainfluxAuthSDK := sdk.NewSDK(authSdkConf)
	th := sdk.Thing{ID: "fe6b4e92-cc98-425e-b0aa-000000007891", Name: "identify", Type: things.ThingTypeDevice}

	grID, err := mainfluxSDK.CreateGroup(group, orgID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	prID, err := mainfluxSDK.CreateProfile(profile, grID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	th.ProfileID = prID
	id, err := mainfluxSDK.CreateThing(th, prID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	thing, err := mainfluxSDK.GetThing(th.ID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	externalKey := "abc12345"

	err = mainfluxSDK.UpdateExternalThingKey(externalKey, thing.ID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	cases := []struct {
		desc     string
		thingKey things.ThingKey
		err      error
		response string
	}{
		{
			desc:     "identify thing using valid internal key",
			thingKey: things.ThingKey{Type: things.KeyTypeInternal, Value: thing.Key},
			err:      nil,
			response: id,
		},
		{
			desc:     "identify thing using invalid internal key",
			thingKey: things.ThingKey{Type: things.KeyTypeInternal, Value: badKey},
			err:      createError(sdk.ErrFailedFetch, http.StatusNotFound),
			response: emptyValue,
		},
		{
			desc:     "identify thing using empty internal key",
			thingKey: things.ThingKey{Type: things.KeyTypeInternal, Value: emptyValue},
			err:      createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			response: emptyValue,
		},
		{
			desc:     "identify thing using valid external key",
			thingKey: things.ThingKey{Type: things.KeyTypeExternal, Value: externalKey},
			err:      nil,
			response: id,
		},
		{
			desc:     "identify thing using invalid external key",
			thingKey: things.ThingKey{Type: things.KeyTypeExternal, Value: badKey},
			err:      createError(sdk.ErrFailedFetch, http.StatusNotFound),
			response: emptyValue,
		},
		{
			desc:     "identify thing using empty external key",
			thingKey: things.ThingKey{Type: things.KeyTypeExternal, Value: emptyValue},
			err:      createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			response: emptyValue,
		},
	}

	for _, tc := range cases {
		thingID, err := mainfluxAuthSDK.IdentifyThing(tc.thingKey)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.response, thingID, fmt.Sprintf("%s: expected response id %s, got %s", tc.desc, tc.response, thingID))
	}
}

func newThingsSDK(url string) sdk.SDK {
	return sdk.NewSDK(sdk.Config{
		ThingsURL:       url,
		MsgContentType:  contentType,
		TLSVerification: false,
	})
}

func createTestThing(t *testing.T, mainfluxSDK sdk.SDK) sdk.Thing {
	grID, err := mainfluxSDK.CreateGroup(group, orgID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	prID, err := mainfluxSDK.CreateProfile(profile, grID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	th := sdk.Thing{Name: "test", Type: thingTypeDevice, Metadata: metadata}
	id, err := mainfluxSDK.CreateThing(th, prID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	th, err = mainfluxSDK.GetThing(id, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	return th
}

func TestListThingsByOrg(t *testing.T) {
	ts := newThingsServer(newThingsService())
	defer ts.Close()
	mainfluxSDK := newThingsSDK(ts.URL)

	th := createTestThing(t, mainfluxSDK)

	cases := []struct {
		desc  string
		orgID string
		pm    sdk.PageMetadata
		token string
		err   error
		res   []sdk.Thing
	}{
		{
			desc:  "list things by org",
			orgID: orgID,
			pm:    sdk.PageMetadata{Offset: offset, Limit: limit},
			token: token,
			err:   nil,
			res:   []sdk.Thing{th},
		},
		{
			desc:  "list things by org with limit greater than max",
			orgID: orgID,
			pm:    sdk.PageMetadata{Offset: offset, Limit: invalidLimit},
			token: token,
			err:   createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			res:   nil,
		},
		{
			desc:  "list things by org with empty token",
			orgID: orgID,
			pm:    sdk.PageMetadata{Offset: offset, Limit: limit},
			token: emptyValue,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   nil,
		},
		{
			desc:  "list things by org with invalid token",
			orgID: orgID,
			pm:    sdk.PageMetadata{Offset: offset, Limit: limit},
			token: wrongValue,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   nil,
		},
	}

	for _, tc := range cases {
		page, err := mainfluxSDK.ListThingsByOrg(tc.orgID, tc.pm, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, page.Things, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, page.Things))
	}
}

func TestSearchThings(t *testing.T) {
	ts := newThingsServer(newThingsService())
	defer ts.Close()
	mainfluxSDK := newThingsSDK(ts.URL)

	th := createTestThing(t, mainfluxSDK)

	cases := []struct {
		desc  string
		pm    sdk.PageMetadata
		token string
		err   error
		res   []sdk.Thing
	}{
		{
			desc:  "search things",
			pm:    sdk.PageMetadata{Offset: offset, Limit: limit},
			token: token,
			err:   nil,
			res:   []sdk.Thing{th},
		},
		{
			desc:  "search things by non-existent name",
			pm:    sdk.PageMetadata{Offset: offset, Limit: limit, Name: wrongValue},
			token: token,
			err:   nil,
			res:   []sdk.Thing{},
		},
		{
			desc:  "search things with limit greater than max",
			pm:    sdk.PageMetadata{Offset: offset, Limit: invalidLimit},
			token: token,
			err:   createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			res:   nil,
		},
		{
			desc:  "search things with empty token",
			pm:    sdk.PageMetadata{Offset: offset, Limit: limit},
			token: emptyValue,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   nil,
		},
		{
			desc:  "search things with invalid token",
			pm:    sdk.PageMetadata{Offset: offset, Limit: limit},
			token: wrongValue,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   nil,
		},
	}

	for _, tc := range cases {
		page, err := mainfluxSDK.SearchThings(tc.pm, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, page.Things, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, page.Things))
	}
}

func TestSearchThingsByProfile(t *testing.T) {
	ts := newThingsServer(newThingsService())
	defer ts.Close()
	mainfluxSDK := newThingsSDK(ts.URL)

	th := createTestThing(t, mainfluxSDK)

	cases := []struct {
		desc      string
		profileID string
		pm        sdk.PageMetadata
		token     string
		err       error
		res       []sdk.Thing
	}{
		{
			desc:      "search things by profile",
			profileID: th.ProfileID,
			pm:        sdk.PageMetadata{Offset: offset, Limit: limit},
			token:     token,
			err:       nil,
			res:       []sdk.Thing{th},
		},
		{
			desc:      "search things by profile with limit greater than max",
			profileID: th.ProfileID,
			pm:        sdk.PageMetadata{Offset: offset, Limit: invalidLimit},
			token:     token,
			err:       createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			res:       nil,
		},
		{
			desc:      "search things by profile with empty token",
			profileID: th.ProfileID,
			pm:        sdk.PageMetadata{Offset: offset, Limit: limit},
			token:     emptyValue,
			err:       createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:       nil,
		},
		{
			desc:      "search things by profile with invalid token",
			profileID: th.ProfileID,
			pm:        sdk.PageMetadata{Offset: offset, Limit: limit},
			token:     wrongValue,
			err:       createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:       nil,
		},
	}

	for _, tc := range cases {
		page, err := mainfluxSDK.SearchThingsByProfile(tc.profileID, tc.pm, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, page.Things, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, page.Things))
	}
}

func TestSearchThingsByGroup(t *testing.T) {
	ts := newThingsServer(newThingsService())
	defer ts.Close()
	mainfluxSDK := newThingsSDK(ts.URL)

	th := createTestThing(t, mainfluxSDK)

	cases := []struct {
		desc    string
		groupID string
		pm      sdk.PageMetadata
		token   string
		err     error
		res     []sdk.Thing
	}{
		{
			desc:    "search things by group",
			groupID: th.GroupID,
			pm:      sdk.PageMetadata{Offset: offset, Limit: limit},
			token:   token,
			err:     nil,
			res:     []sdk.Thing{th},
		},
		{
			desc:    "search things by non-existent name",
			groupID: th.GroupID,
			pm:      sdk.PageMetadata{Offset: offset, Limit: limit, Name: wrongValue},
			token:   token,
			err:     nil,
			res:     []sdk.Thing{},
		},
		{
			desc:    "search things by group with limit greater than max",
			groupID: th.GroupID,
			pm:      sdk.PageMetadata{Offset: offset, Limit: invalidLimit},
			token:   token,
			err:     createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			res:     nil,
		},
		{
			desc:    "search things by group with empty token",
			groupID: th.GroupID,
			pm:      sdk.PageMetadata{Offset: offset, Limit: limit},
			token:   emptyValue,
			err:     createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:     nil,
		},
		{
			desc:    "search things by group with invalid token",
			groupID: th.GroupID,
			pm:      sdk.PageMetadata{Offset: offset, Limit: limit},
			token:   wrongValue,
			err:     createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:     nil,
		},
	}

	for _, tc := range cases {
		page, err := mainfluxSDK.SearchThingsByGroup(tc.groupID, tc.pm, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, page.Things, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, page.Things))
	}
}

func TestSearchThingsByOrg(t *testing.T) {
	ts := newThingsServer(newThingsService())
	defer ts.Close()
	mainfluxSDK := newThingsSDK(ts.URL)

	th := createTestThing(t, mainfluxSDK)

	cases := []struct {
		desc  string
		orgID string
		pm    sdk.PageMetadata
		token string
		err   error
		res   []sdk.Thing
	}{
		{
			desc:  "search things by org",
			orgID: orgID,
			pm:    sdk.PageMetadata{Offset: offset, Limit: limit},
			token: token,
			err:   nil,
			res:   []sdk.Thing{th},
		},
		{
			desc:  "search things by non-existent name",
			orgID: orgID,
			pm:    sdk.PageMetadata{Offset: offset, Limit: limit, Name: wrongValue},
			token: token,
			err:   nil,
			res:   []sdk.Thing{},
		},
		{
			desc:  "search things by org with limit greater than max",
			orgID: orgID,
			pm:    sdk.PageMetadata{Offset: offset, Limit: invalidLimit},
			token: token,
			err:   createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			res:   nil,
		},
		{
			desc:  "search things by org with empty token",
			orgID: orgID,
			pm:    sdk.PageMetadata{Offset: offset, Limit: limit},
			token: emptyValue,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   nil,
		},
		{
			desc:  "search things by org with invalid token",
			orgID: orgID,
			pm:    sdk.PageMetadata{Offset: offset, Limit: limit},
			token: wrongValue,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   nil,
		},
	}

	for _, tc := range cases {
		page, err := mainfluxSDK.SearchThingsByOrg(tc.orgID, tc.pm, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, page.Things, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, page.Things))
	}
}

func TestUpdateThingGroupAndProfile(t *testing.T) {
	ts := newThingsServer(newThingsService())
	defer ts.Close()
	mainfluxSDK := newThingsSDK(ts.URL)

	th := createTestThing(t, mainfluxSDK)
	prID, err := mainfluxSDK.CreateProfile(sdk.Profile{Name: "test2"}, th.GroupID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	cases := []struct {
		desc    string
		thing   sdk.Thing
		thingID string
		token   string
		err     error
	}{
		{
			desc:    "update group and profile of non-existent thing",
			thing:   sdk.Thing{GroupID: th.GroupID, ProfileID: prID},
			thingID: wrongID,
			token:   token,
			err:     createError(sdk.ErrFailedUpdate, http.StatusNotFound),
		},
		{
			desc:    "update group and profile of thing without profile",
			thing:   sdk.Thing{GroupID: th.GroupID},
			thingID: th.ID,
			token:   token,
			err:     createError(sdk.ErrFailedUpdate, http.StatusBadRequest),
		},
		{
			desc:    "update group and profile of thing with empty token",
			thing:   sdk.Thing{GroupID: th.GroupID, ProfileID: prID},
			thingID: th.ID,
			token:   emptyValue,
			err:     createError(sdk.ErrFailedUpdate, http.StatusUnauthorized),
		},
		{
			desc:    "update group and profile of thing with invalid token",
			thing:   sdk.Thing{GroupID: th.GroupID, ProfileID: prID},
			thingID: th.ID,
			token:   wrongValue,
			err:     createError(sdk.ErrFailedUpdate, http.StatusUnauthorized),
		},
		{
			desc:    "update group and profile of existing thing",
			thing:   sdk.Thing{GroupID: th.GroupID, ProfileID: prID},
			thingID: th.ID,
			token:   token,
			err:     nil,
		},
	}

	for _, tc := range cases {
		err := mainfluxSDK.UpdateThingGroupAndProfile(tc.thing, tc.thingID, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
	}

	res, err := mainfluxSDK.GetThing(th.ID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	assert.Equal(t, prID, res.ProfileID, fmt.Sprintf("expected profile %s got %s", prID, res.ProfileID))
}

func TestUpdateThingsMetadata(t *testing.T) {
	ts := newThingsServer(newThingsService())
	defer ts.Close()
	mainfluxSDK := newThingsSDK(ts.URL)

	th := createTestThing(t, mainfluxSDK)

	cases := []struct {
		desc   string
		things []sdk.Thing
		token  string
		err    error
	}{
		{
			desc:   "update metadata of non-existent things",
			things: []sdk.Thing{{ID: wrongID, Metadata: metadata2}},
			token:  token,
			err:    createError(sdk.ErrFailedUpdate, http.StatusNotFound),
		},
		{
			desc:   "update metadata of things without id",
			things: []sdk.Thing{{Metadata: metadata2}},
			token:  token,
			err:    createError(sdk.ErrFailedUpdate, http.StatusBadRequest),
		},
		{
			desc:   "update metadata of things with empty token",
			things: []sdk.Thing{{ID: th.ID, Metadata: metadata2}},
			token:  emptyValue,
			err:    createError(sdk.ErrFailedUpdate, http.StatusUnauthorized),
		},
		{
			desc:   "update metadata of things with invalid token",
			things: []sdk.Thing{{ID: th.ID, Metadata: metadata2}},
			token:  wrongValue,
			err:    createError(sdk.ErrFailedUpdate, http.StatusUnauthorized),
		},
		{
			desc:   "update metadata of existing things",
			things: []sdk.Thing{{ID: th.ID, Metadata: metadata2}},
			token:  token,
			err:    nil,
		},
	}

	for _, tc := range cases {
		err := mainfluxSDK.UpdateThingsMetadata(tc.things, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
	}

	res, err := mainfluxSDK.GetThing(th.ID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	assert.Equal(t, metadata2, res.Metadata, fmt.Sprintf("expected metadata %v got %v", metadata2, res.Metadata))
}

func TestDeleteExternalThingKey(t *testing.T) {
	ts := newThingsServer(newThingsService())
	defer ts.Close()
	mainfluxSDK := newThingsSDK(ts.URL)

	th := createTestThing(t, mainfluxSDK)
	err := mainfluxSDK.UpdateExternalThingKey(thingKey, th.ID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	cases := []struct {
		desc    string
		thingID string
		token   string
		err     error
	}{
		{
			desc:    "delete external key of non-existent thing",
			thingID: wrongID,
			token:   token,
			err:     createError(sdk.ErrFailedRemoval, http.StatusForbidden),
		},
		{
			desc:    "delete external key with empty token",
			thingID: th.ID,
			token:   emptyValue,
			err:     createError(sdk.ErrFailedRemoval, http.StatusUnauthorized),
		},
		{
			desc:    "delete external key with invalid token",
			thingID: th.ID,
			token:   wrongValue,
			err:     createError(sdk.ErrFailedRemoval, http.StatusUnauthorized),
		},
		{
			desc:    "delete external key of existing thing",
			thingID: th.ID,
			token:   token,
			err:     nil,
		},
	}

	for _, tc := range cases {
		err := mainfluxSDK.DeleteExternalThingKey(tc.thingID, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
	}

	res, err := mainfluxSDK.GetThing(th.ID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	assert.Empty(t, res.ExternalKey, fmt.Sprintf("expected empty external key got %s", res.ExternalKey))
}
