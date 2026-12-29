// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package grpc_test

import (
	"context"
	"fmt"
	"maps"
	"testing"
	"time"

	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/things"
	grpcapi "github.com/MainfluxLabs/mainflux/things/api/grpc"
	"github.com/opentracing/opentracing-go/mocktracer"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

const wrongID = ""

var (
	thing   = things.Thing{Name: "test_app", Metadata: map[string]any{"test": "test"}}
	profile = things.Profile{Name: "test", Metadata: map[string]any{"test": "test", "config": things.Config{ContentType: "application/json"}}}
	group   = things.Group{Name: "test-group", Description: "test-group-desc"}
)

func TestGetPubConfigByKey(t *testing.T) {
	grs, err := svc.CreateGroups(context.Background(), token, orgID, group)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	grID := grs[0].ID

	pr := profile
	pr.Config = &domain.ProfileConfig{ContentType: "application/json", KafkaEnabled: true}
	prs, err := svc.CreateProfiles(context.Background(), token, grID, pr)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))
	prID := prs[0].ID

	thing.GroupID = grID
	ths, err := svc.CreateThings(context.Background(), token, prID, thing)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))
	thKey := ths[0].Key

	usersAddr := fmt.Sprintf("localhost:%d", port)
	conn, err := grpc.NewClient(usersAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))
	cli := grpcapi.NewClient(conn, mocktracer.New(), time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	cases := map[string]struct {
		key   string
		kafka bool
		code  codes.Code
	}{
		"check if thing can access existing profile": {
			key:   thKey,
			kafka: true,
			code:  codes.OK,
		},
		"check if thing with wrong access key can access existing profile": {
			key:  wrong,
			code: codes.NotFound,
		},
	}

	for desc, tc := range cases {
		pc, err := cli.GetPubConfigByKey(ctx, domain.ThingKey{Value: tc.key, Type: things.KeyTypeInternal})
		e, ok := status.FromError(err)
		assert.True(t, ok, "OK expected to be true")
		assert.Equal(t, tc.code, e.Code(), fmt.Sprintf("%s: expected %s got %s", desc, tc.code, e.Code()))
		if tc.code == codes.OK {
			assert.Equal(t, tc.kafka, pc.ProfileConfig.KafkaEnabled, fmt.Sprintf("%s: expected kafka enabled %t got %t", desc, tc.kafka, pc.ProfileConfig.KafkaEnabled))
		}
	}
}

func TestIdentify(t *testing.T) {
	grs, err := svc.CreateGroups(context.Background(), token, orgID, group)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	grID := grs[0].ID

	prs, err := svc.CreateProfiles(context.Background(), token, grID, profile)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))
	prID := prs[0].ID

	thing.GroupID = grID
	ths, err := svc.CreateThings(context.Background(), token, prID, thing)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))
	sth := ths[0]

	externalKey := "abc12345"
	err = svc.UpdateExternalKey(context.Background(), token, externalKey, sth.ID)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

	usersAddr := fmt.Sprintf("localhost:%d", port)
	conn, err := grpc.NewClient(usersAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))
	cli := grpcapi.NewClient(conn, mocktracer.New(), time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	cases := map[string]struct {
		key     string
		keyType string
		id      string
		code    codes.Code
	}{
		"identify thing using internal key": {
			key:     sth.Key,
			keyType: things.KeyTypeInternal,
			id:      sth.ID,
			code:    codes.OK,
		},
		"identify thing using invalid internal key": {
			key:     wrong,
			keyType: things.KeyTypeInternal,
			id:      wrongID,
			code:    codes.NotFound,
		},
		"identify thing using external key": {
			key:     externalKey,
			keyType: things.KeyTypeExternal,
			id:      sth.ID,
			code:    codes.OK,
		},
		"identify thing using invalid external key": {
			key:     wrong,
			keyType: things.KeyTypeExternal,
			id:      wrongID,
			code:    codes.NotFound,
		},
	}

	for desc, tc := range cases {
		id, err := cli.Identify(ctx, domain.ThingKey{Value: tc.key, Type: tc.keyType})
		e, ok := status.FromError(err)
		assert.True(t, ok, "OK expected to be true")
		assert.Equal(t, tc.id, id, fmt.Sprintf("%s: expected %s got %s", desc, tc.id, id))
		assert.Equal(t, tc.code, e.Code(), fmt.Sprintf("%s: expected %s got %s", desc, tc.code, e.Code()))
	}
}

