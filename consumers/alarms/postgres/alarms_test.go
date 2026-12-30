// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package postgres_test

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/MainfluxLabs/mainflux/consumers/alarms"
	"github.com/MainfluxLabs/mainflux/consumers/alarms/postgres"
	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	invalidID     = "invalid"
	invalidStatus = "invalid"
	ascDir        = "asc"
	descDir       = "desc"
	idOrder       = "id"
	createdOrder  = "created"
	levelOrder    = "level"
	statusOrder   = "status"
	mqttProtocol  = "mqtt"
	httpProtocol  = "http"
)

var idProvider = uuid.New()

type orderCase struct {
	desc  string
	order string
	dir   string
	ids   []string
}

func newID(t *testing.T) string {
	t.Helper()

	id, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("generating id failed: %s", err))

	return id
}

func newSortedIDs(t *testing.T, n int) []string {
	t.Helper()

	ids := make([]string, n)
	for i := range ids {
		ids[i] = newID(t)
	}
	slices.Sort(ids)

	return ids
}

func newAlarm(t *testing.T, thingID, groupID string) alarms.Alarm {
	t.Helper()

	threshold := float64(30)

	return alarms.Alarm{
		ID:       newID(t),
		ThingID:  thingID,
		GroupID:  groupID,
		RuleID:   newID(t),
		Subtopic: "sensors",
		Protocol: mqttProtocol,
		Rule: &domain.RuleInfo{
			Conditions: []domain.Condition{
				{
					Type:       "threshold",
					Field:      "temperature",
					Comparator: ">",
					Threshold:  &threshold,
				},
			},
			Operator: "AND",
		},
		Level:   1,
		Status:  alarms.StatusActive,
		Created: 100,
	}
}

func newScriptAlarm(t *testing.T, thingID, groupID string) alarms.Alarm {
	t.Helper()

	alarm := newAlarm(t, thingID, groupID)
	alarm.RuleID = ""
	alarm.ScriptID = newID(t)
	alarm.Rule = nil

	return alarm
}

func saveAlarms(t *testing.T, repo alarms.AlarmRepository, als ...alarms.Alarm) {
	t.Helper()

	err := repo.Save(context.Background(), als...)
	require.Nil(t, err, fmt.Sprintf("saving alarms failed: %s", err))
}

// saveListAlarms saves alarms with distinct sort results and returns their ids in ascending order.
func saveListAlarms(t *testing.T, repo alarms.AlarmRepository, thingID, groupID string) []string {
	t.Helper()

	ids := newSortedIDs(t, 4)
	als := make([]alarms.Alarm, len(ids))
	for i, id := range ids {
		als[i] = newAlarm(t, thingID, groupID)
		als[i].ID = id
	}

	als[0].Created = 300
	als[0].Level = 2
	als[0].Status = alarms.StatusNoted
	als[0].Subtopic = "sensors/Temp"

	als[1].Created = 200
	als[1].Level = 3
	als[1].Protocol = httpProtocol
	als[1].Subtopic = "sensors/hum"

	als[2].Created = 100
	als[2].Level = 1
	als[2].Status = alarms.StatusCleared
	als[2].Subtopic = "sensors/temp"

	als[3].Created = 400
	als[3].Level = 2
	als[3].Subtopic = "machines"

	// The save order differs from every expected list order.
	saveAlarms(t, repo, als[3], als[0], als[2], als[1])
	saveAlarms(t, repo, newAlarm(t, newID(t), newID(t)))

	return ids
}

func alarmIDs(als []alarms.Alarm) []string {
	ids := []string{}
	for _, alarm := range als {
		ids = append(ids, alarm.ID)
	}

	return ids
}

func assertNotStored(t *testing.T, repo alarms.AlarmRepository, desc string, ids ...string) {
	t.Helper()

	for _, id := range ids {
		_, err := repo.RetrieveByID(context.Background(), id)
		assert.True(t, errors.Contains(err, dbutil.ErrNotFound), fmt.Sprintf("%s: expected %s got %s", desc, dbutil.ErrNotFound, err))
	}
}

func assertStored(t *testing.T, repo alarms.AlarmRepository, desc string, ids ...string) {
	t.Helper()

	for _, id := range ids {
		_, err := repo.RetrieveByID(context.Background(), id)
		assert.Nil(t, err, fmt.Sprintf("%s: expected alarm %s stored got %s", desc, id, err))
	}
}

