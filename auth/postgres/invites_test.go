// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package postgres_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/MainfluxLabs/mainflux/auth"
	"github.com/MainfluxLabs/mainflux/auth/postgres"
	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const inviteExpiryTime = 24 * 7 * time.Hour

func TestSaveInvite(t *testing.T) {
	dbMiddleware := dbutil.NewDatabase(db)
	repoInvites := postgres.NewOrgInvitesRepo(dbMiddleware)
	repoOrgs := postgres.NewOrgRepo(dbMiddleware)

	orgID, err := idProvider.ID()
	assert.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	ownerID, err := idProvider.ID()
	assert.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	org := auth.Org{
		ID:          orgID,
		OwnerID:     ownerID,
		Name:        "org",
		Description: "org",
	}

	err = repoOrgs.Save(context.Background(), org)
	assert.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	var invites []auth.OrgInvite

	m := 5
	for i := 0; i < m; i++ {
		invID, err := idProvider.ID()
		assert.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

		inviteeID, err := idProvider.ID()
		assert.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

		inviterID, err := idProvider.ID()
		assert.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

		invites = append(invites, auth.OrgInvite{
			ID:          invID,
			InviteeID:   inviteeID,
			InviterID:   inviterID,
			OrgID:       org.ID,
			InviteeRole: auth.Viewer,
			CreatedAt:   time.Now(),
			ExpiresAt:   time.Now().Add(inviteExpiryTime),
			State:       auth.InviteStatePending,
		})
	}

	invID, err := idProvider.ID()
	assert.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))
	inviteeID, err := idProvider.ID()
	assert.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))
	inviterID, err := idProvider.ID()
	assert.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))
	expiredInvite := auth.OrgInvite{
		ID:          invID,
		InviteeID:   inviteeID,
		InviterID:   inviterID,
		OrgID:       org.ID,
		InviteeRole: auth.Editor,
		CreatedAt:   time.Now().Add(-2 * inviteExpiryTime),
		ExpiresAt:   time.Now().Add(-1 * inviteExpiryTime),
		State:       auth.InviteStatePending,
	}
	invites = append(invites, expiredInvite)

	alreadyInvitedInvite := invites[0]
	invID, err = idProvider.ID()
	assert.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	alreadyInvitedInvite.ID = invID

	var invalidOrgIDInvites []auth.OrgInvite
	for _, inv := range invites {
		inv.OrgID = "invalid"
		invalidOrgIDInvites = append(invalidOrgIDInvites, inv)
	}

	var emptyOrgIDInvites []auth.OrgInvite
	for _, inv := range invites {
		inv.OrgID = ""
		emptyOrgIDInvites = append(emptyOrgIDInvites, inv)
	}

	invID, err = idProvider.ID()
	assert.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	reinviteExpiredInvite := auth.OrgInvite{
		ID:          invID,
		InviteeID:   expiredInvite.InviteeID,
		InviterID:   expiredInvite.InviterID,
		OrgID:       expiredInvite.OrgID,
		InviteeRole: expiredInvite.InviteeRole,
		CreatedAt:   time.Now(),
		ExpiresAt:   time.Now().Add(inviteExpiryTime),
		State:       auth.InviteStatePending,
	}

	var groupInvites []auth.OrgInvite
	for i := 0; i < 2; i++ {
		invID, err := idProvider.ID()
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
		inviteeID, err := idProvider.ID()
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
		grID1, err := idProvider.ID()
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
		grID2, err := idProvider.ID()
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

		groupInvites = append(groupInvites, auth.OrgInvite{
			ID:          invID,
			InviteeID:   inviteeID,
			InviterID:   ownerID,
			OrgID:       org.ID,
			InviteeRole: auth.Viewer,
			CreatedAt:   time.Now(),
			ExpiresAt:   time.Now().Add(inviteExpiryTime),
			State:       auth.InviteStatePending,
			GroupInvites: []auth.GroupInvite{
				{GroupID: grID1, MemberRole: auth.Viewer},
				{GroupID: grID2, MemberRole: auth.Editor},
			},
		})
	}

	cases := []struct {
		desc    string
		invites []auth.OrgInvite
		err     error
	}{
		{
			desc:    "save invites",
			invites: invites,
			err:     nil,
		},
		{
			desc:    "save invite that already exists",
			invites: invites,
			err:     dbutil.ErrConflict,
		},
		{
			desc:    "save invite to same invitee by same inviter to same org",
			invites: []auth.OrgInvite{alreadyInvitedInvite},
			err:     dbutil.ErrConflict,
		},
		{
			desc:    "save invites with invalid org id",
			invites: invalidOrgIDInvites,
			err:     dbutil.ErrMalformedEntity,
		},
		{
			desc:    "save invites with empty org id",
			invites: emptyOrgIDInvites,
			err:     dbutil.ErrMalformedEntity,
		},
		{
			desc:    "save invite with same properties as existing expired invite",
			invites: []auth.OrgInvite{reinviteExpiredInvite},
			err:     nil,
		},
		{
			desc:    "save invites with group invites",
			invites: groupInvites,
			err:     nil,
		},
	}

	for _, tc := range cases {
		err := repoInvites.SaveOrgInvite(context.Background(), tc.invites...)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s, got %s\n", tc.desc, tc.err, err))
	}

	for _, inv := range groupInvites {
		saved, err := repoInvites.RetrieveOrgInviteByID(context.Background(), inv.ID)
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
		assert.ElementsMatch(t, inv.GroupInvites, saved.GroupInvites,
			fmt.Sprintf("expected group invites %v got %v", inv.GroupInvites, saved.GroupInvites))
	}
}

