// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package domain

import (
	"context"
	"time"
)

// Subject type constants for authorization.
const (
	PlatformSub = "platform"
	OrgSub      = "org"
)

// Org role constants.
const (
	OrgAdmin  = "admin"
	OrgOwner  = "owner"
	OrgEditor = "editor"
	OrgViewer = "viewer"
)

// Platform role constants.
const (
	// PlatformOwner is the platform owner role.
	PlatformOwner = "platform_owner"
	// PlatformAdmin is the platform admin role.
	PlatformAdmin = "platform_admin"
)

// Key type constants.
const (
	LoginKey uint32 = iota
	RecoveryKey
	APIKey
)

// Identity contains ID and Email. Impersonator is set when a platform admin
// acts on behalf of the user through an impersonated session.
type Identity struct {
	ID           string    `json:"id,omitempty"`
	Email        string    `json:"email,omitempty"`
	Impersonator *Identity `json:"impersonator,omitempty"`
}

// AuthzReq represents an argument struct for authorization requests.
type AuthzReq struct {
	Token   string
	Object  string
	Subject string
	Action  string
}

// OrgsPage contains page metadata and list of orgs.
type OrgsPage struct {
	Total uint64 `json:"total"`
	Orgs  []Org  `json:"orgs"`
}

// Org represents org information.
type Org struct {
	ID          string    `json:"id,omitempty"`
	OwnerID     string    `json:"owner_id,omitempty"`
	Name        string    `json:"name,omitempty"`
	Description string    `json:"description,omitempty"`
	Metadata    Metadata  `json:"metadata,omitempty"`
	CreatedAt   time.Time `json:"created_at,omitempty"`
	UpdatedAt   time.Time `json:"updated_at,omitempty"`
}

// OrgInvite represents org invite information.
type OrgInvite struct {
	ID           string        `json:"id,omitempty"`
	OrgID        string        `json:"org_id,omitempty"`
	OrgName      string        `json:"org_name,omitempty"`
	InviteeRole  string        `json:"invitee_role,omitempty"`
	GroupInvites []GroupInvite `json:"group_invites,omitempty"`
	InviteeID    string        `json:"invitee_id,omitempty"`
	InviteeEmail string        `json:"invitee_email,omitempty"`
	InviterID    string        `json:"inviter_id,omitempty"`
	InviterEmail string        `json:"inviter_email,omitempty"`
	CreatedAt    time.Time     `json:"created_at,omitempty"`
	ExpiresAt    time.Time     `json:"expires_at,omitempty"`
	State        string        `json:"state,omitempty"`
}

// OrgInvitesPage contains page metadata and list of org invites.
type OrgInvitesPage struct {
	Invites []OrgInvite `json:"invites"`
	Total   uint64      `json:"total"`
}

// OrgMembership represents org membership information.
type OrgMembership struct {
	MemberID  string    `json:"member_id,omitempty"`
	OrgID     string    `json:"org_id,omitempty"`
	Role      string    `json:"role,omitempty"`
	CreatedAt time.Time `json:"created_at,omitempty"`
	UpdatedAt time.Time `json:"updated_at,omitempty"`
	Email     string    `json:"email,omitempty"`
}

// OrgMembershipsPage contains page metadata and list of org memberships.
type OrgMembershipsPage struct {
	Total          uint64          `json:"total"`
	OrgMemberships []OrgMembership `json:"org_memberships"`
}

// GroupInvite represents a group membership invite.
type GroupInvite struct {
	GroupID    string `json:"group_id,omitempty"`
	MemberRole string `json:"member_role,omitempty"`
}

// Key represents API key.
type Key struct {
	ID        string    `json:"id,omitempty"`
	Type      uint32    `json:"type,omitempty"`
	IssuerID  string    `json:"issuer_id,omitempty"`
	Subject   string    `json:"subject,omitempty"`
	IssuedAt  time.Time `json:"issued_at,omitempty"`
	ExpiresAt time.Time `json:"expires_at,omitempty"`
	// Impersonator is set only on login keys of impersonated sessions.
	Impersonator *Identity `json:"-"`
}

