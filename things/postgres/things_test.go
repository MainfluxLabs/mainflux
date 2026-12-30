// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package postgres_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"github.com/MainfluxLabs/mainflux/things"
	"github.com/MainfluxLabs/mainflux/things/postgres"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	maxNameSize = 1024
	descDir     = "desc"
	ascDir      = "asc"
	idOrder     = "id"
	nameOrder   = "name"
)

var (
	invalidName = strings.Repeat("m", maxNameSize+1)
	idProvider  = uuid.New()
)

func TestSaveThings(t *testing.T) {
	dbMiddleware := dbutil.NewDatabase(db)
	thingRepo := postgres.NewThingRepository(dbMiddleware)
	profileRepo := postgres.NewProfileRepository(dbMiddleware)

	nonexistentThingKey, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))
	prID := generateUUID(t)
	group := createGroup(t, dbMiddleware)

	p := things.Profile{
		ID:      prID,
		GroupID: group.ID,
		Name:    profileName,
	}
	_, err = profileRepo.Save(context.Background(), p)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	ths := []things.Thing{}
	for i := 1; i <= 5; i++ {
		thkey := generateUUID(t)
		require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))

		thing := things.Thing{
			ID:        fmt.Sprintf("%s%012d", prefixID, i),
			GroupID:   group.ID,
			ProfileID: prID,
			Name:      fmt.Sprintf("%s-%d", thingName, i),
			Key:       thkey,
		}
		ths = append(ths, thing)
	}
	thkey := ths[0].Key
	thID := ths[0].ID

	newTh := things.Thing{
		ID:        generateUUID(t),
		GroupID:   group.ID,
		ProfileID: prID,
		Name:      thingName,
		Key:       generateUUID(t),
	}
	invalidTh := things.Thing{ID: "invalid", GroupID: group.ID, ProfileID: prID, Key: generateUUID(t)}

	cases := []struct {
		desc       string
		things     []things.Thing
		unsavedIDs []string
		err        error
	}{
		{
			desc:   "save new things",
			things: ths,
			err:    nil,
		},
		{
			desc:   "save things that already exist",
			things: ths,
			err:    dbutil.ErrConflict,
		},
		{
			desc: "save thing with invalid ID",
			things: []things.Thing{
				{ID: "invalid", GroupID: group.ID, Key: thkey},
			},
			err: dbutil.ErrMalformedEntity,
		},
		{
			desc: "save thing with invalid name",
			things: []things.Thing{
				{ID: thID, GroupID: group.ID, Key: thkey, Name: invalidName},
			},
			err: dbutil.ErrMalformedEntity,
		},
		{
			desc: "save thing with invalid Key",
			things: []things.Thing{
				{ID: thID, GroupID: group.ID, Key: nonexistentThingKey},
			},
			err: dbutil.ErrMalformedEntity,
		},
		{
			desc:   "save things with conflicting keys",
			things: ths,
			err:    dbutil.ErrConflict,
		},
		{
			desc:       "save things with an invalid ID",
			things:     []things.Thing{newTh, invalidTh},
			unsavedIDs: []string{newTh.ID},
			err:        dbutil.ErrMalformedEntity,
		},
	}

	for _, tc := range cases {
		_, err := thingRepo.Save(context.Background(), tc.things...)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err))

		for _, id := range tc.unsavedIDs {
			_, err := thingRepo.RetrieveByID(context.Background(), id)
			assert.True(t, errors.Contains(err, dbutil.ErrNotFound), fmt.Sprintf("%s: %s\n", tc.desc, err))
		}
	}
}

