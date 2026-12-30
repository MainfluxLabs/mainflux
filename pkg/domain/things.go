// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package domain

import (
	"context"
	"encoding/json"
	"time"
)

// Thing key type constants.
const (
	KeyTypeInternal = "internal"
	KeyTypeExternal = "external"
)

// Group role constants.
const (
	GroupViewer = "viewer"
	GroupEditor = "editor"
	GroupAdmin  = "admin"
	GroupOwner  = "owner"
)

// Location is a geographic position given by latitude and longitude.
type Location struct {
	Lat *float64 `json:"lat,omitempty"`
	Lon *float64 `json:"lon,omitempty"`
}

// UnmarshalJSON accepts an empty location or one with both coordinates.
func (l *Location) UnmarshalJSON(data []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}

	if len(fields) == 0 {
		*l = Location{}
		return nil
	}

	var point Point
	if err := json.Unmarshal(data, &point); err != nil {
		return err
	}

	l.Lat = &point.Lat
	l.Lon = &point.Lon

	return nil
}

// IsEmpty reports whether the location has no coordinates.
func (l Location) IsEmpty() bool {
	return l.Lat == nil && l.Lon == nil
}

// IsValid reports whether the location is empty or has both coordinates within limits.
func (l Location) IsValid() bool {
	if l.IsEmpty() {
		return true
	}

	if l.Lat == nil || l.Lon == nil {
		return false
	}

	return isInRange(*l.Lat, *l.Lon)
}

// Thing represents a Mainflux thing. Each thing is owned by one user, and
// it is assigned with the unique identifier and (temporary) access key.
type Thing struct {
	ID              string    `json:"id,omitempty"`
	GroupID         string    `json:"group_id,omitempty"`
	ProfileID       string    `json:"profile_id,omitempty"`
	Name            string    `json:"name,omitempty"`
	Type            string    `json:"type,omitempty"`
	Key             string    `json:"key,omitempty"`
	ExternalKey     string    `json:"external_key,omitempty"`
	DefaultLocation *Location `json:"default_location,omitempty"`
	Metadata        Metadata  `json:"metadata,omitempty"`
}

// ThingsPage contains page related metadata as well as list of things that
// belong to this page.
type ThingsPage struct {
	Total  uint64  `json:"total"`
	Things []Thing `json:"things"`
}

// ThingKey represents a Thing authentication key and its type.
type ThingKey struct {
	Value string `json:"key"`
	Type  string `json:"type"`
}

// Profile represents a communication group (things that can exchange messages).
type Profile struct {
	ID       string         `json:"id,omitempty"`
	GroupID  string         `json:"group_id,omitempty"`
	Name     string         `json:"name,omitempty"`
	Config   *ProfileConfig `json:"config,omitempty"`
	Metadata Metadata       `json:"metadata,omitempty"`
}

// Group represents group information.
type Group struct {
	ID          string    `json:"id,omitempty"`
	OrgID       string    `json:"org_id,omitempty"`
	Name        string    `json:"name,omitempty"`
	Description string    `json:"description,omitempty"`
	Metadata    Metadata  `json:"metadata,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// GroupPage contains page metadata and list of groups.
type GroupPage struct {
	Total  uint64  `json:"total"`
	Groups []Group `json:"groups"`
}

// ProfilesPage contains page metadata and list of profiles.
type ProfilesPage struct {
	Total    uint64    `json:"total"`
	Profiles []Profile `json:"profiles"`
}

// UserAccessReq represents a user access request.
type UserAccessReq struct {
	Token  string
	ID     string
	Action string
}

// UserAccessThingsReq represents a user access request for multiple things.
// GroupID is optional: when set, every thing must belong to that group and the
// group is authorized once; when empty, the group of each thing is resolved and
// every distinct group is authorized.
type UserAccessThingsReq struct {
	Token   string
	IDs     []string
	GroupID string
	Action  string
}

// ThingAccessReq represents a thing access request.
type ThingAccessReq struct {
	ThingKey
	ID string
}

// OrgAccessReq represents an org access request.
type OrgAccessReq struct {
	OrgID string
	Token string
}

// PubConfigInfo represents publish config from GetPubConfigByKey.
type PubConfigInfo struct {
	ThingID       string
	ProfileConfig *ProfileConfig
}

// ThingCommandReq represents a request to authorize an inter-thing command.
type ThingCommandReq struct {
	ThingID     string
	RecipientID string
}

// ThingGroupCommandReq represents a request to authorize a thing group command.
type ThingGroupCommandReq struct {
	ThingID string
	GroupID string
}

// ProfileConfig represents profile configuration.
type ProfileConfig struct {
	ContentType    string      `json:"content_type"`
	Transformer    Transformer `json:"transformer"`
	WriteEnabled   bool        `json:"write_enabled"`
	WebhookEnabled bool        `json:"webhook_enabled"`
	RuleEnabled    bool        `json:"rule_enabled"`
}

// Transformer represents message transformation config.
type Transformer struct {
	DataFilters  []string `json:"data_filters"`
	DataField    string   `json:"data_field"`
	TimeField    string   `json:"time_field"`
	TimeFormat   string   `json:"time_format"`
	TimeLocation string   `json:"time_location"`
	LatField     string   `json:"lat_field"`
	LonField     string   `json:"lon_field"`
	LatLonField  string   `json:"lat_lon_field"`
}

// GroupMembership represents a group membership.
type GroupMembership struct {
	GroupID  string `json:"group_id,omitempty"`
	MemberID string `json:"member_id,omitempty"`
	Email    string `json:"email,omitempty"`
	Role     string `json:"role,omitempty"`
}

// GroupMembershipsPage contains page metadata and list of group memberships.
type GroupMembershipsPage struct {
	Total            uint64            `json:"total"`
	GroupMemberships []GroupMembership `json:"group_memberships"`
}

type ThingsClient interface {
	GetPubConfigByKey(ctx context.Context, key ThingKey) (PubConfigInfo, error)
	GetConfigByThing(ctx context.Context, thingID string) (*ProfileConfig, error)
	CanUserAccessThing(ctx context.Context, ar UserAccessReq) error
	CanUserAccessThings(ctx context.Context, ar UserAccessThingsReq) error
	CanUserAccessProfile(ctx context.Context, ar UserAccessReq) error
	CanUserAccessGroup(ctx context.Context, ar UserAccessReq) error
	CanThingAccessGroup(ctx context.Context, ar ThingAccessReq) error
	CanThingCommand(ctx context.Context, req ThingCommandReq) error
	CanThingGroupCommand(ctx context.Context, req ThingGroupCommandReq) error
	Identify(ctx context.Context, key ThingKey) (string, error)
	GetGroupIDByThing(ctx context.Context, thingID string) (string, error)
	GetGroupIDByProfile(ctx context.Context, profileID string) (string, error)
	GetGroupIDsByOrg(ctx context.Context, ar OrgAccessReq) ([]string, error)
	GetThingIDsByProfile(ctx context.Context, profileID string) ([]string, error)
	GetThingIDsByGroup(ctx context.Context, ar UserAccessReq) ([]string, error)
	GetThingIDsByOrg(ctx context.Context, ar OrgAccessReq) ([]string, error)
	CreateGroupMemberships(ctx context.Context, memberships ...GroupMembership) error
	RemoveGroupMembershipsByOrg(ctx context.Context, orgID string, memberIDs ...string) error
	GetGroup(ctx context.Context, groupID string) (Group, error)
	GetKeyByThingID(ctx context.Context, thingID string) (ThingKey, error)
}
