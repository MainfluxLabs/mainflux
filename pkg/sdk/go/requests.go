// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package sdk

// UserPasswordReq contains old and new passwords
type UserPasswordReq struct {
	OldPassword string `json:"old_password,omitempty"`
	Password    string `json:"password,omitempty"`
}

// deleteProfilesReq contains IDs of profiles to be deleted
type deleteProfilesReq struct {
	ProfileIDs []string `json:"profile_ids"`
}

// deleteThingsReq contains IDs of things to be deleted
type deleteThingsReq struct {
	ThingIDs []string `json:"thing_ids"`
}

// deleteGroupsReq contains IDs of groups to be deleted
type deleteGroupsReq struct {
	GroupIDs []string `json:"group_ids"`
}

// orgMembershipsReq contains org memberships to be created or updated
type orgMembershipsReq struct {
	OrgMemberships []OrgMembership `json:"org_memberships"`
}

// removeMembershipsReq contains IDs of members to be removed
type removeMembershipsReq struct {
	MemberIDs []string `json:"member_ids"`
}

// deleteWebhooksReq contains IDs of webhooks to be deleted
type deleteWebhooksReq struct {
	WebhookIDs []string `json:"webhook_ids"`
}

// createRulesReq contains rules to be created
type createRulesReq struct {
	Rules []Rule `json:"rules"`
}

// createScriptsReq contains Lua scripts to be created
type createScriptsReq struct {
	Scripts []Script `json:"scripts"`
}

// updateAlarmStatusReq contains the status to be set on an alarm
type updateAlarmStatusReq struct {
	Status string `json:"status"`
}

// deleteAlarmsReq contains IDs of alarms to be deleted
type deleteAlarmsReq struct {
	AlarmIDs []string `json:"alarm_ids"`
}

// deleteNotifiersReq contains IDs of notifiers to be deleted
type deleteNotifiersReq struct {
	NotifierIDs []string `json:"notifier_ids"`
}