func TestUpdateThing(t *testing.T) {
	dbMiddleware := dbutil.NewDatabase(db)
	thingRepo := postgres.NewThingRepository(dbMiddleware)
	profileRepo := postgres.NewProfileRepository(dbMiddleware)

	validName := "mfx_device"

	group := createGroup(t, dbMiddleware)

	prID := generateUUID(t)
	thID := generateUUID(t)
	thkey := generateUUID(t)

	p := things.Profile{
		ID:      prID,
		GroupID: group.ID,
		Name:    profileName,
	}
	_, err := profileRepo.Save(context.Background(), p)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	lat, lon := 45.25, 19.82
	zero := 0.0
	location := &things.Location{Lat: &lat, Lon: &lon}
	zeroLocation := &things.Location{Lat: &zero, Lon: &zero}

	thing := things.Thing{
		ID:              thID,
		GroupID:         group.ID,
		ProfileID:       prID,
		Name:            thingName,
		Key:             thkey,
		DefaultLocation: location,
	}

	sths, err := thingRepo.Save(context.Background(), thing)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	thing.ID = sths[0].ID

	nonexistentThingID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))

	cases := []struct {
		desc  string
		thing things.Thing
		err   error
	}{
		{
			desc:  "update existing thing",
			thing: thing,
			err:   nil,
		},
		{
			desc: "update non-existing thing",
			thing: things.Thing{
				ID:      nonexistentThingID,
				GroupID: group.ID,
			},
			err: dbutil.ErrNotFound,
		},
		{
			desc: "update existing thing ID",
			thing: things.Thing{
				ID:      thing.ID,
				GroupID: group.ID,
			},
			err: nil,
		},
		{
			desc: "update thing with valid name",
			thing: things.Thing{
				ID:      thID,
				GroupID: group.ID,
				Key:     thkey,
				Name:    validName,
			},
			err: nil,
		},
		{
			desc: "update thing with invalid name",
			thing: things.Thing{
				ID:   thID,
				Key:  thkey,
				Name: invalidName,
			},
			err: dbutil.ErrMalformedEntity,
		},
	}

	for _, tc := range cases {
		err := thingRepo.Update(context.Background(), tc.thing)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err))
	}

	locationCases := []struct {
		desc     string
		update   func(context.Context, things.Thing) error
		thing    things.Thing
		location *things.Location
	}{
		{
			desc:     "update thing without default location",
			update:   thingRepo.Update,
			thing:    things.Thing{ID: thID, Name: validName},
			location: location,
		},
		{
			desc:     "update thing group and profile",
			update:   thingRepo.UpdateGroupAndProfile,
			thing:    things.Thing{ID: thID, GroupID: group.ID, ProfileID: prID},
			location: location,
		},
		{
			desc:     "update thing with zero default location",
			update:   thingRepo.Update,
			thing:    things.Thing{ID: thID, DefaultLocation: zeroLocation},
			location: zeroLocation,
		},
		{
			desc:     "update thing with empty default location",
			update:   thingRepo.Update,
			thing:    things.Thing{ID: thID, DefaultLocation: &things.Location{}},
			location: nil,
		},
	}

	for _, tc := range locationCases {
		err := tc.update(context.Background(), tc.thing)
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error: %s", tc.desc, err))

		th, err := thingRepo.RetrieveByID(context.Background(), thID)
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error: %s", tc.desc, err))
		assert.Equal(t, tc.location, th.DefaultLocation,
			fmt.Sprintf("%s: unexpected default location", tc.desc))
	}
}

func TestRetrieveThingByID(t *testing.T) {
	dbMiddleware := dbutil.NewDatabase(db)
	thingRepo := postgres.NewThingRepository(dbMiddleware)
	profileRepo := postgres.NewProfileRepository(dbMiddleware)

	group := createGroup(t, dbMiddleware)
	prID := generateUUID(t)
	id := generateUUID(t)
	key := generateUUID(t)

	p := things.Profile{
		ID:      prID,
		GroupID: group.ID,
		Name:    profileName,
	}
	_, err := profileRepo.Save(context.Background(), p)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	th := things.Thing{
		ID:        id,
		GroupID:   group.ID,
		ProfileID: prID,
		Name:      thingName,
		Key:       key,
	}

	ths, err := thingRepo.Save(context.Background(), th)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))
	th.ID = ths[0].ID

	nonexistentThingID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))

	cases := map[string]struct {
		ID  string
		err error
	}{
		"retrieve thing with existing user": {
			ID:  th.ID,
			err: nil,
		},
		"retrieve non-existing thing with existing user": {
			ID:  nonexistentThingID,
			err: dbutil.ErrNotFound,
		},
		"retrieve thing with malformed ID": {
			ID:  wrongID,
			err: dbutil.ErrNotFound,
		},
	}

	for desc, tc := range cases {
		_, err := thingRepo.RetrieveByID(context.Background(), tc.ID)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", desc, tc.err, err))
	}
}

func TestRetrieveGroupIDsByThings(t *testing.T) {
	dbMiddleware := dbutil.NewDatabase(db)
	thingRepo := postgres.NewThingRepository(dbMiddleware)
	profileRepo := postgres.NewProfileRepository(dbMiddleware)

	group := createGroup(t, dbMiddleware)
	prID := generateUUID(t)

	p := things.Profile{
		ID:      prID,
		GroupID: group.ID,
		Name:    profileName,
	}
	_, err := profileRepo.Save(context.Background(), p)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	var ids []string
	for i := 0; i < 3; i++ {
		th := things.Thing{
			ID:        generateUUID(t),
			GroupID:   group.ID,
			ProfileID: prID,
			Name:      fmt.Sprintf("%s-%d", thingName, i),
			Key:       generateUUID(t),
		}

		ths, err := thingRepo.Save(context.Background(), th)
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))
		ids = append(ids, ths[0].ID)
	}

	nonexistentThingID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))

	cases := map[string]struct {
		ids  []string
		size int
		err  error
	}{
		"retrieve group ids of all existing things": {
			ids:  ids,
			size: len(ids),
			err:  nil,
		},
		"retrieve group ids of a subset of existing things": {
			ids:  ids[:2],
			size: 2,
			err:  nil,
		},
		"retrieve group ids with a non-existing thing id": {
			ids:  append([]string{nonexistentThingID}, ids...),
			size: len(ids),
			err:  nil,
		},
		"retrieve group ids with an empty list of ids": {
			ids:  []string{},
			size: 0,
			err:  nil,
		},
		"retrieve group ids with a malformed thing id": {
			ids:  append([]string{invalidID}, ids...),
			size: 0,
			err:  dbutil.ErrNotFound,
		},
		"retrieve group ids with a non-canonical thing id": {
			ids:  []string{strings.ToUpper(ids[0])},
			size: 1,
			err:  nil,
		},
	}

	for desc, tc := range cases {
		grIDs, err := thingRepo.RetrieveGroupIDsByThings(context.Background(), tc.ids)
		assert.Equal(t, tc.size, len(grIDs), fmt.Sprintf("%s: expected %d group ids got %d\n", desc, tc.size, len(grIDs)))
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", desc, tc.err, err))

		for _, id := range tc.ids {
			if grID, ok := grIDs[id]; ok {
				assert.Equal(t, group.ID, grID, fmt.Sprintf("%s: expected group %s got %s\n", desc, group.ID, grID))
			}
		}
	}
}