func TestCanUserAccessThings(t *testing.T) {
	grs, err := svc.CreateGroups(context.Background(), token, orgID, things.Group{Name: "batch-access-group", Description: "batch-access-group-desc"})
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	grID := grs[0].ID

	prs, err := svc.CreateProfiles(context.Background(), token, grID, things.Profile{Name: "batch-access-profile"})
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))
	prID := prs[0].ID

	ths, err := svc.CreateThings(context.Background(), token, prID, things.Thing{Name: "batch-1"}, things.Thing{Name: "batch-2"})
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))
	thIDs := []string{ths[0].ID, ths[1].ID}

	otherGrs, err := svc.CreateGroups(context.Background(), token, orgID, things.Group{Name: "other-batch-access-group"})
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	otherGrID := otherGrs[0].ID

	usersAddr := fmt.Sprintf("localhost:%d", port)
	conn, err := grpc.NewClient(usersAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))
	cli := grpcapi.NewClient(conn, mocktracer.New(), time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	cases := map[string]struct {
		token   string
		ids     []string
		groupID string
		action  string
		code    codes.Code
	}{
		"check user access to things": {
			token:  token,
			ids:    thIDs,
			action: things.Viewer,
			code:   codes.OK,
		},
		"check user access to things with matching group id": {
			token:   token,
			ids:     thIDs,
			groupID: grID,
			action:  things.Viewer,
			code:    codes.OK,
		},
		"check user access to things with a group id they do not belong to": {
			token:   token,
			ids:     thIDs,
			groupID: otherGrID,
			action:  things.Viewer,
			code:    codes.PermissionDenied,
		},
		"check user access to things with a non-existing thing id": {
			token:  token,
			ids:    append([]string{wrong}, thIDs...),
			action: things.Viewer,
			code:   codes.NotFound,
		},
		"check user access to things with an empty list of ids": {
			token:  token,
			ids:    []string{},
			action: things.Viewer,
			code:   codes.InvalidArgument,
		},
		"check user access to things with an empty thing id": {
			token:  token,
			ids:    []string{""},
			action: things.Viewer,
			code:   codes.InvalidArgument,
		},
		"check user access to things with an invalid action": {
			token:  token,
			ids:    thIDs,
			action: wrong,
			code:   codes.InvalidArgument,
		},
		"check user access to things with an empty token": {
			token:  "",
			ids:    thIDs,
			action: things.Viewer,
			code:   codes.InvalidArgument,
		},
	}

	for desc, tc := range cases {
		err := cli.CanUserAccessThings(ctx, domain.UserAccessThingsReq{Token: tc.token, IDs: tc.ids, GroupID: tc.groupID, Action: tc.action})
		e, ok := status.FromError(err)
		assert.True(t, ok, "OK expected to be true")
		assert.Equal(t, tc.code, e.Code(), fmt.Sprintf("%s: expected %s got %s", desc, tc.code, e.Code()))
	}
}

