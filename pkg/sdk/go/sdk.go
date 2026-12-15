// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package sdk

import (
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/MainfluxLabs/mainflux"
	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
	"github.com/MainfluxLabs/mainflux/pkg/cron"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
)

const (
	// CTJSON represents JSON content type.
	CTJSON ContentType = "application/json"

	// CTJSONSenML represents JSON SenML content type.
	CTJSONSenML ContentType = "application/senml+json"

	// CTBinary represents binary content type.
	CTBinary ContentType = "application/octet-stream"
)

var (
	// ErrFailedCreation indicates that entity creation failed.
	ErrFailedCreation = errors.New("failed to create entity")

	// ErrFailedUpdate indicates that entity update failed.
	ErrFailedUpdate = errors.New("failed to update entity")

	// ErrFailedFetch indicates that fetching of entity data failed.
	ErrFailedFetch = errors.New("failed to fetch entity")

	// ErrFailedRemoval indicates that entity removal failed.
	ErrFailedRemoval = errors.New("failed to remove entity")

	// ErrFailedPublish indicates that publishing message failed.
	ErrFailedPublish = errors.New("failed to publish message")

	// ErrFailedRead indicates that read messages failed.
	ErrFailedRead = errors.New("failed to read messages")

	// ErrInvalidContentType indicates that non-existent message content type
	// was passed.
	ErrInvalidContentType = errors.New("unknown content-type")

	// ErrFetchHealth indicates that fetching of health check failed.
	ErrFetchHealth = errors.New("failed to fetch health check")

	// ErrCerts indicates error fetching certificates.
	ErrCerts = errors.New("failed to fetch certs data")

	// ErrCertsRemove indicates failure while cleaning up from the Certs service.
	ErrCertsRemove = errors.New("failed to remove certificate")

	// ErrAreaNotSupported indicates an area filter on a message deletion request.
	ErrAreaNotSupported = errors.New("area filter is not supported for message deletion")
)

// ContentType represents all possible content types.
type ContentType string

var _ SDK = (*mfSDK)(nil)

// User represents mainflux user its credentials.
type User struct {
	ID       string         `json:"id,omitempty"`
	Email    string         `json:"email,omitempty"`
	Groups   []string       `json:"groups,omitempty"`
	Password string         `json:"password,omitempty"`
	Metadata map[string]any `json:"metadata,omitempty"`
}
type PageMetadata struct {
	Total       uint64         `json:"total"`
	Offset      uint64         `json:"offset"`
	Limit       uint64         `json:"limit"`
	Order       string         `json:"order"`
	Dir         string         `json:"dir"`
	Subtopic    string         `json:"subtopic,omitempty"`
	Format      string         `json:"format,omitempty"`
	Email       string         `json:"email,omitempty"`
	Name        string         `json:"name,omitempty"`
	State       string         `json:"state,omitempty"`
	Type        string         `json:"type,omitempty"`
	ContentType string         `json:"content_type,omitempty"`
	InputType   string         `json:"input_type,omitempty"`
	Status      string         `json:"status,omitempty"`
	From        int64          `json:"from,omitempty"`
	To          int64          `json:"to,omitempty"`
	Method      string         `json:"method,omitempty"`
	URL         string         `json:"url,omitempty"`
	Frequency   string         `json:"frequency,omitempty"`
	IPAddress   string         `json:"ip_address,omitempty"`
	Port        string         `json:"port,omitempty"`
	SlaveID     *uint8         `json:"slave_id,omitempty"`
	Levels      []int32        `json:"levels,omitempty"`
	Protocol    string         `json:"protocol,omitempty"`
	Contact     string         `json:"contact,omitempty"`
	Operation   string         `json:"operation,omitempty"`
	ActionData  map[string]any `json:"action_data,omitempty"`
	Metadata    map[string]any `json:"metadata,omitempty"`
}

// JSONPageMetadata represents query parameters for JSON message endpoints.
type JSONPageMetadata struct {
	Offset      uint64            `json:"offset"`
	Limit       uint64            `json:"limit"`
	Subtopic    string            `json:"subtopic,omitempty"`
	ThingID     string            `json:"thing_id,omitempty"`
	Protocol    string            `json:"protocol,omitempty"`
	From        int64             `json:"from,omitempty"`
	To          int64             `json:"to,omitempty"`
	KeyValues   []domain.KeyValue `json:"key_values,omitempty"`
	Comparator  string            `json:"comparator,omitempty"`
	AggInterval string            `json:"agg_interval,omitempty"`
	AggValue    uint64            `json:"agg_value,omitempty"`
	AggType     string            `json:"agg_type,omitempty"`
	AggFields   []string          `json:"agg_fields,omitempty"`
	Dir         string            `json:"dir,omitempty"`
	Area        domain.Area       `json:"area,omitempty"`
}

// SenMLPageMetadata represents query parameters for SenML message endpoints.
type SenMLPageMetadata struct {
	Offset      uint64      `json:"offset"`
	Limit       uint64      `json:"limit"`
	Subtopic    string      `json:"subtopic,omitempty"`
	ThingID     string      `json:"thing_id,omitempty"`
	Protocol    string      `json:"protocol,omitempty"`
	Name        string      `json:"name,omitempty"`
	Value       float64     `json:"v,omitempty"`
	Comparator  string      `json:"comparator,omitempty"`
	BoolValue   bool        `json:"vb,omitempty"`
	StringValue string      `json:"vs,omitempty"`
	DataValue   string      `json:"vd,omitempty"`
	From        int64       `json:"from,omitempty"`
	To          int64       `json:"to,omitempty"`
	AggInterval string      `json:"agg_interval,omitempty"`
	AggValue    uint64      `json:"agg_value,omitempty"`
	AggType     string      `json:"agg_type,omitempty"`
	AggFields   []string    `json:"agg_fields,omitempty"`
	Dir         string      `json:"dir,omitempty"`
	Area        domain.Area `json:"area,omitempty"`
}