func TestRetrieveByKey(t *testing.T) {
	dbMiddleware := dbutil.NewDatabase(db)
	thingRepo := postgres.NewThingRepository(dbMiddleware)
	profileRepo := postgres.NewProfileRepository(dbMiddleware)

	group := createGroup(t, dbMiddleware)
	prID := generateUUID(t)
	id := generateUUID(t)
	key := generateUUID(t)

	p := things.Profile{
		ID:      prID,
		GroupID: group.ID,
		Name:    profileName,
	}
	_, err := profileRepo.Save(context.Background(), p)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	th := things.Thing{
		ID:        id,
		GroupID:   group.ID,
		ProfileID: prID,
		Name:      thingName,
		Key:       key,
	}

	ths, err := thingRepo.Save(context.Background(), th)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))
	th.ID = ths[0].ID

	externalKey := "abc12345"
	err = thingRepo.UpdateExternalKey(context.Background(), externalKey, th.ID)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

	cases := map[string]struct {
		key     string
		keyType string
		ID      string
		err     error
	}{
		"retrieve existing thing by internal key": {
			key:     th.Key,
			keyType: things.KeyTypeInternal,
			ID:      th.ID,
			err:     nil,
		},
		"retrieve non-existent thing by internal key": {
			key:     wrongID,
			keyType: things.KeyTypeInternal,
			ID:      "",
			err:     dbutil.ErrNotFound,
		},
		"retrieve existing thing by external key": {
			key:     externalKey,
			keyType: things.KeyTypeExternal,
			ID:      th.ID,
			err:     nil,
		},
		"retrieve non-existent thing by external key": {
			key:     wrongID,
			keyType: things.KeyTypeExternal,
			ID:      "",
			err:     dbutil.ErrNotFound,
		},
	}

	for desc, tc := range cases {
		id, err := thingRepo.RetrieveByKey(context.Background(), things.ThingKey{Type: tc.keyType, Value: tc.key})
		assert.Equal(t, tc.ID, id, fmt.Sprintf("%s: expected %s got %s\n", desc, tc.ID, id))
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", desc, tc.err, err))
	}
}

func TestRetrieveThingIDsByGroups(t *testing.T) {
	dbMiddleware := dbutil.NewDatabase(db)
	thingRepo := postgres.NewThingRepository(dbMiddleware)
	profileRepo := postgres.NewProfileRepository(dbMiddleware)

	groups := []things.Group{
		createGroup(t, dbMiddleware),
		createGroup(t, dbMiddleware),
	}

	idsByGroup := make(map[string][]string, len(groups))
	for _, group := range groups {
		prID := generateUUID(t)
		p := things.Profile{
			ID:      prID,
			GroupID: group.ID,
			Name:    profileName,
		}
		_, err := profileRepo.Save(context.Background(), p)
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

		for i := 0; i < 3; i++ {
			th := things.Thing{
				ID:        generateUUID(t),
				GroupID:   group.ID,
				ProfileID: prID,
				Name:      fmt.Sprintf("%s-%d", thingName, i),
				Key:       generateUUID(t),
			}

			ths, err := thingRepo.Save(context.Background(), th)
			require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))
			idsByGroup[group.ID] = append(idsByGroup[group.ID], ths[0].ID)
		}
	}

	firstGroupID := groups[0].ID
	secondGroupID := groups[1].ID
	allIDs := append(append([]string{}, idsByGroup[firstGroupID]...), idsByGroup[secondGroupID]...)

	cases := map[string]struct {
		groupIDs []string
		ids      []string
		err      error
	}{
		"retrieve thing ids of one group": {
			groupIDs: []string{firstGroupID},
			ids:      idsByGroup[firstGroupID],
			err:      nil,
		},
		"retrieve thing ids of several groups": {
			groupIDs: []string{firstGroupID, secondGroupID},
			ids:      allIDs,
			err:      nil,
		},
		"retrieve thing ids with a non-existing group id": {
			groupIDs: []string{generateUUID(t)},
			ids:      []string{},
			err:      nil,
		},
		"retrieve thing ids with an empty list of group ids": {
			groupIDs: []string{},
			ids:      []string{},
			err:      nil,
		},
		"retrieve thing ids with a malformed group id": {
			groupIDs: []string{invalidID},
			ids:      []string{},
			err:      dbutil.ErrMalformedEntity,
		},
	}

	for desc, tc := range cases {
		ids, err := thingRepo.RetrieveIDsByGroups(context.Background(), tc.groupIDs)
		idsMsg := fmt.Sprintf("%s: expected %v got %v\n", desc, tc.ids, ids)
		assert.ElementsMatch(t, tc.ids, ids, idsMsg)
		errMsg := fmt.Sprintf("%s: expected %s got %s\n", desc, tc.err, err)
		assert.True(t, errors.Contains(err, tc.err), errMsg)
	}
}

