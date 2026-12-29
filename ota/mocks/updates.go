// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package mocks

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/MainfluxLabs/mainflux/ota"
	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
)

var _ ota.UpdateRepository = (*updateRepositoryMock)(nil)

type updateRepositoryMock struct {
	mu           sync.Mutex
	updates      map[string]ota.Update
	thingUpdates map[string]ota.ThingUpdate
}

// NewUpdateRepository returns an in-memory update repository.
func NewUpdateRepository() ota.UpdateRepository {
	return &updateRepositoryMock{
		updates:      make(map[string]ota.Update),
		thingUpdates: make(map[string]ota.ThingUpdate),
	}
}

func thingUpdateKey(updateID, thingID string) string {
	return updateID + "/" + thingID
}

func isActive(status string) bool {
	return slices.Contains(ota.ActiveStatuses, status)
}

func (urm *updateRepositoryMock) Save(_ context.Context, u ota.Update, thingIDs ...string) error {
	urm.mu.Lock()
	defer urm.mu.Unlock()

	if _, ok := urm.updates[u.ID]; ok {
		return dbutil.ErrConflict
	}

	thingStatus := ota.StatusPending
	if u.Status == ota.UpdateStatusScheduled {
		thingStatus = ota.StatusScheduled
	} else {
		urm.supersedeActive(u.ID, u.CreatedAt, thingIDs)
	}

	urm.updates[u.ID] = u
	for _, thingID := range thingIDs {
		urm.thingUpdates[thingUpdateKey(u.ID, thingID)] = ota.ThingUpdate{
			UpdateID:  u.ID,
			ThingID:   thingID,
			Status:    thingStatus,
			UpdatedAt: u.CreatedAt,
		}
	}

	return nil
}

func (urm *updateRepositoryMock) RetrieveDue(_ context.Context, now time.Time) ([]ota.Update, error) {
	urm.mu.Lock()
	defer urm.mu.Unlock()

	var items []ota.Update
	for _, u := range urm.updates {
		if u.Status == ota.UpdateStatusScheduled && !u.StartAt.After(now) {
			items = append(items, u)
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].StartAt.Equal(items[j].StartAt) {
			return items[i].CreatedAt.Before(items[j].CreatedAt)
		}
		return items[i].StartAt.Before(items[j].StartAt)
	})

	return items, nil
}

func (urm *updateRepositoryMock) Start(_ context.Context, id string, startedAt time.Time) ([]string, error) {
	urm.mu.Lock()
	defer urm.mu.Unlock()

	var thingIDs []string
	for _, tu := range urm.thingUpdates {
		if tu.UpdateID == id && tu.Status == ota.StatusScheduled {
			thingIDs = append(thingIDs, tu.ThingID)
		}
	}
	if len(thingIDs) == 0 {
		return nil, nil
	}

	urm.supersedeActive(id, startedAt, thingIDs)
	for _, thingID := range thingIDs {
		k := thingUpdateKey(id, thingID)
		tu := urm.thingUpdates[k]
		urm.changeStats(id, tu.Status, ota.StatusPending)
		tu.Status = ota.StatusPending
		tu.UpdatedAt = startedAt
		urm.thingUpdates[k] = tu
	}

	u := urm.updates[id]
	u.StartedAt = startedAt
	urm.updates[id] = u

	return thingIDs, nil
}

func (urm *updateRepositoryMock) RetrieveByID(_ context.Context, id string) (ota.Update, error) {
	urm.mu.Lock()
	defer urm.mu.Unlock()

	u, ok := urm.updates[id]
	if !ok {
		return ota.Update{}, dbutil.ErrNotFound
	}

	return u, nil
}

func (urm *updateRepositoryMock) RetrieveByGroup(_ context.Context, groupID string, pm ota.PageMetadata) (ota.UpdatesPage, error) {
	urm.mu.Lock()
	defer urm.mu.Unlock()

	var items []ota.Update
	for _, u := range urm.updates {
		if u.GroupID != groupID {
			continue
		}
		if pm.Status != "" && u.Status != pm.Status {
			continue
		}
		items = append(items, u)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })

	total := uint64(len(items))
	start, end := pageBounds(total, pm)

	return ota.UpdatesPage{
		Total:   total,
		Updates: items[start:end],
	}, nil
}

func (urm *updateRepositoryMock) Remove(_ context.Context, id string) error {
	urm.mu.Lock()
	defer urm.mu.Unlock()

	if _, ok := urm.updates[id]; !ok {
		return dbutil.ErrNotFound
	}

	delete(urm.updates, id)
	for k, tu := range urm.thingUpdates {
		if tu.UpdateID == id {
			delete(urm.thingUpdates, k)
		}
	}

	return nil
}

func (urm *updateRepositoryMock) RemoveByGroup(_ context.Context, groupID string) error {
	urm.mu.Lock()
	defer urm.mu.Unlock()

	for id, u := range urm.updates {
		if u.GroupID != groupID {
			continue
		}
		delete(urm.updates, id)
		for k, tu := range urm.thingUpdates {
			if tu.UpdateID == id {
				delete(urm.thingUpdates, k)
			}
		}
	}

	return nil
}

func (urm *updateRepositoryMock) RetrieveThingUpdates(_ context.Context, updateID string, pm ota.PageMetadata) (ota.ThingUpdatesPage, error) {
	urm.mu.Lock()
	defer urm.mu.Unlock()

	var items []ota.ThingUpdate
	for _, tu := range urm.thingUpdates {
		if tu.UpdateID == updateID && (pm.Status == "" || tu.Status == pm.Status) {
			items = append(items, tu)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ThingID < items[j].ThingID })

	total := uint64(len(items))
	start, end := pageBounds(total, pm)

	return ota.ThingUpdatesPage{
		Total:        total,
		ThingUpdates: items[start:end],
	}, nil
}