// orderCases expects the ids returned by saveListAlarms.
func orderCases(ids []string) []orderCase {
	return []orderCase{
		{
			desc:  "ordered by id ascending",
			order: idOrder,
			dir:   ascDir,
			ids:   []string{ids[0], ids[1], ids[2], ids[3]},
		},
		{
			desc:  "ordered by id descending",
			order: idOrder,
			dir:   descDir,
			ids:   []string{ids[3], ids[2], ids[1], ids[0]},
		},
		{
			desc:  "ordered by created ascending",
			order: createdOrder,
			dir:   ascDir,
			ids:   []string{ids[2], ids[1], ids[0], ids[3]},
		},
		{
			desc:  "ordered by created descending",
			order: createdOrder,
			dir:   descDir,
			ids:   []string{ids[3], ids[0], ids[1], ids[2]},
		},
		{
			desc:  "ordered by level ascending",
			order: levelOrder,
			dir:   ascDir,
			ids:   []string{ids[2], ids[0], ids[3], ids[1]},
		},
		{
			desc:  "ordered by level descending",
			order: levelOrder,
			dir:   descDir,
			ids:   []string{ids[1], ids[3], ids[0], ids[2]},
		},
		{
			desc:  "ordered by status ascending",
			order: statusOrder,
			dir:   ascDir,
			ids:   []string{ids[1], ids[3], ids[2], ids[0]},
		},
		{
			desc:  "ordered by status descending",
			order: statusOrder,
			dir:   descDir,
			ids:   []string{ids[0], ids[2], ids[3], ids[1]},
		},
		{
			desc: "without order and direction",
			ids:  []string{ids[3], ids[2], ids[1], ids[0]},
		},
	}
}

