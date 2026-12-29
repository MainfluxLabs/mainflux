// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

//go:build !test

package api

import (
	"context"
	"time"

	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/things"
	"github.com/go-kit/kit/metrics"
)

var _ things.Service = (*metricsMiddleware)(nil)

type metricsMiddleware struct {
	counter metrics.Counter
	latency metrics.Histogram
	svc     things.Service
}

// MetricsMiddleware instruments core service by tracking request count and latency.
func MetricsMiddleware(svc things.Service, counter metrics.Counter, latency metrics.Histogram) things.Service {
	return &metricsMiddleware{
		counter: counter,
		latency: latency,
		svc:     svc,
	}
}

func (ms *metricsMiddleware) CreateThings(ctx context.Context, token, profileID string, ths ...things.Thing) (saved []things.Thing, err error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "create_things").Add(1)
		ms.latency.With("method", "create_things").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.CreateThings(ctx, token, profileID, ths...)
}

func (ms *metricsMiddleware) UpdateThing(ctx context.Context, token string, thing things.Thing) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "update_thing").Add(1)
		ms.latency.With("method", "update_thing").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.UpdateThing(ctx, token, thing)
}

func (ms *metricsMiddleware) UpdateThingsMetadata(ctx context.Context, token string, things ...things.Thing) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "update_things_metadata").Add(1)
		ms.latency.With("method", "update_things_metadata").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.UpdateThingsMetadata(ctx, token, things...)
}

func (ms *metricsMiddleware) UpdateThingGroupAndProfile(ctx context.Context, token string, thing things.Thing) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "update_thing_group_and_profile").Add(1)
		ms.latency.With("method", "update_thing_group_and_profile").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.UpdateThingGroupAndProfile(ctx, token, thing)
}

func (ms *metricsMiddleware) ViewThing(ctx context.Context, token, id string) (things.Thing, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "view_thing").Add(1)
		ms.latency.With("method", "view_thing").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ViewThing(ctx, token, id)
}

func (ms *metricsMiddleware) ViewMetadataByKey(ctx context.Context, key things.ThingKey) (things.Metadata, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "view_metadata_by_key").Add(1)
		ms.latency.With("method", "view_metadata_by_key").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ViewMetadataByKey(ctx, key)
}

func (ms *metricsMiddleware) ListThings(ctx context.Context, token string, pm things.PageMetadata) (things.ThingsPage, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "list_things").Add(1)
		ms.latency.With("method", "list_things").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ListThings(ctx, token, pm)
}

func (ms *metricsMiddleware) ListThingsByProfile(ctx context.Context, token, prID string, pm things.PageMetadata) (things.ThingsPage, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "list_things_by_profile").Add(1)
		ms.latency.With("method", "list_things_by_profile").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ListThingsByProfile(ctx, token, prID, pm)
}

func (ms *metricsMiddleware) ListThingsByOrg(ctx context.Context, token string, orgID string, pm things.PageMetadata) (things.ThingsPage, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "list_things_by_org").Add(1)
		ms.latency.With("method", "list_things_by_org").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ListThingsByOrg(ctx, token, orgID, pm)
}

func (ms *metricsMiddleware) ViewThingStatsByOrg(ctx context.Context, token, orgID string) ([]things.ThingStat, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "view_thing_stats_by_org").Add(1)
		ms.latency.With("method", "view_thing_stats_by_org").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ViewThingStatsByOrg(ctx, token, orgID)
}

func (ms *metricsMiddleware) RemoveThings(ctx context.Context, token string, id ...string) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "remove_things").Add(1)
		ms.latency.With("method", "remove_things").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.RemoveThings(ctx, token, id...)
}

func (ms *metricsMiddleware) CreateProfiles(ctx context.Context, token, grID string, profiles ...things.Profile) (saved []things.Profile, err error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "create_profiles").Add(1)
		ms.latency.With("method", "create_profiles").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.CreateProfiles(ctx, token, grID, profiles...)
}

func (ms *metricsMiddleware) UpdateProfile(ctx context.Context, token string, profile things.Profile) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "update_profile").Add(1)
		ms.latency.With("method", "update_profile").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.UpdateProfile(ctx, token, profile)
}

func (ms *metricsMiddleware) ViewProfile(ctx context.Context, token, id string) (things.Profile, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "view_profile").Add(1)
		ms.latency.With("method", "view_profile").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ViewProfile(ctx, token, id)
}

