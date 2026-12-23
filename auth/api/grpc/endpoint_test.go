// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package grpc_test

import (
	"context"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/MainfluxLabs/mainflux/auth"
	grpcapi "github.com/MainfluxLabs/mainflux/auth/api/grpc"
	"github.com/MainfluxLabs/mainflux/auth/jwt"
	"github.com/MainfluxLabs/mainflux/auth/mocks"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"github.com/opentracing/opentracing-go/mocktracer"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

const (
	port               = 8081
	secret             = "secret"
	email              = "test@example.com"
	id                 = "testID"
	orgID              = "orgID"
	adminID            = "adminID"
	adminEmail         = "admin@example.com"
	viewerID           = "viewerID"
	viewerEmail        = "viewer@example.com"
	loginDuration      = 30 * time.Minute
	maxSessionDuration = 168 * time.Hour
	inviteDuration     = 7 * 24 * time.Hour
)

var (
	svc         auth.Service
	membersMock auth.OrgMembershipsRepository
)

func newService() auth.Service {
	repo := mocks.NewKeyRepository()
	roles := mocks.NewRolesRepository()
	membersMock = mocks.NewOrgMembershipsRepository()
	idProvider := uuid.NewMock()
	t := jwt.New(secret)

	return auth.New(nil, nil, nil, repo, mocks.NewSessionRepository(), roles, membersMock, mocks.NewInvitesRepository(), nil, nil, idProvider, t, loginDuration, maxSessionDuration, inviteDuration)
}

func startGRPCServer(svc auth.Service, port int) {
	listener, _ := net.Listen("tcp", fmt.Sprintf(":%d", port))
	server := grpc.NewServer()
	protomfx.RegisterAuthServiceServer(server, grpcapi.NewServer(mocktracer.New(), svc))
	go server.Serve(listener)
}

func TestIssue(t *testing.T) {
	authAddr := fmt.Sprintf("localhost:%d", port)
	conn, _ := grpc.NewClient(authAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	client := grpcapi.NewClient(conn, mocktracer.New(), time.Second)

	cases := []struct {
		desc  string
		id    string
		email string
		kind  uint32
		err   error
		code  codes.Code
	}{
		{
			desc:  "issue for user with valid token",
			id:    id,
			email: email,
			kind:  auth.LoginKey,
			err:   nil,
			code:  codes.OK,
		},
		{
			desc:  "issue recovery key",
			id:    id,
			email: email,
			kind:  auth.RecoveryKey,
			err:   nil,
			code:  codes.OK,
		},
		{
			desc:  "issue API key unauthenticated",
			id:    id,
			email: email,
			kind:  auth.APIKey,
			err:   nil,
			code:  codes.Unauthenticated,
		},
		{
			desc:  "issue for invalid key type",
			id:    id,
			email: email,
			kind:  32,
			err:   status.Error(codes.InvalidArgument, "received invalid token request"),
			code:  codes.InvalidArgument,
		},
		{
			desc:  "issue for user that exist",
			id:    "",
			email: "",
			kind:  auth.APIKey,
			err:   status.Error(codes.Unauthenticated, "unauthenticated access"),
			code:  codes.Unauthenticated,
		},
	}

	for _, tc := range cases {
		_, err := client.Issue(context.Background(), tc.id, tc.email, tc.kind)
		e, ok := status.FromError(err)
		assert.True(t, ok, "gRPC status can't be extracted from the error")
		assert.Equal(t, tc.code, e.Code(), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.code, e.Code()))
	}
}

func TestIdentify(t *testing.T) {
	_, userToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: id, Subject: email})
	require.Nil(t, err, fmt.Sprintf("Issuing user key expected to succeed: %s", err))

	_, recoveryToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.RecoveryKey, IssuedAt: time.Now(), IssuerID: id, Subject: email})
	require.Nil(t, err, fmt.Sprintf("Issuing recovery key expected to succeed: %s", err))

	_, apiToken, err := svc.Issue(context.Background(), userToken, auth.Key{Type: auth.APIKey, IssuedAt: time.Now(), ExpiresAt: time.Now().Add(time.Minute), IssuerID: id, Subject: email})
	require.Nil(t, err, fmt.Sprintf("Issuing API key expected to succeed: %s", err))

	_, expiredAPIToken, err := svc.Issue(context.Background(), userToken, auth.Key{Type: auth.APIKey, IssuedAt: time.Now(), ExpiresAt: time.Now().Add(-time.Minute), IssuerID: id, Subject: email})
	require.Nil(t, err, fmt.Sprintf("Issuing expired API key expected to succeed: %s", err))

	authAddr := fmt.Sprintf("localhost:%d", port)
	conn, _ := grpc.NewClient(authAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	client := grpcapi.NewClient(conn, mocktracer.New(), time.Second)

	cases := []struct {
		desc  string
		token string
		idt   domain.Identity
		err   error
		code  codes.Code
	}{
		{
			desc:  "identify user with expired API token",
			token: expiredAPIToken,
			idt:   domain.Identity{},
			err:   status.Error(codes.Unauthenticated, "use of expired API key"),
			code:  codes.Unauthenticated,
		},
		{
			desc:  "identify user with user token",
			token: userToken,
			idt:   domain.Identity{Email: email, ID: id},
			err:   nil,
			code:  codes.OK,
		},
		{
			desc:  "identify user with recovery token",
			token: recoveryToken,
			idt:   domain.Identity{},
			err:   status.Error(codes.Unauthenticated, "unauthenticated access"),
			code:  codes.Unauthenticated,
		},
		{
			desc:  "identify user with API token",
			token: apiToken,
			idt:   domain.Identity{Email: email, ID: id},
			err:   nil,
			code:  codes.OK,
		},
		{
			desc:  "identify user with invalid user token",
			token: "invalid",
			idt:   domain.Identity{},
			err:   status.Error(codes.Unauthenticated, "unauthenticated access"),
			code:  codes.Unauthenticated,
		},
		{
			desc:  "identify user with empty token",
			token: "",
			idt:   domain.Identity{},
			err:   status.Error(codes.InvalidArgument, "received invalid token request"),
			code:  codes.Unauthenticated,
		},
	}

	for _, tc := range cases {
		idt, err := client.Identify(context.Background(), tc.token)
		if err == nil {
			assert.Equal(t, tc.idt, idt, fmt.Sprintf("%s: expected %v got %v", tc.desc, tc.idt, idt))
		}
		e, ok := status.FromError(err)
		assert.True(t, ok, "gRPC status can't be extracted from the error")
		assert.Equal(t, tc.code, e.Code(), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.code, e.Code()))
	}
}

