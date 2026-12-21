// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package events

import "encoding/json"

const (
	FilestoreStream = mainfluxPrefix + "filestore"

	thingFilePrefix = "thing_file."
	groupFilePrefix = "group_file."

	ThingFileCreate = thingFilePrefix + opCreate
	ThingFileUpdate = thingFilePrefix + opUpdate
	ThingFileRemove = thingFilePrefix + opRemove

	GroupFileCreate = groupFilePrefix + opCreate
	GroupFileUpdate = groupFilePrefix + opUpdate
	GroupFileRemove = groupFilePrefix + opRemove
)

// ThingFileCreated signals that a thing has saved a file.
type ThingFileCreated struct {
	ThingID  string
	Name     string
	Class    string
	Format   string
	Metadata map[string]any
}

func (e ThingFileCreated) Operation() string {
	return ThingFileCreate
}

func (e ThingFileCreated) Encode() map[string]any {
	m := encodeFile(e.Name, e.Class, e.Format, e.Metadata)
	m["thing_id"] = e.ThingID
	return m
}

func decodeThingFileCreated(e redisEvent) ThingFileCreated {
	name, class, format, metadata := decodeFile(e)
	return ThingFileCreated{
		ThingID:  e.field("thing_id", ""),
		Name:     name,
		Class:    class,
		Format:   format,
		Metadata: metadata,
	}
}

// ThingFileUpdated signals that a thing has updated a file's metadata.
type ThingFileUpdated struct {
	ThingID  string
	Name     string
	Class    string
	Format   string
	Metadata map[string]any
}

func (e ThingFileUpdated) Operation() string {
	return ThingFileUpdate
}

func (e ThingFileUpdated) Encode() map[string]any {
	m := encodeFile(e.Name, e.Class, e.Format, e.Metadata)
	m["thing_id"] = e.ThingID
	return m
}

func decodeThingFileUpdated(e redisEvent) ThingFileUpdated {
	name, class, format, metadata := decodeFile(e)
	return ThingFileUpdated{
		ThingID:  e.field("thing_id", ""),
		Name:     name,
		Class:    class,
		Format:   format,
		Metadata: metadata,
	}
}

// ThingFileRemoved signals that a thing has removed a file.
type ThingFileRemoved struct {
	ThingID string
	Name    string
	Class   string
	Format  string
}

func (e ThingFileRemoved) Operation() string {
	return ThingFileRemove
}

func (e ThingFileRemoved) Encode() map[string]any {
	m := encodeFile(e.Name, e.Class, e.Format, nil)
	m["thing_id"] = e.ThingID
	return m
}

func decodeThingFileRemoved(e redisEvent) ThingFileRemoved {
	name, class, format, _ := decodeFile(e)
	return ThingFileRemoved{
		ThingID: e.field("thing_id", ""),
		Name:    name,
		Class:   class,
		Format:  format,
	}
}

// GroupFileCreated signals the upload of a group file.
type GroupFileCreated struct {
	Name     string
	Class    string
	Format   string
	Metadata map[string]any
}

func (e GroupFileCreated) Operation() string {
	return GroupFileCreate
}

func (e GroupFileCreated) Encode() map[string]any {
	return encodeFile(e.Name, e.Class, e.Format, e.Metadata)
}

func decodeGroupFileCreated(e redisEvent) GroupFileCreated {
	name, class, format, metadata := decodeFile(e)
	return GroupFileCreated{
		Name:     name,
		Class:    class,
		Format:   format,
		Metadata: metadata,
	}
}

// GroupFileUpdated signals an update of a group file's metadata.
type GroupFileUpdated struct {
	Name     string
	Class    string
	Format   string
	Metadata map[string]any
}

func (e GroupFileUpdated) Operation() string {
	return GroupFileUpdate
}

func (e GroupFileUpdated) Encode() map[string]any {
	return encodeFile(e.Name, e.Class, e.Format, e.Metadata)
}

func decodeGroupFileUpdated(e redisEvent) GroupFileUpdated {
	name, class, format, metadata := decodeFile(e)
	return GroupFileUpdated{
		Name:     name,
		Class:    class,
		Format:   format,
		Metadata: metadata,
	}
}

// GroupFileRemoved signals that a group file has been removed.
type GroupFileRemoved struct {
	Name   string
	Class  string
	Format string
}

func (e GroupFileRemoved) Operation() string {
	return GroupFileRemove
}

func (e GroupFileRemoved) Encode() map[string]any {
	return encodeFile(e.Name, e.Class, e.Format, nil)
}

func decodeGroupFileRemoved(e redisEvent) GroupFileRemoved {
	name, class, format, _ := decodeFile(e)
	return GroupFileRemoved{
		Name:   name,
		Class:  class,
		Format: format,
	}
}

func encodeFile(name, class, format string, metadata map[string]any) map[string]any {
	m := redisEvent{
		"name":   name,
		"class":  class,
		"format": format,
	}
	if metadata != nil {
		if b, err := json.Marshal(metadata); err == nil {
			m["metadata"] = string(b)
		}
	}
	return m
}

func decodeFile(e redisEvent) (name, class, format string, metadata map[string]any) {
	name = e.field("name", "")
	class = e.field("class", "")
	format = e.field("format", "")
	if raw := e.field("metadata", ""); raw != "" {
		_ = json.Unmarshal([]byte(raw), &metadata)
	}
	return name, class, format, metadata
}