func TestSaveInviteKeepsDormantInvites(t *testing.T) {
	dbMiddleware := dbutil.NewDatabase(db)
	repoInvites := postgres.NewOrgInvitesRepo(dbMiddleware)
	repoOrgs := postgres.NewOrgRepo(dbMiddleware)

	orgID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	ownerID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	org := auth.Org{
		ID:          orgID,
		OwnerID:     ownerID,
		Name:        "org",
		Description: "org",
	}
	err = repoOrgs.Save(context.Background(), org)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	dormantID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	dormantInvite := auth.OrgInvite{
		ID:          dormantID,
		InviterID:   ownerID,
		OrgID:       org.ID,
		InviteeRole: auth.Viewer,
		CreatedAt:   time.Now().Add(-2 * inviteExpiryTime),
		ExpiresAt:   time.Now().Add(-1 * inviteExpiryTime),
		State:       auth.InviteStatePending,
	}
	err = repoInvites.SaveOrgInvite(context.Background(), dormantInvite)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	invID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	inviteeID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	invite := auth.OrgInvite{
		ID:          invID,
		InviteeID:   inviteeID,
		InviterID:   ownerID,
		OrgID:       org.ID,
		InviteeRole: auth.Viewer,
		CreatedAt:   time.Now(),
		ExpiresAt:   time.Now().Add(inviteExpiryTime),
		State:       auth.InviteStatePending,
	}
	err = repoInvites.SaveOrgInvite(context.Background(), invite)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	saved, err := repoInvites.RetrieveOrgInviteByID(context.Background(), dormantID)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	assert.Equal(t, auth.InviteStatePending, saved.State,
		fmt.Sprintf("dormant invite: expected state %s got %s", auth.InviteStatePending, saved.State))
}

