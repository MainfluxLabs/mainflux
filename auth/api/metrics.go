// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

//go:build !test

package api

import (
	"context"
	"net/url"
	"time"

	"github.com/MainfluxLabs/mainflux/auth"
	"github.com/go-kit/kit/metrics"
)

var _ auth.Service = (*metricsMiddleware)(nil)

type metricsMiddleware struct {
	counter metrics.Counter
	latency metrics.Histogram
	svc     auth.Service
}

// MetricsMiddleware instruments core service by tracking request count and latency.
func MetricsMiddleware(svc auth.Service, counter metrics.Counter, latency metrics.Histogram) auth.Service {
	return &metricsMiddleware{
		counter: counter,
		latency: latency,
		svc:     svc,
	}
}

func (ms *metricsMiddleware) Issue(ctx context.Context, token string, key auth.Key) (auth.Key, string, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "issue").Add(1)
		ms.latency.With("method", "issue").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.Issue(ctx, token, key)
}

func (ms *metricsMiddleware) RefreshToken(ctx context.Context, token string) (string, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "refresh").Add(1)
		ms.latency.With("method", "refresh").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.RefreshToken(ctx, token)
}

func (ms *metricsMiddleware) Logout(ctx context.Context, token string) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "logout").Add(1)
		ms.latency.With("method", "logout").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.Logout(ctx, token)
}

func (ms *metricsMiddleware) LogoutAll(ctx context.Context, token string) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "logout_all").Add(1)
		ms.latency.With("method", "logout_all").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.LogoutAll(ctx, token)
}

func (ms *metricsMiddleware) RevokeAPIKeys(ctx context.Context, userID string) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "revoke_api_keys").Add(1)
		ms.latency.With("method", "revoke_api_keys").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.RevokeAPIKeys(ctx, userID)
}

func (ms *metricsMiddleware) RevokeSessions(ctx context.Context, userID string) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "revoke_sessions").Add(1)
		ms.latency.With("method", "revoke_sessions").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.RevokeSessions(ctx, userID)
}

func (ms *metricsMiddleware) Revoke(ctx context.Context, token, id string) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "revoke_key").Add(1)
		ms.latency.With("method", "revoke_key").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.Revoke(ctx, token, id)
}

func (ms *metricsMiddleware) RetrieveKey(ctx context.Context, token, id string) (auth.Key, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "retrieve_key").Add(1)
		ms.latency.With("method", "retrieve_key").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.RetrieveKey(ctx, token, id)
}

func (ms *metricsMiddleware) ListAPIKeys(ctx context.Context, token string, pm auth.PageMetadata) (auth.KeysPage, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "list_api_keys").Add(1)
		ms.latency.With("method", "list_api_keys").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ListAPIKeys(ctx, token, pm)
}

func (ms *metricsMiddleware) Identify(ctx context.Context, token string) (auth.Identity, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "identify").Add(1)
		ms.latency.With("method", "identify").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.Identify(ctx, token)
}

func (ms *metricsMiddleware) IdentifyRecovery(ctx context.Context, token string) (auth.Identity, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "identify_recovery").Add(1)
		ms.latency.With("method", "identify_recovery").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.IdentifyRecovery(ctx, token)
}

func (ms *metricsMiddleware) Authorize(ctx context.Context, ar auth.AuthzReq) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "authorize").Add(1)
		ms.latency.With("method", "authorize").Observe(time.Since(begin).Seconds())
	}(time.Now())
	return ms.svc.Authorize(ctx, ar)
}

func (ms *metricsMiddleware) CreateOrg(ctx context.Context, token string, org auth.Org) (auth.Org, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "create_org").Add(1)
		ms.latency.With("method", "create_org").Observe(time.Since(begin).Seconds())
	}(time.Now())
	return ms.svc.CreateOrg(ctx, token, org)
}

func (ms *metricsMiddleware) UpdateOrg(ctx context.Context, token string, org auth.Org) (auth.Org, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "update_org").Add(1)
		ms.latency.With("method", "update_org").Observe(time.Since(begin).Seconds())
	}(time.Now())
	return ms.svc.UpdateOrg(ctx, token, org)
}

func (ms *metricsMiddleware) RemoveOrgs(ctx context.Context, token string, ids ...string) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "remove_orgs").Add(1)
		ms.latency.With("method", "remove_orgs").Observe(time.Since(begin).Seconds())
	}(time.Now())
	return ms.svc.RemoveOrgs(ctx, token, ids...)
}

