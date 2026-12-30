// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package mocks

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"sync"

	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/mocks"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"github.com/MainfluxLabs/mainflux/things"
)

var _ things.ThingRepository = (*thingRepositoryMock)(nil)

type thingRepositoryMock struct {
	mu      sync.Mutex
	counter uint64
	things  map[string]things.Thing
}

// NewThingRepository creates in-memory thing repository.
func NewThingRepository() things.ThingRepository {
	repo := &thingRepositoryMock{
		things: make(map[string]things.Thing),
	}

	return repo
}

func (trm *thingRepositoryMock) Save(_ context.Context, ths ...things.Thing) ([]things.Thing, error) {
	trm.mu.Lock()
	defer trm.mu.Unlock()

	for i := range ths {
		for _, th := range trm.things {
			if th.Key == ths[i].Key {
				return []things.Thing{}, dbutil.ErrConflict
			}
		}

		trm.counter++
		if ths[i].ID == "" {
			ths[i].ID = fmt.Sprintf("%03d", trm.counter)
		}
		trm.things[ths[i].ID] = ths[i]
	}

	return ths, nil
}

func (trm *thingRepositoryMock) Update(_ context.Context, thing things.Thing) error {
	trm.mu.Lock()
	defer trm.mu.Unlock()

	if _, ok := trm.things[thing.ID]; !ok {
		return dbutil.ErrNotFound
	}
	thing.Key = trm.things[thing.ID].Key
	thing.GroupID = trm.things[thing.ID].GroupID

	if thing.DefaultLocation == nil {
		thing.DefaultLocation = trm.things[thing.ID].DefaultLocation
	} else if thing.DefaultLocation.IsEmpty() {
		thing.DefaultLocation = nil
	}

	trm.things[thing.ID] = thing

	return nil
}

func (trm *thingRepositoryMock) UpdateGroupAndProfile(_ context.Context, thing things.Thing) error {
	trm.mu.Lock()
	defer trm.mu.Unlock()

	existingThing, ok := trm.things[thing.ID]
	if !ok {
		return dbutil.ErrNotFound
	}

	if thing.ProfileID != "" {
		existingThing.ProfileID = thing.ProfileID
	}
	if thing.GroupID != "" {
		existingThing.GroupID = thing.GroupID
	}

	trm.things[thing.ID] = existingThing

	return nil
}

func (trm *thingRepositoryMock) UpdateKey(_ context.Context, id, val string) error {
	trm.mu.Lock()
	defer trm.mu.Unlock()

	for _, th := range trm.things {
		if th.Key == val {
			return dbutil.ErrConflict
		}
	}

	th, ok := trm.things[id]
	if !ok {
		return dbutil.ErrNotFound
	}

	th.Key = val
	trm.things[id] = th

	return nil
}

func (trm *thingRepositoryMock) RetrieveByID(_ context.Context, id string) (things.Thing, error) {
	trm.mu.Lock()
	defer trm.mu.Unlock()

	for _, th := range trm.things {
		if th.ID == id {
			return th, nil
		}
	}

	return things.Thing{}, dbutil.ErrNotFound
}

func (trm *thingRepositoryMock) RetrieveGroupIDsByThings(_ context.Context, ids []string) (map[string]string, error) {
	trm.mu.Lock()
	defer trm.mu.Unlock()

	grIDs := make(map[string]string, len(ids))
	for _, id := range ids {
		for _, th := range trm.things {
			if th.ID == id {
				grIDs[th.ID] = th.GroupID
				break
			}
		}
	}

	return grIDs, nil
}

func (trm *thingRepositoryMock) RetrieveStatsByGroups(_ context.Context, groupIDs []string) ([]things.ThingStat, error) {
	trm.mu.Lock()
	defer trm.mu.Unlock()

	counts := make(map[things.ThingStat]uint64)
	for _, th := range trm.things {
		if !slices.Contains(groupIDs, th.GroupID) {
			continue
		}

		key := things.ThingStat{
			Type:      th.Type,
			ProfileID: th.ProfileID,
		}
		counts[key]++
	}

	stats := make([]things.ThingStat, 0, len(counts))
	for key, count := range counts {
		key.Count = count
		stats = append(stats, key)
	}
	slices.SortFunc(stats, func(a, b things.ThingStat) int {
		return cmp.Or(
			cmp.Compare(a.Type, b.Type),
			cmp.Compare(a.ProfileID, b.ProfileID),
		)
	})

	return stats, nil
}