func TestRetrieveThingsByGroupIDs(t *testing.T) {
	dbMiddleware := dbutil.NewDatabase(db)
	err := cleanTestTable(context.Background(), "things", dbMiddleware)
	assert.Nil(t, err, fmt.Sprintf("cleaning table 'things' expected to success %v", err))
	thingRepo := postgres.NewThingRepository(dbMiddleware)
	profileRepo := postgres.NewProfileRepository(dbMiddleware)

	prID := generateUUID(t)
	group := createGroup(t, dbMiddleware)

	p := things.Profile{
		ID:      prID,
		GroupID: group.ID,
		Name:    profileName,
	}
	_, err = profileRepo.Save(context.Background(), p)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	metadata := things.Metadata{
		"field": "value",
	}

	wrongMeta := things.Metadata{
		"wrong": "wrong",
	}

	offset := uint64(1)
	metaNum := uint64(3)
	lat, lon := 45.25, 19.82
	location := &things.Location{Lat: &lat, Lon: &lon}
	var ths []things.Thing
	n := uint64(101)

	for i := uint64(0); i < n; i++ {
		suffix := i + 1
		key := generateUUID(t)
		require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))
		th := things.Thing{
			ID:              fmt.Sprintf("%s%012d", prefixID, suffix),
			GroupID:         group.ID,
			ProfileID:       prID,
			Name:            fmt.Sprintf("%s-%d", thingName, suffix),
			Key:             key,
			DefaultLocation: location,
		}

		if i < metaNum {
			th.Metadata = metadata
		}

		ths = append(ths, th)
	}

	_, err = thingRepo.Save(context.Background(), ths...)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

	cases := map[string]struct {
		pageMetadata things.PageMetadata
		size         uint64
	}{
		"retrieve all things by group IDs": {
			pageMetadata: things.PageMetadata{
				Offset: 0,
				Limit:  n,
				Dir:    descDir,
				Order:  idOrder,
			},
			size: n,
		},
		"retrieve all things by group IDs without limit": {
			pageMetadata: things.PageMetadata{
				Limit: 0,
				Dir:   descDir,
				Order: idOrder,
			},
			size: n,
		},
		"retrieve subset of things by group IDs": {
			pageMetadata: things.PageMetadata{
				Offset: offset,
				Limit:  n,
				Dir:    descDir,
				Order:  idOrder,
			},
			size: n - offset,
		},
		"retrieve things by group IDs with existing name": {
			pageMetadata: things.PageMetadata{
				Offset: 0,
				Limit:  n,
				Dir:    descDir,
				Order:  idOrder,
				Name:   "test-thing-101",
			},
			size: 1,
		},
		"retrieve things by group IDs with non-existing name": {
			pageMetadata: things.PageMetadata{
				Offset: 0,
				Limit:  n,
				Order:  nameOrder,
				Dir:    descDir,
				Name:   "wrong",
			},
			size: 0,
		},
		"retrieve things by group IDs with existing metadata": {
			pageMetadata: things.PageMetadata{
				Offset:   0,
				Limit:    n,
				Dir:      descDir,
				Order:    idOrder,
				Metadata: metadata,
			},
			size: metaNum,
		},
		"retrieve things by group IDs with non-existing metadata": {
			pageMetadata: things.PageMetadata{
				Offset:   0,
				Limit:    n,
				Order:    nameOrder,
				Dir:      descDir,
				Metadata: wrongMeta,
			},
			size: 0,
		},
		"retrieve things by group IDs sorted by name ascendant": {
			pageMetadata: things.PageMetadata{
				Offset: 0,
				Limit:  n,
				Order:  nameOrder,
				Dir:    ascDir,
			},
			size: n,
		},
		"retrieve things by group IDs sorted by name descendent": {
			pageMetadata: things.PageMetadata{
				Offset: 0,
				Limit:  n,
				Order:  nameOrder,
				Dir:    descDir,
			},
			size: n,
		},
	}

	for desc, tc := range cases {
		page, err := thingRepo.RetrieveByGroups(context.Background(), []string{group.ID}, tc.pageMetadata)
		size := uint64(len(page.Things))
		assert.Equal(t, tc.size, size, fmt.Sprintf("%s: expected size %d got %d\n", desc, tc.size, size))
		assert.Nil(t, err, fmt.Sprintf("%s: expected no error got %d\n", desc, err))

		for _, th := range page.Things {
			assert.Equal(t, location, th.DefaultLocation,
				fmt.Sprintf("%s: unexpected default location", desc))
		}

		// Check if Things list have been sorted properly
		testSortThings(t, tc.pageMetadata, page.Things)
	}
}

