// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package mocks

import (
	"context"

	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	domain "github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/things"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var _ domain.ThingsClient = (*thingsServiceMock)(nil)

type thingsServiceMock struct {
	profiles map[string]domain.Profile
	things   map[string]domain.Thing
	groups   map[string]domain.Group
}

// NewThingsService returns mock implementation of things service
func NewThingsService(profiles map[string]domain.Profile, things map[string]domain.Thing, groups map[string]domain.Group) domain.ThingsClient {
	return &thingsServiceMock{profiles, things, groups}
}

func (svc thingsServiceMock) GetPubConfigByKey(_ context.Context, key domain.ThingKey) (domain.PubConfigInfo, error) {
	// Since there is no appropriate way to simulate internal server error,
	// we had to use this obscure approach. ErrorToken simulates gRPC
	// call which returns internal server error.
	if key.Value == "unavailable" {
		return domain.PubConfigInfo{}, status.Error(codes.Internal, "internal server error")
	}

	th, ok := svc.things[key.Value]
	if !ok {
		return domain.PubConfigInfo{}, errors.ErrAuthentication
	}

	return domain.PubConfigInfo{
		ThingID: th.ID,
	}, nil
}

func (svc thingsServiceMock) GetConfigByThing(_ context.Context, _ string) (*domain.ProfileConfig, error) {
	return &domain.ProfileConfig{}, nil
}

func (svc thingsServiceMock) CanUserAccessThing(_ context.Context, req domain.UserAccessReq) error {
	th, ok := svc.things[req.Token]
	if !ok {
		return errors.ErrAuthentication
	}

	if req.ID == th.ID {
		return nil
	}

	return errors.ErrAuthorization
}

func (svc thingsServiceMock) CanUserAccessThings(_ context.Context, req domain.UserAccessThingsReq) error {
	gr, ok := svc.groups[req.Token]
	if !ok {
		return errors.ErrAuthentication
	}

	if req.GroupID != "" && req.GroupID != gr.ID {
		return errors.ErrAuthorization
	}

	for _, id := range req.IDs {
		th, ok := svc.things[id]
		if !ok {
			return errors.ErrAuthorization
		}

		if th.GroupID != gr.ID {
			return errors.ErrAuthorization
		}
	}

	return nil
}

func (svc thingsServiceMock) CanUserAccessProfile(_ context.Context, req domain.UserAccessReq) error {
	gr, ok := svc.groups[req.Token]
	if !ok {
		return errors.ErrAuthentication
	}

	if pr, ok := svc.profiles[req.Token]; ok {
		if pr.GroupID == gr.ID {
			return nil
		}
	}

	return errors.ErrAuthorization
}

func (svc thingsServiceMock) CanUserAccessGroup(_ context.Context, req domain.UserAccessReq) error {
	gr, ok := svc.groups[req.Token]
	if !ok {
		return errors.ErrAuthentication
	}

	if req.ID == gr.ID {
		return nil
	}

	return errors.ErrAuthorization
}

func (svc thingsServiceMock) CanThingAccessGroup(_ context.Context, req domain.ThingAccessReq) error {
	if th, ok := svc.things[req.Value]; ok {
		if th.GroupID == req.ID {
			return nil
		}
	}

	return errors.ErrAuthorization
}

func (svc thingsServiceMock) CanThingCommand(_ context.Context, req domain.ThingCommandReq) error {
	thing, ok := svc.things[req.ThingID]
	if !ok {
		return errors.ErrAuthentication
	}

	recipient, ok := svc.things[req.RecipientID]
	if !ok {
		return errors.ErrAuthentication
	}

	if thing.GroupID != recipient.GroupID {
		return errors.ErrAuthorization
	}

	return things.CanCommand(thing.Type, recipient.Type)
}

func (svc thingsServiceMock) CanThingGroupCommand(_ context.Context, req domain.ThingGroupCommandReq) error {
	thing, ok := svc.things[req.ThingID]
	if !ok {
		return errors.ErrAuthentication
	}

	if thing.GroupID != req.GroupID {
		return errors.ErrAuthorization
	}

	return things.CanGroupCommand(thing.Type)
}

func (svc thingsServiceMock) Identify(_ context.Context, key domain.ThingKey) (string, error) {
	if th, ok := svc.things[key.Value]; ok {
		return th.ID, nil
	}
	return "", errors.ErrAuthentication
}

func (svc thingsServiceMock) GetKeyByThingID(_ context.Context, thingID string) (domain.ThingKey, error) {
	if th, ok := svc.things[thingID]; ok {
		return domain.ThingKey{Value: th.Key}, nil
	}
	return domain.ThingKey{}, dbutil.ErrNotFound
}

func (svc thingsServiceMock) GetGroupIDByThing(_ context.Context, thingID string) (string, error) {
	if th, ok := svc.things[thingID]; ok {
		return th.GroupID, nil
	}
	return "", dbutil.ErrNotFound
}

func (svc thingsServiceMock) GetGroupIDsByThings(_ context.Context, thingIDs []string) (map[string]string, error) {
	groupIDs := make(map[string]string, len(thingIDs))
	for _, thingID := range thingIDs {
		if th, ok := svc.things[thingID]; ok {
			groupIDs[thingID] = th.GroupID
		}
	}
	return groupIDs, nil
}

func (svc thingsServiceMock) GetGroupIDByProfile(_ context.Context, profileID string) (string, error) {
	if pr, ok := svc.profiles[profileID]; ok {
		return pr.GroupID, nil
	}
	return "", dbutil.ErrNotFound
}

func (svc thingsServiceMock) GetGroupIDsByOrg(_ context.Context, req domain.OrgAccessReq) ([]string, error) {
	var ids []string
	for _, g := range svc.groups {
		if g.OrgID == req.OrgID {
			ids = append(ids, g.ID)
		}
	}
	return ids, nil
}

func (svc thingsServiceMock) GetThingIDsByProfile(_ context.Context, profileID string) ([]string, error) {
	var ids []string
	for _, t := range svc.things {
		if t.ProfileID == profileID {
			ids = append(ids, t.ID)
		}
	}
	return ids, nil
}

func (svc thingsServiceMock) GetThingIDsByGroup(ctx context.Context, req domain.UserAccessReq) ([]string, error) {
	if err := svc.CanUserAccessGroup(ctx, req); err != nil {
		return nil, err
	}

	return svc.thingIDsByGroups([]string{req.ID}), nil
}

func (svc thingsServiceMock) GetThingIDsByOrg(ctx context.Context, req domain.OrgAccessReq) ([]string, error) {
	groupIDs, err := svc.GetGroupIDsByOrg(ctx, req)
	if err != nil {
		return nil, err
	}

	return svc.thingIDsByGroups(groupIDs), nil
}

// thingIDsByGroups returns each thing once.
// The things map can hold the same thing under several keys.
func (svc thingsServiceMock) thingIDsByGroups(groupIDs []string) []string {
	groups := make(map[string]bool, len(groupIDs))
	for _, id := range groupIDs {
		groups[id] = true
	}

	seen := make(map[string]bool)
	var ids []string
	for _, th := range svc.things {
		if !groups[th.GroupID] || seen[th.ID] {
			continue
		}
		seen[th.ID] = true
		ids = append(ids, th.ID)
	}

	return ids
}

func (svc thingsServiceMock) CreateGroupMemberships(_ context.Context, _ ...domain.GroupMembership) error {
	return nil
}

func (svc thingsServiceMock) RemoveGroupMembershipsByOrg(_ context.Context, _ string, _ ...string) error {
	return nil
}

func (svc thingsServiceMock) GetGroup(_ context.Context, groupID string) (domain.Group, error) {
	group, ok := svc.groups[groupID]
	if !ok {
		return domain.Group{}, dbutil.ErrNotFound
	}

	return domain.Group{
		ID:    group.ID,
		OrgID: group.OrgID,
		Name:  group.Name,
	}, nil
}