func TestRevokeDormantOrgInvite(t *testing.T) {
	dbMiddleware := dbutil.NewDatabase(db)
	repoInvites := postgres.NewOrgInvitesRepo(dbMiddleware)
	repoOrgs := postgres.NewOrgRepo(dbMiddleware)

	orgID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	ownerID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	org := auth.Org{
		ID:          orgID,
		OwnerID:     ownerID,
		Name:        "org",
		Description: "org",
	}
	err = repoOrgs.Save(context.Background(), org)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	saveDormantInvite := func() (string, string) {
		orgInviteID, err := idProvider.ID()
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
		platformInviteID, err := idProvider.ID()
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

		err = repoInvites.SaveOrgInvite(context.Background(), auth.OrgInvite{
			ID:          orgInviteID,
			InviterID:   ownerID,
			OrgID:       org.ID,
			InviteeRole: auth.Viewer,
			CreatedAt:   time.Now(),
			ExpiresAt:   time.Now().Add(inviteExpiryTime),
			State:       auth.InviteStatePending,
		})
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
		ctx := context.Background()
		err = repoInvites.SaveDormantInviteRelation(ctx, orgInviteID, platformInviteID)
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

		return orgInviteID, platformInviteID
	}

	orgInviteID, platformInviteID := saveDormantInvite()
	_, otherPlatformInviteID := saveDormantInvite()
	unknownID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	cases := []struct {
		desc             string
		platformInviteID string
		revokedIDs       []string
		err              error
	}{
		{
			desc:             "revoke pending dormant org invite",
			platformInviteID: platformInviteID,
			revokedIDs:       []string{orgInviteID},
			err:              nil,
		},
		{
			desc:             "revoke already revoked dormant org invite",
			platformInviteID: platformInviteID,
			revokedIDs:       nil,
			err:              nil,
		},
		{
			desc:             "revoke for platform invite without org invite",
			platformInviteID: unknownID,
			revokedIDs:       nil,
			err:              nil,
		},
		{
			desc:             "revoke with malformed platform invite id",
			platformInviteID: "invalid",
			revokedIDs:       nil,
			err:              dbutil.ErrMalformedEntity,
		},
	}

	for _, tc := range cases {
		invites, err := repoInvites.RevokeDormantOrgInvite(context.Background(), tc.platformInviteID)
		msg := fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err)
		assert.True(t, errors.Contains(err, tc.err), msg)

		var revokedIDs []string
		for _, invite := range invites {
			revokedIDs = append(revokedIDs, invite.ID)
			msg = fmt.Sprintf("%s: expected org %s got %s", tc.desc, org.ID, invite.OrgID)
			assert.Equal(t, org.ID, invite.OrgID, msg)
		}
		msg = fmt.Sprintf("%s: expected %v got %v", tc.desc, tc.revokedIDs, revokedIDs)
		assert.Equal(t, tc.revokedIDs, revokedIDs, msg)
	}

	states := map[string]string{
		platformInviteID:      auth.InviteStateRevoked,
		otherPlatformInviteID: auth.InviteStatePending,
	}
	for id, state := range states {
		invite, err := repoInvites.RetrieveDormantOrgInviteByPlatformInvite(context.Background(), id)
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
		msg := fmt.Sprintf("expected state %s got %s", state, invite.State)
		assert.Equal(t, state, invite.State, msg)
	}
}

