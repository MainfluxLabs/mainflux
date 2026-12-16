// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package sdk

import "github.com/MainfluxLabs/mainflux/pkg/domain"

// UserPasswordReq contains old and new passwords
type UserPasswordReq struct {
	OldPassword string `json:"old_password,omitempty"`
	Password    string `json:"password,omitempty"`
}

// passwordResetReq contains the email of the user who requests a password reset
type passwordResetReq struct {
	Email        string `json:"email"`
	RedirectPath string `json:"redirect_path"`
}

// resetPasswordReq contains the password reset token and the new password
type resetPasswordReq struct {
	Token        string `json:"token"`
	Password     string `json:"password"`
	ConfPassword string `json:"confirm_password"`
}

// createPlatformInviteReq contains the platform invite to be created
type createPlatformInviteReq struct {
	Email        string               `json:"email"`
	OrgID        string               `json:"org_id,omitempty"`
	Role         string               `json:"role,omitempty"`
	GroupInvites []domain.GroupInvite `json:"group_invites,omitempty"`
	RedirectPath string               `json:"redirect_path"`
}

// registerByInviteReq contains the user to be registered by platform invite
type registerByInviteReq struct {
	User         User   `json:"user"`
	RedirectPath string `json:"redirect_path"`
}

// deleteProfilesReq contains IDs of profiles to be deleted
type deleteProfilesReq struct {
	ProfileIDs []string `json:"profile_ids"`
}

// deleteThingsReq contains IDs of things to be deleted
type deleteThingsReq struct {
	ThingIDs []string `json:"thing_ids"`
}

// updateThingGroupAndProfileReq contains the group and profile to be assigned to a thing
type updateThingGroupAndProfileReq struct {
	ProfileID string `json:"profile_id"`
	GroupID   string `json:"group_id"`
}

// updateThingMetadataReq contains the metadata to be set for a thing
type updateThingMetadataReq struct {
	ID       string         `json:"id"`
	Metadata map[string]any `json:"metadata,omitempty"`
}

// deleteGroupsReq contains IDs of groups to be deleted
type deleteGroupsReq struct {
	GroupIDs []string `json:"group_ids"`
}

// deleteOrgsReq contains IDs of orgs to be deleted
type deleteOrgsReq struct {
	OrgIDs []string `json:"org_ids"`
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

// ruleThingsReq contains IDs of things to be assigned to or unassigned from a rule
type ruleThingsReq struct {
	ThingIDs []string `json:"thing_ids"`
}

// deleteRulesReq contains IDs of rules to be deleted
type deleteRulesReq struct {
	RuleIDs []string `json:"rule_ids"`
}

// deleteRuleRunsReq contains IDs of rule runs to be deleted
type deleteRuleRunsReq struct {
	RunIDs []string `json:"run_ids"`
}

// deleteScriptsReq contains IDs of Lua scripts to be deleted
type deleteScriptsReq struct {
	ScriptIDs []string `json:"script_ids"`
}

// deleteDownlinksReq contains IDs of downlinks to be deleted
type deleteDownlinksReq struct {
	DownlinkIDs []string `json:"downlink_ids"`
}

// deleteModbusClientsReq contains IDs of Modbus clients to be deleted
type deleteModbusClientsReq struct {
	ClientIDs []string `json:"client_ids"`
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