func TestIdentifyRecovery(t *testing.T) {
	_, userToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: id, Subject: email})
	require.Nil(t, err, fmt.Sprintf("Issuing user key expected to succeed: %s", err))

	_, recoveryToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.RecoveryKey, IssuedAt: time.Now(), IssuerID: id, Subject: email})
	require.Nil(t, err, fmt.Sprintf("Issuing recovery key expected to succeed: %s", err))

	_, apiToken, err := svc.Issue(context.Background(), userToken, auth.Key{Type: auth.APIKey, IssuedAt: time.Now(), ExpiresAt: time.Now().Add(time.Minute), IssuerID: id, Subject: email})
	require.Nil(t, err, fmt.Sprintf("Issuing API key expected to succeed: %s", err))

	authAddr := fmt.Sprintf("localhost:%d", port)
	conn, _ := grpc.NewClient(authAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	client := grpcapi.NewClient(conn, mocktracer.New(), time.Second)

	cases := []struct {
		desc  string
		token string
		idt   domain.Identity
		code  codes.Code
	}{
		{
			desc:  "identify user with recovery token",
			token: recoveryToken,
			idt:   domain.Identity{Email: email, ID: id},
			code:  codes.OK,
		},
		{
			desc:  "identify user with user token",
			token: userToken,
			idt:   domain.Identity{},
			code:  codes.Unauthenticated,
		},
		{
			desc:  "identify user with API token",
			token: apiToken,
			idt:   domain.Identity{},
			code:  codes.Unauthenticated,
		},
		{
			desc:  "identify user with invalid token",
			token: "invalid",
			idt:   domain.Identity{},
			code:  codes.Unauthenticated,
		},
		{
			desc:  "identify user with empty token",
			token: "",
			idt:   domain.Identity{},
			code:  codes.Unauthenticated,
		},
	}

	for _, tc := range cases {
		idt, err := client.IdentifyRecovery(context.Background(), tc.token)
		assert.Equal(t, tc.idt, idt, fmt.Sprintf("%s: expected %v got %v", tc.desc, tc.idt, idt))
		e, ok := status.FromError(err)
		assert.True(t, ok, "gRPC status can't be extracted from the error")
		assert.Equal(t, tc.code, e.Code(), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.code, e.Code()))
	}
}