// testRetrievePage expects the ids returned by saveListAlarms.
func testRetrievePage(t *testing.T, ids []string, retrieve func(pm alarms.PageMetadata) (alarms.AlarmsPage, error)) {
	t.Helper()

	type pageCase struct {
		desc  string
		pm    alarms.PageMetadata
		ids   []string
		total uint64
	}

	cases := []pageCase{
		{
			desc: "retrieve alarms with limit",
			pm: alarms.PageMetadata{
				Limit: 2,
				Order: idOrder,
				Dir:   ascDir,
			},
			ids:   []string{ids[0], ids[1]},
			total: 4,
		},
		{
			desc: "retrieve alarms with offset and limit",
			pm: alarms.PageMetadata{
				Offset: 1,
				Limit:  2,
				Order:  idOrder,
				Dir:    ascDir,
			},
			ids:   []string{ids[1], ids[2]},
			total: 4,
		},
		{
			desc: "retrieve last page of alarms",
			pm: alarms.PageMetadata{
				Offset: 3,
				Limit:  2,
				Order:  idOrder,
				Dir:    ascDir,
			},
			ids:   []string{ids[3]},
			total: 4,
		},
		{
			desc: "retrieve alarms with offset past the end",
			pm: alarms.PageMetadata{
				Offset: 4,
				Limit:  2,
				Order:  idOrder,
				Dir:    ascDir,
			},
			ids:   []string{},
			total: 4,
		},
		{
			desc: "retrieve alarms by level",
			pm: alarms.PageMetadata{
				Order:  idOrder,
				Dir:    ascDir,
				Levels: []int32{2},
			},
			ids:   []string{ids[0], ids[3]},
			total: 2,
		},
		{
			desc: "retrieve alarms by several levels",
			pm: alarms.PageMetadata{
				Order:  idOrder,
				Dir:    ascDir,
				Levels: []int32{1, 3},
			},
			ids:   []string{ids[1], ids[2]},
			total: 2,
		},
		{
			desc: "retrieve alarms by status",
			pm: alarms.PageMetadata{
				Order:  idOrder,
				Dir:    ascDir,
				Status: alarms.StatusActive,
			},
			ids:   []string{ids[1], ids[3]},
			total: 2,
		},
		{
			desc: "retrieve alarms by protocol",
			pm: alarms.PageMetadata{
				Order:    idOrder,
				Dir:      ascDir,
				Protocol: httpProtocol,
			},
			ids:   []string{ids[1]},
			total: 1,
		},
		{
			desc: "retrieve alarms by part of subtopic in different case",
			pm: alarms.PageMetadata{
				Order:    idOrder,
				Dir:      ascDir,
				Subtopic: "TEMP",
			},
			ids:   []string{ids[0], ids[2]},
			total: 2,
		},
		{
			desc: "retrieve alarms created from inclusive time",
			pm: alarms.PageMetadata{
				Order: idOrder,
				Dir:   ascDir,
				From:  300,
			},
			ids:   []string{ids[0], ids[3]},
			total: 2,
		},
		{
			desc: "retrieve alarms created to exclusive time",
			pm: alarms.PageMetadata{
				Order: idOrder,
				Dir:   ascDir,
				To:    300,
			},
			ids:   []string{ids[1], ids[2]},
			total: 2,
		},
		{
			desc: "retrieve alarms created in time range",
			pm: alarms.PageMetadata{
				Order: idOrder,
				Dir:   ascDir,
				From:  200,
				To:    400,
			},
			ids:   []string{ids[0], ids[1]},
			total: 2,
		},
		{
			desc: "retrieve page of alarms by all filters",
			pm: alarms.PageMetadata{
				Limit:    1,
				Order:    idOrder,
				Dir:      ascDir,
				Levels:   []int32{2, 3},
				Status:   alarms.StatusActive,
				Protocol: mqttProtocol,
				Subtopic: "machines",
				From:     100,
				To:       500,
			},
			ids:   []string{ids[3]},
			total: 1,
		},
		{
			desc: "retrieve page of alarms by protocol and subtopic",
			pm: alarms.PageMetadata{
				Limit:    1,
				Order:    idOrder,
				Dir:      ascDir,
				Protocol: mqttProtocol,
				Subtopic: "sensors",
			},
			ids:   []string{ids[0]},
			total: 2,
		},
		{
			desc: "retrieve alarms without match",
			pm: alarms.PageMetadata{
				Order:    idOrder,
				Dir:      ascDir,
				Subtopic: "unknown",
			},
			ids:   []string{},
			total: 0,
		},
	}

	for _, oc := range orderCases(ids) {
		cases = append(cases, pageCase{
			desc: fmt.Sprintf("retrieve alarms %s", oc.desc),
			pm: alarms.PageMetadata{
				Order: oc.order,
				Dir:   oc.dir,
			},
			ids:   oc.ids,
			total: 4,
		})
	}

	for _, tc := range cases {
		page, err := retrieve(tc.pm)
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error: %s", tc.desc, err))
		assert.Equal(t, tc.ids, alarmIDs(page.Alarms), fmt.Sprintf("%s: alarms mismatch", tc.desc))
		assert.Equal(t, tc.total, page.Total, fmt.Sprintf("%s: total mismatch", tc.desc))
	}
}

func TestSave(t *testing.T) {
	repo := postgres.NewAlarmRepository(dbutil.NewDatabase(db))
	thingID, groupID := newID(t), newID(t)

	saved := newAlarm(t, thingID, groupID)

	malformed := newAlarm(t, thingID, groupID)
	malformed.ID = invalidID

	withBothOrigins := newAlarm(t, thingID, groupID)
	withBothOrigins.ScriptID = newID(t)

	withoutOrigin := newAlarm(t, thingID, groupID)
	withoutOrigin.RuleID = ""

	withInvalidStatus := newAlarm(t, thingID, groupID)
	withInvalidStatus.Status = invalidStatus

	unsaved := newAlarm(t, thingID, groupID)

	cases := []struct {
		desc       string
		alarms     []alarms.Alarm
		unsavedIDs []string
		err        error
	}{
		{
			desc:   "save rule alarm",
			alarms: []alarms.Alarm{saved},
			err:    nil,
		},
		{
			desc:   "save script alarm",
			alarms: []alarms.Alarm{newScriptAlarm(t, thingID, groupID)},
			err:    nil,
		},
		{
			desc: "save several alarms",
			alarms: []alarms.Alarm{
				newAlarm(t, thingID, groupID),
				newScriptAlarm(t, thingID, groupID),
			},
			err: nil,
		},
		{
			desc:   "save alarm with existing id",
			alarms: []alarms.Alarm{saved},
			err:    dbutil.ErrConflict,
		},
		{
			desc:   "save alarm with invalid id",
			alarms: []alarms.Alarm{malformed},
			err:    dbutil.ErrMalformedEntity,
		},
		{
			desc:       "save alarm with both rule and script id",
			alarms:     []alarms.Alarm{withBothOrigins},
			unsavedIDs: []string{withBothOrigins.ID},
			err:        dbutil.ErrCreateEntity,
		},
		{
			desc:       "save alarm without rule and script id",
			alarms:     []alarms.Alarm{withoutOrigin},
			unsavedIDs: []string{withoutOrigin.ID},
			err:        dbutil.ErrCreateEntity,
		},
		{
			desc:       "save alarm with invalid status",
			alarms:     []alarms.Alarm{withInvalidStatus},
			unsavedIDs: []string{withInvalidStatus.ID},
			err:        dbutil.ErrCreateEntity,
		},
		{
			desc:       "save several alarms with an existing one",
			alarms:     []alarms.Alarm{unsaved, saved},
			unsavedIDs: []string{unsaved.ID},
			err:        dbutil.ErrConflict,
		},
	}

	for _, tc := range cases {
		err := repo.Save(context.Background(), tc.alarms...)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err))
		assertNotStored(t, repo, tc.desc, tc.unsavedIDs...)

		if tc.err == nil {
			assertStored(t, repo, tc.desc, alarmIDs(tc.alarms)...)
		}
	}
}

