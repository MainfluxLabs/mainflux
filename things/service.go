// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package things

import (
	"context"
	"time"

	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
)

// Role constants are aliases for the shared domain types.
const (
	Viewer = domain.GroupViewer
	Editor = domain.GroupEditor
	Admin  = domain.GroupAdmin
	Owner  = domain.GroupOwner
)

var (
	ErrProfileAssigned = errors.New("profile currently assigned to thing(s)")
)

// PageMetadata contains page metadata that helps navigation.
type PageMetadata struct {
	Total       uint64         `json:"total,omitempty"`
	Offset      uint64         `json:"offset,omitempty"`
	Limit       uint64         `json:"limit,omitempty"`
	Order       string         `json:"order,omitempty"`
	Dir         string         `json:"dir,omitempty"`
	Name        string         `json:"name,omitempty"`
	Metadata    map[string]any `json:"metadata,omitempty"`
	Email       string         `json:"email,omitempty"`
	Type        string         `json:"type,omitempty"`
	ContentType string         `json:"content_type,omitempty"`
	Role        string         `json:"role,omitempty"`
}

// Service specifies an API that must be fulfilled by the domain service
// implementation, and all of its decorators (e.g. logging & metrics).
type Service interface {
	// CreateThings adds things to the user identified by the token.
	// The group ID for each thing is assigned based on the provided profile ID.
	CreateThings(ctx context.Context, token, profileID string, things ...Thing) ([]Thing, error)

	// UpdateThing updates the Thing identified by the provided ID, as the user authenticated by 'token',
	// who must possess required permissions in the Thing's belonging Group.
	UpdateThing(ctx context.Context, token string, thing Thing) error

	// UpdateThingGroupAndProfile updates the Thing's belonging Profile or Group.
	UpdateThingGroupAndProfile(ctx context.Context, token string, thing Thing) error

	// UpdateThingsMetadata updates the things metadata identified by the provided IDs, that
	// belongs to the user identified by the provided token.
	UpdateThingsMetadata(ctx context.Context, token string, things ...Thing) error

	// ViewThing retrieves data about the thing identified with the provided
	// ID, that belongs to the user identified by the provided key.
	ViewThing(ctx context.Context, token, id string) (Thing, error)

	// ListThings retrieves data about subset of things that belongs to the
	// user identified by the provided key.
	ListThings(ctx context.Context, token string, pm PageMetadata) (ThingsPage, error)

	// ListThingsByOrg retrieves page of things that belong to an org identified by ID.
	ListThingsByOrg(ctx context.Context, token string, orgID string, pm PageMetadata) (ThingsPage, error)

	// ViewThingStatsByOrg retrieves the number of things per type and profile
	// of the organization groups the user can access.
	ViewThingStatsByOrg(ctx context.Context, token, orgID string) ([]ThingStat, error)

	// ListThingsByProfile retrieves data about subset of things that are
	// connected or not connected to specified profile and belong to the user identified by
	// the provided key.
	ListThingsByProfile(ctx context.Context, token, prID string, pm PageMetadata) (ThingsPage, error)

	// RemoveThings removes the things identified with the provided IDs, that
	// belongs to the user identified by the provided key.
	RemoveThings(ctx context.Context, token string, id ...string) error

	// CreateProfiles adds profiles to the user identified by the token.
	// The group ID is assigned to each profile.
	CreateProfiles(ctx context.Context, token, groupID string, profiles ...Profile) ([]Profile, error)

	// UpdateProfile updates the profile identified by the provided ID, that
	// belongs to the user identified by the provided key.
	UpdateProfile(ctx context.Context, token string, profile Profile) error

	// ViewProfile retrieves data about the profile identified by the provided
	// ID, that belongs to the user identified by the provided key.
	ViewProfile(ctx context.Context, token, id string) (Profile, error)

	// ListProfiles retrieves data about subset of profiles that belongs to the
	// user identified by the provided key.
	ListProfiles(ctx context.Context, token string, pm PageMetadata) (ProfilesPage, error)

	// ListProfilesByOrg retrieves page of profiles that belong to an org identified by ID.
	ListProfilesByOrg(ctx context.Context, token string, orgID string, pm PageMetadata) (ProfilesPage, error)

	// ViewProfileByThing retrieves data about profile that have
	// specified thing connected or not connected to it and belong to the user identified by
	// the provided key.
	ViewProfileByThing(ctx context.Context, token, thID string) (Profile, error)

	// ViewMetadataByKey retrieves metadata about the thing identified by the given key.
	ViewMetadataByKey(ctx context.Context, key ThingKey) (Metadata, error)

	// RemoveProfiles removes the things identified by the provided IDs, that
	// belongs to the user identified by the provided key.
	RemoveProfiles(ctx context.Context, token string, ids ...string) error

	// GetPubConfigByKey retrieves the thing ID and its corresponding profile config
	// associated with the provided key.
	GetPubConfigByKey(ctx context.Context, key ThingKey) (PubConfigInfo, error)

	// GetConfigByThing returns profile config for given thing ID.
	GetConfigByThing(ctx context.Context, thingID string) (*domain.ProfileConfig, error)

	// CanUserAccessThing determines whether a user has access to a thing.
	CanUserAccessThing(ctx context.Context, req UserAccessReq) error

	// CanUserAccessThings determines whether a user has access to all of the
	// given things. GroupID is optional; see domain.UserAccessThingsReq.
	CanUserAccessThings(ctx context.Context, req UserAccessThingsReq) error

	// CanUserAccessProfile determines whether a user has access to a profile.
	CanUserAccessProfile(ctx context.Context, req UserAccessReq) error

	// CanUserAccessGroup determines whether a user has access to a group.
	CanUserAccessGroup(ctx context.Context, req UserAccessReq) error

	// CanThingAccessGroup determines whether a given thing has access to a group with a key.
	CanThingAccessGroup(ctx context.Context, req ThingAccessReq) error

	// CanThingCommand determines whether a given thing is allowed to send a command to another thing.
	CanThingCommand(ctx context.Context, req ThingCommandReq) error

	// CanThingGroupCommand determines whether a given thing may issue commands to an entire group.
	CanThingGroupCommand(ctx context.Context, req ThingGroupCommandReq) error

	// Identify returns thing ID for given thing key.
	Identify(ctx context.Context, key ThingKey) (string, error)

	// GetKeyByThingID returns a thing's key for given thing ID.
	GetKeyByThingID(ctx context.Context, thingID string) (ThingKey, error)

	// GetGroupIDByThing returns a thing's group ID for given thing ID.
	GetGroupIDByThing(ctx context.Context, thingID string) (string, error)

	// GetGroupIDsByThings returns the group ID of each given thing; things that don't exist are left out.
	GetGroupIDsByThings(ctx context.Context, thingIDs []string) (map[string]string, error)

	// GetGroupIDByProfile returns a profile's group ID for given profile ID.
	GetGroupIDByProfile(ctx context.Context, profileID string) (string, error)

	// GetOrgIDByGroup returns a group's org ID for given group ID.
	GetOrgIDByGroup(ctx context.Context, groupID string) (string, error)

	// GetGroupIDsByOrg returns all group IDs belonging to an org.
	GetGroupIDsByOrg(ctx context.Context, orgID string, token string) ([]string, error)

	// GetThingIDsByGroup returns the IDs of all things in a group the user can access.
	GetThingIDsByGroup(ctx context.Context, ar UserAccessReq) ([]string, error)

	// GetThingIDsByOrg returns the IDs of all things in the org groups the user can access.
	GetThingIDsByOrg(ctx context.Context, orgID string, token string) ([]string, error)

	// UpdateExternalKey updates the external key of the Thing identified by `thingID`. The authenticated user must have Editor rights within the Thing's belonging Group.
	UpdateExternalKey(ctx context.Context, token, key, thingID string) error

	// RemoveExternalKey removes the external thing key of the Thing identified by `thingID`.
	// The authenticated user must have Editor rights within the Thing's belonging Group.
	RemoveExternalKey(ctx context.Context, token, thingID string) error

	// Backup retrieves all things, profiles, groups, and groups memberships for all users. Only accessible by admin.
	Backup(ctx context.Context, token string) (Backup, error)

	// Restore adds things, profiles, groups, and groups memberships from a backup. Only accessible by admin.
	Restore(ctx context.Context, token string, backup Backup) error

	// GetThingIDsByProfile returns the IDs of all things associated with the given profile ID.
	GetThingIDsByProfile(ctx context.Context, profileID string) ([]string, error)

	// GetThingIDsByGroupInternal returns the IDs of all things in a group, without auth.
	GetThingIDsByGroupInternal(ctx context.Context, groupID string) ([]string, error)

	// GetGroupIDsByOrgInternal returns all group IDs belonging to an org, without auth.
	GetGroupIDsByOrgInternal(ctx context.Context, orgID string) ([]string, error)

	Groups

	GroupMemberships
}

