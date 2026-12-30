package mocks

import (
	"cmp"
	"context"
	"slices"
	"sync"

	"github.com/MainfluxLabs/mainflux/consumers/alarms"
	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
)

var _ alarms.AlarmRepository = (*alarmRepositoryMock)(nil)

type alarmRepositoryMock struct {
	mu     sync.Mutex
	alarms map[string]alarms.Alarm
}

// NewAlarmRepository creates in-memory alarm repository used for testing.
func NewAlarmRepository() alarms.AlarmRepository {
	return &alarmRepositoryMock{
		alarms: make(map[string]alarms.Alarm),
	}
}

func (arm *alarmRepositoryMock) Save(_ context.Context, als ...alarms.Alarm) error {
	arm.mu.Lock()
	defer arm.mu.Unlock()

	for _, a := range als {
		arm.alarms[a.ID] = a
	}

	return nil
}

func (arm *alarmRepositoryMock) RetrieveByID(_ context.Context, id string) (alarms.Alarm, error) {
	arm.mu.Lock()
	defer arm.mu.Unlock()

	a, ok := arm.alarms[id]
	if !ok {
		return alarms.Alarm{}, dbutil.ErrNotFound
	}

	return a, nil
}

func (arm *alarmRepositoryMock) RetrieveByThing(_ context.Context, thingID string, pm alarms.PageMetadata) (alarms.AlarmsPage, error) {
	arm.mu.Lock()
	defer arm.mu.Unlock()

	var items []alarms.Alarm
	for _, a := range arm.alarms {
		if a.ThingID == thingID {
			items = append(items, a)
		}
	}

	return arm.retrieve(items, pm), nil
}

func (arm *alarmRepositoryMock) RetrieveByGroup(_ context.Context, groupID string, pm alarms.PageMetadata) (alarms.AlarmsPage, error) {
	arm.mu.Lock()
	defer arm.mu.Unlock()

	var items []alarms.Alarm
	for _, a := range arm.alarms {
		if a.GroupID == groupID {
			items = append(items, a)
		}
	}

	return arm.retrieve(items, pm), nil
}

func (arm *alarmRepositoryMock) RetrieveByGroups(_ context.Context, groupIDs []string, pm alarms.PageMetadata) (alarms.AlarmsPage, error) {
	arm.mu.Lock()
	defer arm.mu.Unlock()

	groupSet := make(map[string]struct{}, len(groupIDs))
	for _, id := range groupIDs {
		groupSet[id] = struct{}{}
	}

	var items []alarms.Alarm
	for _, a := range arm.alarms {
		if _, ok := groupSet[a.GroupID]; ok {
			items = append(items, a)
		}
	}

	return arm.retrieve(items, pm), nil
}

func (arm *alarmRepositoryMock) RetrieveStatsByGroups(_ context.Context, groupIDs []string) ([]alarms.AlarmStat, error) {
	arm.mu.Lock()
	defer arm.mu.Unlock()

	counts := make(map[alarms.AlarmStat]uint64)
	for _, a := range arm.alarms {
		if !slices.Contains(groupIDs, a.GroupID) {
			continue
		}

		key := alarms.AlarmStat{
			Level:  a.Level,
			Status: a.Status,
		}
		counts[key]++
	}

	stats := make([]alarms.AlarmStat, 0, len(counts))
	for key, count := range counts {
		key.Count = count
		stats = append(stats, key)
	}
	slices.SortFunc(stats, func(a, b alarms.AlarmStat) int {
		return cmp.Or(
			cmp.Compare(a.Level, b.Level),
			cmp.Compare(a.Status, b.Status),
		)
	})

	return stats, nil
}

func (arm *alarmRepositoryMock) retrieve(als []alarms.Alarm, pm alarms.PageMetadata) alarms.AlarmsPage {
	var all, items []alarms.Alarm
	first := uint64(pm.Offset) + 1
	last := first + pm.Limit

	for _, a := range als {
		if len(pm.Levels) > 0 && !slices.Contains(pm.Levels, a.Level) {
			continue
		}
		if pm.Status != "" && a.Status != pm.Status {
			continue
		}
		all = append(all, a)
		id := uuid.ParseID(a.ID)
		if pm.Limit == 0 || (id >= first && id < last) {
			items = append(items, a)
		}
	}

	return alarms.AlarmsPage{
		Total:  uint64(len(all)),
		Alarms: items,
	}
}

func (arm *alarmRepositoryMock) UpdateStatus(_ context.Context, id, status string) error {
	arm.mu.Lock()
	defer arm.mu.Unlock()

	a, ok := arm.alarms[id]
	if !ok {
		return dbutil.ErrNotFound
	}

	a.Status = status
	arm.alarms[id] = a

	return nil
}

func (arm *alarmRepositoryMock) UpdateGroup(_ context.Context, thingID, groupID string) error {
	arm.mu.Lock()
	defer arm.mu.Unlock()

	for id, a := range arm.alarms {
		if a.ThingID == thingID {
			a.GroupID = groupID
			arm.alarms[id] = a
		}
	}

	return nil
}

func (arm *alarmRepositoryMock) Remove(_ context.Context, ids ...string) ([]alarms.Alarm, error) {
	arm.mu.Lock()
	defer arm.mu.Unlock()

	var removed []alarms.Alarm
	for _, id := range ids {
		alarm, ok := arm.alarms[id]
		if !ok {
			continue
		}
		delete(arm.alarms, id)
		removed = append(removed, alarm)
	}

	return removed, nil
}

func (arm *alarmRepositoryMock) RemoveByThing(_ context.Context, thingID string) error {
	arm.mu.Lock()
	defer arm.mu.Unlock()

	for id, a := range arm.alarms {
		if a.ThingID == thingID {
			delete(arm.alarms, id)
		}
	}

	return nil
}

func (arm *alarmRepositoryMock) RemoveByGroup(_ context.Context, groupID string) error {
	arm.mu.Lock()
	defer arm.mu.Unlock()

	for id, a := range arm.alarms {
		if a.GroupID == groupID {
			delete(arm.alarms, id)
		}
	}

	return nil
}

func (arm *alarmRepositoryMock) ExportByThing(_ context.Context, thingID string, pm alarms.PageMetadata) (alarms.AlarmsPage, error) {
	arm.mu.Lock()
	defer arm.mu.Unlock()

	var all, items []alarms.Alarm
	first := uint64(pm.Offset) + 1
	last := first + pm.Limit

	for _, a := range arm.alarms {
		if a.ThingID == thingID {
			all = append(all, a)
			id := uuid.ParseID(a.ID)
			if pm.Limit == 0 || (id >= first && id < last) {
				items = append(items, a)
			}
		}
	}

	return alarms.AlarmsPage{
		Total:  uint64(len(all)),
		Alarms: items,
	}, nil
}