func TestRetrieveInviteByID(t *testing.T) {
	dbMiddleware := dbutil.NewDatabase(db)
	repoInvites := postgres.NewOrgInvitesRepo(dbMiddleware)
	repoOrgs := postgres.NewOrgRepo(dbMiddleware)

	orgID, err := idProvider.ID()
	assert.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	ownerID, err := idProvider.ID()
	assert.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	org := auth.Org{
		ID:          orgID,
		OwnerID:     ownerID,
		Name:        "org",
		Description: "org",
	}

	err = repoOrgs.Save(context.Background(), org)
	assert.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	var invites []auth.OrgInvite

	m := 5
	for i := 0; i < m; i++ {
		invID, err := idProvider.ID()
		assert.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

		inviteeID, err := idProvider.ID()
		assert.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

		inviterID, err := idProvider.ID()
		assert.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

		invites = append(invites, auth.OrgInvite{
			ID:          invID,
			InviteeID:   inviteeID,
			InviterID:   inviterID,
			OrgID:       org.ID,
			InviteeRole: auth.Viewer,
			CreatedAt:   time.Now(),
			ExpiresAt:   time.Now(),
			State:       auth.InviteStatePending,
		})
	}

	err = repoInvites.SaveOrgInvite(context.Background(), invites...)
	assert.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	nonExistentID, err := idProvider.ID()
	assert.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	cases := []struct {
		desc     string
		inviteID string
		err      error
	}{
		{
			desc:     "retrieve invite",
			inviteID: invites[1].ID,
			err:      nil,
		},
		{
			desc:     "retrieve invite with empty ID",
			inviteID: "",
			err:      dbutil.ErrMalformedEntity,
		},
		{
			desc:     "retrieve invite with invalid ID",
			inviteID: "invalid",
			err:      dbutil.ErrMalformedEntity,
		},
		{
			desc:     "retrieve invite with non-existent ID",
			inviteID: nonExistentID,
			err:      dbutil.ErrNotFound,
		},
	}

	for _, tc := range cases {
		_, err := repoInvites.RetrieveOrgInviteByID(context.Background(), tc.inviteID)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s, got %s\n", tc.desc, tc.err, err))
	}
}

func TestRemoveInvite(t *testing.T) {
	dbMiddleware := dbutil.NewDatabase(db)
	repoInvites := postgres.NewOrgInvitesRepo(dbMiddleware)
	repoOrgs := postgres.NewOrgRepo(dbMiddleware)

	orgID, err := idProvider.ID()
	assert.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	ownerID, err := idProvider.ID()
	assert.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	org := auth.Org{
		ID:          orgID,
		OwnerID:     ownerID,
		Name:        "org",
		Description: "org",
	}

	err = repoOrgs.Save(context.Background(), org)
	assert.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	var invites []auth.OrgInvite

	m := 5
	for i := 0; i < m; i++ {
		invID, err := idProvider.ID()
		assert.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

		inviteeID, err := idProvider.ID()
		assert.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

		inviterID, err := idProvider.ID()
		assert.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

		invites = append(invites, auth.OrgInvite{
			ID:          invID,
			InviteeID:   inviteeID,
			InviterID:   inviterID,
			OrgID:       org.ID,
			InviteeRole: auth.Viewer,
			CreatedAt:   time.Now(),
			ExpiresAt:   time.Now(),
			State:       auth.InviteStatePending,
		})
	}

	err = repoInvites.SaveOrgInvite(context.Background(), invites...)
	assert.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	nonExistentID, err := idProvider.ID()
	assert.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	cases := []struct {
		desc     string
		inviteID string
		err      error
	}{
		{
			desc:     "remove invite",
			inviteID: invites[1].ID,
			err:      nil,
		},
		{
			desc:     "remove invite with empty ID",
			inviteID: "",
			err:      dbutil.ErrMalformedEntity,
		},
		{
			desc:     "remove invite with invalid ID",
			inviteID: "invalid",
			err:      dbutil.ErrMalformedEntity,
		},
		{
			desc:     "remove invite with non-existent ID",
			inviteID: nonExistentID,
			err:      dbutil.ErrRemoveEntity,
		},
	}

	for _, tc := range cases {
		err := repoInvites.RemoveOrgInvite(context.Background(), tc.inviteID)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s, got %s\n", tc.desc, tc.err, err))
	}
}