func TestRetrieveByID(t *testing.T) {
	repo := postgres.NewAlarmRepository(dbutil.NewDatabase(db))
	thingID, groupID := newID(t), newID(t)

	ruleAlarm := newAlarm(t, thingID, groupID)
	scriptAlarm := newScriptAlarm(t, thingID, groupID)
	saveAlarms(t, repo, ruleAlarm, scriptAlarm)

	cases := []struct {
		desc  string
		id    string
		alarm alarms.Alarm
		err   error
	}{
		{
			desc:  "retrieve rule alarm",
			id:    ruleAlarm.ID,
			alarm: ruleAlarm,
			err:   nil,
		},
		{
			desc:  "retrieve script alarm",
			id:    scriptAlarm.ID,
			alarm: scriptAlarm,
			err:   nil,
		},
		{
			desc: "retrieve non-existing alarm",
			id:   newID(t),
			err:  dbutil.ErrNotFound,
		},
		{
			desc: "retrieve alarm with invalid id",
			id:   invalidID,
			err:  dbutil.ErrNotFound,
		},
	}

	for _, tc := range cases {
		alarm, err := repo.RetrieveByID(context.Background(), tc.id)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.alarm, alarm, fmt.Sprintf("%s: alarm mismatch", tc.desc))
	}
}

func TestRetrieveByThing(t *testing.T) {
	repo := postgres.NewAlarmRepository(dbutil.NewDatabase(db))
	thingID, groupID := newID(t), newID(t)

	ids := saveListAlarms(t, repo, thingID, groupID)
	saveAlarms(t, repo, newAlarm(t, newID(t), groupID))

	testRetrievePage(t, ids, func(pm alarms.PageMetadata) (alarms.AlarmsPage, error) {
		return repo.RetrieveByThing(context.Background(), thingID, pm)
	})

	cases := []struct {
		desc    string
		thingID string
		err     error
	}{
		{
			desc:    "retrieve alarms of thing without alarms",
			thingID: newID(t),
			err:     nil,
		},
		{
			desc:    "retrieve alarms with invalid thing id",
			thingID: invalidID,
			err:     dbutil.ErrNotFound,
		},
	}

	for _, tc := range cases {
		page, err := repo.RetrieveByThing(context.Background(), tc.thingID, alarms.PageMetadata{})
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err))
		assert.Empty(t, page, fmt.Sprintf("%s: expected empty page", tc.desc))
	}
}