// Expired reports whether the key is expired.
func (k Key) Expired() bool {
	if k.Type == APIKey && k.ExpiresAt.IsZero() {
		return false
	}
	return k.ExpiresAt.UTC().Before(time.Now().UTC())
}

// Session records one issued login token. A token is identified by its JTI;
// the session it belongs to is identified by FamilyID, which is set once at
// login and carried forward unchanged through every rotation. Revoking a JTI
// kills that one token, not the session: normal rotation revokes the old JTI
// at the same moment it mints a successor in the same family.
type Session struct {
	JTI            string
	UserID         string
	FamilyID       string
	ImpersonatorID string
	StartedAt      time.Time
	RevokedAt      time.Time
}

func (s Session) Revoked() bool {
	return !s.RevokedAt.IsZero()
}

// KeysPage contains page metadata and list of keys.
type KeysPage struct {
	Total uint64
	Keys  []Key
}

type AuthClient interface {
	// Issue issues a token for the given id, email and key type.
	Issue(ctx context.Context, id, email string, keyType uint32) (string, error)

	// IssueImpersonated issues a login token for the given user on behalf of the impersonator.
	IssueImpersonated(ctx context.Context, id, email string, impersonator Identity) (string, error)

	// RefreshToken issues a new token to the owner of the provided still-valid one.
	RefreshToken(ctx context.Context, token string) (string, error)

	// RevokeSessions ends every session belonging to the identified user,
	// including the sessions they impersonate.
	RevokeSessions(ctx context.Context, id string) error

	// RevokeAPIKeys removes every API key issued by the identified user.
	RevokeAPIKeys(ctx context.Context, id string) error

	// Identify validates the token and returns the identity.
	Identify(ctx context.Context, token string) (Identity, error)

	// IdentifyRecovery validates a password recovery token and returns the identity.
	IdentifyRecovery(ctx context.Context, token string) (Identity, error)

	// Authorize checks if the subject is authorized to perform the action on the object.
	Authorize(ctx context.Context, ar AuthzReq) error

	// GetOwnerIDByOrg returns the owner ID of the organization.
	GetOwnerIDByOrg(ctx context.Context, orgID string) (string, error)

	// AssignRole assigns a role to a user.
	AssignRole(ctx context.Context, id, role string) error

	// RetrieveRole retrieves the role for a user.
	RetrieveRole(ctx context.Context, id string) (string, error)

	// RetrieveRoles retrieves the roles of the users with the provided IDs, keyed by user ID.
	RetrieveRoles(ctx context.Context, ids []string) (map[string]string, error)

	// UnassignRole unassigns the role from a user.
	UnassignRole(ctx context.Context, id string) error

	// CreateDormantOrgInvite creates a dormant org invite.
	CreateDormantOrgInvite(ctx context.Context, token, orgID, inviteeRole, platformInviteID string, groupInvites []GroupInvite) error

	// RevokeDormantOrgInvite revokes the dormant org invite associated with the platform invite.
	RevokeDormantOrgInvite(ctx context.Context, token, platformInviteID string) error

	// ActivateOrgInvite activates an org invite.
	ActivateOrgInvite(ctx context.Context, platformInviteID, userID, redirectPath string) error

	// GetDormantOrgInviteByPlatformInvite retrieves a dormant org invite by platform invite ID.
	GetDormantOrgInviteByPlatformInvite(ctx context.Context, platformInviteID string) (OrgInvite, error)

	// ViewOrg retrieves organization details.
	ViewOrg(ctx context.Context, token, orgID string) (Org, error)

	// GetAdminsByOrg returns memberships with the owner or admin role in the organization.
	GetAdminsByOrg(ctx context.Context, orgID string) ([]OrgMembership, error)

	// GetOrgIDsByAdmin returns IDs of organizations where the member has the owner or admin role.
	GetOrgIDsByAdmin(ctx context.Context, memberID string) ([]string, error)

	// GetOrgMembership returns the membership of the member in the organization.
	GetOrgMembership(ctx context.Context, orgID, memberID string) (OrgMembership, error)
}