type Backup struct {
	Things           []Thing
	Profiles         []Profile
	Groups           []Group
	GroupMemberships []GroupMembership
}

// Domain type aliases
type (
	UserAccessReq        = domain.UserAccessReq
	UserAccessThingsReq  = domain.UserAccessThingsReq
	ThingAccessReq       = domain.ThingAccessReq
	PubConfigInfo        = domain.PubConfigInfo
	ThingCommandReq      = domain.ThingCommandReq
	ThingGroupCommandReq = domain.ThingGroupCommandReq
)

var _ Service = (*thingsService)(nil)

type thingsService struct {
	auth             domain.AuthClient
	users            domain.UsersClient
	things           ThingRepository
	profiles         ProfileRepository
	groups           GroupRepository
	groupMemberships GroupMembershipsRepository
	profileCache     ProfileCache
	thingCache       ThingCache
	groupCache       GroupCache
	idProvider       uuid.IDProvider
	email            Emailer
}

// New instantiates the things service implementation.
func New(auth domain.AuthClient, users domain.UsersClient, things ThingRepository, profiles ProfileRepository,
	groups GroupRepository, groupMemberships GroupMembershipsRepository,
	pcache ProfileCache, tcache ThingCache, gcache GroupCache, idp uuid.IDProvider,
	emailer Emailer) Service {
	return &thingsService{
		auth:             auth,
		users:            users,
		things:           things,
		profiles:         profiles,
		groups:           groups,
		groupMemberships: groupMemberships,
		profileCache:     pcache,
		thingCache:       tcache,
		groupCache:       gcache,
		idProvider:       idp,
		email:            emailer,
	}
}