func TestRetrieveByGroup(t *testing.T) {
	repo := postgres.NewAlarmRepository(dbutil.NewDatabase(db))
	thingID, groupID := newID(t), newID(t)

	ids := saveListAlarms(t, repo, thingID, groupID)

	testRetrievePage(t, ids, func(pm alarms.PageMetadata) (alarms.AlarmsPage, error) {
		return repo.RetrieveByGroup(context.Background(), groupID, pm)
	})

	cases := []struct {
		desc    string
		groupID string
		err     error
	}{
		{
			desc:    "retrieve alarms of group without alarms",
			groupID: newID(t),
			err:     nil,
		},
		{
			desc:    "retrieve alarms with invalid group id",
			groupID: invalidID,
			err:     dbutil.ErrNotFound,
		},
	}

	for _, tc := range cases {
		page, err := repo.RetrieveByGroup(context.Background(), tc.groupID, alarms.PageMetadata{})
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err))
		assert.Empty(t, page, fmt.Sprintf("%s: expected empty page", tc.desc))
	}
}

func TestRetrieveByGroups(t *testing.T) {
	repo := postgres.NewAlarmRepository(dbutil.NewDatabase(db))
	groupID, otherGroupID := newID(t), newID(t)

	ids := saveListAlarms(t, repo, newID(t), groupID)
	other := newAlarm(t, newID(t), otherGroupID)
	saveAlarms(t, repo, other)

	testRetrievePage(t, ids, func(pm alarms.PageMetadata) (alarms.AlarmsPage, error) {
		return repo.RetrieveByGroups(context.Background(), []string{groupID}, pm)
	})

	cases := []struct {
		desc     string
		groupIDs []string
		ids      []string
		err      error
	}{
		{
			desc:     "retrieve alarms of several groups",
			groupIDs: []string{groupID, otherGroupID},
			ids:      append([]string{other.ID}, ids...),
			err:      nil,
		},
		{
			desc:     "retrieve alarms of group without alarms",
			groupIDs: []string{newID(t)},
			err:      nil,
		},
		{
			desc:     "retrieve alarms without group ids",
			groupIDs: []string{},
			err:      nil,
		},
		{
			desc:     "retrieve alarms with invalid group id",
			groupIDs: []string{groupID, invalidID},
			err:      dbutil.ErrRetrieveEntity,
		},
	}

	for _, tc := range cases {
		page, err := repo.RetrieveByGroups(context.Background(), tc.groupIDs, alarms.PageMetadata{})
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err))
		assert.ElementsMatch(t, tc.ids, alarmIDs(page.Alarms), fmt.Sprintf("%s: alarms mismatch", tc.desc))
		assert.Equal(t, uint64(len(tc.ids)), page.Total, fmt.Sprintf("%s: total mismatch", tc.desc))
	}
}

func TestRetrieveStatsByGroups(t *testing.T) {
	repo := postgres.NewAlarmRepository(dbutil.NewDatabase(db))
	groupID, otherGroupID := newID(t), newID(t)

	active := newAlarm(t, newID(t), groupID)
	otherActive := newAlarm(t, newID(t), groupID)
	noted := newAlarm(t, newID(t), groupID)
	noted.Status = alarms.StatusNoted
	cleared := newAlarm(t, newID(t), groupID)
	cleared.Level = 3
	cleared.Status = alarms.StatusCleared
	other := newAlarm(t, newID(t), otherGroupID)
	saveAlarms(t, repo, active, otherActive, noted, cleared, other)

	cases := []struct {
		desc     string
		groupIDs []string
		stats    []alarms.AlarmStat
		err      error
	}{
		{
			desc:     "retrieve alarm stats of group",
			groupIDs: []string{groupID},
			stats: []alarms.AlarmStat{
				{Level: 1, Status: alarms.StatusActive, Count: 2},
				{Level: 1, Status: alarms.StatusNoted, Count: 1},
				{Level: 3, Status: alarms.StatusCleared, Count: 1},
			},
			err: nil,
		},
		{
			desc:     "retrieve alarm stats of several groups",
			groupIDs: []string{groupID, otherGroupID},
			stats: []alarms.AlarmStat{
				{Level: 1, Status: alarms.StatusActive, Count: 3},
				{Level: 1, Status: alarms.StatusNoted, Count: 1},
				{Level: 3, Status: alarms.StatusCleared, Count: 1},
			},
			err: nil,
		},
		{
			desc:     "retrieve alarm stats of group without alarms",
			groupIDs: []string{newID(t)},
			stats:    []alarms.AlarmStat{},
			err:      nil,
		},
		{
			desc:     "retrieve alarm stats without group ids",
			groupIDs: []string{},
			stats:    []alarms.AlarmStat{},
			err:      nil,
		},
		{
			desc:     "retrieve alarm stats with invalid group id",
			groupIDs: []string{groupID, invalidID},
			stats:    nil,
			err:      dbutil.ErrRetrieveEntity,
		},
	}

	for _, tc := range cases {
		stats, err := repo.RetrieveStatsByGroups(context.Background(), tc.groupIDs)
		errMsg := fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err)
		assert.True(t, errors.Contains(err, tc.err), errMsg)
		assert.Equal(t, tc.stats, stats, fmt.Sprintf("%s: stats mismatch", tc.desc))
	}
}