func TestAuthorize(t *testing.T) {
	_, userToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: id, Subject: email})
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	_, adminToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: adminID, Subject: adminEmail})
	require.Nil(t, err, fmt.Sprintf("Issuing admin login key expected to succeed: %s", err))

	err = svc.AssignRole(context.Background(), adminID, auth.PlatformAdmin)
	require.Nil(t, err, fmt.Sprintf("Assigning admin role expected to succeed: %s", err))

	_, viewerToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: viewerID, Subject: viewerEmail})
	require.Nil(t, err, fmt.Sprintf("Issuing viewer login key expected to succeed: %s", err))

	err = membersMock.Save(context.Background(), auth.OrgMembership{MemberID: viewerID, OrgID: orgID, Role: auth.Viewer})
	require.Nil(t, err, fmt.Sprintf("Saving org membership expected to succeed: %s", err))

	authAddr := fmt.Sprintf("localhost:%d", port)
	conn, _ := grpc.NewClient(authAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	client := grpcapi.NewClient(conn, mocktracer.New(), time.Second)

	cases := []struct {
		desc string
		ar   domain.AuthzReq
		code codes.Code
	}{
		{
			desc: "authorize with empty token",
			ar:   domain.AuthzReq{Token: "", Subject: auth.PlatformSub},
			code: codes.Unauthenticated,
		},
		{
			desc: "authorize with invalid token",
			ar:   domain.AuthzReq{Token: "invalid", Subject: auth.PlatformSub},
			code: codes.Unauthenticated,
		},
		{
			desc: "authorize with invalid subject",
			ar:   domain.AuthzReq{Token: userToken, Subject: "invalid"},
			code: codes.Internal,
		},
		{
			desc: "authorize with valid token, non-admin user",
			ar:   domain.AuthzReq{Token: userToken, Subject: auth.PlatformSub},
			code: codes.PermissionDenied,
		},
		{
			desc: "authorize with valid token, admin user",
			ar:   domain.AuthzReq{Token: adminToken, Subject: auth.PlatformSub},
			code: codes.OK,
		},
		{
			desc: "authorize org member with no membership",
			ar:   domain.AuthzReq{Token: userToken, Subject: auth.OrgSub, Object: orgID, Action: auth.Viewer},
			code: codes.NotFound,
		},
		{
			desc: "authorize org member with viewer role and viewer action",
			ar:   domain.AuthzReq{Token: viewerToken, Subject: auth.OrgSub, Object: orgID, Action: auth.Viewer},
			code: codes.OK,
		},
		{
			desc: "authorize org member with viewer role and editor action",
			ar:   domain.AuthzReq{Token: viewerToken, Subject: auth.OrgSub, Object: orgID, Action: auth.Editor},
			code: codes.PermissionDenied,
		},
		{
			desc: "authorize admin user via org subject",
			ar:   domain.AuthzReq{Token: adminToken, Subject: auth.OrgSub, Object: orgID, Action: auth.Owner},
			code: codes.OK,
		},
	}

	for _, tc := range cases {
		err := client.Authorize(context.Background(), tc.ar)
		e, ok := status.FromError(err)
		assert.True(t, ok, "gRPC status can't be extracted from the error")
		assert.Equal(t, tc.code, e.Code(), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.code, e.Code()))
	}
}

func TestGetAdminsByOrg(t *testing.T) {
	adminsOrgID := "adminsOrgID"
	oms := []auth.OrgMembership{
		{
			MemberID: "ownerID",
			OrgID:    adminsOrgID,
			Role:     auth.Owner,
		},
		{
			MemberID: "orgAdminID",
			OrgID:    adminsOrgID,
			Role:     auth.Admin,
		},
		{
			MemberID: "editorID",
			OrgID:    adminsOrgID,
			Role:     auth.Editor,
		},
	}
	err := membersMock.Save(context.Background(), oms...)
	require.Nil(t, err, fmt.Sprintf("Saving org memberships expected to succeed: %s", err))

	authAddr := fmt.Sprintf("localhost:%d", port)
	conn, _ := grpc.NewClient(authAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	client := grpcapi.NewClient(conn, mocktracer.New(), time.Second)

	cases := []struct {
		desc  string
		orgID string
		roles map[string]string
		code  codes.Code
	}{
		{
			desc:  "get admins by org",
			orgID: adminsOrgID,
			roles: map[string]string{
				"ownerID":    auth.Owner,
				"orgAdminID": auth.Admin,
			},
			code: codes.OK,
		},
		{
			desc:  "get admins by org without admins",
			orgID: "unknownOrgID",
			roles: map[string]string{},
			code:  codes.OK,
		},
		{
			desc:  "get admins by org without org id",
			orgID: "",
			roles: map[string]string{},
			code:  codes.InvalidArgument,
		},
	}

	for _, tc := range cases {
		admins, err := client.GetAdminsByOrg(context.Background(), tc.orgID)
		roles := make(map[string]string)
		for _, om := range admins {
			roles[om.MemberID] = om.Role
		}
		msg := fmt.Sprintf("%s: expected %v got %v", tc.desc, tc.roles, roles)
		assert.Equal(t, tc.roles, roles, msg)
		e, ok := status.FromError(err)
		assert.True(t, ok, "gRPC status can't be extracted from the error")
		msg = fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.code, e.Code())
		assert.Equal(t, tc.code, e.Code(), msg)
	}
}

