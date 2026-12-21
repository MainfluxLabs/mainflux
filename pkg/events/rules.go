// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package events

import "strings"

const (
	RulesStream = mainfluxPrefix + "rules"

	rulePrefix    = "rule."
	scriptPrefix  = "script."
	ruleRunPrefix = "rule_run."

	RuleCreate         = rulePrefix + opCreate
	RuleUpdate         = rulePrefix + opUpdate
	RuleAssignThings   = rulePrefix + "assign_things"
	RuleUnassignThings = rulePrefix + "unassign_things"
	RuleRemove         = rulePrefix + opRemove

	ScriptCreate = scriptPrefix + opCreate
	ScriptUpdate = scriptPrefix + opUpdate
	ScriptRemove = scriptPrefix + opRemove

	RuleRunRemove = ruleRunPrefix + opRemove
)

// RuleCreated signals the creation of a rule and the things it was assigned to.
type RuleCreated struct {
	ID          string
	Name        string
	Description string
	ThingIDs    []string
}

func (e RuleCreated) Operation() string {
	return RuleCreate
}

func (e RuleCreated) Encode() map[string]any {
	m := encodeDescribed(e.ID, e.Name, e.Description, nil)
	if len(e.ThingIDs) > 0 {
		m["thing_ids"] = strings.Join(e.ThingIDs, ",")
	}
	return m
}

func decodeRuleCreated(e redisEvent) RuleCreated {
	r := RuleCreated{
		ID:          e.field("id", ""),
		Name:        e.field("name", ""),
		Description: e.field("description", ""),
	}
	if raw := e.field("thing_ids", ""); raw != "" {
		r.ThingIDs = strings.Split(raw, ",")
	}
	return r
}

// RuleUpdated signals a rule update.
type RuleUpdated struct {
	ID          string
	Name        string
	Description string
}

func (e RuleUpdated) Operation() string {
	return RuleUpdate
}

func (e RuleUpdated) Encode() map[string]any {
	return encodeDescribed(e.ID, e.Name, e.Description, nil)
}

func decodeRuleUpdated(e redisEvent) RuleUpdated {
	return RuleUpdated{
		ID:          e.field("id", ""),
		Name:        e.field("name", ""),
		Description: e.field("description", ""),
	}
}

// RuleThingsAssigned signals that things have been assigned to a rule.
type RuleThingsAssigned struct {
	ID       string
	ThingIDs []string
}

func (e RuleThingsAssigned) Operation() string {
	return RuleAssignThings
}

func (e RuleThingsAssigned) Encode() map[string]any {
	return redisEvent{
		"id":        e.ID,
		"thing_ids": strings.Join(e.ThingIDs, ","),
	}
}

func decodeRuleThingsAssigned(e redisEvent) RuleThingsAssigned {
	r := RuleThingsAssigned{ID: e.field("id", "")}
	if raw := e.field("thing_ids", ""); raw != "" {
		r.ThingIDs = strings.Split(raw, ",")
	}
	return r
}

// RuleThingsUnassigned signals that things have been unassigned from a rule.
type RuleThingsUnassigned struct {
	ID       string
	ThingIDs []string
}

func (e RuleThingsUnassigned) Operation() string {
	return RuleUnassignThings
}

func (e RuleThingsUnassigned) Encode() map[string]any {
	return redisEvent{
		"id":        e.ID,
		"thing_ids": strings.Join(e.ThingIDs, ","),
	}
}

func decodeRuleThingsUnassigned(e redisEvent) RuleThingsUnassigned {
	r := RuleThingsUnassigned{ID: e.field("id", "")}
	if raw := e.field("thing_ids", ""); raw != "" {
		r.ThingIDs = strings.Split(raw, ",")
	}
	return r
}

// RuleRemoved signals that a rule has been removed.
type RuleRemoved struct {
	ID string
}

func (e RuleRemoved) Operation() string {
	return RuleRemove
}

func (e RuleRemoved) Encode() map[string]any {
	return redisEvent{
		"id": e.ID,
	}
}

func decodeRuleRemoved(e redisEvent) RuleRemoved {
	return RuleRemoved{ID: e.field("id", "")}
}

// ScriptCreated signals the creation of a Lua script, without its source code.
type ScriptCreated struct {
	ID          string
	Name        string
	Description string
}

func (e ScriptCreated) Operation() string {
	return ScriptCreate
}

func (e ScriptCreated) Encode() map[string]any {
	return encodeDescribed(e.ID, e.Name, e.Description, nil)
}

func decodeScriptCreated(e redisEvent) ScriptCreated {
	return ScriptCreated{
		ID:          e.field("id", ""),
		Name:        e.field("name", ""),
		Description: e.field("description", ""),
	}
}

// ScriptUpdated signals a Lua script update, without its source code.
type ScriptUpdated struct {
	ID          string
	Name        string
	Description string
}

func (e ScriptUpdated) Operation() string {
	return ScriptUpdate
}

func (e ScriptUpdated) Encode() map[string]any {
	return encodeDescribed(e.ID, e.Name, e.Description, nil)
}

func decodeScriptUpdated(e redisEvent) ScriptUpdated {
	return ScriptUpdated{
		ID:          e.field("id", ""),
		Name:        e.field("name", ""),
		Description: e.field("description", ""),
	}
}

// ScriptRemoved signals that a Lua script has been removed.
type ScriptRemoved struct {
	ID string
}

func (e ScriptRemoved) Operation() string {
	return ScriptRemove
}

func (e ScriptRemoved) Encode() map[string]any {
	return redisEvent{
		"id": e.ID,
	}
}

func decodeScriptRemoved(e redisEvent) ScriptRemoved {
	return ScriptRemoved{ID: e.field("id", "")}
}

// RuleRunRemoved signals that a rule run has been removed.
type RuleRunRemoved struct {
	ID string
}

func (e RuleRunRemoved) Operation() string {
	return RuleRunRemove
}

func (e RuleRunRemoved) Encode() map[string]any {
	return redisEvent{
		"id": e.ID,
	}
}

func decodeRuleRunRemoved(e redisEvent) RuleRunRemoved {
	return RuleRunRemoved{ID: e.field("id", "")}
}