func TestRetrieveByUserID(t *testing.T) {
	dbMiddleware := dbutil.NewDatabase(db)
	repoInvites := postgres.NewOrgInvitesRepo(dbMiddleware)
	repoOrgs := postgres.NewOrgRepo(dbMiddleware)

	m := 5

	var invites []auth.OrgInvite

	inviteeID, err := idProvider.ID()
	assert.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

	inviterID, err := idProvider.ID()
	assert.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

	for i := range m {
		orgID, err := idProvider.ID()
		assert.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

		ownerID, err := idProvider.ID()
		assert.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

		org := auth.Org{
			ID:          orgID,
			OwnerID:     ownerID,
			Name:        fmt.Sprintf("org%d", i),
			Description: fmt.Sprintf("org%d", i),
		}

		err = repoOrgs.Save(context.Background(), org)
		assert.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

		invID, err := idProvider.ID()
		assert.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

		invites = append(invites, auth.OrgInvite{
			ID:          invID,
			InviteeID:   inviteeID,
			InviterID:   inviterID,
			OrgID:       org.ID,
			InviteeRole: auth.Viewer,
			CreatedAt:   time.Now(),
			ExpiresAt:   time.Now().Add(inviteExpiryTime),
			State:       auth.InviteStatePending,
		})
	}

	err = repoInvites.SaveOrgInvite(context.Background(), invites...)
	assert.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

	cases := []struct {
		desc     string
		pm       auth.PageMetadata
		userType string
		userID   string
		size     int
		err      error
	}{
		{
			desc:     "retrieve all pending invites towards invitee",
			pm:       auth.PageMetadata{},
			userID:   inviteeID,
			userType: auth.UserTypeInvitee,
			size:     m,
			err:      nil,
		},
		{
			desc:     "retrieve 1 pending invite towards invitee",
			pm:       auth.PageMetadata{Limit: 1},
			userID:   inviteeID,
			userType: auth.UserTypeInvitee,
			size:     1,
			err:      nil,
		},
		{
			desc:     "retrieve pending invites with empty user id",
			pm:       auth.PageMetadata{Limit: 1},
			userID:   "",
			userType: auth.UserTypeInvitee,
			size:     0,
			err:      dbutil.ErrRetrieveEntity,
		},
		{
			desc:     "retrieve all sent invites by inviter",
			pm:       auth.PageMetadata{},
			userID:   inviterID,
			userType: auth.UserTypeInviter,
			size:     m,
			err:      nil,
		},
		{
			desc:     "retrieve 1 sent invite by inviter",
			pm:       auth.PageMetadata{Limit: 1},
			userID:   inviterID,
			userType: auth.UserTypeInviter,
			size:     1,
			err:      nil,
		},
	}

	for _, tc := range cases {
		invPage, err := repoInvites.RetrieveOrgInvitesByUser(context.Background(), tc.userType, tc.userID, tc.pm)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s, got %s\n", tc.desc, tc.err, err))
		assert.Equal(t, tc.size, len(invPage.Invites), fmt.Sprintf("%s: expected size %d got %d\n", tc.desc, tc.size, len(invPage.Invites)))
	}
}

func TestRetrieveOrgInviteUserIDs(t *testing.T) {
	repoInvites := postgres.NewOrgInvitesRepo(dbutil.NewDatabase(db))
	inviterID, firstInviteeID, secondInviteeID := saveInvitesOfInviter(t)

	cases := []struct {
		desc     string
		userType string
		userID   string
		ids      []string
		err      error
	}{
		{
			desc:     "retrieve distinct invitee ids without dormant invites",
			userType: auth.UserTypeInviter,
			userID:   inviterID,
			ids:      []string{firstInviteeID, secondInviteeID},
			err:      nil,
		},
		{
			desc:     "retrieve distinct inviter ids",
			userType: auth.UserTypeInvitee,
			userID:   firstInviteeID,
			ids:      []string{inviterID},
			err:      nil,
		},
		{
			desc:     "retrieve user ids for user without invites",
			userType: auth.UserTypeInvitee,
			userID:   inviterID,
			ids:      nil,
			err:      nil,
		},
		{
			desc:     "retrieve user ids with invalid user id",
			userType: auth.UserTypeInvitee,
			userID:   "invalid",
			ids:      nil,
			err:      dbutil.ErrMalformedEntity,
		},
	}

	for _, tc := range cases {
		ids, err := repoInvites.RetrieveOrgInviteUserIDs(context.Background(), tc.userType, tc.userID)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s, got %s\n", tc.desc, tc.err, err))
		assert.ElementsMatch(t, tc.ids, ids, fmt.Sprintf("%s: expected ids %v got %v\n", tc.desc, tc.ids, ids))
	}
}