func (ts *thingsService) CreateThings(ctx context.Context, token, profileID string, things ...Thing) ([]Thing, error) {
	groupID, err := ts.getGroupIDByProfile(ctx, profileID)
	if err != nil {
		return []Thing{}, err
	}

	ar := UserAccessReq{
		Token:  token,
		ID:     groupID,
		Action: Editor,
	}
	if err := ts.CanUserAccessGroup(ctx, ar); err != nil {
		return nil, err
	}

	ths := []Thing{}
	for _, thing := range things {
		thing.ProfileID = profileID
		thing.GroupID = groupID
		if thing.ID == "" {
			id, err := ts.idProvider.ID()
			if err != nil {
				return []Thing{}, err
			}
			thing.ID = id
		}

		if thing.Key == "" {
			key, err := ts.idProvider.ID()

			if err != nil {
				return []Thing{}, err
			}
			thing.Key = key
		}

		ths = append(ths, thing)
	}

	return ts.things.Save(ctx, ths...)
}

func (ts *thingsService) UpdateThing(ctx context.Context, token string, thing Thing) error {
	ar := UserAccessReq{
		Token:  token,
		ID:     thing.ID,
		Action: Editor,
	}

	if err := ts.CanUserAccessThing(ctx, ar); err != nil {
		return err
	}

	if err := ts.thingCache.SaveType(ctx, thing.ID, thing.Type); err != nil {
		return err
	}

	return ts.things.Update(ctx, thing)
}

func (ts *thingsService) UpdateThingGroupAndProfile(ctx context.Context, token string, thing Thing) error {
	ar := UserAccessReq{
		Token:  token,
		ID:     thing.ID,
		Action: Editor,
	}

	if err := ts.CanUserAccessThing(ctx, ar); err != nil {
		return err
	}

	if err := ts.canAccessGroup(ctx, token, thing.GroupID, Editor); err != nil {
		return err
	}

	prGrID, err := ts.getGroupIDByProfile(ctx, thing.ProfileID)
	if err != nil {
		return err
	}

	if prGrID != thing.GroupID {
		return errors.ErrAuthorization
	}

	if err := ts.things.UpdateGroupAndProfile(ctx, thing); err != nil {
		return err
	}

	if err := ts.thingCache.RemoveGroup(ctx, thing.ID); err != nil {
		return err
	}

	return ts.thingCache.RemoveProfile(ctx, thing.ID)
}

func (ts *thingsService) UpdateThingsMetadata(ctx context.Context, token string, things ...Thing) error {
	thIDs := make([]string, 0, len(things))
	for _, thing := range things {
		thIDs = append(thIDs, thing.ID)
	}

	ar := UserAccessThingsReq{
		Token:  token,
		IDs:    thIDs,
		Action: Editor,
	}

	if err := ts.CanUserAccessThings(ctx, ar); err != nil {
		return err
	}

	for _, thing := range things {
		th, err := ts.things.RetrieveByID(ctx, thing.ID)
		if err != nil {
			return err
		}

		for k, v := range thing.Metadata {
			th.Metadata[k] = v
		}

		if err := ts.things.Update(ctx, th); err != nil {
			return err
		}
	}

	return nil
}

func (ts *thingsService) ViewThing(ctx context.Context, token, id string) (Thing, error) {
	ar := UserAccessReq{
		Token:  token,
		ID:     id,
		Action: Viewer,
	}
	if err := ts.CanUserAccessThing(ctx, ar); err != nil {
		return Thing{}, err
	}

	thing, err := ts.things.RetrieveByID(ctx, id)
	if err != nil {
		return Thing{}, err
	}

	return thing, nil
}

func (ts *thingsService) ViewMetadataByKey(ctx context.Context, key ThingKey) (Metadata, error) {
	thingID, err := ts.Identify(ctx, key)
	if err != nil {
		return Metadata{}, err
	}

	thing, err := ts.things.RetrieveByID(ctx, thingID)
	if err != nil {
		return Metadata{}, err
	}

	return thing.Metadata, nil
}

func (ts *thingsService) ListThings(ctx context.Context, token string, pm PageMetadata) (ThingsPage, error) {
	if err := ts.canAccessPlatform(ctx, token); err == nil {
		return ts.things.RetrieveAll(ctx, pm)
	}

	res, err := ts.auth.Identify(ctx, token)
	if err != nil {
		return ThingsPage{}, err
	}

	grIDs, err := ts.getGroupIDsByMember(ctx, res.ID)
	if err != nil {
		return ThingsPage{}, err
	}

	return ts.things.RetrieveByGroups(ctx, grIDs, pm)
}