func (urm *updateRepositoryMock) RetrieveThingUpdate(_ context.Context, updateID, thingID string) (ota.ThingUpdate, error) {
	urm.mu.Lock()
	defer urm.mu.Unlock()

	tu, ok := urm.thingUpdates[thingUpdateKey(updateID, thingID)]
	if !ok {
		return ota.ThingUpdate{}, dbutil.ErrNotFound
	}

	return tu, nil
}

func (urm *updateRepositoryMock) RetrieveActiveThingUpdate(_ context.Context, thingID string) (ota.ThingUpdate, error) {
	urm.mu.Lock()
	defer urm.mu.Unlock()

	var newest ota.ThingUpdate
	found := false
	for _, tu := range urm.thingUpdates {
		if tu.ThingID != thingID || !isActive(tu.Status) {
			continue
		}
		createdAt := urm.updates[tu.UpdateID].CreatedAt
		if !found || createdAt.After(urm.updates[newest.UpdateID].CreatedAt) {
			newest = tu
			found = true
		}
	}

	if !found {
		return ota.ThingUpdate{}, dbutil.ErrNotFound
	}

	return newest, nil
}

func (urm *updateRepositoryMock) UpdateThingUpdate(_ context.Context, tu ota.ThingUpdate) error {
	urm.mu.Lock()
	defer urm.mu.Unlock()

	k := thingUpdateKey(tu.UpdateID, tu.ThingID)
	current, ok := urm.thingUpdates[k]
	if !ok || !slices.Contains(ota.ActiveStatuses, current.Status) {
		return dbutil.ErrNotFound
	}
	urm.changeStats(tu.UpdateID, current.Status, tu.Status)
	urm.thingUpdates[k] = tu

	return nil
}

func (urm *updateRepositoryMock) RetrieveFailedThingIDs(_ context.Context, updateID string) ([]string, error) {
	urm.mu.Lock()
	defer urm.mu.Unlock()

	var thingIDs []string
	for _, tu := range urm.thingUpdates {
		if tu.UpdateID == updateID && tu.Status == ota.StatusFailed {
			thingIDs = append(thingIDs, tu.ThingID)
		}
	}

	return thingIDs, nil
}

func (urm *updateRepositoryMock) RetryFailed(_ context.Context, updateID string, thingIDs []string) ([]string, error) {
	urm.mu.Lock()
	defer urm.mu.Unlock()

	var retriedThingIDs []string
	for k, tu := range urm.thingUpdates {
		if tu.UpdateID != updateID || !slices.Contains(thingIDs, tu.ThingID) ||
			tu.Status != ota.StatusFailed || urm.hasNewerUpdate(tu) {
			continue
		}
		urm.changeStats(tu.UpdateID, tu.Status, ota.StatusPending)
		tu.Status = ota.StatusPending
		tu.Error = ""
		tu.UpdatedAt = time.Now().UTC()
		urm.thingUpdates[k] = tu
		retriedThingIDs = append(retriedThingIDs, tu.ThingID)
	}

	return retriedThingIDs, nil
}

func (urm *updateRepositoryMock) FailTimedOut(_ context.Context, now time.Time) error {
	urm.mu.Lock()
	defer urm.mu.Unlock()

	for k, tu := range urm.thingUpdates {
		if isActive(tu.Status) && tu.UpdatedAt.Add(urm.updates[tu.UpdateID].Timeout).Before(now) {
			urm.changeStats(tu.UpdateID, tu.Status, ota.StatusFailed)
			tu.Status = ota.StatusFailed
			tu.Error = ota.ErrMsgTimedOut
			tu.UpdatedAt = now
			urm.thingUpdates[k] = tu
		}
	}

	return nil
}

func (urm *updateRepositoryMock) RemoveThingUpdatesByThing(_ context.Context, thingID string) error {
	urm.mu.Lock()
	defer urm.mu.Unlock()

	for k, tu := range urm.thingUpdates {
		if tu.ThingID == thingID {
			urm.changeStats(tu.UpdateID, tu.Status, "")
			delete(urm.thingUpdates, k)
		}
	}

	return nil
}

func (urm *updateRepositoryMock) supersedeActive(updateID string, now time.Time, thingIDs []string) {
	for k, tu := range urm.thingUpdates {
		if !slices.Contains(thingIDs, tu.ThingID) || !isActive(tu.Status) {
			continue
		}
		urm.changeStats(tu.UpdateID, tu.Status, ota.StatusFailed)
		tu.Status = ota.StatusFailed
		tu.Error = fmt.Sprintf(ota.ErrMsgSuperseded, updateID)
		tu.UpdatedAt = now
		urm.thingUpdates[k] = tu
	}
}

func (urm *updateRepositoryMock) hasNewerUpdate(tu ota.ThingUpdate) bool {
	startedAt := urm.updates[tu.UpdateID].StartedAt
	for _, other := range urm.thingUpdates {
		if other.ThingID == tu.ThingID && urm.updates[other.UpdateID].StartedAt.After(startedAt) {
			return true
		}
	}

	return false
}

func (urm *updateRepositoryMock) changeStats(updateID, oldStatus, newStatus string) {
	u := urm.updates[updateID]
	u.Stats.Remove(oldStatus)
	if newStatus != "" {
		u.Stats.Add(newStatus)
	}
	u.Status = u.Stats.Status()
	urm.updates[updateID] = u
}

func pageBounds(total uint64, pm ota.PageMetadata) (uint64, uint64) {
	start := min(pm.Offset, total)
	end := total
	if pm.Limit > 0 {
		end = min(start+pm.Limit, total)
	}

	return start, end
}