// Group represents mainflux users group.
type Group struct {
	ID          string         `json:"id,omitempty"`
	Name        string         `json:"name,omitempty"`
	OwnerID     string         `json:"owner_id,omitempty"`
	OrgID       string         `json:"org_id,omitempty"`
	Description string         `json:"description,omitempty"`
	Metadata    map[string]any `json:"metadata,omitempty"`
	CreatedAt   time.Time      `json:"created_at,omitempty"`
	UpdatedAt   time.Time      `json:"updated_at,omitempty"`
}

// Thing represents mainflux thing.
type Thing struct {
	ID          string         `json:"id,omitempty"`
	GroupID     string         `json:"group_id,omitempty"`
	ProfileID   string         `json:"profile_id,omitempty"`
	Name        string         `json:"name,omitempty"`
	Type        string         `json:"type,omitempty"`
	Key         string         `json:"key,omitempty"`
	ExternalKey string         `json:"external_key,omitempty"`
	Metadata    map[string]any `json:"metadata,omitempty"`
}

// Profile represents mainflux profile.
type Profile struct {
	ID       string         `json:"id,omitempty"`
	GroupID  string         `json:"group_id,omitempty"`
	Name     string         `json:"name,omitempty"`
	Config   map[string]any `json:"config,omitempty"`
	Metadata map[string]any `json:"metadata,omitempty"`
}

// Org represents mainflux org.
type Org struct {
	ID          string         `json:"id,omitempty"`
	OwnerID     string         `json:"owner_id,omitempty"`
	Name        string         `json:"name,omitempty"`
	Description string         `json:"description,omitempty"`
	Metadata    map[string]any `json:"metadata,omitempty"`
	CreatedAt   time.Time      `json:"created_at,omitempty"`
	UpdatedAt   time.Time      `json:"updated_at,omitempty"`
}

// OrgMembership represents mainflux Org Membership.
type OrgMembership struct {
	MemberID  string    `json:"member_id,omitempty"`
	OrgID     string    `json:"org_id,omitempty"`
	Role      string    `json:"role,omitempty"`
	CreatedAt time.Time `json:"created_at,omitempty"`
	UpdatedAt time.Time `json:"updated_at,omitempty"`
	Email     string    `json:"email,omitempty"`
}

// GroupMembership represents mainflux Group Membership.
type GroupMembership struct {
	MemberID string `json:"member_id,omitempty"`
	Role     string `json:"role,omitempty"`
	Email    string `json:"email,omitempty"`
}

type Key struct {
	ID        string
	Type      uint32
	IssuerID  string
	Subject   string
	IssuedAt  time.Time
	ExpiresAt time.Time
}

type Invite struct {
	ID           string    `json:"id"`
	InviteeID    string    `json:"invitee_id"`
	InviteeEmail string    `json:"invitee_email"`
	InviterID    string    `json:"inviter_id"`
	OrgID        string    `json:"org_id"`
	InviteeRole  string    `json:"invitee_role"`
	CreatedAt    time.Time `json:"created_at"`
	ExpiresAt    time.Time `json:"expires_at"`
}

// PlatformInvite represents an invite to register on the platform.
type PlatformInvite struct {
	ID           string            `json:"id,omitempty"`
	InviteeEmail string            `json:"invitee_email,omitempty"`
	CreatedAt    time.Time         `json:"created_at,omitempty"`
	ExpiresAt    time.Time         `json:"expires_at,omitempty"`
	State        string            `json:"state,omitempty"`
	OrgInvite    *DormantOrgInvite `json:"org_invite,omitempty"`
}

// DormantOrgInvite represents an org invite that is activated when the invitee registers.
type DormantOrgInvite struct {
	ID           string               `json:"id,omitempty"`
	OrgID        string               `json:"org_id,omitempty"`
	OrgName      string               `json:"org_name,omitempty"`
	InviteeRole  string               `json:"invitee_role,omitempty"`
	GroupInvites []domain.GroupInvite `json:"group_invites,omitempty"`
}

type Webhook struct {
	ID      string            `json:"id"`
	GroupID string            `json:"group_id"`
	Name    string            `json:"name"`
	Url     string            `json:"url"`
	Headers map[string]string `json:"headers"`
}

// RuleInput represents the input of a rule.
type RuleInput struct {
	Type     string         `json:"type"`
	ThingIDs []string       `json:"thing_ids"`
	Config   map[string]any `json:"config,omitempty"`
}

// RuleAction represents an action that a rule runs when its conditions are met.
type RuleAction struct {
	ID    string `json:"id,omitempty"`
	Type  string `json:"type"`
	Level int32  `json:"level,omitempty"`
}

// Rule represents mainflux rule.
type Rule struct {
	ID          string             `json:"id,omitempty"`
	GroupID     string             `json:"group_id,omitempty"`
	Name        string             `json:"name"`
	Description string             `json:"description,omitempty"`
	Input       RuleInput          `json:"input"`
	Conditions  []domain.Condition `json:"conditions"`
	Operator    string             `json:"operator,omitempty"`
	Actions     []RuleAction       `json:"actions"`
}