func (ts *thingsService) ListThingsByOrg(ctx context.Context, token string, orgID string, pm PageMetadata) (ThingsPage, error) {
	grIDs, err := ts.GetGroupIDsByOrg(ctx, orgID, token)
	if err != nil {
		return ThingsPage{}, err
	}

	return ts.things.RetrieveByGroups(ctx, grIDs, pm)
}

func (ts *thingsService) ViewThingStatsByOrg(ctx context.Context, token, orgID string) ([]ThingStat, error) {
	grIDs, err := ts.GetGroupIDsByOrg(ctx, orgID, token)
	if err != nil {
		return nil, err
	}

	return ts.things.RetrieveStatsByGroups(ctx, grIDs)
}

func (ts *thingsService) ListThingsByProfile(ctx context.Context, token, prID string, pm PageMetadata) (ThingsPage, error) {
	ar := UserAccessReq{
		Token:  token,
		ID:     prID,
		Action: Viewer,
	}
	if err := ts.CanUserAccessProfile(ctx, ar); err != nil {
		return ThingsPage{}, err
	}

	tp, err := ts.things.RetrieveByProfile(ctx, prID, pm)
	if err != nil {
		return ThingsPage{}, err
	}

	return tp, nil
}

func (ts *thingsService) RemoveThings(ctx context.Context, token string, ids ...string) error {
	ar := UserAccessThingsReq{
		Token:  token,
		IDs:    ids,
		Action: Admin,
	}
	if err := ts.CanUserAccessThings(ctx, ar); err != nil {
		return err
	}

	for _, id := range ids {
		if err := ts.thingCache.RemoveThing(ctx, id); err != nil {
			return err
		}

		if err := ts.thingCache.RemoveGroup(ctx, id); err != nil {
			return err
		}

		if err := ts.thingCache.RemoveType(ctx, id); err != nil {
			return err
		}

		if err := ts.thingCache.RemoveProfile(ctx, id); err != nil {
			return err
		}
	}

	if err := ts.things.Remove(ctx, ids...); err != nil {
		return err
	}

	return nil
}

func (ts *thingsService) CreateProfiles(ctx context.Context, token, groupID string, profiles ...Profile) ([]Profile, error) {
	ar := UserAccessReq{
		Token:  token,
		ID:     groupID,
		Action: Editor,
	}
	if err := ts.CanUserAccessGroup(ctx, ar); err != nil {
		return nil, err
	}

	for i := range profiles {
		profiles[i].GroupID = groupID
		if profiles[i].ID == "" {
			prID, err := ts.idProvider.ID()
			if err != nil {
				return []Profile{}, err
			}
			profiles[i].ID = prID
		}
	}

	prs, err := ts.profiles.Save(ctx, profiles...)
	if err != nil {
		return []Profile{}, err
	}

	return prs, nil
}

func (ts *thingsService) UpdateProfile(ctx context.Context, token string, profile Profile) error {
	ar := UserAccessReq{
		Token:  token,
		ID:     profile.ID,
		Action: Editor,
	}
	if err := ts.CanUserAccessProfile(ctx, ar); err != nil {
		return err
	}

	if err := ts.profiles.Update(ctx, profile); err != nil {
		return err
	}

	return ts.profileCache.RemoveConfig(ctx, profile.ID)
}

func (ts *thingsService) ViewProfile(ctx context.Context, token, id string) (Profile, error) {
	ar := UserAccessReq{
		Token:  token,
		ID:     id,
		Action: Viewer,
	}
	if err := ts.CanUserAccessProfile(ctx, ar); err != nil {
		return Profile{}, err
	}

	profile, err := ts.profiles.RetrieveByID(ctx, id)
	if err != nil {
		return Profile{}, err
	}

	return profile, nil
}

func (ts *thingsService) ListProfiles(ctx context.Context, token string, pm PageMetadata) (ProfilesPage, error) {
	if err := ts.canAccessPlatform(ctx, token); err == nil {
		return ts.profiles.RetrieveAll(ctx, pm)
	}

	res, err := ts.auth.Identify(ctx, token)
	if err != nil {
		return ProfilesPage{}, err
	}

	grIDs, err := ts.getGroupIDsByMember(ctx, res.ID)
	if err != nil {
		return ProfilesPage{}, err
	}

	return ts.profiles.RetrieveByGroups(ctx, grIDs, pm)
}

func (ts *thingsService) ListProfilesByOrg(ctx context.Context, token string, orgID string, pm PageMetadata) (ProfilesPage, error) {
	grIDs, err := ts.GetGroupIDsByOrg(ctx, orgID, token)
	if err != nil {
		return ProfilesPage{}, err
	}

	return ts.profiles.RetrieveByGroups(ctx, grIDs, pm)
}