func TestRetrieveThingStatsByGroups(t *testing.T) {
	dbMiddleware := dbutil.NewDatabase(db)
	thingRepo := postgres.NewThingRepository(dbMiddleware)
	profileRepo := postgres.NewProfileRepository(dbMiddleware)

	group := createGroup(t, dbMiddleware)
	otherGroup := createGroup(t, dbMiddleware)

	profiles := []things.Profile{
		{
			ID:      generateUUID(t),
			GroupID: group.ID,
			Name:    "alpha",
		},
		{
			ID:      generateUUID(t),
			GroupID: group.ID,
			Name:    "beta",
		},
		{
			ID:      generateUUID(t),
			GroupID: otherGroup.ID,
			Name:    "gamma",
		},
	}
	_, err := profileRepo.Save(context.Background(), profiles...)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	alpha, beta, gamma := profiles[0], profiles[1], profiles[2]

	thingsByProfile := []struct {
		profile things.Profile
		thType  string
	}{
		{profile: alpha, thType: things.ThingTypeSensor},
		{profile: alpha, thType: things.ThingTypeSensor},
		{profile: beta, thType: things.ThingTypeSensor},
		{profile: alpha, thType: things.ThingTypeGateway},
		{profile: gamma, thType: things.ThingTypeSensor},
	}
	for i, tp := range thingsByProfile {
		th := things.Thing{
			ID:        generateUUID(t),
			GroupID:   tp.profile.GroupID,
			ProfileID: tp.profile.ID,
			Name:      fmt.Sprintf("%s-stats-%d", thingName, i),
			Type:      tp.thType,
			Key:       generateUUID(t),
		}
		_, err := thingRepo.Save(context.Background(), th)
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	}

	cases := map[string]struct {
		groupIDs []string
		stats    []things.ThingStat
		err      error
	}{
		"retrieve thing stats of group": {
			groupIDs: []string{group.ID},
			stats: []things.ThingStat{
				{Type: things.ThingTypeGateway, ProfileID: alpha.ID, ProfileName: alpha.Name, Count: 1},
				{Type: things.ThingTypeSensor, ProfileID: alpha.ID, ProfileName: alpha.Name, Count: 2},
				{Type: things.ThingTypeSensor, ProfileID: beta.ID, ProfileName: beta.Name, Count: 1},
			},
			err: nil,
		},
		"retrieve thing stats of several groups": {
			groupIDs: []string{group.ID, otherGroup.ID},
			stats: []things.ThingStat{
				{Type: things.ThingTypeGateway, ProfileID: alpha.ID, ProfileName: alpha.Name, Count: 1},
				{Type: things.ThingTypeSensor, ProfileID: alpha.ID, ProfileName: alpha.Name, Count: 2},
				{Type: things.ThingTypeSensor, ProfileID: beta.ID, ProfileName: beta.Name, Count: 1},
				{Type: things.ThingTypeSensor, ProfileID: gamma.ID, ProfileName: gamma.Name, Count: 1},
			},
			err: nil,
		},
		"retrieve thing stats of group without things": {
			groupIDs: []string{generateUUID(t)},
			stats:    []things.ThingStat{},
			err:      nil,
		},
		"retrieve thing stats without group ids": {
			groupIDs: []string{},
			stats:    []things.ThingStat{},
			err:      nil,
		},
		"retrieve thing stats with invalid group id": {
			groupIDs: []string{group.ID, invalidID},
			stats:    nil,
			err:      dbutil.ErrMalformedEntity,
		},
	}

	for desc, tc := range cases {
		stats, err := thingRepo.RetrieveStatsByGroups(context.Background(), tc.groupIDs)
		errMsg := fmt.Sprintf("%s: expected %s got %s\n", desc, tc.err, err)
		assert.True(t, errors.Contains(err, tc.err), errMsg)
		assert.Equal(t, tc.stats, stats, fmt.Sprintf("%s: stats mismatch\n", desc))
	}
}

