// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package domain

const (
	// AlarmOriginRule indicates an alarm was triggered by a rule.
	AlarmOriginRule = "rule"
	// AlarmOriginScript indicates an alarm was triggered by a Lua script.
	AlarmOriginScript = "script"
)

const (
	// ConditionTypeThreshold compares a payload field against a numeric threshold.
	ConditionTypeThreshold = "threshold"
	// ConditionTypeScript runs a Lua script and uses its boolean return value.
	ConditionTypeScript = "script"
	// ConditionTypeGeofence checks the record position against an area.
	ConditionTypeGeofence = "geofence"
	// GeofenceModeInside matches a record positioned inside the area.
	GeofenceModeInside = "inside"
	// GeofenceModeOutside matches a record positioned outside the area.
	GeofenceModeOutside = "outside"
	// GeofenceModeEnter matches a record inside the area whose previous position is outside it.
	GeofenceModeEnter = "enter"
	// GeofenceModeExit matches a record outside the area whose previous position is inside it.
	GeofenceModeExit = "exit"
)

// Condition represents a single evaluatable condition used in rules and recorded on alarms.
// Type selects how the condition is evaluated: "threshold" compares Field against Threshold
// using Comparator; "script" runs the Lua script identified by ScriptID and uses its boolean
// return value; "geofence" checks the record position against Area according to Mode.
type Condition struct {
	Type       string   `json:"type"`
	Field      string   `json:"field,omitempty"`
	Comparator string   `json:"comparator,omitempty"`
	Threshold  *float64 `json:"threshold,omitempty"`
	ScriptID   string   `json:"script_id,omitempty"`
	Mode       string   `json:"mode,omitempty"`
	Area       Area     `json:"area,omitempty"`
}

// RuleInfo captures the evaluation logic of the rule that triggered an alarm.
type RuleInfo struct {
	Conditions []Condition `json:"conditions"`
	Operator   string      `json:"operator,omitempty"`
}