func (ts *thingsService) ViewProfileByThing(ctx context.Context, token, thID string) (Profile, error) {
	ar := UserAccessReq{
		Token:  token,
		ID:     thID,
		Action: Viewer,
	}
	if err := ts.CanUserAccessThing(ctx, ar); err != nil {
		return Profile{}, err
	}

	profile, err := ts.profiles.RetrieveByThing(ctx, thID)
	if err != nil {
		return Profile{}, err
	}

	return profile, nil
}

func (ts *thingsService) RemoveProfiles(ctx context.Context, token string, ids ...string) error {
	for _, id := range ids {
		ar := UserAccessReq{
			Token:  token,
			ID:     id,
			Action: Admin,
		}

		if err := ts.CanUserAccessProfile(ctx, ar); err != nil {
			return err
		}

		if err := ts.profileCache.RemoveGroup(ctx, id); err != nil {
			return err
		}

		if err := ts.profileCache.RemoveConfig(ctx, id); err != nil {
			return err
		}
	}

	return ts.profiles.Remove(ctx, ids...)
}

func (ts *thingsService) GetPubConfigByKey(ctx context.Context, key ThingKey) (PubConfigInfo, error) {
	thID, err := ts.thingCache.ID(ctx, key)
	if err != nil {
		id, err := ts.things.RetrieveByKey(ctx, key)
		if err != nil {
			return PubConfigInfo{}, err
		}
		thID = id

		if err := ts.thingCache.Save(ctx, key, thID); err != nil {
			return PubConfigInfo{}, err
		}
	}

	config, err := ts.getConfigByThing(ctx, thID)
	if err != nil {
		return PubConfigInfo{}, err
	}

	res := PubConfigInfo{
		ThingID:       thID,
		ProfileConfig: config,
	}

	return res, nil
}

func (ts *thingsService) GetConfigByThing(ctx context.Context, thingID string) (*domain.ProfileConfig, error) {
	return ts.getConfigByThing(ctx, thingID)
}

func (ts *thingsService) CanUserAccessThing(ctx context.Context, req UserAccessReq) error {
	grID, err := ts.getGroupIDByThing(ctx, req.ID)
	if err != nil {
		return err
	}

	return ts.canAccessGroup(ctx, req.Token, grID, req.Action)
}

func (ts *thingsService) CanUserAccessThings(ctx context.Context, req UserAccessThingsReq) error {
	user, err := ts.auth.Identify(ctx, req.Token)
	if err != nil {
		return err
	}

	grIDsByThings, err := ts.getGroupIDsByThings(ctx, req.IDs)
	if err != nil {
		return err
	}

	for _, id := range req.IDs {
		if _, ok := grIDsByThings[id]; !ok {
			return dbutil.ErrNotFound
		}
	}

	var grIDs []string
	switch req.GroupID {
	case "":
		seen := make(map[string]bool, len(grIDsByThings))
		for _, grID := range grIDsByThings {
			if !seen[grID] {
				seen[grID] = true
				grIDs = append(grIDs, grID)
			}
		}
	default:
		for _, grID := range grIDsByThings {
			if grID != req.GroupID {
				return errors.ErrAuthorization
			}
		}
		grIDs = []string{req.GroupID}
	}

	for _, grID := range grIDs {
		if err := ts.canMemberAccessGroup(ctx, req.Token, user.ID, grID, req.Action); err != nil {
			return err
		}
	}

	return nil
}

func (ts *thingsService) CanUserAccessProfile(ctx context.Context, req UserAccessReq) error {
	grID, err := ts.getGroupIDByProfile(ctx, req.ID)
	if err != nil {
		return err
	}

	return ts.canAccessGroup(ctx, req.Token, grID, req.Action)
}

func (ts *thingsService) CanUserAccessGroup(ctx context.Context, req UserAccessReq) error {
	if _, err := ts.groups.RetrieveByID(ctx, req.ID); err != nil {
		return err
	}
	return ts.canAccessGroup(ctx, req.Token, req.ID, req.Action)
}

func (ts *thingsService) CanThingAccessGroup(ctx context.Context, req ThingAccessReq) error {
	thID, err := ts.Identify(ctx, req.ThingKey)
	if err != nil {
		return err
	}

	grID, err := ts.getGroupIDByThing(ctx, thID)
	if err != nil {
		return err
	}

	if grID != req.ID {
		return errors.ErrAuthorization
	}

	return nil
}

func (ts *thingsService) CanThingCommand(ctx context.Context, req ThingCommandReq) error {
	thingGroupID, thingType, err := ts.getThingGroupAndType(ctx, req.ThingID)
	if err != nil {
		return err
	}

	recGroupID, recType, err := ts.getThingGroupAndType(ctx, req.RecipientID)
	if err != nil {
		return err
	}

	if thingGroupID != recGroupID {
		return errors.ErrAuthorization
	}

	return CanCommand(thingType, recType)
}