func TestRetrieveEqualCreated(t *testing.T) {
	repo := postgres.NewAlarmRepository(dbutil.NewDatabase(db))
	thingID, groupID := newID(t), newID(t)
	ids := newSortedIDs(t, 2)

	lower := newAlarm(t, thingID, groupID)
	lower.ID = ids[0]
	higher := newAlarm(t, thingID, groupID)
	higher.ID = ids[1]

	saveAlarms(t, repo, higher)
	saveAlarms(t, repo, lower)

	// The update moves the higher id after the lower one in the table.
	err := repo.UpdateStatus(context.Background(), higher.ID, alarms.StatusNoted)
	require.Nil(t, err, fmt.Sprintf("updating alarm status failed: %s", err))

	pm := alarms.PageMetadata{
		Order: createdOrder,
		Dir:   descDir,
	}

	cases := []struct {
		desc     string
		retrieve func() (alarms.AlarmsPage, error)
	}{
		{
			desc: "retrieve alarms by thing",
			retrieve: func() (alarms.AlarmsPage, error) {
				return repo.RetrieveByThing(context.Background(), thingID, pm)
			},
		},
		{
			desc: "retrieve alarms by group",
			retrieve: func() (alarms.AlarmsPage, error) {
				return repo.RetrieveByGroup(context.Background(), groupID, pm)
			},
		},
		{
			desc: "retrieve alarms by groups",
			retrieve: func() (alarms.AlarmsPage, error) {
				return repo.RetrieveByGroups(context.Background(), []string{groupID}, pm)
			},
		},
		{
			desc: "export alarms by thing",
			retrieve: func() (alarms.AlarmsPage, error) {
				return repo.ExportByThing(context.Background(), thingID, pm)
			},
		},
	}

	expected := []string{higher.ID, lower.ID}
	for _, tc := range cases {
		page, err := tc.retrieve()
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error: %s", tc.desc, err))
		assert.Equal(t, expected, alarmIDs(page.Alarms), fmt.Sprintf("%s: alarms with equal created must be ordered by id", tc.desc))
	}
}

func TestUpdateStatus(t *testing.T) {
	repo := postgres.NewAlarmRepository(dbutil.NewDatabase(db))
	alarm := newAlarm(t, newID(t), newID(t))
	other := newAlarm(t, alarm.ThingID, alarm.GroupID)
	saveAlarms(t, repo, alarm, other)

	cases := []struct {
		desc         string
		id           string
		status       string
		storedStatus string
		err          error
	}{
		{
			desc:         "update status to noted",
			id:           alarm.ID,
			status:       alarms.StatusNoted,
			storedStatus: alarms.StatusNoted,
			err:          nil,
		},
		{
			desc:         "update status to cleared",
			id:           alarm.ID,
			status:       alarms.StatusCleared,
			storedStatus: alarms.StatusCleared,
			err:          nil,
		},
		{
			desc:         "update status to invalid status",
			id:           alarm.ID,
			status:       invalidStatus,
			storedStatus: alarms.StatusCleared,
			err:          dbutil.ErrUpdateEntity,
		},
		{
			desc:         "update status of non-existing alarm",
			id:           newID(t),
			status:       alarms.StatusNoted,
			storedStatus: alarms.StatusCleared,
			err:          dbutil.ErrNotFound,
		},
	}

	for _, tc := range cases {
		err := repo.UpdateStatus(context.Background(), tc.id, tc.status)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err))

		expected := alarm
		expected.Status = tc.storedStatus
		stored, err := repo.RetrieveByID(context.Background(), alarm.ID)
		require.Nil(t, err, fmt.Sprintf("%s: retrieving alarm failed: %s", tc.desc, err))
		assert.Equal(t, expected, stored, fmt.Sprintf("%s: alarm mismatch", tc.desc))
	}

	stored, err := repo.RetrieveByID(context.Background(), other.ID)
	require.Nil(t, err, fmt.Sprintf("retrieving alarm failed: %s", err))
	assert.Equal(t, other, stored, "other alarm must not be updated")
}