func TestGetOrgIDsByAdmin(t *testing.T) {
	memberID := "multiOrgMemberID"
	roleByOrgID := map[string]string{
		"ownedOrgID":  auth.Owner,
		"adminOrgID":  auth.Admin,
		"editorOrgID": auth.Editor,
		"viewerOrgID": auth.Viewer,
	}
	for orgID, role := range roleByOrgID {
		om := auth.OrgMembership{
			MemberID: memberID,
			OrgID:    orgID,
			Role:     role,
		}
		err := membersMock.Save(context.Background(), om)
		require.Nil(t, err, fmt.Sprintf("Saving org membership expected to succeed: %s", err))
	}

	authAddr := fmt.Sprintf("localhost:%d", port)
	conn, _ := grpc.NewClient(authAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	client := grpcapi.NewClient(conn, mocktracer.New(), time.Second)

	cases := []struct {
		desc     string
		memberID string
		orgIDs   []string
		code     codes.Code
	}{
		{
			desc:     "get org ids by admin",
			memberID: memberID,
			orgIDs:   []string{"ownedOrgID", "adminOrgID"},
			code:     codes.OK,
		},
		{
			desc:     "get org ids by admin without orgs",
			memberID: "unknownMemberID",
			orgIDs:   nil,
			code:     codes.OK,
		},
		{
			desc:     "get org ids by admin without member id",
			memberID: "",
			orgIDs:   nil,
			code:     codes.InvalidArgument,
		},
	}

	for _, tc := range cases {
		orgIDs, err := client.GetOrgIDsByAdmin(context.Background(), tc.memberID)
		msg := fmt.Sprintf("%s: expected %v got %v", tc.desc, tc.orgIDs, orgIDs)
		assert.ElementsMatch(t, tc.orgIDs, orgIDs, msg)
		e, ok := status.FromError(err)
		assert.True(t, ok, "gRPC status can't be extracted from the error")
		msg = fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.code, e.Code())
		assert.Equal(t, tc.code, e.Code(), msg)
	}
}

func TestGetOrgMembership(t *testing.T) {
	membershipOrgID := "membershipOrgID"
	memberID := "membershipMemberID"
	om := auth.OrgMembership{MemberID: memberID, OrgID: membershipOrgID, Role: auth.Editor}
	err := membersMock.Save(context.Background(), om)
	require.Nil(t, err, fmt.Sprintf("Saving org membership expected to succeed: %s", err))

	authAddr := fmt.Sprintf("localhost:%d", port)
	conn, _ := grpc.NewClient(authAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	client := grpcapi.NewClient(conn, mocktracer.New(), time.Second)

	cases := []struct {
		desc     string
		orgID    string
		memberID string
		role     string
		code     codes.Code
	}{
		{
			desc:     "get org membership",
			orgID:    membershipOrgID,
			memberID: memberID,
			role:     auth.Editor,
			code:     codes.OK,
		},
		{
			desc:     "get org membership of non-member",
			orgID:    membershipOrgID,
			memberID: "unknownMemberID",
			role:     "",
			code:     codes.OK,
		},
		{
			desc:     "get org membership without org id",
			orgID:    "",
			memberID: memberID,
			role:     "",
			code:     codes.InvalidArgument,
		},
		{
			desc:     "get org membership without member id",
			orgID:    membershipOrgID,
			memberID: "",
			role:     "",
			code:     codes.InvalidArgument,
		},
	}

	for _, tc := range cases {
		om, err := client.GetOrgMembership(context.Background(), tc.orgID, tc.memberID)
		msg := fmt.Sprintf("%s: expected role %s got %s", tc.desc, tc.role, om.Role)
		assert.Equal(t, tc.role, om.Role, msg)
		e, ok := status.FromError(err)
		assert.True(t, ok, "gRPC status can't be extracted from the error")
		msg = fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.code, e.Code())
		assert.Equal(t, tc.code, e.Code(), msg)
	}
}

