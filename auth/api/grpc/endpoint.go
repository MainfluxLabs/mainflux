// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package grpc

import (
	"context"
	"time"

	"github.com/MainfluxLabs/mainflux/auth"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/go-kit/kit/endpoint"
)

func issueEndpoint(svc auth.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(issueReq)
		if err := req.validate(); err != nil {
			return issueRes{}, err
		}

		key := auth.Key{
			Type:     req.keyType,
			Subject:  req.email,
			IssuerID: req.id,
			IssuedAt: time.Now().UTC(),
		}

		if req.impersonatorID != "" {
			key.Impersonator = &domain.Identity{
				ID:    req.impersonatorID,
				Email: req.impersonatorEmail,
			}
		}

		_, secret, err := svc.Issue(ctx, "", key)
		if err != nil {
			return issueRes{}, err
		}

		return issueRes{secret}, nil
	}
}

func refreshEndpoint(svc auth.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(refreshReq)
		if err := req.validate(); err != nil {
			return issueRes{}, err
		}

		secret, err := svc.RefreshToken(ctx, req.token)
		if err != nil {
			return issueRes{}, err
		}

		return issueRes{secret}, nil
	}
}

func revokeAPIKeysEndpoint(svc auth.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(revokeAPIKeysReq)
		if err := req.validate(); err != nil {
			return emptyRes{}, err
		}

		if err := svc.RevokeAPIKeys(ctx, req.id); err != nil {
			return emptyRes{}, err
		}

		return emptyRes{}, nil
	}
}

func revokeSessionsEndpoint(svc auth.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(revokeSessionsReq)
		if err := req.validate(); err != nil {
			return emptyRes{}, err
		}

		if err := svc.RevokeSessions(ctx, req.id); err != nil {
			return emptyRes{}, err
		}

		return emptyRes{}, nil
	}
}

func identifyEndpoint(svc auth.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(identityReq)
		if err := req.validate(); err != nil {
			return identityRes{}, err
		}

		id, err := svc.Identify(ctx, req.token)
		if err != nil {
			return identityRes{}, err
		}

		ret := identityRes{
			id:    id.ID,
			email: id.Email,
		}

		if id.Impersonator != nil {
			ret.impersonatorID = id.Impersonator.ID
			ret.impersonatorEmail = id.Impersonator.Email
		}

		return ret, nil
	}
}

func identifyRecoveryEndpoint(svc auth.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(identityReq)
		if err := req.validate(); err != nil {
			return identityRes{}, err
		}

		id, err := svc.IdentifyRecovery(ctx, req.token)
		if err != nil {
			return identityRes{}, err
		}

		ret := identityRes{
			id:    id.ID,
			email: id.Email,
		}

		return ret, nil
	}
}

func authorizeEndpoint(svc auth.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(authReq)

		if err := req.validate(); err != nil {
			return emptyRes{}, err
		}

		ar := auth.AuthzReq{
			Token:   req.Token,
			Object:  req.Object,
			Subject: req.Subject,
			Action:  req.Action,
		}

		if err := svc.Authorize(ctx, ar); err != nil {
			return emptyRes{}, err
		}

		return emptyRes{}, nil
	}
}

func getOwnerIDByOrgEndpoint(svc auth.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(ownerIDByOrgReq)
		if err := req.validate(); err != nil {
			return nil, err
		}

		ownerID, err := svc.GetOwnerIDByOrg(ctx, req.orgID)
		if err != nil {
			return ownerIDByOrgReq{}, err
		}

		return ownerIDByOrgRes{ownerID: ownerID}, nil
	}
}

func getAdminsByOrgEndpoint(svc auth.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(adminsByOrgReq)
		if err := req.validate(); err != nil {
			return adminsByOrgRes{}, err
		}

		oms, err := svc.GetAdminsByOrg(ctx, req.orgID)
		if err != nil {
			return adminsByOrgRes{}, err
		}

		return adminsByOrgRes{memberships: oms}, nil
	}
}

func getOrgIDsByAdminEndpoint(svc auth.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(orgIDsByAdminReq)
		if err := req.validate(); err != nil {
			return orgIDsByAdminRes{}, err
		}

		orgIDs, err := svc.GetOrgIDsByAdmin(ctx, req.memberID)
		if err != nil {
			return orgIDsByAdminRes{}, err
		}

		return orgIDsByAdminRes{orgIDs: orgIDs}, nil
	}
}

