// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package things

import (
	"context"

	"github.com/MainfluxLabs/mainflux/pkg/domain"
)

// Domain type aliases
type (
	Metadata = domain.Metadata

	Thing      = domain.Thing
	ThingsPage = domain.ThingsPage

	ThingKey = domain.ThingKey

	Location = domain.Location
)

// ThingStat is the number of things having a certain type and profile.
type ThingStat struct {
	Type        string
	ProfileID   string
	ProfileName string
	Count       uint64
}

// ThingOrderFields maps API-facing order keys to SQL column expressions for the things table.
var ThingOrderFields = map[string]string{
	"id":   "id",
	"name": "LOWER(name)",
	"type": "type",
}

const (
	KeyTypeInternal = domain.KeyTypeInternal
	KeyTypeExternal = domain.KeyTypeExternal

	ThingTypeDevice     = "device"
	ThingTypeSensor     = "sensor"
	ThingTypeActuator   = "actuator"
	ThingTypeController = "controller"
	ThingTypeGateway    = "gateway"
)

// ThingRepository specifies a thing persistence API.
type ThingRepository interface {
	// Save persists multiple things. Things are saved using a transaction. If one thing
	// fails then none will be saved. Successful operation is indicated by non-nil
	// error response.
	Save(ctx context.Context, ths ...Thing) ([]Thing, error)

	// Update performs an update to the existing thing. A non-nil error is
	// returned to indicate operation failure.
	Update(ctx context.Context, t Thing) error

	// UpdateGroupAndProfile performs a an update of an existing Thing's Profile and/or Group. A non-nil error is
	// returned to indicate operation failure.
	UpdateGroupAndProfile(ctx context.Context, t Thing) error

	// RetrieveByID retrieves the thing having the provided identifier, that is owned
	// by the specified user.
	RetrieveByID(ctx context.Context, id string) (Thing, error)

	// RetrieveByKey returns thing ID for given thing key based on its type.
	RetrieveByKey(ctx context.Context, key ThingKey) (string, error)

	// RetrieveGroupIDsByThings returns the group ID of each of the given things.
	RetrieveGroupIDsByThings(ctx context.Context, ids []string) (map[string]string, error)

	// RetrieveByGroups retrieves the subset of things specified by given group ids.
	RetrieveByGroups(ctx context.Context, groupIDs []string, pm PageMetadata) (ThingsPage, error)

	// RetrieveIDsByGroups retrieves the IDs of all things that belong to the given groups.
	RetrieveIDsByGroups(ctx context.Context, groupIDs []string) ([]string, error)

	// RetrieveStatsByGroups retrieves the number of things per type and profile
	// of the groups identified by the given group IDs.
	RetrieveStatsByGroups(ctx context.Context, groupIDs []string) ([]ThingStat, error)

	// RetrieveByProfile retrieves the subset of things assigned to the specified profile.
	RetrieveByProfile(ctx context.Context, prID string, pm PageMetadata) (ThingsPage, error)

	// Remove removes the things having the provided identifiers, that is owned
	// by the specified user.
	Remove(ctx context.Context, ids ...string) error

	// BackupAll retrieves all things for all users.
	BackupAll(ctx context.Context) ([]Thing, error)

	// RetrieveAll retrieves all things for all users with pagination.
	RetrieveAll(ctx context.Context, pm PageMetadata) (ThingsPage, error)

	// UpdateExternalKey sets/updates the external key of the Thing identified by `thingID`.
	UpdateExternalKey(ctx context.Context, key, thingID string) error

	// RemoveExternalKey removes an external key from the thing identified by `thingID`.
	RemoveExternalKey(ctx context.Context, thingID string) error
}

// ThingCache contains thing caching interface.
type ThingCache interface {
	// Save stores the pair (thing key, thing id).
	Save(ctx context.Context, key ThingKey, thingID string) error

	// ID returns thing ID for a given thing key.
	ID(ctx context.Context, key ThingKey) (string, error)

	// RemoveThing removes thing from cache.
	RemoveThing(context.Context, string) error

	// RemoveKey removes a specific thing key from the cache.
	RemoveKey(ctx context.Context, key ThingKey) error

	// SaveGroup stores group ID by given thing ID.
	SaveGroup(context.Context, string, string) error

	// ViewGroup returns group ID by given thing ID.
	ViewGroup(context.Context, string) (string, error)

	// RemoveGroup removes group ID by given thing ID.
	RemoveGroup(context.Context, string) error

	// SaveType stores thing type by given thing ID.
	SaveType(context.Context, string, string) error

	// ViewType returns thing type by given thing ID.
	ViewType(context.Context, string) (string, error)

	// RemoveType removes thing type by given thing ID.
	RemoveType(context.Context, string) error

	// SaveProfile stores profile ID by given thing ID.
	SaveProfile(context.Context, string, string) error

	// ViewProfile returns profile ID by given thing ID.
	ViewProfile(context.Context, string) (string, error)

	// RemoveProfile removes profile ID by given thing ID.
	RemoveProfile(context.Context, string) error
}
