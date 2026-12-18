package mocks

import (
	"context"

	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
)

var _ domain.AuthClient = (*authServiceMock)(nil)

type SubjectSet struct {
	Object   string
	Relation string
}

type authServiceMock struct {
	users map[string]string
	authz map[string][]SubjectSet
}

// NewAuth creates mock of auth service client.
func NewAuth(users map[string]string, authz map[string][]SubjectSet) domain.AuthClient {
	return &authServiceMock{users, authz}
}

func (svc authServiceMock) Identify(_ context.Context, token string) (domain.Identity, error) {
	if id, ok := svc.users[token]; ok {
		return domain.Identity{ID: id, Email: id}, nil
	}
	return domain.Identity{}, errors.ErrAuthentication
}

func (svc authServiceMock) IdentifyRecovery(_ context.Context, _ string) (domain.Identity, error) {
	return domain.Identity{}, errors.ErrAuthentication
}

func (svc authServiceMock) RefreshToken(_ context.Context, token string) (string, error) {
	id, ok := svc.users[token]
	if !ok {
		return "", errors.ErrAuthentication
	}

	return id, nil
}

func (svc authServiceMock) RevokeSessions(_ context.Context, id string) error {
	return nil
}

func (svc authServiceMock) RevokeAPIKeys(_ context.Context, id string) error {
	return nil
}

func (svc authServiceMock) IssueImpersonated(_ context.Context, id, email string, impersonator domain.Identity) (string, error) {
	return "", errors.ErrAuthorization
}

func (svc authServiceMock) Issue(_ context.Context, id, email string, keyType uint32) (string, error) {
	if id, ok := svc.users[email]; ok {
		switch keyType {
		default:
			return id, nil
		}
	}
	return "", errors.ErrAuthentication
}

func (svc authServiceMock) Authorize(_ context.Context, ar domain.AuthzReq) error {
	if ar.Token != "token" {
		return errors.ErrAuthorization
	}

	return nil
}

func (svc authServiceMock) GetOwnerIDByOrg(context.Context, string) (string, error) {
	panic("not implemented")
}

func (svc authServiceMock) AssignRole(context.Context, string, string) error {
	panic("not implemented")
}

func (svc authServiceMock) RetrieveRole(context.Context, string) (string, error) {
	panic("not implemented")
}

func (svc authServiceMock) RetrieveRoles(context.Context, []string) (map[string]string, error) {
	panic("not implemented")
}

func (svc authServiceMock) UnassignRole(context.Context, string) error {
	panic("not implemented")
}

func (svc authServiceMock) CreateDormantOrgInvite(context.Context, string, string, string, string, []domain.GroupInvite) error {
	panic("not implemented")
}

func (svc authServiceMock) RevokeDormantOrgInvite(context.Context, string, string) error {
	panic("not implemented")
}

func (svc authServiceMock) ActivateOrgInvite(context.Context, string, string, string) error {
	panic("not implemented")
}

func (svc authServiceMock) GetDormantOrgInviteByPlatformInvite(context.Context, string) (domain.OrgInvite, error) {
	panic("not implemented")
}

func (svc authServiceMock) ViewOrg(context.Context, string, string) (domain.Org, error) {
	panic("not implemented")
}

func (svc authServiceMock) GetAdminsByOrg(context.Context, string) ([]domain.OrgMembership, error) {
	panic("not implemented")
}

func (svc authServiceMock) GetOrgIDsByAdmin(context.Context, string) ([]string, error) {
	panic("not implemented")
}

func (svc authServiceMock) GetOrgMembership(context.Context, string, string) (domain.OrgMembership, error) {
	panic("not implemented")
}