func TestBackupAll(t *testing.T) {
	dbMiddleware := dbutil.NewDatabase(db)
	err := cleanTestTable(context.Background(), "things", dbMiddleware)
	assert.Nil(t, err, fmt.Sprintf("cleaning table 'things' expected to success %v", err))
	thingRepo := postgres.NewThingRepository(dbMiddleware)
	profileRepo := postgres.NewProfileRepository(dbMiddleware)

	group := createGroup(t, dbMiddleware)
	prID := generateUUID(t)

	p := things.Profile{
		ID:      prID,
		GroupID: group.ID,
		Name:    profileName,
	}
	_, err = profileRepo.Save(context.Background(), p)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	metaStr := `{"field1":"value1","field2":{"subfield11":"value2","subfield12":{"subfield121":"value3","subfield122":"value4"}}}`
	subMetaStr := `{"field2":{"subfield12":{"subfield121":"value3"}}}`

	metadata := things.Metadata{}
	json.Unmarshal([]byte(metaStr), &metadata)

	subMeta := things.Metadata{}
	json.Unmarshal([]byte(subMetaStr), &subMeta)

	metaNum := uint64(3)
	lat, lon := 45.25, 19.82
	location := &things.Location{Lat: &lat, Lon: &lon}
	ths := []things.Thing{}
	n := uint64(101)
	for i := uint64(0); i < n; i++ {
		suffix := i + 1
		key := generateUUID(t)
		require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))
		th := things.Thing{
			ID:              fmt.Sprintf("%s%012d", prefixID, suffix),
			GroupID:         group.ID,
			ProfileID:       prID,
			Name:            fmt.Sprintf("%s-%d", thingName, suffix),
			Key:             key,
			DefaultLocation: location,
		}
		if i < metaNum {
			th.Metadata = metadata
		}

		ths = append(ths, th)
	}

	_, err = thingRepo.Save(context.Background(), ths...)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

	cases := map[string]struct {
		size uint64
		err  error
	}{
		"retrieve all things": {
			size: n,
			err:  nil,
		},
	}

	for desc, tc := range cases {
		things, err := thingRepo.BackupAll(context.Background())
		size := uint64(len(things))
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", desc, tc.err, err))
		assert.Equal(t, tc.size, size, fmt.Sprintf("%s: expected size %d got %d\n", desc, tc.size, size))
		assert.Nil(t, err, fmt.Sprintf("%s: expected no error got %d\n", desc, err))
		for _, thing := range things {
			assert.Equal(t, location, thing.DefaultLocation,
				fmt.Sprintf("%s: unexpected default location", desc))
		}
	}
}

func TestRetrieveAll(t *testing.T) {
	dbMiddleware := dbutil.NewDatabase(db)
	err := cleanTestTable(context.Background(), "things", dbMiddleware)
	require.Nil(t, err, fmt.Sprintf("cleaning table 'things' expected to success %v", err))
	thingRepo := postgres.NewThingRepository(dbMiddleware)
	profileRepo := postgres.NewProfileRepository(dbMiddleware)

	group := createGroup(t, dbMiddleware)
	profile := things.Profile{
		ID:      generateUUID(t),
		GroupID: group.ID,
		Name:    profileName,
	}
	_, err = profileRepo.Save(context.Background(), profile)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	lat, lon := 45.25, 19.82
	location := &things.Location{Lat: &lat, Lon: &lon}
	n := uint64(5)
	ths := []things.Thing{}
	for i := uint64(0); i < n; i++ {
		suffix := i + 1
		th := things.Thing{
			ID:              fmt.Sprintf("%s%012d", prefixID, suffix),
			GroupID:         group.ID,
			ProfileID:       profile.ID,
			Name:            fmt.Sprintf("%s-%d", thingName, suffix),
			Key:             generateUUID(t),
			DefaultLocation: location,
		}
		ths = append(ths, th)
	}
	_, err = thingRepo.Save(context.Background(), ths...)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	cases := map[string]struct {
		pageMetadata things.PageMetadata
		size         uint64
	}{
		"retrieve all things": {
			pageMetadata: things.PageMetadata{
				Limit: n,
				Order: nameOrder,
				Dir:   ascDir,
			},
			size: n,
		},
		"retrieve subset of things": {
			pageMetadata: things.PageMetadata{
				Offset: 2,
				Limit:  n,
				Order:  nameOrder,
				Dir:    descDir,
			},
			size: n - 2,
		},
	}

	for desc, tc := range cases {
		page, err := thingRepo.RetrieveAll(context.Background(), tc.pageMetadata)
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error: %s", desc, err))
		size := uint64(len(page.Things))
		assert.Equal(t, tc.size, size,
			fmt.Sprintf("%s: expected size %d got %d", desc, tc.size, size))
		assert.Equal(t, n, page.Total,
			fmt.Sprintf("%s: expected total %d got %d", desc, n, page.Total))
		for _, th := range page.Things {
			assert.Equal(t, location, th.DefaultLocation,
				fmt.Sprintf("%s: unexpected default location", desc))
		}

		testSortThings(t, tc.pageMetadata, page.Things)
	}
}

