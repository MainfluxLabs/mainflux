// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package grpc

import (
	"github.com/MainfluxLabs/mainflux/auth"
	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
)

type identityReq struct {
	token string
}

func (req identityReq) validate() error {
	if req.token == "" {
		return apiutil.ErrBearerToken
	}

	return nil
}

type issueReq struct {
	id                string
	email             string
	keyType           uint32
	impersonatorID    string
	impersonatorEmail string
}

func (req issueReq) validate() error {
	if req.email == "" {
		return apiutil.ErrMissingEmail
	}
	if req.keyType != auth.LoginKey &&
		req.keyType != auth.APIKey &&
		req.keyType != auth.RecoveryKey {
		return apiutil.ErrInvalidAuthKey
	}

	// Only login sessions can be impersonated.
	if req.impersonatorID != "" && req.keyType != auth.LoginKey {
		return apiutil.ErrInvalidAuthKey
	}

	return nil
}

type refreshReq struct {
	token string
}

func (req refreshReq) validate() error {
	if req.token == "" {
		return apiutil.ErrBearerToken
	}

	return nil
}

type revokeSessionsReq struct {
	id string
}

func (req revokeSessionsReq) validate() error {
	if req.id == "" {
		return apiutil.ErrMissingUserID
	}

	return nil
}

type revokeAPIKeysReq struct {
	id string
}

func (req revokeAPIKeysReq) validate() error {
	if req.id == "" {
		return apiutil.ErrMissingUserID
	}

	return nil
}

type authReq struct {
	Token   string
	Object  string
	Subject string
	Action  string
}

func (req authReq) validate() error {
	if req.Token == "" {
		return apiutil.ErrBearerToken
	}

	if req.Subject != auth.PlatformSub &&
		req.Subject != auth.OrgSub {
		return apiutil.ErrInvalidSubject
	}

	return nil
}

type ownerIDByOrgReq struct {
	orgID string
}

func (req ownerIDByOrgReq) validate() error {
	if req.orgID == "" {
		return apiutil.ErrMissingOrgID
	}

	return nil
}

type adminsByOrgReq struct {
	orgID string
}

func (req adminsByOrgReq) validate() error {
	if req.orgID == "" {
		return apiutil.ErrMissingOrgID
	}

	return nil
}

type orgIDsByAdminReq struct {
	memberID string
}

func (req orgIDsByAdminReq) validate() error {
	if req.memberID == "" {
		return apiutil.ErrMissingMemberID
	}

	return nil
}

type orgMembershipReq struct {
	orgID    string
	memberID string
}

func (req orgMembershipReq) validate() error {
	if req.orgID == "" {
		return apiutil.ErrMissingOrgID
	}

	if req.memberID == "" {
		return apiutil.ErrMissingMemberID
	}

	return nil
}

type assignRoleReq struct {
	ID   string
	Role string
}

func (req assignRoleReq) validate() error {
	if req.Role == "" {
		return apiutil.ErrMissingRole
	}

	if req.ID == "" {
		return apiutil.ErrMissingOrgID
	}

	return nil
}

type retrieveRoleReq struct {
	id string
}

func (req retrieveRoleReq) validate() error {
	if req.id == "" {
		return apiutil.ErrMissingUserID
	}

	return nil
}

type retrieveRolesReq struct {
	ids []string
}

func (req retrieveRolesReq) validate() error {
	if len(req.ids) == 0 {
		return apiutil.ErrMissingUserID
	}

	return nil
}

type unassignRoleReq struct {
	id string
}

func (req unassignRoleReq) validate() error {
	if req.id == "" {
		return apiutil.ErrMissingUserID
	}

	return nil
}

type createDormantOrgInviteReq struct {
	token            string
	orgID            string
	inviteeRole      string
	groupInvites     []domain.GroupInvite
	platformInviteID string
}

func (req createDormantOrgInviteReq) validate() error {
	if req.token == "" {
		return apiutil.ErrBearerToken
	}

	if req.orgID == "" {
		return apiutil.ErrMissingOrgID
	}

	if req.inviteeRole == "" {
		return apiutil.ErrMissingRole
	}

	// Org admins hold their group roles through their org role.
	if req.inviteeRole == auth.Admin && len(req.groupInvites) > 0 {
		return errors.ErrMalformedEntity
	}

	if req.platformInviteID == "" {
		return apiutil.ErrMissingInviteID
	}

	return nil
}

type revokeDormantOrgInviteReq struct {
	token            string
	platformInviteID string
}

func (req revokeDormantOrgInviteReq) validate() error {
	if req.token == "" {
		return apiutil.ErrBearerToken
	}

	if req.platformInviteID == "" {
		return apiutil.ErrMissingInviteID
	}

	return nil
}

type activateOrgInviteReq struct {
	platformInviteID string
	userID           string
	redirectPath     string
}

func (req activateOrgInviteReq) validate() error {
	if req.platformInviteID == "" {
		return apiutil.ErrMissingInviteID
	}

	if req.userID == "" {
		return apiutil.ErrMissingUserID
	}

	if req.redirectPath == "" {
		return apiutil.ErrMissingRedirectPath
	}

	return nil
}

type getDormantOrgInviteByPlatformInviteReq struct {
	platformInviteID string
}

func (req getDormantOrgInviteByPlatformInviteReq) validate() error {
	if req.platformInviteID == "" {
		return apiutil.ErrMissingInviteID
	}

	return nil
}

type viewOrgReq struct {
	token string
	id    string
}

func (req viewOrgReq) validate() error {
	if req.token == "" {
		return apiutil.ErrBearerToken
	}

	if req.id == "" {
		return apiutil.ErrMissingOrgID
	}

	return nil
}