// Script represents mainflux Lua script.
type Script struct {
	ID          string `json:"id,omitempty"`
	GroupID     string `json:"group_id,omitempty"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Script      string `json:"script"`
}

// RuleRunCondition represents the outcome of a rule condition evaluation.
type RuleRunCondition struct {
	Type     string   `json:"type"`
	ScriptID string   `json:"script_id,omitempty"`
	Met      bool     `json:"met"`
	Result   any      `json:"result,omitempty"`
	Logs     []string `json:"logs,omitempty"`
	Error    string   `json:"error,omitempty"`
}

// RuleRunAction represents the outcome of a rule action execution.
type RuleRunAction struct {
	Type  string `json:"type"`
	ID    string `json:"id,omitempty"`
	Error string `json:"error,omitempty"`
}

// RuleRun represents an execution of a rule.
type RuleRun struct {
	ID         string             `json:"id"`
	RuleID     string             `json:"rule_id"`
	ThingID    string             `json:"thing_id"`
	StartedAt  time.Time          `json:"started_at"`
	FinishedAt time.Time          `json:"finished_at"`
	Status     string             `json:"status"`
	Error      string             `json:"error,omitempty"`
	Conditions []RuleRunCondition `json:"conditions,omitempty"`
	Actions    []RuleRunAction    `json:"actions,omitempty"`
}

// TimeFilter represents the time range that a downlink adds to its URL query.
type TimeFilter struct {
	StartParam string `json:"start_param"`
	EndParam   string `json:"end_param"`
	Format     string `json:"format"`
	Forecast   bool   `json:"forecast"`
	Interval   string `json:"interval"`
	Value      uint   `json:"value"`
}

// Downlink represents mainflux downlink.
type Downlink struct {
	ID         string            `json:"id,omitempty"`
	GroupID    string            `json:"group_id,omitempty"`
	ThingID    string            `json:"thing_id,omitempty"`
	Name       string            `json:"name"`
	Url        string            `json:"url"`
	Method     string            `json:"method"`
	Payload    string            `json:"payload,omitempty"`
	Headers    map[string]string `json:"headers,omitempty"`
	Scheduler  cron.Scheduler    `json:"scheduler"`
	TimeFilter TimeFilter        `json:"time_filter"`
	Metadata   map[string]any    `json:"metadata,omitempty"`
}

// ModbusField represents a Modbus data field that a Modbus client reads or writes.
type ModbusField struct {
	Name      string  `json:"name"`
	Type      string  `json:"type"`
	Unit      string  `json:"unit,omitempty"`
	Scale     float64 `json:"scale,omitempty"`
	ByteOrder string  `json:"byte_order,omitempty"`
	Address   uint16  `json:"address"`
	Length    uint16  `json:"length,omitempty"`
	Value     any     `json:"value,omitempty"`
}

// ModbusClient represents mainflux Modbus client.
type ModbusClient struct {
	ID           string         `json:"id,omitempty"`
	GroupID      string         `json:"group_id,omitempty"`
	ThingID      string         `json:"thing_id,omitempty"`
	Name         string         `json:"name"`
	IPAddress    string         `json:"ip_address"`
	Port         string         `json:"port"`
	SlaveID      uint8          `json:"slave_id,omitempty"`
	FunctionCode string         `json:"function_code"`
	Scheduler    cron.Scheduler `json:"scheduler"`
	DataFields   []ModbusField  `json:"data_fields"`
	Metadata     map[string]any `json:"metadata,omitempty"`
}

// ModbusRegister represents a Modbus register that is read or written on request.
type ModbusRegister struct {
	ThingID      string  `json:"thing_id"`
	Name         string  `json:"name,omitempty"`
	Unit         string  `json:"unit,omitempty"`
	IPAddress    string  `json:"ip_address"`
	Port         string  `json:"port"`
	SlaveID      uint8   `json:"slave_id,omitempty"`
	FunctionCode string  `json:"function_code,omitempty"`
	Address      uint16  `json:"address"`
	Type         string  `json:"type,omitempty"`
	ByteOrder    string  `json:"byte_order,omitempty"`
	Scale        float64 `json:"scale,omitempty"`
	Length       uint16  `json:"length,omitempty"`
	Value        any     `json:"value,omitempty"`
}

// Alarm represents mainflux alarm.
type Alarm struct {
	ID       string           `json:"id"`
	ThingID  string           `json:"thing_id"`
	GroupID  string           `json:"group_id"`
	RuleID   string           `json:"rule_id,omitempty"`
	ScriptID string           `json:"script_id,omitempty"`
	Subtopic string           `json:"subtopic"`
	Protocol string           `json:"protocol"`
	Rule     *domain.RuleInfo `json:"rule,omitempty"`
	Level    int32            `json:"level"`
	Status   string           `json:"status"`
	Created  int64            `json:"created"`
}

// Notifier represents mainflux notifier.
type Notifier struct {
	ID       string         `json:"id,omitempty"`
	GroupID  string         `json:"group_id,omitempty"`
	Name     string         `json:"name"`
	Contacts []string       `json:"contacts"`
	Metadata map[string]any `json:"metadata,omitempty"`
}

// Event represents mainflux audit event.
type Event struct {
	ID         string          `json:"id"`
	OccurredAt time.Time       `json:"occurred_at"`
	Operation  string          `json:"operation"`
	Actor      domain.Identity `json:"actor"`
	OrgID      string          `json:"org_id,omitempty"`
	GroupID    string          `json:"group_id,omitempty"`
	ActionData map[string]any  `json:"action_data,omitempty"`
}

type Metadata map[string]any

// SDK contains Mainflux API.
type SDK interface {
	// CreateUser creates mainflux user.
	CreateUser(user User, token string) (string, error)

	// GetUser returns user object by id.
	GetUser(id, token string) (User, error)

	// ListUsers returns list of users.
	ListUsers(pm PageMetadata, token string) (UsersPage, error)

	// CreateToken receives credentials and returns user token.
	CreateToken(user User) (string, error)

	// RegisterUser registers mainflux user.
	RegisterUser(user User) (string, error)

	// UpdateUser updates existing user.
	UpdateUser(user User, token string) error

	// UpdatePassword updates user password.
	UpdatePassword(oldPass, newPass, token string) error

	// GetUserProfile returns the user identified by the provided token.
	GetUserProfile(token string) (User, error)

	// SearchUsers returns page of users that match the provided criteria.
	SearchUsers(pm PageMetadata, token string) (UsersPage, error)

	// VerifyEmail completes self-registration and returns the ID of the registered user.
	VerifyEmail(emailToken string) (string, error)

	// RequestPasswordReset sends a password reset link to the provided email.
	RequestPasswordReset(email string) error

	// ResetPassword sets a new password using the provided password reset token.
	ResetPassword(resetToken, password, confPassword string) error

	// RefreshToken returns a new login token for the session of the provided token.
	RefreshToken(token string) (string, error)

	// EnableUser enables the specified user.
	EnableUser(id, token string) error

	// DisableUser disables the specified user.
	DisableUser(id, token string) error

	// AssignAdminRole assigns the platform admin role to the specified user.
	AssignAdminRole(id, token string) error

	// UnassignAdminRole unassigns the platform admin role from the specified user.
	UnassignAdminRole(id, token string) error

	// ImpersonateUser returns a login token that acts on behalf of the specified user.
	ImpersonateUser(id, token string) (string, error)

	// CreatePlatformInvite creates and sends a new platform invite and returns its ID.
	CreatePlatformInvite(invite PlatformInvite, token string) (string, error)

	// GetPlatformInvite retrieves the specified platform invite.
	GetPlatformInvite(inviteID string) (PlatformInvite, error)

	// ListPlatformInvites returns page of platform invites.
	ListPlatformInvites(pm PageMetadata, token string) (PlatformInvitesPage, error)

	// RevokePlatformInvite revokes the specified platform invite.
	RevokePlatformInvite(inviteID, token string) error

	// RegisterByInvite registers a user by the specified platform invite and returns the user ID.
	RegisterByInvite(user User, inviteID string) (string, error)

	// CreateThing registers new thing and returns its id.
	CreateThing(thing Thing, profileID, token string) (string, error)

	// CreateThings registers new things and returns their ids.
	CreateThings(things []Thing, profileID, token string) ([]Thing, error)

	// ListThings returns page of things.
	ListThings(pm PageMetadata, token string) (ThingsPage, error)

	// ListThingsByProfile returns page of things assigned to the specified profile.
	ListThingsByProfile(profileID string, pm PageMetadata, token string) (ThingsPage, error)

	// GetThing returns thing object by id.
	GetThing(id, token string) (Thing, error)

	// GetThingMetadataByKey retrieves metadata about the thing identified by the given key.
	GetThingMetadataByKey(key domain.ThingKey) (Metadata, error)

	// UpdateThing updates existing thing.
	UpdateThing(thing Thing, thingID, token string) error

	// DeleteThing removes existing thing.
	DeleteThing(id, token string) error

	// DeleteThings removes existing things.
	DeleteThings(ids []string, token string) error

	// IdentifyThing validates thing's key and returns its ID
	IdentifyThing(key domain.ThingKey) (string, error)

	// UpdateExternalThingKey sets the external key of the Thing identified by `thingID`.`
	UpdateExternalThingKey(key, thingID, token string) error

	// ListThingsByOrg returns page of things that belong to the specified org.
	ListThingsByOrg(orgID string, pm PageMetadata, token string) (ThingsPage, error)

	// SearchThings returns page of things that match the provided criteria.
	SearchThings(pm PageMetadata, token string) (ThingsPage, error)

	// SearchThingsByProfile returns page of matching things assigned to the specified profile.
	SearchThingsByProfile(profileID string, pm PageMetadata, token string) (ThingsPage, error)

	// SearchThingsByGroup returns page of matching things that belong to the specified group.
	SearchThingsByGroup(groupID string, pm PageMetadata, token string) (ThingsPage, error)

	// SearchThingsByOrg returns page of matching things that belong to the specified org.
	SearchThingsByOrg(orgID string, pm PageMetadata, token string) (ThingsPage, error)

	// UpdateThingGroupAndProfile assigns the provided group and profile to the specified thing.
	UpdateThingGroupAndProfile(thing Thing, thingID, token string) error

	// UpdateThingsMetadata updates metadata of existing things.
	UpdateThingsMetadata(things []Thing, token string) error

	// DeleteExternalThingKey removes the external key of the specified thing.
	DeleteExternalThingKey(thingID, token string) error

	// CreateGroup creates new group and returns its id.
	CreateGroup(group Group, orgID, token string) (string, error)

	// CreateGroups creates new groups and returns them.
	CreateGroups(groups []Group, orgID, token string) ([]Group, error)

	// DeleteGroup deletes users group.
	DeleteGroup(id, token string) error

	// DeleteGroups delete users groups.
	DeleteGroups(ids []string, token string) error

	// ListGroups returns page of groups.
	ListGroups(meta PageMetadata, token string) (GroupsPage, error)

	// ListGroupsByOrg returns a page of all Groups belonging to the spcified Org.
	ListGroupsByOrg(orgID string, meta PageMetadata, token string) (GroupsPage, error)

	// SearchGroups returns page of groups that match the provided criteria.
	SearchGroups(pm PageMetadata, token string) (GroupsPage, error)

	// SearchGroupsByOrg returns page of matching groups that belong to the specified org.
	SearchGroupsByOrg(orgID string, pm PageMetadata, token string) (GroupsPage, error)

	// GetGroup returns users group object by id.
	GetGroup(id, token string) (Group, error)

	// ListThingsByGroup lists things that are members of specified group.
	ListThingsByGroup(groupID string, meta PageMetadata, token string) (ThingsPage, error)

	// GetGroupByThing retrieves a group that the specified thing is a member of.
	GetGroupByThing(thingID, token string) (Group, error)

	// UpdateGroup updates existing group.
	UpdateGroup(group Group, groupID, token string) error

	// CreateProfile creates new profile and returns its id.
	CreateProfile(profile Profile, groupID, token string) (string, error)

	// CreateProfiles registers new profiles and returns their ids.
	CreateProfiles(profiles []Profile, groupID, token string) ([]Profile, error)

	// ListProfiles returns page of profiles.
	ListProfiles(pm PageMetadata, token string) (ProfilesPage, error)

	// GetProfileByThing returns profile that are assigned to specified thing.
	GetProfileByThing(thingID, token string) (Profile, error)

	// GetProfile returns profile data by id.
	GetProfile(id, token string) (Profile, error)

	// UpdateProfile updates existing profile.
	UpdateProfile(profile Profile, profileID, token string) error

	// DeleteProfile removes existing profile.
	DeleteProfile(id, token string) error

	// DeleteProfiles removes existing profile.
	DeleteProfiles(ids []string, token string) error

	// ListProfilesByGroup lists profiles that are members of specified group.
	ListProfilesByGroup(groupID string, pm PageMetadata, token string) (ProfilesPage, error)

	// GetGroupByProfile retrieves a group that the specified profile is a member of.
	GetGroupByProfile(profileID, token string) (Group, error)

	// ListProfilesByOrg returns page of profiles that belong to the specified org.
	ListProfilesByOrg(orgID string, pm PageMetadata, token string) (ProfilesPage, error)

	// SearchProfiles returns page of profiles that match the provided criteria.
	SearchProfiles(pm PageMetadata, token string) (ProfilesPage, error)

	// SearchProfilesByGroup returns page of matching profiles that belong to the specified group.
	SearchProfilesByGroup(groupID string, pm PageMetadata, token string) (ProfilesPage, error)

	// SearchProfilesByOrg returns page of matching profiles that belong to the specified org.
	SearchProfilesByOrg(orgID string, pm PageMetadata, token string) (ProfilesPage, error)

	// CreateGroupMemberships creates memberships to the specified group.
	CreateGroupMemberships(gms []GroupMembership, groupID, token string) error

	// UpdateGroupMemberships updates existing memberships.
	UpdateGroupMemberships(gms []GroupMembership, groupID, token string) error

	// RemoveGroupMemberships removes memberships from the specified group.
	RemoveGroupMemberships(ids []string, groupID, token string) error

	// ListGroupMemberships lists memberships created for a specified group.
	ListGroupMemberships(groupID string, pm PageMetadata, token string) (GroupMembershipsPage, error)

	// CreateOrg registers a new Org and returns its ID.
	CreateOrg(org Org, token string) (string, error)

	// GetOrg returns org data by id.
	GetOrg(id, token string) (Org, error)

	// UpdateOrg updates existing org.
	UpdateOrg(o Org, orgID, token string) error

	// DeleteOrg removes existing org.
	DeleteOrg(id, token string) error

	// ListOrgs returns page of orgs.
	ListOrgs(meta PageMetadata, token string) (OrgsPage, error)

	// SearchOrgs returns page of orgs that match the provided criteria.
	SearchOrgs(pm PageMetadata, token string) (OrgsPage, error)

	// DeleteOrgs removes existing orgs.
	DeleteOrgs(ids []string, token string) error

	// CreateOrgMemberships creates memberships to the specified org.
	CreateOrgMemberships(oms []OrgMembership, orgID, token string) error

	// GetOrgMembership retrieves a membership for the specified org and member.
	GetOrgMembership(memberID, orgID, token string) (OrgMembership, error)

	// ListOrgMemberships lists memberships created for a specified org.
	ListOrgMemberships(orgID string, meta PageMetadata, token string) (OrgMembershipsPage, error)

	// UpdateOrgMemberships updates existing memberships.
	UpdateOrgMemberships(oms []OrgMembership, orgID, token string) error

	// RemoveOrgMemberships removes memberships from the specified org.
	RemoveOrgMemberships(memberIDs []string, orgID, token string) error

	// SendMessage send message.
	SendMessage(subtopic, msg string, key domain.ThingKey) error

	// ReadMessages read messages.
	ReadMessages(isAdmin bool, pm PageMetadata, keyType, token string) (map[string]any, error)

	// ListJSONMessages lists JSON messages with filtering.
	ListJSONMessages(pm JSONPageMetadata, token string, key domain.ThingKey) (map[string]any, error)

	// ListSenMLMessages lists SenML messages with filtering.
	ListSenMLMessages(pm SenMLPageMetadata, token string, key domain.ThingKey) (map[string]any, error)

	// DeleteJSONMessages deletes JSON messages by thing ID.
	DeleteJSONMessages(thingID, token string, pm JSONPageMetadata) error

	// DeleteSenMLMessages deletes SenML messages by thing ID.
	DeleteSenMLMessages(thingID, token string, pm SenMLPageMetadata) error

	// DeleteAllJSONMessages deletes all JSON messages (admin only).
	DeleteAllJSONMessages(token string, pm JSONPageMetadata) error

	// DeleteAllSenMLMessages deletes all SenML messages (admin only).
	DeleteAllSenMLMessages(token string, pm SenMLPageMetadata) error

	// ExportJSONMessages exports JSON messages.
	ExportJSONMessages(token string, pm JSONPageMetadata, convert, timeFormat string) ([]byte, error)

	// ExportSenMLMessages exports SenML messages.
	ExportSenMLMessages(token string, pm SenMLPageMetadata, convert, timeFormat string) ([]byte, error)

	// BackupMessages backs up all messages (admin only).
	BackupMessages(token string) ([]byte, error)

	// RestoreMessages restores messages from backup data (admin only).
	RestoreMessages(token string, data []byte) error

	// ValidateContentType sets message content type.
	ValidateContentType(ct ContentType) error

	// Health returns things service health check.
	Health() (mainflux.HealthInfo, error)

	// IssueCert issues a certificate for a thing required for mtls.
	IssueCert(thingID string, keyBits int, keyType, valid, token string) (Cert, error)

	// ViewCert retrieves a certificate by its serial number.
	ViewCert(serial, token string) (Cert, error)

	// RevokeCert revokes a certificate by its serial number.
	RevokeCert(serial, token string) error

	// RenewCert renews a certificate by its serial number.
	RenewCert(serial, token string) (Cert, error)

	// ListSerials lists certificate serial numbers for a given thing.
	ListSerials(thingID string, offset, limit uint64, token string) (CertsPage, error)

	// RemoveCert removes a certificate.
	RemoveCert(id, token string) error

	// Issue issues a new key, returning its token value alongside.
	Issue(duration time.Duration, token string) (KeyRes, error)

	// Revoke removes the key with the provided ID that is issued by the user identified by the provided key.
	Revoke(id, token string) error

	// RetrieveKey retrieves data for the key identified by the provided ID, that is issued by the user identified by the provided key.
	RetrieveKey(id, token string) (retrieveKeyRes, error)

	// ListAPIKeys returns page of API keys issued by the user identified by the provided key.
	ListAPIKeys(pm PageMetadata, token string) (KeysPage, error)

	// Logout terminates the session of the provided login key.
	Logout(token string) error

	// LogoutAll terminates all sessions of the user identified by the provided login key.
	LogoutAll(token string) error

	// CreateInvite creates and sends a new Invite.
	CreateInvite(orgID string, om OrgMembership, token string) (Invite, error)

	// RevokeInvite revokes a specific Invite.
	RevokeInvite(inviteID string, token string) error

	// InviteRespond responds to a specific Invite either accepting or declining it.
	InviteRespond(inviteID string, accept bool, token string) error

	// GetInvite retrieves a specific Invite.
	GetInvite(inviteID string, token string) (Invite, error)

	// ListInvitesByUser retrieves a list of Invites either sent out by, or sent to the user identifed by
	// the specific userID.
	ListInvitesByUser(userID string, userType string, pm PageMetadata, token string) (InvitesPage, error)

	// ListInvitesByOrg retrieves a list of Invites sent for the specified org.
	ListInvitesByOrg(orgID string, pm PageMetadata, token string) (InvitesPage, error)

	// CreateWebhooks creates new webhooks.
	CreateWebhooks(whs []Webhook, groupID, token string) ([]Webhook, error)

	// ListWebhooksByGroup lists webhooks who belong to a specified group.
	ListWebhooksByGroup(groupID, token string) (WebhooksPage, error)

	// ListWebhooksByThing lists webhooks who belong to a specified thing.
	ListWebhooksByThing(thingID, token string) (WebhooksPage, error)

	// GetWebhook returns webhook data by id.
	GetWebhook(webhookID, token string) (Webhook, error)

	// UpdateWebhook updates existing webhook.
	UpdateWebhook(wh Webhook, webhookID, token string) error

	// DeleteWebhooks removes existing webhooks.
	DeleteWebhooks(ids []string, token string) error

	// CreateRules creates new rules in the specified group.
	CreateRules(rules []Rule, groupID, token string) ([]Rule, error)

	// GetRule returns rule data by id.
	GetRule(id, token string) (Rule, error)

	// ListRulesByThing lists rules that are assigned to the specified thing.
	ListRulesByThing(thingID string, pm PageMetadata, token string) (RulesPage, error)

	// ListRulesByGroup lists rules that belong to the specified group.
	ListRulesByGroup(groupID string, pm PageMetadata, token string) (RulesPage, error)

	// ListThingIDsByRule lists IDs of things that are assigned to the specified rule.
	ListThingIDsByRule(ruleID, token string) ([]string, error)

	// UpdateRule updates existing rule.
	UpdateRule(rule Rule, ruleID, token string) error

	// AssignThingsToRule assigns things to the specified rule.
	AssignThingsToRule(thingIDs []string, ruleID, token string) error

	// UnassignThingsFromRule unassigns things from the specified rule.
	UnassignThingsFromRule(thingIDs []string, ruleID, token string) error

	// DeleteRules removes existing rules.
	DeleteRules(ids []string, token string) error

	// ListRuleRunsByRule lists runs of the specified rule.
	ListRuleRunsByRule(ruleID string, pm PageMetadata, token string) (RuleRunsPage, error)

	// ListRuleRunsByThing lists rule runs triggered by the specified thing.
	ListRuleRunsByThing(thingID string, pm PageMetadata, token string) (RuleRunsPage, error)

	// DeleteRuleRuns removes existing rule runs.
	DeleteRuleRuns(ids []string, token string) error

	// CreateScripts creates new Lua scripts in the specified group.
	CreateScripts(scripts []Script, groupID, token string) ([]Script, error)

	// ListScriptsByGroup lists Lua scripts that belong to the specified group.
	ListScriptsByGroup(groupID string, pm PageMetadata, token string) (ScriptsPage, error)

	// GetScript returns Lua script data by id.
	GetScript(id, token string) (Script, error)

	// UpdateScript updates existing Lua script.
	UpdateScript(script Script, scriptID, token string) error

	// DeleteScripts removes existing Lua scripts.
	DeleteScripts(ids []string, token string) error

	// CreateDownlinks creates new downlinks for the specified thing.
	CreateDownlinks(dls []Downlink, thingID, token string) ([]Downlink, error)

	// ListDownlinksByThing lists downlinks of the specified thing.
	ListDownlinksByThing(thingID string, pm PageMetadata, token string) (DownlinksPage, error)

	// ListDownlinksByGroup lists downlinks that belong to the specified group.
	ListDownlinksByGroup(groupID string, pm PageMetadata, token string) (DownlinksPage, error)

	// GetDownlink returns downlink data by id.
	GetDownlink(id, token string) (Downlink, error)

	// UpdateDownlink updates existing downlink.
	UpdateDownlink(downlink Downlink, downlinkID, token string) error

	// DeleteDownlinks removes existing downlinks.
	DeleteDownlinks(ids []string, token string) error

	// CreateModbusClients creates new Modbus clients for the specified thing.
	CreateModbusClients(clients []ModbusClient, thingID, token string) ([]ModbusClient, error)

	// ImportModbusClientFromCSV creates a Modbus client with data fields from a CSV file.
	ImportModbusClientFromCSV(client ModbusClient, fields []byte, thingID, token string) (ModbusClient, error)

	// ImportModbusClientFromJSON creates a Modbus client with data fields from a JSON file.
	ImportModbusClientFromJSON(client ModbusClient, fields []byte, thingID, token string) (ModbusClient, error)

	// ListModbusClientsByThing lists Modbus clients of the specified thing.
	ListModbusClientsByThing(thingID string, pm PageMetadata, token string) (ModbusClientsPage, error)

	// ListModbusClientsByGroup lists Modbus clients that belong to the specified group.
	ListModbusClientsByGroup(groupID string, pm PageMetadata, token string) (ModbusClientsPage, error)

	// GetModbusClient returns Modbus client data by id.
	GetModbusClient(id, token string) (ModbusClient, error)

	// UpdateModbusClient updates existing Modbus client.
	UpdateModbusClient(client ModbusClient, clientID, token string) error

	// DeleteModbusClients removes existing Modbus clients.
	DeleteModbusClients(ids []string, token string) error

	// ReadModbusRegister reads the value of a Modbus register.
	ReadModbusRegister(register ModbusRegister, token string) (any, error)

	// WriteModbusRegister writes a value to a Modbus register.
	WriteModbusRegister(register ModbusRegister, token string) error

	// ListAlarmsByThing lists alarms of the specified thing.
	ListAlarmsByThing(thingID string, pm PageMetadata, token string) (AlarmsPage, error)

	// ListAlarmsByGroup lists alarms that belong to the specified group.
	ListAlarmsByGroup(groupID string, pm PageMetadata, token string) (AlarmsPage, error)

	// ListAlarmsByOrg lists alarms that belong to the specified organization.
	ListAlarmsByOrg(orgID string, pm PageMetadata, token string) (AlarmsPage, error)

	// GetAlarm returns alarm data by id.
	GetAlarm(id, token string) (Alarm, error)

	// UpdateAlarmStatus updates the status of existing alarm.
	UpdateAlarmStatus(status, alarmID, token string) error

	// DeleteAlarms removes existing alarms.
	DeleteAlarms(ids []string, token string) error

	// ExportAlarmsByThing exports alarms of the specified thing in the requested file format.
	ExportAlarmsByThing(thingID string, pm PageMetadata, convert, timeFormat, token string) ([]byte, error)

	// CreateSMTPNotifiers creates new SMTP notifiers in the specified group.
	CreateSMTPNotifiers(notifiers []Notifier, groupID, token string) ([]Notifier, error)

	// ListSMTPNotifiersByGroup lists SMTP notifiers that belong to the specified group.
	ListSMTPNotifiersByGroup(groupID string, pm PageMetadata, token string) (NotifiersPage, error)

	// SearchSMTPNotifiersByGroup searches SMTP notifiers that belong to the specified group.
	SearchSMTPNotifiersByGroup(groupID string, pm PageMetadata, token string) (NotifiersPage, error)

	// GetSMTPNotifier returns SMTP notifier data by id.
	GetSMTPNotifier(id, token string) (Notifier, error)

	// UpdateSMTPNotifier updates existing SMTP notifier.
	UpdateSMTPNotifier(notifier Notifier, notifierID, token string) error

	// DeleteSMTPNotifiers removes existing SMTP notifiers.
	DeleteSMTPNotifiers(ids []string, token string) error

	// CreateSMPPNotifiers creates new SMPP notifiers in the specified group.
	CreateSMPPNotifiers(notifiers []Notifier, groupID, token string) ([]Notifier, error)

	// ListSMPPNotifiersByGroup lists SMPP notifiers that belong to the specified group.
	ListSMPPNotifiersByGroup(groupID string, pm PageMetadata, token string) (NotifiersPage, error)

	// SearchSMPPNotifiersByGroup searches SMPP notifiers that belong to the specified group.
	SearchSMPPNotifiersByGroup(groupID string, pm PageMetadata, token string) (NotifiersPage, error)

	// GetSMPPNotifier returns SMPP notifier data by id.
	GetSMPPNotifier(id, token string) (Notifier, error)

	// UpdateSMPPNotifier updates existing SMPP notifier.
	UpdateSMPPNotifier(notifier Notifier, notifierID, token string) error

	// DeleteSMPPNotifiers removes existing SMPP notifiers.
	DeleteSMPPNotifiers(ids []string, token string) error

	// ListEvents lists audit events of the platform.
	ListEvents(pm PageMetadata, token string) (EventsPage, error)

	// ListEventsByOrg lists audit events that belong to the specified organization.
	ListEventsByOrg(orgID string, pm PageMetadata, token string) (EventsPage, error)

	// ListEventsByGroup lists audit events that belong to the specified group.
	ListEventsByGroup(groupID string, pm PageMetadata, token string) (EventsPage, error)
}