func getOrgMembershipEndpoint(svc auth.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(orgMembershipReq)
		if err := req.validate(); err != nil {
			return orgMembershipRes{}, err
		}

		om, err := svc.GetOrgMembership(ctx, req.orgID, req.memberID)
		if err != nil {
			return orgMembershipRes{}, err
		}

		return orgMembershipRes{memberID: om.MemberID, role: om.Role}, nil
	}
}

func assignRoleEndpoint(svc auth.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(assignRoleReq)

		if err := req.validate(); err != nil {
			return emptyRes{}, err
		}

		if err := svc.AssignRole(ctx, req.ID, req.Role); err != nil {
			return emptyRes{}, err
		}

		return emptyRes{}, nil
	}
}
func retrieveRoleEndpoint(svc auth.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(retrieveRoleReq)

		if err := req.validate(); err != nil {
			return retrieveRoleRes{}, err
		}

		role, err := svc.RetrieveRole(ctx, req.id)
		if err != nil {
			return retrieveRoleRes{}, err
		}

		res := retrieveRoleRes{
			role: role,
		}

		return res, nil
	}
}

func retrieveRolesEndpoint(svc auth.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(retrieveRolesReq)

		if err := req.validate(); err != nil {
			return retrieveRolesRes{}, err
		}

		roles, err := svc.RetrieveRoles(ctx, req.ids)
		if err != nil {
			return retrieveRolesRes{}, err
		}

		res := retrieveRolesRes{
			roles: roles,
		}

		return res, nil
	}
}

func unassignRoleEndpoint(svc auth.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(unassignRoleReq)

		if err := req.validate(); err != nil {
			return emptyRes{}, err
		}

		if err := svc.UnassignRole(ctx, req.id); err != nil {
			return emptyRes{}, err
		}

		return emptyRes{}, nil
	}
}

func createDormantOrgInviteEndpoint(svc auth.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(createDormantOrgInviteReq)

		if err := req.validate(); err != nil {
			return emptyRes{}, err
		}

		orgInvite := auth.OrgInvite{
			OrgID:        req.orgID,
			InviteeRole:  req.inviteeRole,
			GroupInvites: req.groupInvites,
		}

		if _, err := svc.CreateDormantOrgInvite(ctx, req.token, orgInvite, req.platformInviteID); err != nil {
			return emptyRes{}, err
		}

		return emptyRes{}, nil
	}
}

func revokeDormantOrgInviteEndpoint(svc auth.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(revokeDormantOrgInviteReq)

		if err := req.validate(); err != nil {
			return emptyRes{}, err
		}

		if _, err := svc.RevokeDormantOrgInvite(ctx, req.token, req.platformInviteID); err != nil {
			return emptyRes{}, err
		}

		return emptyRes{}, nil
	}
}

func activateOrgInviteEndpoint(svc auth.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(activateOrgInviteReq)

		if err := req.validate(); err != nil {
			return emptyRes{}, err
		}

		err := svc.ActivateOrgInvite(ctx, req.platformInviteID, req.userID, req.redirectPath)
		if err != nil {
			return emptyRes{}, err
		}

		return emptyRes{}, nil
	}
}

func getDormantOrgInviteByPlatformInviteEndpoint(svc auth.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(getDormantOrgInviteByPlatformInviteReq)
		if err := req.validate(); err != nil {
			return orgInviteRes{}, err
		}

		invite, err := svc.GetDormantOrgInviteByPlatformInvite(ctx, req.platformInviteID)
		if err != nil {
			return orgInviteRes{}, err
		}

		return orgInviteRes{invite}, nil
	}
}

func viewOrgEndpoint(svc auth.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(viewOrgReq)
		if err := req.validate(); err != nil {
			return nil, err
		}

		org, err := svc.ViewOrg(ctx, req.token, req.id)
		if err != nil {
			return nil, err
		}

		return orgRes{
			id:      org.ID,
			ownerID: org.OwnerID,
			name:    org.Name,
		}, nil
	}
}
