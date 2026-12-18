package auth

import (
	"context"
	"time"

	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var (
	// ErrInvalidInviteResponse indicates an invalid Invite response action string.
	ErrInvalidInviteResponse = errors.New("invalid invite response action")
	// ErrGroupsDifferingOrgs indicates that groups associated with an Org invite belong to different Orgs
	ErrGroupsDifferingOrgs = errors.New("groups belong to differing organizations")
)

// OrgInviteOrderFields maps API-facing order keys to SQL column expressions for the org_invites table.
var OrgInviteOrderFields = map[string]string{
	"id":         "id",
	"invitee_id": "invitee_id",
	"inviter_id": "inviter_id",
	"org_id":     "org_id",
	"state":      "state",
	"created_at": "created_at",
}

// Domain type aliases
type (
	OrgInvite      = domain.OrgInvite
	OrgInvitesPage = domain.OrgInvitesPage
	GroupInvite    = domain.GroupInvite
)

const (
	UserTypeInvitee = "invitee"
	UserTypeInviter = "inviter"

	InviteStatePending  = "pending"
	InviteStateExpired  = "expired"
	InviteStateRevoked  = "revoked"
	InviteStateAccepted = "accepted"
	InviteStateDeclined = "declined"
)

type Invites interface {
	// CreateOrgInvite creates a pending Invite on behalf of the User authenticated by `token`,
	// towards the user identified by invite.Email, to join the Org identified by invite.OrgID with the invite.Role role.
	// invite.GroupInvites is an optional list of Group memberships. If present, the invitee will additionally
	// be assigned as a member of each of the groups after they accept the Org invite.
	CreateOrgInvite(ctx context.Context, token string, oi OrgInvite, invRedirectPath string) (OrgInvite, error)

	// CreateDormantOrgInvite creates a pending, dormant Org Invite associated with a specific Platform Invite
	// denoted by `platformInviteID`.
	// orgInvite.GroupInvites is an optional list of Group memberships. If present, the invitee will additionally
	// be assigned as a member of each group after they accept the Org invite.
	CreateDormantOrgInvite(ctx context.Context, token string, oi OrgInvite, platformInviteID string) (OrgInvite, error)

	// RevokeDormantOrgInvite revokes all pending dormant Org Invites associated with the specific
	// Platform Invite. Requires platform admin privileges. Returns the revoked Invites, if any.
	RevokeDormantOrgInvite(ctx context.Context, token, platformInviteID string) ([]OrgInvite, error)

	// RevokeOrgInvite revokes a specific pending Invite. An existing pending Invite can only be revoked
	// by its original inviter (creator). Returns the revoked Invite.
	RevokeOrgInvite(ctx context.Context, token, inviteID string) (OrgInvite, error)

	// RespondOrgInvite responds to a specific invite, either accepting it (after which the invitee
	// is assigned as a member of the appropriate Org), or declining it. An Invite can only be responded
	// to by the invitee that it's directed towards. Returns the responded Invite.
	RespondOrgInvite(ctx context.Context, token, inviteID string, accept bool) (OrgInvite, error)

	// ActivateOrgInvite activates all dormant Org Invites associated with the specific Platform Invite.
	// The expiration time of the invites is reset. An e-mail notification is sent to the invitee for each
	// activated invite.
	ActivateOrgInvite(ctx context.Context, platformInviteID, userID, invRedirectPath string) error

	// ViewOrgInvite retrieves a single Invite denoted by its ID.  A specific Org Invite can be retrieved
	// by any user with admin privileges within the Org to which the invite belongs,
	// the Invitee towards who it is directed, the Platform Owner, or a Platform Admin.
	ViewOrgInvite(ctx context.Context, token, inviteID string) (OrgInvite, error)

	// ListOrgInvitesByUser retrieves a list of invites either directed towards a specific Invitee,
	// or sent out by a specific Inviter, depending on the value of the `userType` argument, which
	// must be either 'invitee' or 'inviter'.
	ListOrgInvitesByUser(ctx context.Context, token, userType, userID string, pm PageMetadata) (OrgInvitesPage, error)

	// ListOrgInvitesByOrg retrieves a list of invites towards any user(s) to join the org identified
	// by its ID
	ListOrgInvitesByOrg(ctx context.Context, token, orgID string, pm PageMetadata) (OrgInvitesPage, error)

	// GetDormantOrgInviteByPlatformInvite retrieves the dormant Org Invite associated with the specified Platform Invite.
	GetDormantOrgInviteByPlatformInvite(ctx context.Context, platformInviteID string) (OrgInvite, error)

	// SendOrgInviteEmail sends an e-mail notifying the invitee of the corresponding Invite.
	SendOrgInviteEmail(ctx context.Context, invite OrgInvite, email, orgName, invRedirectPath string) error
}

type OrgInvitesRepository interface {
	// SaveOrgInvite saves one or more pending org invites to the repository.
	SaveOrgInvite(ctx context.Context, invites ...OrgInvite) error

	// SaveDormantInviteRelation saves a relation of a dormant Org Invite with a specific Platform Invite.
	SaveDormantInviteRelation(ctx context.Context, orgInviteID, platformInviteID string) error

	// ActivateOrgInvite activates all dormant Org Invites corresponding to the specified Platform Invite by:
	// - Updating the "invitee_id" and "expires_at" columns of all matching Org Invites to the supplied values
	// - Removing the associated rows from the "dormant_org_invites" table
	// Returns slice of activated Org Invites.
	ActivateOrgInvite(ctx context.Context, platformInviteID, userID string, expirationTime time.Time) ([]OrgInvite, error)

	// RevokeDormantOrgInvite revokes all pending dormant Org Invites corresponding to the specified
	// Platform Invite. The associated rows in the "dormant_org_invites" table are kept.
	// Returns slice of revoked Org Invites.
	RevokeDormantOrgInvite(ctx context.Context, platformInviteID string) ([]OrgInvite, error)

	// RetrieveOrgInviteByID retrieves a specific OrgInvite by its ID.
	RetrieveOrgInviteByID(ctx context.Context, inviteID string) (OrgInvite, error)

	// RemoveOrgInvite removes a specific pending OrgInvite.
	RemoveOrgInvite(ctx context.Context, inviteID string) error

	// RetrieveOrgInviteByUser retrieves a list of invites either directed towards a specific Invitee, or sent out by a
	// specific Inviter, depending on the value of the `userType` argument, which must be either 'invitee' or 'inviter'.
	// If `userIDs` are passed, only invites exchanged with those users are retrieved.
	RetrieveOrgInvitesByUser(ctx context.Context, userType, userID string, pm PageMetadata, userIDs ...string) (OrgInvitesPage, error)

	// RetrieveOrgInviteUserIDs retrieves distinct IDs of users who exchanged invites with a specific user: inviters
	// if the `userType` argument is 'invitee', or invitees if it is 'inviter'.
	RetrieveOrgInviteUserIDs(ctx context.Context, userType, userID string) ([]string, error)

	// RetrieveOrgInvitesByOrg retrieves a list of invites towards any user(s) to join the Org identified
	// by its ID.
	RetrieveOrgInvitesByOrg(ctx context.Context, orgID string, pm PageMetadata) (OrgInvitesPage, error)

	// UpdateOrgInviteState updates the state of a specific Invite denoted by its ID.
	UpdateOrgInviteState(ctx context.Context, inviteID, state string) error

	// RetrieveDormantOrgInviteByPlatformInvite retrieves the dormant Org Invite associated with the specified Platform Invite.
	RetrieveDormantOrgInviteByPlatformInvite(ctx context.Context, platformInviteID string) (OrgInvite, error)
}

func (svc service) CreateOrgInvite(ctx context.Context, token string, oi OrgInvite, invRedirectPath string) (OrgInvite, error) {
	// Check if currently authenticated User has "admin" or higher privileges within Org
	if err := svc.canAccessOrg(ctx, token, oi.OrgID, Admin); err != nil {
		return OrgInvite{}, err
	}

	inviter, err := svc.identify(ctx, token)
	if err != nil {
		return OrgInvite{}, err
	}

	org, err := svc.orgs.RetrieveByID(ctx, oi.OrgID)
	if err != nil {
		return OrgInvite{}, err
	}

	usr, err := svc.users.GetUsersByEmails(ctx, []string{oi.InviteeEmail})
	if err != nil {
		st, ok := status.FromError(err)
		if ok {
			switch st.Code() {
			case codes.NotFound:
				return OrgInvite{}, dbutil.ErrNotFound
			default:
				return OrgInvite{}, err
			}
		}

		return OrgInvite{}, err
	}

	inviteeID := usr[0].ID

	_, err = svc.memberships.RetrieveRole(ctx, inviteeID, oi.OrgID)
	if err != nil && !errors.Contains(err, dbutil.ErrNotFound) {
		return OrgInvite{}, err
	}

	if err == nil {
		return OrgInvite{}, ErrOrgMembershipExists
	}

	// If the invite is associated with one or more Groups, make sure that they all belong to the target Org
	if len(oi.GroupInvites) > 0 {
		groupIDs := make([]string, 0, len(oi.GroupInvites))
		for _, gi := range oi.GroupInvites {
			groupIDs = append(groupIDs, gi.GroupID)
		}

		if err := svc.groupsBelongToOrg(ctx, oi.OrgID, groupIDs); err != nil {
			return OrgInvite{}, err
		}
	}

	createdAt := getTimestamp()
	inviteID, err := svc.idProvider.ID()
	if err != nil {
		return OrgInvite{}, err
	}

	oi = OrgInvite{
		ID:           inviteID,
		InviteeID:    inviteeID,
		InviteeEmail: oi.InviteeEmail,
		InviterID:    inviter.ID,
		OrgID:        oi.OrgID,
		GroupInvites: oi.GroupInvites,
		InviteeRole:  oi.InviteeRole,
		CreatedAt:    createdAt,
		ExpiresAt:    createdAt.Add(svc.inviteDuration),
		State:        InviteStatePending,
	}

	if err := svc.invites.SaveOrgInvite(ctx, oi); err != nil {
		return OrgInvite{}, err
	}

	go func() {
		svc.SendOrgInviteEmail(ctx, oi, oi.InviteeEmail, org.Name, invRedirectPath)
	}()

	return oi, nil
}

func (svc service) CreateDormantOrgInvite(ctx context.Context, token string, oi OrgInvite, platformInviteID string) (OrgInvite, error) {
	if err := svc.canAccessOrg(ctx, token, oi.OrgID, Admin); err != nil {
		return OrgInvite{}, err
	}

	// If the invite is associated with one or more Groups, make sure that they all belong to the target Org
	if len(oi.GroupInvites) > 0 {
		groupIDs := make([]string, 0, len(oi.GroupInvites))
		for _, gi := range oi.GroupInvites {
			groupIDs = append(groupIDs, gi.GroupID)
		}

		if err := svc.groupsBelongToOrg(ctx, oi.OrgID, groupIDs); err != nil {
			return OrgInvite{}, err
		}
	}

	inviter, err := svc.identify(ctx, token)
	if err != nil {
		return OrgInvite{}, err
	}

	createdAt := getTimestamp()

	inviteID, err := svc.idProvider.ID()
	if err != nil {
		return OrgInvite{}, err
	}

	oi = OrgInvite{
		ID:           inviteID,
		InviteeID:    "",
		InviterID:    inviter.ID,
		OrgID:        oi.OrgID,
		InviteeRole:  oi.InviteeRole,
		GroupInvites: oi.GroupInvites,
		CreatedAt:    createdAt,
		ExpiresAt:    createdAt.Add(svc.inviteDuration),
		State:        InviteStatePending,
	}

	if err := svc.invites.SaveOrgInvite(ctx, oi); err != nil {
		return OrgInvite{}, err
	}

	if err := svc.invites.SaveDormantInviteRelation(ctx, inviteID, platformInviteID); err != nil {
		if err := svc.invites.RemoveOrgInvite(ctx, inviteID); err != nil {
			return OrgInvite{}, err
		}

		return OrgInvite{}, err
	}

	return oi, nil
}

func (svc service) RevokeDormantOrgInvite(ctx context.Context, token, platformInviteID string) ([]OrgInvite, error) {
	if err := svc.canAccessPlatform(ctx, token); err != nil {
		return nil, err
	}

	return svc.invites.RevokeDormantOrgInvite(ctx, platformInviteID)
}

func (svc service) RevokeOrgInvite(ctx context.Context, token, inviteID string) (OrgInvite, error) {
	user, err := svc.identify(ctx, token)
	if err != nil {
		return OrgInvite{}, err
	}

	invite, err := svc.invites.RetrieveOrgInviteByID(ctx, inviteID)
	if err != nil {
		return OrgInvite{}, err
	}

	// An Invite can only be revoked by its issuer
	if invite.InviterID != user.ID {
		return OrgInvite{}, errors.ErrAuthorization
	}

	if invite.State != InviteStatePending {
		if invite.State == InviteStateExpired {
			return OrgInvite{}, apiutil.ErrInviteExpired
		}

		return OrgInvite{}, apiutil.ErrInvalidInviteState
	}

	if err := svc.invites.UpdateOrgInviteState(ctx, inviteID, InviteStateRevoked); err != nil {
		return OrgInvite{}, err
	}
	invite.State = InviteStateRevoked

	return invite, nil
}

func (svc service) ActivateOrgInvite(ctx context.Context, platformInviteID, userID, orgInviteRedirectPath string) error {
	newExpirationTime := getTimestamp().Add(svc.inviteDuration)

	invites, err := svc.invites.ActivateOrgInvite(ctx, platformInviteID, userID, newExpirationTime)
	if err != nil {
		return err
	}

	// Send e-mail notification for each activated Org Invite
	for _, invite := range invites {
		if invite.State != InviteStatePending {
			continue
		}

		if err := svc.populateInviteInfo(ctx, &invite); err != nil {
			continue
		}

		go func() {
			svc.SendOrgInviteEmail(ctx, invite, invite.InviteeEmail, invite.OrgName, orgInviteRedirectPath)
		}()
	}

	return nil
}

func (svc service) ViewOrgInvite(ctx context.Context, token, inviteID string) (OrgInvite, error) {
	invite, err := svc.invites.RetrieveOrgInviteByID(ctx, inviteID)
	if err != nil {
		return OrgInvite{}, err
	}

	if err := svc.populateInviteInfo(ctx, &invite); err != nil {
		return OrgInvite{}, err
	}

	if err := svc.canAccessPlatform(ctx, token); err == nil {
		return invite, nil
	}

	if err := svc.canAccessOrg(ctx, token, invite.OrgID, Admin); err == nil {
		return invite, nil
	}

	user, err := svc.identify(ctx, token)
	if err != nil {
		return OrgInvite{}, err
	}

	if user.ID == invite.InviteeID {
		return invite, nil
	}

	return OrgInvite{}, errors.ErrAuthorization
}

func (svc service) RespondOrgInvite(ctx context.Context, token, inviteID string, accept bool) (OrgInvite, error) {
	user, err := svc.identify(ctx, token)
	if err != nil {
		return OrgInvite{}, err
	}

	invite, err := svc.invites.RetrieveOrgInviteByID(ctx, inviteID)
	if err != nil {
		return OrgInvite{}, err
	}

	// An Invite can only be responded to by the invitee
	if user.ID != invite.InviteeID {
		return OrgInvite{}, errors.ErrAuthorization
	}

	if invite.State != InviteStatePending {
		if invite.State == InviteStateExpired {
			return OrgInvite{}, apiutil.ErrInviteExpired
		}

		return OrgInvite{}, apiutil.ErrInvalidInviteState
	}

	newState := InviteStateDeclined

	if accept {
		newState = InviteStateAccepted
		if err := svc.acceptInvite(ctx, invite); err != nil {
			return OrgInvite{}, err
		}
	}

	if err := svc.invites.UpdateOrgInviteState(ctx, inviteID, newState); err != nil {
		return OrgInvite{}, err
	}
	invite.State = newState

	return invite, nil
}

func (svc service) ListOrgInvitesByOrg(ctx context.Context, token, orgID string, pm PageMetadata) (OrgInvitesPage, error) {
	if err := svc.canAccessOrg(ctx, token, orgID, Admin); err != nil {
		return OrgInvitesPage{}, err
	}

	page, err := svc.invites.RetrieveOrgInvitesByOrg(ctx, orgID, pm)
	if err != nil {
		return OrgInvitesPage{}, err
	}

	for idx := range page.Invites {
		if err := svc.populateInviteInfo(ctx, &page.Invites[idx]); err != nil {
			return OrgInvitesPage{}, err
		}
	}

	return page, nil
}

func (svc service) ListOrgInvitesByUser(ctx context.Context, token, userType, userID string, pm PageMetadata) (OrgInvitesPage, error) {
	if err := svc.canAccessPlatform(ctx, token); err != nil {
		if err != errors.ErrAuthorization {
			return OrgInvitesPage{}, err
		}

		// Current User is neither the Platform Owner nor a Platform Admin -
		// must be either the Invitee or Inviter
		user, err := svc.identify(ctx, token)
		if err != nil {
			return OrgInvitesPage{}, err
		}

		if user.ID != userID {
			return OrgInvitesPage{}, errors.ErrAuthorization
		}
	}

	var userIDs []string
	if pm.Email != "" {
		ids, err := svc.retrieveOrgInviteUserIDsByEmail(ctx, userType, userID, pm.Email)
		if err != nil {
			return OrgInvitesPage{}, err
		}

		if len(ids) == 0 {
			return OrgInvitesPage{}, nil
		}

		userIDs = ids
	}

	invitesPage, err := svc.invites.RetrieveOrgInvitesByUser(ctx, userType, userID, pm, userIDs...)
	if err != nil {
		return OrgInvitesPage{}, err
	}

	for idx := range invitesPage.Invites {
		if err := svc.populateInviteInfo(ctx, &invitesPage.Invites[idx]); err != nil {
			return OrgInvitesPage{}, err
		}
	}

	return invitesPage, nil
}

// Retrieves IDs of users who exchanged invites with the given user and whose email contains the given text.
func (svc service) retrieveOrgInviteUserIDsByEmail(ctx context.Context, userType, userID, email string) ([]string, error) {
	userIDs, err := svc.invites.RetrieveOrgInviteUserIDs(ctx, userType, userID)
	if err != nil {
		return nil, err
	}

	// The users service rejects requests without IDs.
	if len(userIDs) == 0 {
		return nil, nil
	}

	page, err := svc.users.GetUsersByIDs(ctx, userIDs, domain.UsersPageMetadata{Email: email})
	if err != nil {
		return nil, err
	}

	ids := make([]string, 0, len(page.Users))
	for _, user := range page.Users {
		ids = append(ids, user.ID)
	}

	return ids, nil
}

// Sets the invite.InviterEmail, invite.InviteeEmail and invite.OrgName fields of the passed invite.
func (svc service) populateInviteInfo(ctx context.Context, invite *OrgInvite) error {
	org, err := svc.orgs.RetrieveByID(ctx, invite.OrgID)
	if err != nil {
		return err
	}

	invite.OrgName = org.Name

	userIDs := []string{invite.InviterID}
	if invite.InviteeID != "" {
		userIDs = append(userIDs, invite.InviteeID)
	}

	page, err := svc.users.GetUsersByIDs(ctx, userIDs, domain.UsersPageMetadata{})
	if err != nil {
		return err
	}

	for _, user := range page.Users {
		switch user.ID {
		case invite.InviterID:
			invite.InviterEmail = user.Email
		case invite.InviteeID:
			invite.InviteeEmail = user.Email
		}
	}

	return nil
}

// Validates that all passed Groups (denoted by their IDs) belong to the same Organization denoted by `orgID`. Returns ErrGroupsDifferingOrgs
// if at least one of the Groups belongs to a different Org, and nil otherwise.
func (svc service) groupsBelongToOrg(ctx context.Context, orgID string, groupIDs []string) error {
	for _, groupID := range groupIDs {
		group, err := svc.things.GetGroup(ctx, groupID)
		if err != nil {
			return err
		}

		if group.OrgID != orgID {
			return ErrGroupsDifferingOrgs
		}
	}

	return nil
}

// acceptInvite is a helper that assigns the invitee as a member of the invite's destination Org, and optionally
// any associated Groups. Note that it does not update the invite state.
func (svc service) acceptInvite(ctx context.Context, invite OrgInvite) error {
	ts := getTimestamp()

	membership := OrgMembership{
		MemberID:  invite.InviteeID,
		OrgID:     invite.OrgID,
		Role:      invite.InviteeRole,
		CreatedAt: ts,
		UpdatedAt: ts,
	}

	if err := svc.memberships.Save(ctx, membership); err != nil {
		return err
	}

	// Create one group membership in the things service for each group the invite was associated with
	if len(invite.GroupInvites) > 0 {
		memberships := make([]domain.GroupMembership, 0, len(invite.GroupInvites))
		for _, gi := range invite.GroupInvites {
			memberships = append(memberships, domain.GroupMembership{
				MemberID: invite.InviteeID,
				GroupID:  gi.GroupID,
				Role:     gi.MemberRole,
			})
		}
		if err := svc.things.CreateGroupMemberships(ctx, memberships...); err != nil {
			return err
		}
	}

	return nil
}

func (svc service) GetDormantOrgInviteByPlatformInvite(ctx context.Context, platformInviteID string) (OrgInvite, error) {
	invite, err := svc.invites.RetrieveDormantOrgInviteByPlatformInvite(ctx, platformInviteID)
	if err != nil {
		return OrgInvite{}, err
	}

	if err := svc.populateInviteInfo(ctx, &invite); err != nil {
		return OrgInvite{}, err
	}

	return invite, nil
}

func (svc service) SendOrgInviteEmail(ctx context.Context, invite OrgInvite, email, orgName, invRedirectPath string) error {
	to := []string{email}

	var groupNames map[string]string

	if len(invite.GroupInvites) > 0 {
		groupNames = make(map[string]string, len(invite.GroupInvites))

		for _, groupInvite := range invite.GroupInvites {
			group, err := svc.things.GetGroup(context.Background(), groupInvite.GroupID)
			if err != nil {
				return err
			}

			groupNames[groupInvite.GroupID] = group.Name
		}
	}

	return svc.email.SendOrgInvite(to, invite, orgName, invRedirectPath, groupNames)
}