func (ms *metricsMiddleware) ListProfiles(ctx context.Context, token string, pm things.PageMetadata) (things.ProfilesPage, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "list_profiles").Add(1)
		ms.latency.With("method", "list_profiles").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ListProfiles(ctx, token, pm)
}

func (ms *metricsMiddleware) ListProfilesByOrg(ctx context.Context, token string, orgID string, pm things.PageMetadata) (things.ProfilesPage, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "list_profiles_by_org").Add(1)
		ms.latency.With("method", "list_profiles_by_org").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ListProfilesByOrg(ctx, token, orgID, pm)
}

func (ms *metricsMiddleware) ViewProfileByThing(ctx context.Context, token, thID string) (things.Profile, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "view_profile_by_thing").Add(1)
		ms.latency.With("method", "view_profile_by_thing").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ViewProfileByThing(ctx, token, thID)
}

func (ms *metricsMiddleware) RemoveProfiles(ctx context.Context, token string, ids ...string) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "remove_profiles").Add(1)
		ms.latency.With("method", "remove_profiles").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.RemoveProfiles(ctx, token, ids...)
}

func (ms *metricsMiddleware) GetPubConfigByKey(ctx context.Context, key things.ThingKey) (things.PubConfigInfo, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "get_pub_config_by_key").Add(1)
		ms.latency.With("method", "get_pub_config_by_key").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.GetPubConfigByKey(ctx, key)
}

func (ms *metricsMiddleware) GetConfigByThing(ctx context.Context, thingID string) (*domain.ProfileConfig, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "get_config_by_thing").Add(1)
		ms.latency.With("method", "get_config_by_thing").Observe(time.Since(begin).Seconds())
	}(time.Now())
	return ms.svc.GetConfigByThing(ctx, thingID)
}

func (ms *metricsMiddleware) CanUserAccessThing(ctx context.Context, req things.UserAccessReq) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "can_user_access_thing").Add(1)
		ms.latency.With("method", "can_user_access_thing").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.CanUserAccessThing(ctx, req)
}

func (ms *metricsMiddleware) CanUserAccessThings(ctx context.Context, req things.UserAccessThingsReq) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "can_user_access_things").Add(1)
		ms.latency.With("method", "can_user_access_things").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.CanUserAccessThings(ctx, req)
}

func (ms *metricsMiddleware) CanUserAccessProfile(ctx context.Context, req things.UserAccessReq) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "can_user_access_profile").Add(1)
		ms.latency.With("method", "can_user_access_profile").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.CanUserAccessProfile(ctx, req)
}

func (ms *metricsMiddleware) CanUserAccessGroup(ctx context.Context, req things.UserAccessReq) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "can_user_access_group").Add(1)
		ms.latency.With("method", "can_user_access_group").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.CanUserAccessGroup(ctx, req)
}

func (ms *metricsMiddleware) CanThingAccessGroup(ctx context.Context, req things.ThingAccessReq) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "can_thing_access_group").Add(1)
		ms.latency.With("method", "can_thing_access_group").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.CanThingAccessGroup(ctx, req)
}

func (ms *metricsMiddleware) CanThingCommand(ctx context.Context, req things.ThingCommandReq) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "can_thing_command").Add(1)
		ms.latency.With("method", "can_thing_command").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.CanThingCommand(ctx, req)
}

func (ms *metricsMiddleware) CanThingGroupCommand(ctx context.Context, req things.ThingGroupCommandReq) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "can_thing_group_command").Add(1)
		ms.latency.With("method", "can_thing_group_command").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.CanThingGroupCommand(ctx, req)
}

func (ms *metricsMiddleware) Identify(ctx context.Context, key things.ThingKey) (string, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "identify").Add(1)
		ms.latency.With("method", "identify").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.Identify(ctx, key)
}

func (ms *metricsMiddleware) GetKeyByThingID(ctx context.Context, thingID string) (things.ThingKey, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "get_key_by_thing_id").Add(1)
		ms.latency.With("method", "get_key_by_thing_id").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.GetKeyByThingID(ctx, thingID)
}

func (ms *metricsMiddleware) GetGroupIDByThing(ctx context.Context, thingID string) (string, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "get_group_id_by_thing").Add(1)
		ms.latency.With("method", "get_group_id_by_thing").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.GetGroupIDByThing(ctx, thingID)
}

func (ms *metricsMiddleware) GetGroupIDsByThings(ctx context.Context, thingIDs []string) (map[string]string, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "get_group_ids_by_things").Add(1)
		ms.latency.With("method", "get_group_ids_by_things").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.GetGroupIDsByThings(ctx, thingIDs)
}