func (ts *thingsService) CanThingGroupCommand(ctx context.Context, req ThingGroupCommandReq) error {
	thingGroupID, thingType, err := ts.getThingGroupAndType(ctx, req.ThingID)
	if err != nil {
		return err
	}

	if thingGroupID != req.GroupID {
		return errors.ErrAuthorization
	}

	return CanGroupCommand(thingType)
}

func (ts *thingsService) Identify(ctx context.Context, key ThingKey) (string, error) {
	id, err := ts.thingCache.ID(ctx, key)
	if err == nil {
		return id, nil
	}

	id, err = ts.things.RetrieveByKey(ctx, key)
	if err != nil {
		return "", err
	}

	if err := ts.thingCache.Save(ctx, key, id); err != nil {
		return "", err
	}
	return id, nil
}

func (ts *thingsService) UpdateExternalKey(ctx context.Context, token, key, thingID string) error {
	accessReq := UserAccessReq{
		Token:  token,
		ID:     thingID,
		Action: Editor,
	}

	if err := ts.CanUserAccessThing(ctx, accessReq); err != nil {
		return errors.Wrap(errors.ErrAuthorization, err)
	}

	thing, err := ts.things.RetrieveByID(ctx, thingID)
	if err != nil {
		return err
	}

	if err := ts.things.UpdateExternalKey(ctx, key, thingID); err != nil {
		return err
	}

	if err := ts.thingCache.RemoveKey(ctx, ThingKey{Type: KeyTypeExternal, Value: thing.ExternalKey}); err != nil {
		return err
	}

	return nil
}

func (ts *thingsService) RemoveExternalKey(ctx context.Context, token, thingID string) error {
	accessReq := UserAccessReq{
		Token:  token,
		ID:     thingID,
		Action: Admin,
	}

	if err := ts.CanUserAccessThing(ctx, accessReq); err != nil {
		return errors.Wrap(errors.ErrAuthorization, err)
	}

	thing, err := ts.things.RetrieveByID(ctx, thingID)
	if err != nil {
		return err
	}

	if err := ts.things.RemoveExternalKey(ctx, thingID); err != nil {
		return err
	}

	if err := ts.thingCache.RemoveKey(ctx, ThingKey{Type: KeyTypeExternal, Value: thing.ExternalKey}); err != nil {
		return err
	}

	return nil
}

func (ts *thingsService) GetKeyByThingID(ctx context.Context, thingID string) (ThingKey, error) {
	thing, err := ts.things.RetrieveByID(ctx, thingID)
	if err != nil {
		return ThingKey{}, err
	}

	return ThingKey{
		Value: thing.Key,
		Type:  KeyTypeInternal,
	}, nil
}

func (ts *thingsService) GetGroupIDByThing(ctx context.Context, thingID string) (string, error) {
	return ts.getGroupIDByThing(ctx, thingID)
}

func (ts *thingsService) GetGroupIDsByThings(ctx context.Context, thingIDs []string) (map[string]string, error) {
	return ts.getGroupIDsByThings(ctx, thingIDs)
}

func (ts *thingsService) GetGroupIDByProfile(ctx context.Context, profileID string) (string, error) {
	return ts.getGroupIDByProfile(ctx, profileID)
}

func (ts *thingsService) GetOrgIDByGroup(ctx context.Context, groupID string) (string, error) {
	return ts.getOrgIDByGroup(ctx, groupID)
}

func (ts *thingsService) Backup(ctx context.Context, token string) (Backup, error) {
	if err := ts.canAccessPlatform(ctx, token); err != nil {
		return Backup{}, err
	}

	groups, err := ts.groups.BackupAll(ctx)
	if err != nil {
		return Backup{}, err
	}

	groupMemberships, err := ts.groupMemberships.BackupAll(ctx)
	if err != nil {
		return Backup{}, err
	}

	things, err := ts.things.BackupAll(ctx)
	if err != nil {
		return Backup{}, err
	}

	profiles, err := ts.profiles.BackupAll(ctx)
	if err != nil {
		return Backup{}, err
	}

	return Backup{
		Things:           things,
		Profiles:         profiles,
		Groups:           groups,
		GroupMemberships: groupMemberships,
	}, nil
}

func (ts *thingsService) Restore(ctx context.Context, token string, backup Backup) error {
	if err := ts.canAccessPlatform(ctx, token); err != nil {
		return err
	}

	for _, group := range backup.Groups {
		if _, err := ts.groups.Save(ctx, group); err != nil {
			return err
		}
	}

	if _, err := ts.profiles.Save(ctx, backup.Profiles...); err != nil {
		return err
	}

	if _, err := ts.things.Save(ctx, backup.Things...); err != nil {
		return err
	}

	for _, g := range backup.GroupMemberships {
		gm := GroupMembership{
			MemberID: g.MemberID,
			GroupID:  g.GroupID,
			Role:     g.Role,
		}

		if err := ts.groupMemberships.Save(ctx, gm); err != nil {
			return err
		}
	}

	return nil
}

func getTimestamp() time.Time {
	return time.Now().UTC().Round(time.Millisecond)
}