func TestRetrieveInvitesByUserIDs(t *testing.T) {
	repoInvites := postgres.NewOrgInvitesRepo(dbutil.NewDatabase(db))
	inviterID, firstInviteeID, secondInviteeID := saveInvitesOfInviter(t)

	cases := []struct {
		desc    string
		pm      auth.PageMetadata
		userIDs []string
		size    int
		total   uint64
	}{
		{
			desc:    "retrieve invites by one user id",
			pm:      auth.PageMetadata{Limit: 10},
			userIDs: []string{secondInviteeID},
			size:    1,
			total:   1,
		},
		{
			desc:    "retrieve invites by several user ids",
			pm:      auth.PageMetadata{Limit: 10},
			userIDs: []string{firstInviteeID, secondInviteeID},
			size:    3,
			total:   3,
		},
		{
			desc:    "retrieve page of invites by user id",
			pm:      auth.PageMetadata{Limit: 1},
			userIDs: []string{firstInviteeID},
			size:    1,
			total:   2,
		},
		{
			desc:    "retrieve invites by user id and state",
			pm:      auth.PageMetadata{Limit: 10, State: auth.InviteStateRevoked},
			userIDs: []string{firstInviteeID},
			size:    0,
			total:   0,
		},
		{
			desc:    "retrieve invites without user ids",
			pm:      auth.PageMetadata{Limit: 10},
			userIDs: nil,
			size:    3,
			total:   3,
		},
	}

	for _, tc := range cases {
		page, err := repoInvites.RetrieveOrgInvitesByUser(context.Background(), auth.UserTypeInviter, inviterID, tc.pm, tc.userIDs...)
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error: %s", tc.desc, err))
		assert.Equal(t, tc.size, len(page.Invites), fmt.Sprintf("%s: expected size %d got %d\n", tc.desc, tc.size, len(page.Invites)))
		assert.Equal(t, tc.total, page.Total, fmt.Sprintf("%s: expected total %d got %d\n", tc.desc, tc.total, page.Total))
	}
}

// Saves two invites to the first invitee, one to the second, and a dormant one.
func saveInvitesOfInviter(t *testing.T) (string, string, string) {
	dbMiddleware := dbutil.NewDatabase(db)
	repoInvites := postgres.NewOrgInvitesRepo(dbMiddleware)
	repoOrgs := postgres.NewOrgRepo(dbMiddleware)

	newID := func() string {
		id, err := idProvider.ID()
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
		return id
	}

	inviterID, firstInviteeID, secondInviteeID := newID(), newID(), newID()

	for i, inviteeID := range []string{firstInviteeID, firstInviteeID, secondInviteeID, ""} {
		org := auth.Org{
			ID:          newID(),
			OwnerID:     inviterID,
			Name:        fmt.Sprintf("user-ids-org%d", i),
			Description: "org",
		}
		err := repoOrgs.Save(context.Background(), org)
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

		err = repoInvites.SaveOrgInvite(context.Background(), auth.OrgInvite{
			ID:          newID(),
			InviteeID:   inviteeID,
			InviterID:   inviterID,
			OrgID:       org.ID,
			InviteeRole: auth.Viewer,
			CreatedAt:   time.Now(),
			ExpiresAt:   time.Now().Add(inviteExpiryTime),
			State:       auth.InviteStatePending,
		})
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	}

	return inviterID, firstInviteeID, secondInviteeID
}