func (ms *metricsMiddleware) GetGroupIDByProfile(ctx context.Context, profileID string) (string, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "get_group_id_by_profile").Add(1)
		ms.latency.With("method", "get_group_id_by_profile").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.GetGroupIDByProfile(ctx, profileID)
}

func (ms *metricsMiddleware) GetOrgIDByGroup(ctx context.Context, groupID string) (string, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "get_org_id_by_group").Add(1)
		ms.latency.With("method", "get_org_id_by_group").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.GetOrgIDByGroup(ctx, groupID)
}

func (ms *metricsMiddleware) GetGroupIDsByOrg(ctx context.Context, orgID string, token string) ([]string, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "get_group_ids_by_org").Add(1)
		ms.latency.With("method", "get_group_ids_by_org").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.GetGroupIDsByOrg(ctx, orgID, token)
}

func (ms *metricsMiddleware) GetThingIDsByGroup(ctx context.Context, req things.UserAccessReq) ([]string, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "get_thing_ids_by_group").Add(1)
		ms.latency.With("method", "get_thing_ids_by_group").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.GetThingIDsByGroup(ctx, req)
}

func (ms *metricsMiddleware) GetThingIDsByOrg(ctx context.Context, orgID string, token string) ([]string, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "get_thing_ids_by_org").Add(1)
		ms.latency.With("method", "get_thing_ids_by_org").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.GetThingIDsByOrg(ctx, orgID, token)
}

func (ms *metricsMiddleware) Backup(ctx context.Context, token string) (bk things.Backup, err error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "backup").Add(1)
		ms.latency.With("method", "backup").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.Backup(ctx, token)
}

func (ms *metricsMiddleware) Restore(ctx context.Context, token string, backup things.Backup) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "restore").Add(1)
		ms.latency.With("method", "restore").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.Restore(ctx, token, backup)
}

func (ms *metricsMiddleware) CreateGroups(ctx context.Context, token, orgID string, grs ...things.Group) ([]things.Group, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "create_groups").Add(1)
		ms.latency.With("method", "create_groups").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.CreateGroups(ctx, token, orgID, grs...)
}

func (ms *metricsMiddleware) UpdateGroup(ctx context.Context, token string, g things.Group) (things.Group, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "update_group").Add(1)
		ms.latency.With("method", "update_group").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.UpdateGroup(ctx, token, g)
}

func (ms *metricsMiddleware) ViewGroup(ctx context.Context, token, id string) (things.Group, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "view_group").Add(1)
		ms.latency.With("method", "view_group").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ViewGroup(ctx, token, id)
}

func (ms *metricsMiddleware) ViewGroupInternal(ctx context.Context, id string) (things.Group, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "view_group_internal").Add(1)
		ms.latency.With("method", "view_group_internal").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ViewGroupInternal(ctx, id)
}

func (ms *metricsMiddleware) ListGroups(ctx context.Context, token string, pm things.PageMetadata) (things.GroupPage, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "list_groups").Add(1)
		ms.latency.With("method", "list_groups").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ListGroups(ctx, token, pm)
}

func (ms *metricsMiddleware) ListGroupsByOrg(ctx context.Context, token, orgID string, pm things.PageMetadata) (things.GroupPage, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "list_groups_by_org").Add(1)
		ms.latency.With("method", "list_groups_by_org").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ListGroupsByOrg(ctx, token, orgID, pm)
}

func (ms *metricsMiddleware) ListThingsByGroup(ctx context.Context, token, groupID string, pm things.PageMetadata) (tp things.ThingsPage, err error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "list_things_by_group").Add(1)
		ms.latency.With("method", "list_things_by_group").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ListThingsByGroup(ctx, token, groupID, pm)
}

func (ms *metricsMiddleware) ViewThingStatsByGroup(ctx context.Context, token, groupID string) ([]things.ThingStat, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "view_thing_stats_by_group").Add(1)
		ms.latency.With("method", "view_thing_stats_by_group").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ViewThingStatsByGroup(ctx, token, groupID)
}

func (ms *metricsMiddleware) ViewGroupByThing(ctx context.Context, token, thingID string) (things.Group, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "view_group_by_thing").Add(1)
		ms.latency.With("method", "view_group_by_thing").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ViewGroupByThing(ctx, token, thingID)
}

func (ms *metricsMiddleware) RemoveGroups(ctx context.Context, token string, ids ...string) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "remove_groups").Add(1)
		ms.latency.With("method", "remove_groups").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.RemoveGroups(ctx, token, ids...)
}