func TestUpdateGroup(t *testing.T) {
	repo := postgres.NewAlarmRepository(dbutil.NewDatabase(db))
	thingID, groupID, newGroupID := newID(t), newID(t), newID(t)

	ruleAlarm := newAlarm(t, thingID, groupID)
	scriptAlarm := newScriptAlarm(t, thingID, groupID)
	other := newAlarm(t, newID(t), groupID)
	saveAlarms(t, repo, ruleAlarm, scriptAlarm, other)

	cases := []struct {
		desc          string
		thingID       string
		groupID       string
		storedGroupID string
		err           error
	}{
		{
			desc:          "update group with invalid group id",
			thingID:       thingID,
			groupID:       invalidID,
			storedGroupID: groupID,
			err:           dbutil.ErrUpdateEntity,
		},
		{
			desc:          "update group of thing without alarms",
			thingID:       newID(t),
			groupID:       newGroupID,
			storedGroupID: groupID,
			err:           nil,
		},
		{
			desc:          "update group of thing alarms",
			thingID:       thingID,
			groupID:       newGroupID,
			storedGroupID: newGroupID,
			err:           nil,
		},
	}

	for _, tc := range cases {
		err := repo.UpdateGroup(context.Background(), tc.thingID, tc.groupID)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %v got %v", tc.desc, tc.err, err))

		for _, expected := range []alarms.Alarm{ruleAlarm, scriptAlarm} {
			expected.GroupID = tc.storedGroupID
			stored, err := repo.RetrieveByID(context.Background(), expected.ID)
			require.Nil(t, err, fmt.Sprintf("%s: retrieving alarm failed: %s", tc.desc, err))
			assert.Equal(t, expected, stored, fmt.Sprintf("%s: alarm mismatch", tc.desc))
		}
	}

	stored, err := repo.RetrieveByID(context.Background(), other.ID)
	require.Nil(t, err, fmt.Sprintf("retrieving alarm failed: %s", err))
	assert.Equal(t, other, stored, "alarm of other thing must not be updated")
}

func TestRemove(t *testing.T) {
	repo := postgres.NewAlarmRepository(dbutil.NewDatabase(db))
	thingID, groupID := newID(t), newID(t)

	first := newAlarm(t, thingID, groupID)
	second := newScriptAlarm(t, thingID, groupID)
	third := newAlarm(t, thingID, groupID)
	retained := newAlarm(t, thingID, groupID)
	saveAlarms(t, repo, first, second, third, retained)

	cases := []struct {
		desc        string
		ids         []string
		removed     []alarms.Alarm
		retainedIDs []string
		err         error
	}{
		{
			desc:        "remove alarms with an invalid id",
			ids:         []string{first.ID, invalidID},
			retainedIDs: []string{first.ID, second.ID, third.ID, retained.ID},
			err:         dbutil.ErrRemoveEntity,
		},
		{
			desc:        "remove several alarms",
			ids:         []string{first.ID, second.ID},
			removed:     []alarms.Alarm{first, second},
			retainedIDs: []string{third.ID, retained.ID},
			err:         nil,
		},
		{
			desc:        "remove alarms with a non-existing id",
			ids:         []string{third.ID, newID(t)},
			removed:     []alarms.Alarm{third},
			retainedIDs: []string{retained.ID},
			err:         nil,
		},
		{
			desc:        "remove already removed alarm",
			ids:         []string{first.ID},
			retainedIDs: []string{retained.ID},
			err:         nil,
		},
	}

	for _, tc := range cases {
		removed, err := repo.Remove(context.Background(), tc.ids...)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err))
		assert.ElementsMatch(t, tc.removed, removed, fmt.Sprintf("%s: removed alarms mismatch", tc.desc))
		assertNotStored(t, repo, tc.desc, alarmIDs(tc.removed)...)
		assertStored(t, repo, tc.desc, tc.retainedIDs...)
	}
}