func (ts *thingsService) ListThingsByGroup(ctx context.Context, token string, groupID string, pm PageMetadata) (ThingsPage, error) {
	ar := UserAccessReq{
		Token:  token,
		ID:     groupID,
		Action: Viewer,
	}
	if err := ts.CanUserAccessGroup(ctx, ar); err != nil {
		return ThingsPage{}, err
	}

	return ts.things.RetrieveByGroups(ctx, []string{groupID}, pm)
}

func (ts *thingsService) ViewThingStatsByGroup(ctx context.Context, token, groupID string) ([]ThingStat, error) {
	ar := UserAccessReq{
		Token:  token,
		ID:     groupID,
		Action: Viewer,
	}
	if err := ts.CanUserAccessGroup(ctx, ar); err != nil {
		return nil, err
	}

	return ts.things.RetrieveStatsByGroups(ctx, []string{groupID})
}

func (ts *thingsService) ListProfilesByGroup(ctx context.Context, token, groupID string, pm PageMetadata) (ProfilesPage, error) {
	ar := UserAccessReq{
		Token:  token,
		ID:     groupID,
		Action: Viewer,
	}
	if err := ts.CanUserAccessGroup(ctx, ar); err != nil {
		return ProfilesPage{}, err
	}

	return ts.profiles.RetrieveByGroups(ctx, []string{groupID}, pm)
}

func (ts *thingsService) canAccessPlatform(ctx context.Context, token string) error {
	return ts.auth.Authorize(ctx, domain.AuthzReq{Token: token, Subject: domain.PlatformSub})
}

func (ts *thingsService) canAccessOrg(ctx context.Context, token, orgID, subject, action string) error {
	if err := ts.auth.Authorize(ctx, domain.AuthzReq{Token: token, Object: orgID, Subject: subject, Action: action}); err != nil {
		return errors.Wrap(errors.ErrAuthorization, err)
	}

	return nil
}

func (ts *thingsService) getThingGroupAndType(ctx context.Context, thID string) (groupID, thingType string, err error) {
	groupID, groupErr := ts.thingCache.ViewGroup(ctx, thID)
	thingType, typeErr := ts.thingCache.ViewType(ctx, thID)
	if groupErr == nil && typeErr == nil {
		return groupID, thingType, nil
	}

	th, err := ts.things.RetrieveByID(ctx, thID)
	if err != nil {
		return "", "", err
	}

	if groupErr != nil {
		if err := ts.thingCache.SaveGroup(ctx, th.ID, th.GroupID); err != nil {
			return "", "", err
		}
	}

	if typeErr != nil {
		if err := ts.thingCache.SaveType(ctx, th.ID, th.Type); err != nil {
			return "", "", err
		}
	}

	return th.GroupID, th.Type, nil
}

func (ts *thingsService) getGroupIDByThing(ctx context.Context, thID string) (string, error) {
	grID, err := ts.thingCache.ViewGroup(ctx, thID)
	if err != nil {
		th, err := ts.things.RetrieveByID(ctx, thID)
		if err != nil {
			return "", err
		}
		grID = th.GroupID

		if err := ts.thingCache.SaveGroup(ctx, th.ID, th.GroupID); err != nil {
			return "", err
		}
	}

	return grID, nil
}

func (ts *thingsService) getGroupIDsByThings(ctx context.Context, thIDs []string) (map[string]string, error) {
	grIDs := make(map[string]string, len(thIDs))
	seen := make(map[string]bool, len(thIDs))
	var missing []string

	for _, thID := range thIDs {
		if seen[thID] {
			continue
		}

		seen[thID] = true

		grID, err := ts.thingCache.ViewGroup(ctx, thID)
		if err != nil {
			missing = append(missing, thID)
			continue
		}
		grIDs[thID] = grID
	}

	if len(missing) == 0 {
		return grIDs, nil
	}

	fetched, err := ts.things.RetrieveGroupIDsByThings(ctx, missing)
	if err != nil {
		return nil, err
	}

	for thID, grID := range fetched {
		grIDs[thID] = grID

		if err := ts.thingCache.SaveGroup(ctx, thID, grID); err != nil {
			return nil, err
		}
	}

	return grIDs, nil
}

func (ts *thingsService) getOrgIDByGroup(ctx context.Context, grID string) (string, error) {
	orgID, err := ts.groupCache.ViewOrg(ctx, grID)
	if err != nil {
		gr, err := ts.groups.RetrieveByID(ctx, grID)
		if err != nil {
			return "", err
		}
		orgID = gr.OrgID

		if err := ts.groupCache.SaveOrg(ctx, grID, orgID); err != nil {
			return "", err
		}
	}

	return orgID, nil
}

func (ts *thingsService) getGroupIDByProfile(ctx context.Context, prID string) (string, error) {
	grID, err := ts.profileCache.ViewGroup(ctx, prID)
	if err != nil {
		pr, err := ts.profiles.RetrieveByID(ctx, prID)
		if err != nil {
			return "", err
		}
		grID = pr.GroupID

		if err := ts.profileCache.SaveGroup(ctx, pr.ID, pr.GroupID); err != nil {
			return "", err
		}
	}

	return grID, nil
}