func (ms *metricsMiddleware) RemoveGroupsByOrg(ctx context.Context, orgID string) ([]string, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "remove_groups_by_org").Add(1)
		ms.latency.With("method", "remove_groups_by_org").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.RemoveGroupsByOrg(ctx, orgID)
}

func (ms *metricsMiddleware) ListProfilesByGroup(ctx context.Context, token, groupID string, pm things.PageMetadata) (things.ProfilesPage, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "list_profiles_by_group").Add(1)
		ms.latency.With("method", "list_profiles_by_group").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ListProfilesByGroup(ctx, token, groupID, pm)
}

func (ms *metricsMiddleware) ViewGroupByProfile(ctx context.Context, token, profileID string) (things.Group, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "view_group_by_profile").Add(1)
		ms.latency.With("method", "view_group_by_profile").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ViewGroupByProfile(ctx, token, profileID)
}

func (ms *metricsMiddleware) CreateGroupMemberships(ctx context.Context, token, redirectPath string, gms ...things.GroupMembership) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "create_group_memberships").Add(1)
		ms.latency.With("method", "create_group_memberships").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.CreateGroupMemberships(ctx, token, redirectPath, gms...)
}

func (ms *metricsMiddleware) CreateGroupMembershipsInternal(ctx context.Context, gms ...things.GroupMembership) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "create_group_memberships_internal").Add(1)
		ms.latency.With("method", "create_group_memberships_internal").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.CreateGroupMembershipsInternal(ctx, gms...)
}

func (ms *metricsMiddleware) ListGroupMemberships(ctx context.Context, token, groupID string, pm things.PageMetadata) (things.GroupMembershipsPage, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "list_group_memberships").Add(1)
		ms.latency.With("method", "list_group_memberships").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.ListGroupMemberships(ctx, token, groupID, pm)
}

func (ms *metricsMiddleware) UpdateGroupMemberships(ctx context.Context, token string, gms ...things.GroupMembership) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "update_group_memberships").Add(1)
		ms.latency.With("method", "update_group_memberships").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.UpdateGroupMemberships(ctx, token, gms...)
}

func (ms *metricsMiddleware) RemoveGroupMemberships(ctx context.Context, token, groupID string, memberIDs ...string) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "remove_group_memberships").Add(1)
		ms.latency.With("method", "remove_group_memberships").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.RemoveGroupMemberships(ctx, token, groupID, memberIDs...)
}

func (ms *metricsMiddleware) RemoveGroupMembershipsByOrg(ctx context.Context, orgID string, memberIDs ...string) error {
	defer func(begin time.Time) {
		method := "remove_group_memberships_by_org"
		ms.counter.With("method", method).Add(1)
		ms.latency.With("method", method).Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.RemoveGroupMembershipsByOrg(ctx, orgID, memberIDs...)
}

func (ms *metricsMiddleware) UpdateExternalKey(ctx context.Context, token, key, thingID string) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "update_external_key").Add(1)
		ms.latency.With("method", "update_external_key").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.UpdateExternalKey(ctx, token, key, thingID)
}

func (ms *metricsMiddleware) RemoveExternalKey(ctx context.Context, token, thingID string) error {
	defer func(begin time.Time) {
		ms.counter.With("method", "remove_external_key").Add(1)
		ms.latency.With("method", "remove_external_key").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.RemoveExternalKey(ctx, token, thingID)
}

func (ms *metricsMiddleware) GetThingIDsByProfile(ctx context.Context, profileID string) ([]string, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "get_thing_ids_by_profile").Add(1)
		ms.latency.With("method", "get_thing_ids_by_profile").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.GetThingIDsByProfile(ctx, profileID)
}

func (ms *metricsMiddleware) GetThingIDsByGroupInternal(ctx context.Context, groupID string) ([]string, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "get_thing_ids_by_group_internal").Add(1)
		latency := time.Since(begin).Seconds()
		ms.latency.With("method", "get_thing_ids_by_group_internal").Observe(latency)
	}(time.Now())

	return ms.svc.GetThingIDsByGroupInternal(ctx, groupID)
}

func (ms *metricsMiddleware) GetGroupIDsByOrgInternal(ctx context.Context, orgID string) ([]string, error) {
	defer func(begin time.Time) {
		ms.counter.With("method", "get_group_ids_by_org_internal").Add(1)
		ms.latency.With("method", "get_group_ids_by_org_internal").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return ms.svc.GetGroupIDsByOrgInternal(ctx, orgID)
}