func TestRetrieveByProfile(t *testing.T) {
	dbMiddleware := dbutil.NewDatabase(db)
	thingRepo := postgres.NewThingRepository(dbMiddleware)
	profileRepo := postgres.NewProfileRepository(dbMiddleware)

	n := uint64(101)
	group := createGroup(t, dbMiddleware)
	prID := generateUUID(t)

	p := things.Profile{
		ID:      prID,
		GroupID: group.ID,
		Name:    profileName,
	}
	_, err := profileRepo.Save(context.Background(), p)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	lat, lon := 45.25, 19.82
	location := &things.Location{Lat: &lat, Lon: &lon}
	var ths []things.Thing
	for i := uint64(0); i < n; i++ {
		suffix := n + i + 1
		thkey, err := idProvider.ID()
		require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))
		th := things.Thing{
			ID:              fmt.Sprintf("%s%012d", prefixID, suffix),
			GroupID:         group.ID,
			ProfileID:       prID,
			Name:            fmt.Sprintf("%s-%d", thingName, suffix),
			Key:             thkey,
			DefaultLocation: location,
		}
		ths = append(ths, th)
	}

	_, err = thingRepo.Save(context.Background(), ths...)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	nonexistentProfileID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("got unexpected error: %s", err))

	cases := map[string]struct {
		prID         string
		pageMetadata things.PageMetadata
		size         uint64
		err          error
	}{
		"retrieve all things by profile": {
			prID: prID,
			pageMetadata: things.PageMetadata{
				Offset: 0,
				Limit:  n,
				Dir:    descDir,
				Order:  idOrder,
			},
			size: n,
		},

		"retrieve all things by profile without limit": {
			prID: prID,
			pageMetadata: things.PageMetadata{
				Limit: 0,
				Dir:   descDir,
				Order: idOrder,
			},
			size: n,
		},
		"retrieve subset of things by profile": {
			prID: prID,
			pageMetadata: things.PageMetadata{
				Offset: n / 2,
				Limit:  n,
				Dir:    descDir,
				Order:  idOrder,
			},
			size: n - (n / 2),
		},
		"retrieve things by non-existing profile": {
			prID: nonexistentProfileID,
			pageMetadata: things.PageMetadata{
				Offset: 0,
				Limit:  n,
				Dir:    descDir,
				Order:  idOrder,
			},
			size: 0,
		},
		"retrieve things with malformed UUID": {
			prID: "wrong",
			pageMetadata: things.PageMetadata{
				Offset: 0,
				Limit:  n,
			},
			size: 0,
			err:  dbutil.ErrNotFound,
		},
		"retrieve all things by profile sorted by name ascendant": {
			prID: prID,
			pageMetadata: things.PageMetadata{
				Offset: 0,
				Limit:  n,
				Order:  nameOrder,
				Dir:    ascDir,
			},
			size: n,
		},
		"retrieve all things by profile sorted by name descendent": {
			prID: prID,
			pageMetadata: things.PageMetadata{
				Offset: 0,
				Limit:  n,
				Order:  nameOrder,
				Dir:    descDir,
			},
			size: n,
		},
	}

	for desc, tc := range cases {
		page, err := thingRepo.RetrieveByProfile(context.Background(), tc.prID, tc.pageMetadata)
		size := uint64(len(page.Things))
		assert.Equal(t, tc.size, size, fmt.Sprintf("%s: expected size %d got %d\n", desc, tc.size, size))
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected no error got %d\n", desc, err))

		for _, th := range page.Things {
			msg := fmt.Sprintf("%s: expected profile id %s got %s\n", desc, tc.prID, th.ProfileID)
			assert.Equal(t, tc.prID, th.ProfileID, msg)
			assert.Equal(t, location, th.DefaultLocation,
				fmt.Sprintf("%s: unexpected default location", desc))
		}

		// Check if Things by Profile list have been sorted properly
		testSortThings(t, tc.pageMetadata, page.Things)
	}
}

func TestRemoveThing(t *testing.T) {
	dbMiddleware := dbutil.NewDatabase(db)
	thingRepo := postgres.NewThingRepository(dbMiddleware)
	profileRepo := postgres.NewProfileRepository(dbMiddleware)

	group := createGroup(t, dbMiddleware)
	id := generateUUID(t)
	key := generateUUID(t)
	prID := generateUUID(t)

	p := things.Profile{
		ID:      prID,
		GroupID: group.ID,
		Name:    profileName,
	}
	_, err := profileRepo.Save(context.Background(), p)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	thing := things.Thing{
		ID:        id,
		GroupID:   group.ID,
		ProfileID: prID,
		Name:      thingName,
		Key:       key,
	}

	ths, _ := thingRepo.Save(context.Background(), thing)
	thing.ID = ths[0].ID

	var thingIDs []string
	for i := 0; i < 2; i++ {
		th := things.Thing{
			ID:        generateUUID(t),
			GroupID:   group.ID,
			ProfileID: prID,
			Name:      fmt.Sprintf("%s-%d", thingName, i),
			Key:       generateUUID(t),
		}
		_, err := thingRepo.Save(context.Background(), th)
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
		thingIDs = append(thingIDs, th.ID)
	}

	cases := []struct {
		desc        string
		thingIDs    []string
		retainedIDs []string
		err         error
	}{
		{
			desc:     "remove non-existing thing",
			thingIDs: []string{"wrong"},
			err:      dbutil.ErrRemoveEntity,
		},
		{
			desc:     "remove thing",
			thingIDs: []string{thing.ID},
			err:      nil,
		},
		{
			desc:        "remove things with a malformed id",
			thingIDs:    append([]string{"wrong"}, thingIDs...),
			retainedIDs: thingIDs,
			err:         dbutil.ErrRemoveEntity,
		},
		{
			desc:     "remove things",
			thingIDs: thingIDs,
			err:      nil,
		},
	}

	for _, tc := range cases {
		err := thingRepo.Remove(context.Background(), tc.thingIDs...)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err))

		for _, id := range tc.retainedIDs {
			_, err := thingRepo.RetrieveByID(context.Background(), id)
			assert.Nil(t, err, fmt.Sprintf("%s: expected %s retained got %s\n", tc.desc, id, err))
		}
	}

	for _, id := range append([]string{thing.ID}, thingIDs...) {
		_, err := thingRepo.RetrieveByID(context.Background(), id)
		assert.True(t, errors.Contains(err, dbutil.ErrNotFound), fmt.Sprintf("%s: %s\n", id, err))
	}
}