type mfSDK struct {
	alarmsURL       string
	auditURL        string
	authURL         string
	certsURL        string
	downlinksURL    string
	httpAdapterURL  string
	modbusURL       string
	readerURL       string
	rulesURL        string
	smppNotifierURL string
	smtpNotifierURL string
	thingsURL       string
	usersURL        string
	webhooksURL     string

	msgContentType ContentType
	client         *http.Client
}

// Config contains sdk configuration parameters.
type Config struct {
	AlarmsURL       string
	AuditURL        string
	AuthURL         string
	CertsURL        string
	DownlinksURL    string
	HTTPAdapterURL  string
	ModbusURL       string
	ReaderURL       string
	RulesURL        string
	SMPPNotifierURL string
	SMTPNotifierURL string
	ThingsURL       string
	UsersURL        string
	WebhooksURL     string

	MsgContentType  ContentType
	TLSVerification bool
}

// NewSDK returns new mainflux SDK instance.
func NewSDK(conf Config) SDK {
	return &mfSDK{
		alarmsURL:       conf.AlarmsURL,
		auditURL:        conf.AuditURL,
		authURL:         conf.AuthURL,
		certsURL:        conf.CertsURL,
		downlinksURL:    conf.DownlinksURL,
		httpAdapterURL:  conf.HTTPAdapterURL,
		modbusURL:       conf.ModbusURL,
		readerURL:       conf.ReaderURL,
		rulesURL:        conf.RulesURL,
		smppNotifierURL: conf.SMPPNotifierURL,
		smtpNotifierURL: conf.SMTPNotifierURL,
		thingsURL:       conf.ThingsURL,
		usersURL:        conf.UsersURL,
		webhooksURL:     conf.WebhooksURL,

		msgContentType: conf.MsgContentType,
		client: &http.Client{
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{
					InsecureSkipVerify: !conf.TLSVerification,
				},
			},
		},
	}
}