func (ts *thingsService) getConfigByThing(ctx context.Context, thID string) (*Config, error) {
	if prID, err := ts.thingCache.ViewProfile(ctx, thID); err == nil {
		if config, err := ts.profileCache.ViewConfig(ctx, prID); err == nil {
			return config, nil
		}
	}

	profile, err := ts.profiles.RetrieveByThing(ctx, thID)
	if err != nil {
		return nil, err
	}

	// Group membership is cached so that group removal also removes the cached profile and config.
	if err := ts.thingCache.SaveGroup(ctx, thID, profile.GroupID); err != nil {
		return nil, err
	}

	if err := ts.profileCache.SaveGroup(ctx, profile.ID, profile.GroupID); err != nil {
		return nil, err
	}

	if err := ts.thingCache.SaveProfile(ctx, thID, profile.ID); err != nil {
		return nil, err
	}

	if err := ts.profileCache.SaveConfig(ctx, profile.ID, profile.Config); err != nil {
		return nil, err
	}

	return profile.Config, nil
}

func (ts *thingsService) getGroupIDsByMember(ctx context.Context, memberID string) ([]string, error) {
	grIDs, err := ts.groupCache.RetrieveGroupIDsByMember(ctx, memberID)
	if err != nil {
		grIDs, err = ts.groupMemberships.RetrieveGroupIDsByMember(ctx, memberID)
		if err != nil {
			return []string{}, err
		}
	}

	// Org owners and org admins access every group in their orgs without group memberships.
	orgIDs, err := ts.auth.GetOrgIDsByAdmin(ctx, memberID)
	if err != nil {
		return []string{}, err
	}

	seen := make(map[string]bool, len(grIDs))
	for _, grID := range grIDs {
		seen[grID] = true
	}

	orgGrIDs, err := ts.groups.RetrieveIDsByOrgs(ctx, orgIDs)
	if err != nil {
		return []string{}, err
	}

	for _, grID := range orgGrIDs {
		if !seen[grID] {
			seen[grID] = true
			grIDs = append(grIDs, grID)
		}
	}

	return grIDs, nil
}

func (ts *thingsService) getOrgAdminRoles(ctx context.Context, groupID string) (map[string]string, error) {
	orgID, err := ts.getOrgIDByGroup(ctx, groupID)
	if err != nil {
		return nil, err
	}

	oms, err := ts.auth.GetAdminsByOrg(ctx, orgID)
	if err != nil {
		return nil, err
	}

	roles := make(map[string]string, len(oms))
	// Org admins hold every right of the org owner within groups.
	for _, om := range oms {
		roles[om.MemberID] = Owner
	}

	return roles, nil
}

func (ts *thingsService) GetGroupIDsByOrg(ctx context.Context, orgID string, token string) ([]string, error) {
	if err := ts.canAccessOrg(ctx, token, orgID, domain.OrgSub, domain.OrgAdmin); err == nil {
		return ts.groups.RetrieveIDsByOrg(ctx, orgID)
	}

	if err := ts.canAccessOrg(ctx, token, orgID, domain.OrgSub, Viewer); err != nil {
		return []string{}, err
	}

	user, err := ts.auth.Identify(ctx, token)
	if err != nil {
		return nil, err
	}

	return ts.groups.RetrieveIDsByOrgMembership(ctx, orgID, user.ID)
}

func (ts *thingsService) GetThingIDsByGroup(ctx context.Context, ar UserAccessReq) ([]string, error) {
	if err := ts.CanUserAccessGroup(ctx, ar); err != nil {
		return []string{}, err
	}

	return ts.things.RetrieveIDsByGroups(ctx, []string{ar.ID})
}

func (ts *thingsService) GetThingIDsByOrg(ctx context.Context, orgID string, token string) ([]string, error) {
	groupIDs, err := ts.GetGroupIDsByOrg(ctx, orgID, token)
	if err != nil {
		return []string{}, err
	}

	return ts.things.RetrieveIDsByGroups(ctx, groupIDs)
}

func (ts *thingsService) GetThingIDsByProfile(ctx context.Context, profileID string) ([]string, error) {
	if _, err := ts.profiles.RetrieveByID(ctx, profileID); err != nil {
		return []string{}, err
	}

	page, err := ts.things.RetrieveByProfile(ctx, profileID, PageMetadata{})
	if err != nil {
		return []string{}, err
	}

	var thingIDs []string
	for _, t := range page.Things {
		thingIDs = append(thingIDs, t.ID)
	}
	return thingIDs, nil
}

func (ts *thingsService) GetThingIDsByGroupInternal(ctx context.Context, groupID string) ([]string, error) {
	return ts.things.RetrieveIDsByGroups(ctx, []string{groupID})
}

func (ts *thingsService) GetGroupIDsByOrgInternal(ctx context.Context, orgID string) ([]string, error) {
	return ts.groups.RetrieveIDsByOrg(ctx, orgID)
}
