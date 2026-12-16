// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package events

import "encoding/json"

const (
	ShadowsStream = mainfluxPrefix + "shadows"

	shadowPrefix = "shadow."

	ShadowUpdateDesiredState = shadowPrefix + "update_desired_state"
	ShadowRemove             = shadowPrefix + opRemove
)

// ShadowDesiredStateUpdated signals a change of a thing's desired state.
type ShadowDesiredStateUpdated struct {
	ThingID string
	Desired map[string]any
}

func (e ShadowDesiredStateUpdated) Operation() string {
	return ShadowUpdateDesiredState
}

func (e ShadowDesiredStateUpdated) Encode() map[string]any {
	m := redisEvent{
		"thing_id": e.ThingID,
	}
	if e.Desired != nil {
		if b, err := json.Marshal(e.Desired); err == nil {
			m["desired"] = string(b)
		}
	}
	return m
}

func decodeShadowDesiredStateUpdated(e redisEvent) ShadowDesiredStateUpdated {
	sh := ShadowDesiredStateUpdated{ThingID: e.field("thing_id", "")}
	if raw := e.field("desired", ""); raw != "" {
		_ = json.Unmarshal([]byte(raw), &sh.Desired)
	}
	return sh
}

// ShadowRemoved signals that a thing's shadow has been removed.
type ShadowRemoved struct {
	ThingID string
}

func (e ShadowRemoved) Operation() string {
	return ShadowRemove
}

func (e ShadowRemoved) Encode() map[string]any {
	return redisEvent{
		"thing_id": e.ThingID,
	}
}

func decodeShadowRemoved(e redisEvent) ShadowRemoved {
	return ShadowRemoved{ThingID: e.field("thing_id", "")}
}