func TestGetGroupIDsByThings(t *testing.T) {
	grs, err := svc.CreateGroups(context.Background(), token, orgID, things.Group{Name: "batch-lookup-group"})
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	grID := grs[0].ID

	prs, err := svc.CreateProfiles(context.Background(), token, grID, things.Profile{Name: "batch-lookup-profile"})
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))
	prID := prs[0].ID

	ths, err := svc.CreateThings(context.Background(), token, prID, things.Thing{Name: "lookup-1"}, things.Thing{Name: "lookup-2"})
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

	usersAddr := fmt.Sprintf("localhost:%d", port)
	conn, err := grpc.NewClient(usersAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))
	cli := grpcapi.NewClient(conn, mocktracer.New(), time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	cases := map[string]struct {
		ids      []string
		groupIDs map[string]string
		code     codes.Code
	}{
		"get group ids by thing ids": {
			ids:      []string{ths[0].ID, ths[1].ID},
			groupIDs: map[string]string{ths[0].ID: grID, ths[1].ID: grID},
			code:     codes.OK,
		},
		"get group ids by existing and non-existing thing ids": {
			ids:      []string{ths[0].ID, wrong},
			groupIDs: map[string]string{ths[0].ID: grID},
			code:     codes.OK,
		},
		"get group ids by non-existing thing ids": {
			ids:      []string{wrong},
			groupIDs: map[string]string{},
			code:     codes.OK,
		},
		"get group ids by empty list of thing ids": {
			ids:      []string{},
			groupIDs: map[string]string{},
			code:     codes.OK,
		},
	}

	for desc, tc := range cases {
		groupIDs, err := cli.GetGroupIDsByThings(ctx, tc.ids)
		e, ok := status.FromError(err)
		assert.True(t, ok, "OK expected to be true")
		assert.Equal(t, tc.code, e.Code(), fmt.Sprintf("%s: expected %s got %s", desc, tc.code, e.Code()))
		assert.True(t, maps.Equal(tc.groupIDs, groupIDs), fmt.Sprintf("%s: expected %v got %v", desc, tc.groupIDs, groupIDs))
	}
}

func TestRemoveGroupMembershipsByOrg(t *testing.T) {
	grs, err := svc.CreateGroups(context.Background(), token, orgID, group)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	memberID := "574106f7-030e-4881-8ab0-151195c29f94"
	gm := things.GroupMembership{
		MemberID: memberID,
		GroupID:  grs[0].ID,
		Role:     things.Viewer,
	}
	err = svc.CreateGroupMembershipsInternal(context.Background(), gm)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	thingsAddr := fmt.Sprintf("localhost:%d", port)
	creds := grpc.WithTransportCredentials(insecure.NewCredentials())
	conn, err := grpc.NewClient(thingsAddr, creds)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))
	cli := grpcapi.NewClient(conn, mocktracer.New(), time.Second)

	cases := []struct {
		desc      string
		orgID     string
		memberIDs []string
		code      codes.Code
	}{
		{
			desc:      "remove group memberships by org",
			orgID:     orgID,
			memberIDs: []string{memberID},
			code:      codes.OK,
		},
		{
			desc:      "remove group memberships by org without org id",
			orgID:     "",
			memberIDs: []string{memberID},
			code:      codes.InvalidArgument,
		},
		{
			desc:      "remove group memberships by org without member ids",
			orgID:     orgID,
			memberIDs: []string{},
			code:      codes.InvalidArgument,
		},
		{
			desc:      "remove group memberships by org with empty member id",
			orgID:     orgID,
			memberIDs: []string{""},
			code:      codes.InvalidArgument,
		},
	}

	for _, tc := range cases {
		err := cli.RemoveGroupMembershipsByOrg(context.Background(), tc.orgID, tc.memberIDs...)
		e, ok := status.FromError(err)
		assert.True(t, ok, "gRPC status can't be extracted from the error")
		msg := fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.code, e.Code())
		assert.Equal(t, tc.code, e.Code(), msg)
	}
}

