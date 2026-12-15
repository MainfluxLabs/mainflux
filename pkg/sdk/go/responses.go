// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package sdk

import (
	"net/http"
	"time"

	"github.com/MainfluxLabs/mainflux/pkg/transformers/senml"
)

type tokenRes struct {
	Token string `json:"token,omitempty"`
}

type createThingsRes struct {
	Things []Thing `json:"things"`
}

type createProfilesRes struct {
	Profiles []Profile `json:"profiles"`
}

type createGroupsRes struct {
	Groups []Group `json:"groups"`
}

type pageRes struct {
	Total  uint64 `json:"total"`
	Offset uint64 `json:"offset"`
	Limit  uint64 `json:"limit"`
}

// ThingsPage contains list of things in a page with proper metadata.
type ThingsPage struct {
	Things []Thing `json:"things"`
	pageRes
}

// ProfilesPage contains list of profiles in a page with proper metadata.
type ProfilesPage struct {
	Profiles []Profile `json:"profiles"`
	pageRes
}

// MessagesPage contains list of messages in a page with proper metadata.
type MessagesPage struct {
	Messages []senml.Message `json:"messages,omitempty"`
	pageRes
}

// GroupsPage contains list of groups in a page with proper metadata.
type GroupsPage struct {
	Groups []Group `json:"groups"`
	pageRes
}

// OrgsPage contains list of orgs in a page with proper metadata.
type OrgsPage struct {
	Orgs []Org `json:"orgs"`
	pageRes
}

// GroupMembershipsPage contains a list of memberships for a certain group with proper metadata.
type GroupMembershipsPage struct {
	GroupMemberships []GroupMembership `json:"group_memberships"`
	pageRes
}

// OrgMembershipsPage contains org memberships in a page with proper metadata.
type OrgMembershipsPage struct {
	OrgMemberships []OrgMembership `json:"org_memberships"`
	pageRes
}

// UsersPage contains list of users in a page with proper metadata.
type UsersPage struct {
	Users []User `json:"users"`
	pageRes
}

// PlatformInvitesPage contains list of platform invites in a page with proper metadata.
type PlatformInvitesPage struct {
	Invites []PlatformInvite `json:"invites"`
	pageRes
}

type KeyRes struct {
	ID        string     `json:"id,omitempty"`
	Value     string     `json:"value,omitempty"`
	IssuedAt  time.Time  `json:"issued_at,omitempty"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

type InvitesPage struct {
	Invites []Invite `json:"invites,omitempty"`
	pageRes
}

// KeysPage contains list of API keys in a page with proper metadata.
type KeysPage struct {
	Keys []retrieveKeyRes `json:"keys"`
	pageRes
}

func (res KeyRes) Code() int {
	return http.StatusCreated
}

func (res KeyRes) Headers() map[string]string {
	return map[string]string{}
}

func (res KeyRes) Empty() bool {
	return res.Value == ""
}

type retrieveKeyRes struct {
	ID        string     `json:"id,omitempty"`
	IssuerID  string     `json:"issuer_id,omitempty"`
	Subject   string     `json:"subject,omitempty"`
	IssuedAt  time.Time  `json:"issued_at,omitempty"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

func (res retrieveKeyRes) Code() int {
	return http.StatusOK
}

func (res retrieveKeyRes) Headers() map[string]string {
	return map[string]string{}
}

func (res retrieveKeyRes) Empty() bool {
	return false
}

type createWebhooksRes struct {
	Webhooks []Webhook `json:"webhooks"`
}

type createRulesRes struct {
	Rules []Rule `json:"rules"`
}

type createScriptsRes struct {
	Scripts []Script `json:"scripts"`
}

type thingIDsRes struct {
	ThingIDs []string `json:"thing_ids"`
}

type createDownlinksRes struct {
	Downlinks []Downlink `json:"downlinks"`
}

type createModbusClientsRes struct {
	Clients []ModbusClient `json:"clients"`
}

type readModbusRegisterRes struct {
	Value any `json:"value"`
}

type createNotifiersRes struct {
	Notifiers []Notifier `json:"notifiers"`
}

// WebhooksPage contains list of webhooks in a page with proper metadata.
type WebhooksPage struct {
	Webhooks []Webhook `json:"webhooks"`
	pageRes
}

// DownlinksPage contains list of downlinks in a page with proper metadata.
type DownlinksPage struct {
	Downlinks []Downlink `json:"downlinks"`
	pageRes
}

// ModbusClientsPage contains list of Modbus clients in a page with proper metadata.
type ModbusClientsPage struct {
	Clients []ModbusClient `json:"clients"`
	pageRes
}

// RulesPage contains list of rules in a page with proper metadata.
type RulesPage struct {
	Rules []Rule `json:"rules"`
	pageRes
}

// RuleRunsPage contains list of rule runs in a page with proper metadata.
type RuleRunsPage struct {
	Runs []RuleRun `json:"runs"`
	pageRes
}

// ScriptsPage contains list of Lua scripts in a page with proper metadata.
type ScriptsPage struct {
	Scripts []Script `json:"scripts"`
	pageRes
}

// AlarmsPage contains list of alarms in a page with proper metadata.
type AlarmsPage struct {
	Alarms []Alarm `json:"alarms"`
	pageRes
}

// NotifiersPage contains list of notifiers in a page with proper metadata.
type NotifiersPage struct {
	Notifiers []Notifier `json:"notifiers"`
	pageRes
}

// EventsPage contains list of audit events in a page with proper metadata.
type EventsPage struct {
	Events []Event `json:"events"`
	pageRes
}
