// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package events

import "strings"

const (
	OTAStream = mainfluxPrefix + "ota"

	otaUpdatePrefix = "ota_update."

	OTAUpdateCreate      = otaUpdatePrefix + opCreate
	OTAUpdateRetryFailed = otaUpdatePrefix + "retry_failed"
	OTAUpdateRemove      = otaUpdatePrefix + opRemove
)

// OTAUpdateCreated signals the creation of an OTA update for the given things.
type OTAUpdateCreated struct {
	ID       string
	FileName string
	Version  string
	ThingIDs []string
}

func (e OTAUpdateCreated) Operation() string {
	return OTAUpdateCreate
}

func (e OTAUpdateCreated) Encode() map[string]any {
	return redisEvent{
		"id":        e.ID,
		"file_name": e.FileName,
		"version":   e.Version,
		"thing_ids": strings.Join(e.ThingIDs, ","),
	}
}

func decodeOTAUpdateCreated(e redisEvent) OTAUpdateCreated {
	var thingIDs []string
	if ids := e.field("thing_ids", ""); ids != "" {
		thingIDs = strings.Split(ids, ",")
	}

	return OTAUpdateCreated{
		ID:       e.field("id", ""),
		FileName: e.field("file_name", ""),
		Version:  e.field("version", ""),
		ThingIDs: thingIDs,
	}
}

// OTAUpdateFailedRetried signals that an OTA update's failed things were sent the update again.
type OTAUpdateFailedRetried struct {
	ID       string
	ThingIDs []string
}

func (e OTAUpdateFailedRetried) Operation() string {
	return OTAUpdateRetryFailed
}

func (e OTAUpdateFailedRetried) Encode() map[string]any {
	return redisEvent{
		"id":        e.ID,
		"thing_ids": strings.Join(e.ThingIDs, ","),
	}
}

func decodeOTAUpdateFailedRetried(e redisEvent) OTAUpdateFailedRetried {
	var thingIDs []string
	if ids := e.field("thing_ids", ""); ids != "" {
		thingIDs = strings.Split(ids, ",")
	}

	return OTAUpdateFailedRetried{
		ID:       e.field("id", ""),
		ThingIDs: thingIDs,
	}
}

// OTAUpdateRemoved signals that an OTA update has been removed.
type OTAUpdateRemoved struct {
	ID string
}

func (e OTAUpdateRemoved) Operation() string {
	return OTAUpdateRemove
}

func (e OTAUpdateRemoved) Encode() map[string]any {
	return redisEvent{
		"id": e.ID,
	}
}

func decodeOTAUpdateRemoved(e redisEvent) OTAUpdateRemoved {
	return OTAUpdateRemoved{ID: e.field("id", "")}
}