func TestGetThingIDsByGroup(t *testing.T) {
	thingIDsGroup := things.Group{Name: "thing-ids-group"}
	grs, err := svc.CreateGroups(context.Background(), token, orgID, thingIDsGroup)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	grID := grs[0].ID

	thingIDsProfile := things.Profile{Name: "thing-ids-profile"}
	prs, err := svc.CreateProfiles(context.Background(), token, grID, thingIDsProfile)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))
	prID := prs[0].ID

	firstThing := things.Thing{Name: "thing-ids-1"}
	secondThing := things.Thing{Name: "thing-ids-2"}
	ths, err := svc.CreateThings(context.Background(), token, prID, firstThing, secondThing)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))
	thIDs := []string{ths[0].ID, ths[1].ID}

	thingsAddr := fmt.Sprintf("localhost:%d", port)
	creds := grpc.WithTransportCredentials(insecure.NewCredentials())
	conn, err := grpc.NewClient(thingsAddr, creds)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))
	cli := grpcapi.NewClient(conn, mocktracer.New(), time.Second)

	cases := []struct {
		desc     string
		req      domain.UserAccessReq
		thingIDs []string
		code     codes.Code
	}{
		{
			desc:     "get thing ids by group",
			req:      domain.UserAccessReq{Token: token, ID: grID, Action: things.Viewer},
			thingIDs: thIDs,
			code:     codes.OK,
		},
		{
			desc: "get thing ids by group with wrong credentials",
			req:  domain.UserAccessReq{Token: wrong, ID: grID, Action: things.Viewer},
			code: codes.Unauthenticated,
		},
		{
			desc: "get thing ids by non-existing group",
			req:  domain.UserAccessReq{Token: token, ID: wrong, Action: things.Viewer},
			code: codes.NotFound,
		},
		{
			desc: "get thing ids by group without group id",
			req:  domain.UserAccessReq{Token: token, ID: "", Action: things.Viewer},
			code: codes.InvalidArgument,
		},
		{
			desc: "get thing ids by group with invalid action",
			req:  domain.UserAccessReq{Token: token, ID: grID, Action: wrong},
			code: codes.InvalidArgument,
		},
		{
			desc: "get thing ids by group with empty token",
			req:  domain.UserAccessReq{Token: "", ID: grID, Action: things.Viewer},
			code: codes.InvalidArgument,
		},
	}

	for _, tc := range cases {
		thingIDs, err := cli.GetThingIDsByGroup(context.Background(), tc.req)
		e, ok := status.FromError(err)
		assert.True(t, ok, "gRPC status can't be extracted from the error")
		msg := fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.code, e.Code())
		assert.Equal(t, tc.code, e.Code(), msg)
		idsMsg := fmt.Sprintf("%s: expected %v got %v", tc.desc, tc.thingIDs, thingIDs)
		assert.ElementsMatch(t, tc.thingIDs, thingIDs, idsMsg)
	}
}

func TestGetThingIDsByOrg(t *testing.T) {
	thingIDsGroup := things.Group{Name: "org-thing-ids-group"}
	grs, err := svc.CreateGroups(context.Background(), token, orgID, thingIDsGroup)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	grID := grs[0].ID

	thingIDsProfile := things.Profile{Name: "org-thing-ids-profile"}
	prs, err := svc.CreateProfiles(context.Background(), token, grID, thingIDsProfile)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))
	prID := prs[0].ID

	orgThing := things.Thing{Name: "org-thing-ids-1"}
	ths, err := svc.CreateThings(context.Background(), token, prID, orgThing)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

	thingsAddr := fmt.Sprintf("localhost:%d", port)
	creds := grpc.WithTransportCredentials(insecure.NewCredentials())
	conn, err := grpc.NewClient(thingsAddr, creds)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))
	cli := grpcapi.NewClient(conn, mocktracer.New(), time.Second)

	// Other tests add things to the same org, so a successful case checks only the new thing.
	cases := []struct {
		desc    string
		req     domain.OrgAccessReq
		thingID string
		code    codes.Code
	}{
		{
			desc:    "get thing ids by org",
			req:     domain.OrgAccessReq{Token: token, OrgID: orgID},
			thingID: ths[0].ID,
			code:    codes.OK,
		},
		{
			desc: "get thing ids by org with wrong credentials",
			req:  domain.OrgAccessReq{Token: wrong, OrgID: orgID},
			code: codes.Unauthenticated,
		},
		{
			desc: "get thing ids by org without org id",
			req:  domain.OrgAccessReq{Token: token, OrgID: ""},
			code: codes.InvalidArgument,
		},
		{
			desc: "get thing ids by org with empty token",
			req:  domain.OrgAccessReq{Token: "", OrgID: orgID},
			code: codes.InvalidArgument,
		},
	}

	for _, tc := range cases {
		thingIDs, err := cli.GetThingIDsByOrg(context.Background(), tc.req)
		e, ok := status.FromError(err)
		assert.True(t, ok, "gRPC status can't be extracted from the error")
		msg := fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.code, e.Code())
		assert.Equal(t, tc.code, e.Code(), msg)
		if tc.thingID != "" {
			idsMsg := fmt.Sprintf("%s: expected %s in %v", tc.desc, tc.thingID, thingIDs)
			assert.Contains(t, thingIDs, tc.thingID, idsMsg)
		}
	}
}