func (trm *thingRepositoryMock) RetrieveByGroups(_ context.Context, groupIDs []string, pm things.PageMetadata) (things.ThingsPage, error) {
	trm.mu.Lock()
	defer trm.mu.Unlock()

	items := make([]things.Thing, 0)
	filteredItems := make([]things.Thing, 0)

	if pm.Limit == 0 {
		return things.ThingsPage{}, nil
	}

	first := uint64(pm.Offset) + 1
	last := first + pm.Limit

	for _, grID := range groupIDs {
		for _, v := range trm.things {
			if v.GroupID == grID {
				id := uuid.ParseID(v.ID)
				if id >= first && id < last {
					items = append(items, v)
				}
			}
		}
	}

	if pm.Name != "" {
		for _, v := range items {
			if v.Name == pm.Name {
				filteredItems = append(filteredItems, v)
			}
		}
		items = filteredItems
	}

	items = mocks.SortItems(pm.Order, pm.Dir, items, func(i int) (string, string) {
		return items[i].Name, items[i].ID
	})

	page := things.ThingsPage{
		Things: items,
		Total:  trm.counter,
	}

	return page, nil
}

func (trm *thingRepositoryMock) RetrieveIDsByGroups(_ context.Context, groupIDs []string) ([]string, error) {
	trm.mu.Lock()
	defer trm.mu.Unlock()

	ids := make([]string, 0)
	for _, grID := range groupIDs {
		for _, th := range trm.things {
			if th.GroupID == grID {
				ids = append(ids, th.ID)
			}
		}
	}

	return ids, nil
}

func (trm *thingRepositoryMock) RetrieveByProfile(_ context.Context, chID string, pm things.PageMetadata) (things.ThingsPage, error) {
	trm.mu.Lock()
	defer trm.mu.Unlock()

	first := uint64(pm.Offset) + 1
	last := first + uint64(pm.Limit)

	var ths []things.Thing

	for _, t := range trm.things {
		if t.ProfileID == chID {
			id := uuid.ParseID(t.ID)
			if id >= first && id < last || pm.Limit == 0 {
				ths = append(ths, t)
			}
		}
	}

	// Sort Things by Profile list
	ths = mocks.SortItems(pm.Order, pm.Dir, ths, func(i int) (string, string) {
		return ths[i].Name, ths[i].ID
	})

	page := things.ThingsPage{
		Things: ths,
		Total:  uint64(len(ths)),
	}

	return page, nil
}

func (trm *thingRepositoryMock) Remove(_ context.Context, ids ...string) error {
	trm.mu.Lock()
	defer trm.mu.Unlock()

	for _, id := range ids {
		if _, ok := trm.things[id]; !ok {
			return dbutil.ErrNotFound
		}
		delete(trm.things, id)
	}

	return nil
}

func (trm *thingRepositoryMock) RetrieveByKey(_ context.Context, key things.ThingKey) (string, error) {
	trm.mu.Lock()
	defer trm.mu.Unlock()

	for _, thing := range trm.things {
		if key.Type == things.KeyTypeInternal && thing.Key == key.Value {
			return thing.ID, nil
		}

		if key.Type == things.KeyTypeExternal && thing.ExternalKey == key.Value {
			return thing.ID, nil
		}
	}

	return "", dbutil.ErrNotFound
}

func (trm *thingRepositoryMock) UpdateExternalKey(_ context.Context, key, thingID string) error {
	trm.mu.Lock()
	defer trm.mu.Unlock()

	if _, ok := trm.things[thingID]; !ok {
		return dbutil.ErrConflict
	}

	for _, thing := range trm.things {
		if thing.ExternalKey == key {
			return dbutil.ErrConflict
		}
	}

	if key == "" {
		return dbutil.ErrMalformedEntity
	}

	thing := trm.things[thingID]
	thing.ExternalKey = key

	trm.things[thingID] = thing

	return nil
}

func (trm *thingRepositoryMock) RemoveExternalKey(_ context.Context, thingID string) error {
	trm.mu.Lock()
	defer trm.mu.Unlock()

	if _, ok := trm.things[thingID]; !ok {
		return dbutil.ErrNotFound
	}

	thing := trm.things[thingID]
	thing.ExternalKey = ""

	trm.things[thingID] = thing

	return nil
}

func (trm *thingRepositoryMock) BackupAll(_ context.Context) ([]things.Thing, error) {
	trm.mu.Lock()
	defer trm.mu.Unlock()
	var ths []things.Thing

	for _, th := range trm.things {
		ths = append(ths, th)
	}

	return ths, nil
}

func (trm *thingRepositoryMock) RetrieveAll(_ context.Context, pm things.PageMetadata) (things.ThingsPage, error) {
	trm.mu.Lock()
	defer trm.mu.Unlock()

	i := uint64(0)
	var ths []things.Thing
	for _, th := range trm.things {
		if i >= pm.Offset && i < pm.Offset+pm.Limit {
			ths = append(ths, th)
		}
		i++
	}

	page := things.ThingsPage{
		Things: ths,
		Total:  trm.counter,
	}

	return page, nil
}