func TestUpdateExternalKey(t *testing.T) {
	dbMiddleware := dbutil.NewDatabase(db)
	thingRepo := postgres.NewThingRepository(dbMiddleware)
	profileRepo := postgres.NewProfileRepository(dbMiddleware)

	err := cleanTestTable(context.Background(), "things", dbMiddleware)
	assert.Nil(t, err, fmt.Sprintf("cleaning table 'things' expected to success %v", err))

	group := createGroup(t, dbMiddleware)

	p := things.Profile{
		ID:      generateUUID(t),
		GroupID: group.ID,
		Name:    profileName,
	}
	_, err = profileRepo.Save(context.Background(), p)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	thing := things.Thing{
		GroupID:   group.ID,
		ProfileID: p.ID,
		Name:      "thing",
		Key:       "123",
		ID:        generateUUID(t),
	}

	_, err = thingRepo.Save(context.Background(), thing)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	thing2 := things.Thing{
		GroupID:   group.ID,
		ProfileID: p.ID,
		Name:      "thing2",
		Key:       "456",
		ID:        generateUUID(t),
	}

	_, err = thingRepo.Save(context.Background(), thing2)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	cases := []struct {
		desc    string
		key     string
		thingID string
		err     error
	}{
		{
			desc:    "save external key",
			key:     "abc123",
			thingID: thing.ID,
			err:     nil,
		},
		{
			desc:    "save existing external key",
			key:     "abc123",
			thingID: thing2.ID,
			err:     dbutil.ErrConflict,
		},
		{
			desc:    "save external key of non-existent thing ID",
			key:     "def123",
			thingID: generateUUID(t),
			err:     dbutil.ErrNotFound,
		},
	}

	for _, tc := range cases {
		err := thingRepo.UpdateExternalKey(context.Background(), tc.key, tc.thingID)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err))
	}
}

func TestRemoveExternalKey(t *testing.T) {
	dbMiddleware := dbutil.NewDatabase(db)
	thingRepo := postgres.NewThingRepository(dbMiddleware)
	profileRepo := postgres.NewProfileRepository(dbMiddleware)

	err := cleanTestTable(context.Background(), "things", dbMiddleware)
	assert.Nil(t, err, fmt.Sprintf("cleaning table 'things' expected to success %v", err))

	group := createGroup(t, dbMiddleware)

	p := things.Profile{
		ID:      generateUUID(t),
		GroupID: group.ID,
		Name:    profileName,
	}
	_, err = profileRepo.Save(context.Background(), p)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	thing := things.Thing{
		GroupID:   group.ID,
		ProfileID: p.ID,
		Name:      "thing",
		ID:        generateUUID(t),
	}

	_, err = thingRepo.Save(context.Background(), thing)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	const externalKey = "abc12345"
	err = thingRepo.UpdateExternalKey(context.Background(), externalKey, thing.ID)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	cases := []struct {
		desc    string
		thingID string
		err     error
	}{
		{
			desc:    "remove external key",
			thingID: thing.ID,
			err:     nil,
		},
	}

	for _, tc := range cases {
		err := thingRepo.RemoveExternalKey(context.Background(), tc.thingID)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err))
	}
}

func testSortThings(t *testing.T, pm things.PageMetadata, ths []things.Thing) {
	if len(ths) < 1 {
		return
	}

	switch pm.Order {
	case "name":
		current := ths[0]
		for _, res := range ths {
			if pm.Dir == "asc" {
				assert.GreaterOrEqual(t, res.Name, current.Name)
			}
			if pm.Dir == "desc" {
				assert.GreaterOrEqual(t, current.Name, res.Name)
			}
			current = res
		}
	default:
		break
	}
}

func cleanTestTable(ctx context.Context, table string, db dbutil.Database) error {
	q := fmt.Sprintf(`DELETE FROM %s CASCADE;`, table)
	_, err := db.NamedExecContext(ctx, q, map[string]any{})
	return err
}