func TestRemoveByThing(t *testing.T) {
	repo := postgres.NewAlarmRepository(dbutil.NewDatabase(db))
	thingID, groupID := newID(t), newID(t)

	first := newAlarm(t, thingID, groupID)
	second := newAlarm(t, thingID, groupID)
	retained := newAlarm(t, newID(t), groupID)
	saveAlarms(t, repo, first, second, retained)

	cases := []struct {
		desc        string
		thingID     string
		removedIDs  []string
		retainedIDs []string
		err         error
	}{
		{
			desc:        "remove alarms with invalid thing id",
			thingID:     invalidID,
			retainedIDs: []string{first.ID, second.ID, retained.ID},
			err:         dbutil.ErrRemoveEntity,
		},
		{
			desc:        "remove alarms of thing without alarms",
			thingID:     newID(t),
			retainedIDs: []string{first.ID, second.ID, retained.ID},
			err:         nil,
		},
		{
			desc:        "remove alarms of thing",
			thingID:     thingID,
			removedIDs:  []string{first.ID, second.ID},
			retainedIDs: []string{retained.ID},
			err:         nil,
		},
	}

	for _, tc := range cases {
		err := repo.RemoveByThing(context.Background(), tc.thingID)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err))
		assertNotStored(t, repo, tc.desc, tc.removedIDs...)
		assertStored(t, repo, tc.desc, tc.retainedIDs...)
	}
}

func TestRemoveByGroup(t *testing.T) {
	repo := postgres.NewAlarmRepository(dbutil.NewDatabase(db))
	groupID := newID(t)

	first := newAlarm(t, newID(t), groupID)
	second := newAlarm(t, newID(t), groupID)
	retained := newAlarm(t, newID(t), newID(t))
	saveAlarms(t, repo, first, second, retained)

	cases := []struct {
		desc        string
		groupID     string
		removedIDs  []string
		retainedIDs []string
		err         error
	}{
		{
			desc:        "remove alarms with invalid group id",
			groupID:     invalidID,
			retainedIDs: []string{first.ID, second.ID, retained.ID},
			err:         dbutil.ErrRemoveEntity,
		},
		{
			desc:        "remove alarms of group without alarms",
			groupID:     newID(t),
			retainedIDs: []string{first.ID, second.ID, retained.ID},
			err:         nil,
		},
		{
			desc:        "remove alarms of group",
			groupID:     groupID,
			removedIDs:  []string{first.ID, second.ID},
			retainedIDs: []string{retained.ID},
			err:         nil,
		},
	}

	for _, tc := range cases {
		err := repo.RemoveByGroup(context.Background(), tc.groupID)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err))
		assertNotStored(t, repo, tc.desc, tc.removedIDs...)
		assertStored(t, repo, tc.desc, tc.retainedIDs...)
	}
}

func TestExportByThing(t *testing.T) {
	repo := postgres.NewAlarmRepository(dbutil.NewDatabase(db))
	thingID, groupID := newID(t), newID(t)

	ids := saveListAlarms(t, repo, thingID, groupID)
	saveAlarms(t, repo, newAlarm(t, newID(t), groupID))

	for _, oc := range orderCases(ids) {
		pm := alarms.PageMetadata{
			Order: oc.order,
			Dir:   oc.dir,
		}
		page, err := repo.ExportByThing(context.Background(), thingID, pm)
		require.Nil(t, err, fmt.Sprintf("export alarms %s: unexpected error: %s", oc.desc, err))
		assert.Equal(t, oc.ids, alarmIDs(page.Alarms), fmt.Sprintf("export alarms %s: alarms mismatch", oc.desc))
		assert.Equal(t, uint64(len(oc.ids)), page.Total, fmt.Sprintf("export alarms %s: total mismatch", oc.desc))
	}

	cases := []struct {
		desc    string
		thingID string
		err     error
	}{
		{
			desc:    "export alarms of thing without alarms",
			thingID: newID(t),
			err:     nil,
		},
		{
			desc:    "export alarms with invalid thing id",
			thingID: invalidID,
			err:     dbutil.ErrNotFound,
		},
	}

	for _, tc := range cases {
		page, err := repo.ExportByThing(context.Background(), tc.thingID, alarms.PageMetadata{})
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err))
		assert.Empty(t, page, fmt.Sprintf("%s: expected empty page", tc.desc))
	}
}