func (ms *metricsMiddleware) ViewOrg(ctx context.Context, token, id string) (auth.Org, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "view_org").Add(1)
		ms.latency.With("method", "view_org").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ViewOrg(ctx, token, id)
}

func (ms *metricsMiddleware) ListOrgs(ctx context.Context, token string, pm auth.PageMetadata) (auth.OrgsPage, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "list_orgs").Add(1)
		ms.latency.With("method", "list_orgs").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ListOrgs(ctx, token, pm)
}

func (ms *metricsMiddleware) GetOwnerIDByOrg(ctx context.Context, orgID string) (string, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "get_owner_id_by_org").Add(1)
		ms.latency.With("method", "get_owner_id_by_org").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.GetOwnerIDByOrg(ctx, orgID)
}

func (ms *metricsMiddleware) GetAdminsByOrg(ctx context.Context, orgID string) ([]auth.OrgMembership, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "get_admins_by_org").Add(1)
		ms.latency.With("method", "get_admins_by_org").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.GetAdminsByOrg(ctx, orgID)
}

func (ms *metricsMiddleware) GetOrgIDsByAdmin(ctx context.Context, memberID string) ([]string, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "get_org_ids_by_admin").Add(1)
		ms.latency.With("method", "get_org_ids_by_admin").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.GetOrgIDsByAdmin(ctx, memberID)
}

func (ms *metricsMiddleware) GetOrgMembership(ctx context.Context, orgID, memberID string) (auth.OrgMembership, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "get_org_membership").Add(1)
		ms.latency.With("method", "get_org_membership").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.GetOrgMembership(ctx, orgID, memberID)
}

func (ms *metricsMiddleware) CreateOrgMemberships(ctx context.Context, token, orgID string, oms ...auth.OrgMembership) ([]auth.OrgMembership, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "create_org_memberships").Add(1)
		ms.latency.With("method", "create_org_memberships").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.CreateOrgMemberships(ctx, token, orgID, oms...)
}

func (ms *metricsMiddleware) ViewOrgMembership(ctx context.Context, token, orgID, memberID string) (auth.OrgMembership, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "view_org_membership").Add(1)
		ms.latency.With("method", "view_org_membership").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ViewOrgMembership(ctx, token, orgID, memberID)
}

func (ms *metricsMiddleware) ListOrgMemberships(ctx context.Context, token, orgID string, pm auth.PageMetadata) (auth.OrgMembershipsPage, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "list_org_memberships").Add(1)
		ms.latency.With("method", "list_org_memberships").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ListOrgMemberships(ctx, token, orgID, pm)
}

func (ms *metricsMiddleware) UpdateOrgMemberships(ctx context.Context, token, orgID string, oms ...auth.OrgMembership) ([]auth.OrgMembership, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "update_org_memberships").Add(1)
		ms.latency.With("method", "update_org_memberships").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.UpdateOrgMemberships(ctx, token, orgID, oms...)
}

func (ms *metricsMiddleware) RemoveOrgMemberships(ctx context.Context, token, orgID string, memberIDs ...string) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "remove_org_memberships").Add(1)
		ms.latency.With("method", "remove_org_memberships").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.RemoveOrgMemberships(ctx, token, orgID, memberIDs...)
}

func (ms *metricsMiddleware) Backup(ctx context.Context, token string) (auth.Backup, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "backup").Add(1)
		ms.latency.With("method", "backup").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.Backup(ctx, token)
}

func (ms *metricsMiddleware) Restore(ctx context.Context, token string, backup auth.Backup) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "restore").Add(1)
		ms.latency.With("method", "restore").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.Restore(ctx, token, backup)
}

func (ms *metricsMiddleware) AssignRole(ctx context.Context, id, role string) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "assign_role").Add(1)
		ms.latency.With("method", "assign_role").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.AssignRole(ctx, id, role)
}

func (ms *metricsMiddleware) RetrieveRole(ctx context.Context, id string) (string, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "retrieve_role").Add(1)
		ms.latency.With("method", "retrieve_role").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.RetrieveRole(ctx, id)
}

func (ms *metricsMiddleware) RetrieveRoles(ctx context.Context, ids []string) (map[string]string, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "retrieve_roles").Add(1)
		ms.latency.With("method", "retrieve_roles").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.RetrieveRoles(ctx, ids)
}

