package mocks

import (
	"context"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/MainfluxLabs/mainflux/auth"
	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
)

var _ auth.OrgInvitesRepository = (*invitesRepositoryMock)(nil)

type invitesRepositoryMock struct {
	mu                                sync.Mutex
	orgInvites                        map[string]auth.OrgInvite
	dormantOrgInvitesByPlatformInvite map[string][]string
}

func NewInvitesRepository() auth.OrgInvitesRepository {
	return &invitesRepositoryMock{
		orgInvites:                        make(map[string]auth.OrgInvite),
		dormantOrgInvitesByPlatformInvite: make(map[string][]string),
	}
}

func (irm *invitesRepositoryMock) SaveOrgInvite(ctx context.Context, invites ...auth.OrgInvite) error {
	irm.mu.Lock()
	defer irm.mu.Unlock()

	for _, invite := range invites {
		if _, ok := irm.orgInvites[invite.ID]; ok {
			return dbutil.ErrConflict
		}

		for _, existingInvite := range irm.orgInvites {
			if existingInvite.InviteeID == invite.InviteeID &&
				existingInvite.OrgID == invite.OrgID &&
				existingInvite.InviterID == invite.InviterID &&
				existingInvite.State == "pending" &&
				existingInvite.ExpiresAt.After(time.Now()) {
				return dbutil.ErrConflict
			}
		}

		irm.orgInvites[invite.ID] = invite
	}

	return nil
}

func (irm *invitesRepositoryMock) SaveDormantInviteRelation(ctx context.Context, orgInviteID, platformInviteID string) error {
	irm.mu.Lock()
	defer irm.mu.Unlock()

	irm.dormantOrgInvitesByPlatformInvite[platformInviteID] = append(irm.dormantOrgInvitesByPlatformInvite[platformInviteID], orgInviteID)

	return nil
}

func (irm *invitesRepositoryMock) ActivateOrgInvite(ctx context.Context, platformInviteID, newUserID string, expiresAt time.Time) ([]auth.OrgInvite, error) {
	panic("not implemented")
}

func (irm *invitesRepositoryMock) RevokeDormantOrgInvite(ctx context.Context, platformInviteID string) ([]auth.OrgInvite, error) {
	irm.mu.Lock()
	defer irm.mu.Unlock()

	var invites []auth.OrgInvite
	for _, orgInviteID := range irm.dormantOrgInvitesByPlatformInvite[platformInviteID] {
		invite, ok := irm.orgInvites[orgInviteID]
		if !ok || invite.State != auth.InviteStatePending {
			continue
		}

		invite.State = auth.InviteStateRevoked
		irm.orgInvites[orgInviteID] = invite
		invites = append(invites, invite)
	}

	return invites, nil
}

func (irm *invitesRepositoryMock) RetrieveOrgInviteByID(ctx context.Context, inviteID string) (auth.OrgInvite, error) {
	irm.mu.Lock()
	defer irm.mu.Unlock()

	if _, ok := irm.orgInvites[inviteID]; !ok {
		return auth.OrgInvite{}, dbutil.ErrNotFound
	}

	return irm.orgInvites[inviteID], nil
}

func (irm *invitesRepositoryMock) RemoveOrgInvite(ctx context.Context, inviteID string) error {
	irm.mu.Lock()
	defer irm.mu.Unlock()

	if _, ok := irm.orgInvites[inviteID]; !ok {
		return dbutil.ErrNotFound
	}

	delete(irm.orgInvites, inviteID)

	return nil
}

func (irm *invitesRepositoryMock) RetrieveOrgInvitesByOrg(ctx context.Context, orgID string, pm auth.PageMetadata) (auth.OrgInvitesPage, error) {
	irm.mu.Lock()
	defer irm.mu.Unlock()

	keys := make([]string, 0)
	for k := range irm.orgInvites {
		keys = append(keys, k)
	}

	sort.Strings(keys)

	invites := make([]auth.OrgInvite, 0)
	idxEnd := pm.Offset + pm.Limit
	if idxEnd > uint64(len(keys)) {
		idxEnd = uint64(len(keys))
	}

	for _, key := range keys[pm.Offset:idxEnd] {
		if irm.orgInvites[key].OrgID == orgID {
			invites = append(invites, irm.orgInvites[key])
		}
	}

	return auth.OrgInvitesPage{
		Invites: invites,
		Total:   uint64(len(irm.orgInvites)),
	}, nil
}

func (irm *invitesRepositoryMock) RetrieveOrgInvitesByUser(ctx context.Context, userType, userID string, pm auth.PageMetadata, userIDs ...string) (auth.OrgInvitesPage, error) {
	irm.mu.Lock()
	defer irm.mu.Unlock()

	keys := make([]string, 0)
	for k, inv := range irm.orgInvites {
		id, exchangedID := inviteUserIDs(inv, userType)
		if id != userID {
			continue
		}

		if len(userIDs) > 0 && !slices.Contains(userIDs, exchangedID) {
			continue
		}

		keys = append(keys, k)
	}

	sort.Strings(keys)

	invites := make([]auth.OrgInvite, 0)
	idxEnd := pm.Offset + pm.Limit
	if idxEnd > uint64(len(keys)) {
		idxEnd = uint64(len(keys))
	}

	for _, key := range keys[pm.Offset:idxEnd] {
		invites = append(invites, irm.orgInvites[key])
	}

	return auth.OrgInvitesPage{
		Invites: invites,
		Total:   uint64(len(keys)),
	}, nil
}

func (irm *invitesRepositoryMock) RetrieveOrgInviteUserIDs(ctx context.Context, userType, userID string) ([]string, error) {
	irm.mu.Lock()
	defer irm.mu.Unlock()

	var ids []string
	for _, inv := range irm.orgInvites {
		id, exchangedID := inviteUserIDs(inv, userType)
		if id == userID && inv.InviteeID != "" && !slices.Contains(ids, exchangedID) {
			ids = append(ids, exchangedID)
		}
	}

	return ids, nil
}

// Returns the ID of the invite's user of the given type, and the ID of the user they exchanged the invite with.
func inviteUserIDs(inv auth.OrgInvite, userType string) (string, string) {
	if userType == auth.UserTypeInvitee {
		return inv.InviteeID, inv.InviterID
	}

	return inv.InviterID, inv.InviteeID
}

func (irm *invitesRepositoryMock) RetrieveDormantOrgInviteByPlatformInvite(ctx context.Context, platformInviteID string) (auth.OrgInvite, error) {
	irm.mu.Lock()
	defer irm.mu.Unlock()

	orgInviteIDs, ok := irm.dormantOrgInvitesByPlatformInvite[platformInviteID]
	if !ok || len(orgInviteIDs) == 0 {
		return auth.OrgInvite{}, dbutil.ErrNotFound
	}

	invite, ok := irm.orgInvites[orgInviteIDs[0]]
	if !ok {
		return auth.OrgInvite{}, dbutil.ErrNotFound
	}

	return invite, nil
}

func (irm *invitesRepositoryMock) UpdateOrgInviteState(ctx context.Context, inviteID, state string) error {
	irm.mu.Lock()
	defer irm.mu.Unlock()

	if _, ok := irm.orgInvites[inviteID]; !ok {
		return dbutil.ErrNotFound
	}

	inv := irm.orgInvites[inviteID]
	inv.State = state

	irm.orgInvites[inviteID] = inv
	return nil
}
