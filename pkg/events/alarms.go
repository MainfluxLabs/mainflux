// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package events

const (
	AlarmsStream = mainfluxPrefix + "alarms"

	alarmPrefix = "alarm."

	AlarmUpdateStatus = alarmPrefix + "update_status"
	AlarmRemove       = alarmPrefix + opRemove
)

// AlarmStatusUpdated signals a change of an alarm's status.
type AlarmStatusUpdated struct {
	ID     string
	Status string
}

func (e AlarmStatusUpdated) Operation() string {
	return AlarmUpdateStatus
}

func (e AlarmStatusUpdated) Encode() map[string]any {
	return redisEvent{
		"id":     e.ID,
		"status": e.Status,
	}
}

func decodeAlarmStatusUpdated(e redisEvent) AlarmStatusUpdated {
	return AlarmStatusUpdated{
		ID:     e.field("id", ""),
		Status: e.field("status", ""),
	}
}

// AlarmRemoved signals that an alarm has been removed.
type AlarmRemoved struct {
	ID string
}

func (e AlarmRemoved) Operation() string {
	return AlarmRemove
}

func (e AlarmRemoved) Encode() map[string]any {
	return redisEvent{
		"id": e.ID,
	}
}

func decodeAlarmRemoved(e redisEvent) AlarmRemoved {
	return AlarmRemoved{ID: e.field("id", "")}
}