func (ms *metricsMiddleware) UnassignRole(ctx context.Context, id string) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "unassign_role").Add(1)
		ms.latency.With("method", "unassign_role").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.UnassignRole(ctx, id)
}

func (ms *metricsMiddleware) CreateOrgInvite(ctx context.Context, token string, oi auth.OrgInvite, invRedirectPath string) (auth.OrgInvite, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "create_org_invite").Add(1)
		ms.latency.With("method", "create_org_invite").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.CreateOrgInvite(ctx, token, oi, invRedirectPath)
}

func (ms *metricsMiddleware) CreateDormantOrgInvite(ctx context.Context, token string, oi auth.OrgInvite, platformInviteID string) (auth.OrgInvite, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "create_dormant_org_invite").Add(1)
		ms.latency.With("method", "create_dormant_org_invite").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.CreateDormantOrgInvite(ctx, token, oi, platformInviteID)
}

func (ms *metricsMiddleware) RevokeDormantOrgInvite(ctx context.Context, token, platformInviteID string) ([]auth.OrgInvite, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "revoke_dormant_org_invite").Add(1)
		ms.latency.With("method", "revoke_dormant_org_invite").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.RevokeDormantOrgInvite(ctx, token, platformInviteID)
}

func (ms *metricsMiddleware) ViewOrgInvite(ctx context.Context, token, inviteID string) (auth.OrgInvite, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "view_org_invite").Add(1)
		ms.latency.With("method", "view_org_invite").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ViewOrgInvite(ctx, token, inviteID)
}

func (ms *metricsMiddleware) RevokeOrgInvite(ctx context.Context, token, inviteID string) (auth.OrgInvite, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "revoke_org_invite").Add(1)
		ms.latency.With("method", "revoke_org_invite").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.RevokeOrgInvite(ctx, token, inviteID)
}

func (ms *metricsMiddleware) RespondOrgInvite(ctx context.Context, token, inviteID string, accept bool) (auth.OrgInvite, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "respond_org_invite").Add(1)
		ms.latency.With("method", "respond_org_invite").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.RespondOrgInvite(ctx, token, inviteID, accept)
}

func (ms *metricsMiddleware) ListOrgInvitesByUser(ctx context.Context, token, userType, userID string, pm auth.PageMetadata) (auth.OrgInvitesPage, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "list_org_invites_by_user").Add(1)
		ms.latency.With("method", "list_org_invites_by_user").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ListOrgInvitesByUser(ctx, token, userType, userID, pm)
}

func (ms *metricsMiddleware) ListOrgInvitesByOrg(ctx context.Context, token, orgID string, pm auth.PageMetadata) (auth.OrgInvitesPage, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "list_org_invites_by_org").Add(1)
		ms.latency.With("method", "list_org_invites_by_org").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ListOrgInvitesByOrg(ctx, token, orgID, pm)
}

func (ms *metricsMiddleware) SendOrgInviteEmail(ctx context.Context, invite auth.OrgInvite, email, orgName, invRedirectPath string) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "send_org_invite_email").Add(1)
		ms.latency.With("method", "send_org_invite_email").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.SendOrgInviteEmail(ctx, invite, email, orgName, invRedirectPath)
}

func (ms *metricsMiddleware) GetDormantOrgInviteByPlatformInvite(ctx context.Context, platformInviteID string) (auth.OrgInvite, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "get_dormant_org_invite_by_platform_invite").Add(1)
		ms.latency.With("method", "get_dormant_org_invite_by_platform_invite").Observe(time.Since(begin).Seconds())
	}(time.Now())
	return ms.svc.GetDormantOrgInviteByPlatformInvite(ctx, platformInviteID)
}

func (ms *metricsMiddleware) ActivateOrgInvite(ctx context.Context, platformInviteID, userID, orgInviteRedirectPath string) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "activate_org_invite").Add(1)
		ms.latency.With("method", "activate_org_invite").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ActivateOrgInvite(ctx, platformInviteID, userID, orgInviteRedirectPath)
}

func (ms *metricsMiddleware) QueryMetrics(ctx context.Context, token, endpoint string, params url.Values) (auth.MetricsResult, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "query_metrics").Add(1)
		ms.latency.With("method", "query_metrics").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.QueryMetrics(ctx, token, endpoint, params)
}