func (sdk mfSDK) sendRequest(req *http.Request, token, contentType string) (*http.Response, error) {
	if token != "" {
		req.Header.Set("Authorization", apiutil.BearerPrefix+token)
	}

	if contentType != "" {
		req.Header.Add("Content-Type", contentType)
	}

	return sdk.client.Do(req)
}

func (sdk mfSDK) sendThingRequest(req *http.Request, key domain.ThingKey, contentType string) (*http.Response, error) {
	if key.Value != "" {
		switch key.Type {
		case domain.KeyTypeInternal:
			req.Header.Set("Authorization", apiutil.ThingKeyPrefixInternal+key.Value)
		case domain.KeyTypeExternal:
			req.Header.Set("Authorization", apiutil.ThingKeyPrefixExternal+key.Value)
		}
	}

	if contentType != "" {
		req.Header.Add("Content-Type", contentType)
	}

	return sdk.client.Do(req)
}

func (sdk mfSDK) withQueryParams(baseURL, endpoint string, pm PageMetadata) (string, error) {
	q, err := pm.query()
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s/%s?%s", baseURL, endpoint, q), nil
}

func (pm PageMetadata) query() (string, error) {
	q := url.Values{}
	q.Add("total", strconv.FormatUint(pm.Total, 10))
	q.Add("offset", strconv.FormatUint(pm.Offset, 10))
	q.Add("limit", strconv.FormatUint(pm.Limit, 10))

	if pm.Email != "" {
		q.Add("email", pm.Email)
	}

	if pm.Name != "" {
		q.Add("name", pm.Name)
	}

	if pm.Contact != "" {
		q.Add("contact", pm.Contact)
	}

	if pm.Subtopic != "" {
		q.Add("subtopic", pm.Subtopic)
	}

	if pm.Format != "" {
		q.Add("format", pm.Format)
	}

	if pm.Order != "" {
		q.Add("order", pm.Order)
	}

	if pm.Dir != "" {
		q.Add("dir", pm.Dir)
	}

	if pm.State != "" {
		q.Add("state", pm.State)
	}

	if pm.Type != "" {
		q.Add("type", pm.Type)
	}

	if pm.ContentType != "" {
		q.Add("content_type", pm.ContentType)
	}

	if pm.InputType != "" {
		q.Add("input_type", pm.InputType)
	}

	if len(pm.Levels) > 0 {
		levels := make([]string, 0, len(pm.Levels))
		for _, l := range pm.Levels {
			levels = append(levels, strconv.FormatInt(int64(l), 10))
		}
		q.Add("level", strings.Join(levels, ","))
	}

	if pm.Status != "" {
		q.Add("status", pm.Status)
	}

	if pm.Protocol != "" {
		q.Add("protocol", pm.Protocol)
	}

	if pm.From != 0 {
		q.Add("from", strconv.FormatInt(pm.From, 10))
	}

	if pm.To != 0 {
		q.Add("to", strconv.FormatInt(pm.To, 10))
	}

	if pm.Method != "" {
		q.Add("method", pm.Method)
	}

	if pm.URL != "" {
		q.Add("url", pm.URL)
	}

	if pm.Frequency != "" {
		q.Add("frequency", pm.Frequency)
	}

	if pm.IPAddress != "" {
		q.Add("ip_address", pm.IPAddress)
	}

	if pm.Port != "" {
		q.Add("port", pm.Port)
	}

	if pm.SlaveID != nil {
		q.Add("slave_id", strconv.FormatUint(uint64(*pm.SlaveID), 10))
	}

	if pm.Operation != "" {
		q.Add("operation", pm.Operation)
	}

	if pm.ActionData != nil {
		ad, err := json.Marshal(pm.ActionData)
		if err != nil {
			return "", err
		}
		q.Add("action_data", string(ad))
	}

	if pm.Metadata != nil {
		md, err := json.Marshal(pm.Metadata)
		if err != nil {
			return "", err
		}
		q.Add("metadata", string(md))
	}

	return q.Encode(), nil
}