func TestCreateDormantOrgInvite(t *testing.T) {
	authAddr := fmt.Sprintf("localhost:%d", port)
	conn, _ := grpc.NewClient(authAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	client := grpcapi.NewClient(conn, mocktracer.New(), time.Second)

	gis := []domain.GroupInvite{
		{
			GroupID:    "groupID",
			MemberRole: auth.Viewer,
		},
	}

	platformInviteID := "platformInviteID"
	ctx := context.Background()
	err := client.CreateDormantOrgInvite(ctx, "token", orgID, auth.Admin, platformInviteID, gis)
	e, ok := status.FromError(err)
	assert.True(t, ok, "gRPC status can't be extracted from the error")
	desc := "create dormant org invite with admin role and group invites"
	msg := fmt.Sprintf("%s: expected %s got %s", desc, codes.InvalidArgument, e.Code())
	assert.Equal(t, codes.InvalidArgument, e.Code(), msg)
}

func TestRevokeDormantOrgInvite(t *testing.T) {
	adminID := "revokeDormantAdminID"
	err := svc.AssignRole(context.Background(), adminID, auth.PlatformAdmin)
	require.Nil(t, err, fmt.Sprintf("Assigning role expected to succeed: %s", err))

	adminKey := auth.Key{
		Type:     auth.LoginKey,
		IssuedAt: time.Now(),
		IssuerID: adminID,
		Subject:  "admin@example.com",
	}
	_, adminToken, err := svc.Issue(context.Background(), "", adminKey)
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	userKey := auth.Key{
		Type:     auth.LoginKey,
		IssuedAt: time.Now(),
		IssuerID: "revokeDormantUserID",
		Subject:  "user@example.com",
	}
	_, userToken, err := svc.Issue(context.Background(), "", userKey)
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	authAddr := fmt.Sprintf("localhost:%d", port)
	conn, _ := grpc.NewClient(authAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	client := grpcapi.NewClient(conn, mocktracer.New(), time.Second)

	platformInviteID := "platformInviteID"
	cases := []struct {
		desc             string
		token            string
		platformInviteID string
		code             codes.Code
	}{
		{
			desc:             "revoke dormant org invite as platform admin",
			token:            adminToken,
			platformInviteID: platformInviteID,
			code:             codes.OK,
		},
		{
			desc:             "revoke dormant org invite as regular user",
			token:            userToken,
			platformInviteID: platformInviteID,
			code:             codes.PermissionDenied,
		},
		{
			desc:             "revoke dormant org invite without token",
			token:            "",
			platformInviteID: platformInviteID,
			code:             codes.Unauthenticated,
		},
	}

	for _, tc := range cases {
		err := client.RevokeDormantOrgInvite(context.Background(), tc.token, tc.platformInviteID)
		e, ok := status.FromError(err)
		assert.True(t, ok, "gRPC status can't be extracted from the error")
		msg := fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.code, e.Code())
		assert.Equal(t, tc.code, e.Code(), msg)
	}
}

func TestAssignRole(t *testing.T) {
	roleUserID := "assignRoleUserID"

	authAddr := fmt.Sprintf("localhost:%d", port)
	conn, _ := grpc.NewClient(authAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	client := grpcapi.NewClient(conn, mocktracer.New(), time.Second)

	cases := []struct {
		desc string
		id   string
		role string
		code codes.Code
	}{
		{
			desc: "assign role",
			id:   roleUserID,
			role: auth.PlatformAdmin,
			code: codes.OK,
		},
		{
			desc: "assign role to user with role",
			id:   roleUserID,
			role: auth.PlatformAdmin,
			code: codes.AlreadyExists,
		},
	}

	for _, tc := range cases {
		err := client.AssignRole(context.Background(), tc.id, tc.role)
		e, ok := status.FromError(err)
		assert.True(t, ok, "gRPC status can't be extracted from the error")
		msg := fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.code, e.Code())
		assert.Equal(t, tc.code, e.Code(), msg)
	}
}

func TestRetrieveRoles(t *testing.T) {
	adminUserID := "retrieveRolesAdminID"
	err := svc.AssignRole(context.Background(), adminUserID, auth.PlatformAdmin)
	require.Nil(t, err, fmt.Sprintf("Assigning role expected to succeed: %s", err))

	authAddr := fmt.Sprintf("localhost:%d", port)
	conn, _ := grpc.NewClient(authAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	client := grpcapi.NewClient(conn, mocktracer.New(), time.Second)

	cases := []struct {
		desc  string
		ids   []string
		roles map[string]string
		code  codes.Code
	}{
		{
			desc: "retrieve roles",
			ids:  []string{adminUserID, "retrieveRolesUserID"},
			roles: map[string]string{
				adminUserID: auth.PlatformAdmin,
			},
			code: codes.OK,
		},
		{
			desc:  "retrieve roles without user ids",
			ids:   []string{},
			roles: nil,
			code:  codes.InvalidArgument,
		},
	}

	for _, tc := range cases {
		roles, err := client.RetrieveRoles(context.Background(), tc.ids)
		e, ok := status.FromError(err)
		assert.True(t, ok, "gRPC status can't be extracted from the error")
		msg := fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.code, e.Code())
		assert.Equal(t, tc.code, e.Code(), msg)
		msg = fmt.Sprintf("%s: expected %v got %v", tc.desc, tc.roles, roles)
		assert.Equal(t, tc.roles, roles, msg)
	}
}

func TestUnassignRole(t *testing.T) {
	roleUserID := "roleUserID"
	err := svc.AssignRole(context.Background(), roleUserID, auth.PlatformAdmin)
	require.Nil(t, err, fmt.Sprintf("Assigning role expected to succeed: %s", err))

	authAddr := fmt.Sprintf("localhost:%d", port)
	conn, _ := grpc.NewClient(authAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	client := grpcapi.NewClient(conn, mocktracer.New(), time.Second)

	cases := []struct {
		desc string
		id   string
		code codes.Code
	}{
		{
			desc: "unassign role",
			id:   roleUserID,
			code: codes.OK,
		},
		{
			desc: "unassign non-existing role",
			id:   roleUserID,
			code: codes.NotFound,
		},
		{
			desc: "unassign role without user id",
			id:   "",
			code: codes.InvalidArgument,
		},
	}

	for _, tc := range cases {
		err := client.UnassignRole(context.Background(), tc.id)
		e, ok := status.FromError(err)
		assert.True(t, ok, "gRPC status can't be extracted from the error")
		msg := fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.code, e.Code())
		assert.Equal(t, tc.code, e.Code(), msg)
	}

	role, err := svc.RetrieveRole(context.Background(), roleUserID)
	require.Nil(t, err, fmt.Sprintf("Retrieving role expected to succeed: %s", err))
	assert.Equal(t, "", role, fmt.Sprintf("expected empty role got %s", role))
}

func TestRevokeAPIKeys(t *testing.T) {
	loginKey := auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: viewerID, Subject: viewerEmail}
	_, loginSecret, err := svc.Issue(context.Background(), "", loginKey)
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	apiKey := auth.Key{Type: auth.APIKey, IssuedAt: time.Now()}
	_, apiSecret, err := svc.Issue(context.Background(), loginSecret, apiKey)
	require.Nil(t, err, fmt.Sprintf("Issuing API key expected to succeed: %s", err))

	authAddr := fmt.Sprintf("localhost:%d", port)
	conn, _ := grpc.NewClient(authAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	client := grpcapi.NewClient(conn, mocktracer.New(), time.Second)

	cases := []struct {
		desc string
		id   string
		code codes.Code
	}{
		{
			desc: "revoke API keys",
			id:   viewerID,
			code: codes.OK,
		},
		{
			desc: "revoke API keys without user id",
			id:   "",
			code: codes.InvalidArgument,
		},
	}

	for _, tc := range cases {
		err := client.RevokeAPIKeys(context.Background(), tc.id)
		e, ok := status.FromError(err)
		assert.True(t, ok, "gRPC status can't be extracted from the error")
		msg := fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.code, e.Code())
		assert.Equal(t, tc.code, e.Code(), msg)
	}

	_, err = svc.Identify(context.Background(), apiSecret)
	msg := fmt.Sprintf("revoked API key: expected %s got %s", errors.ErrAuthentication, err)
	assert.True(t, errors.Contains(err, errors.ErrAuthentication), msg)
}
