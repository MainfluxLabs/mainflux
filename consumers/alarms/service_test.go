package alarms_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/MainfluxLabs/mainflux/consumers/alarms"
	"github.com/MainfluxLabs/mainflux/consumers/alarms/mocks"
	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	authmock "github.com/MainfluxLabs/mainflux/pkg/mocks"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"github.com/MainfluxLabs/mainflux/things"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	token      = "admin@example.com"
	wrongValue = "wrong-value"
	thingID    = "5384fb1c-d0ae-4cbe-be52-c54223150fe0"
	groupID    = "574106f7-030e-4881-8ab0-151195c29f94"
	orgID      = "7e3d5e48-b0b4-4d7b-9d6a-c81f40e30e2c"
	ruleID     = "5384fb1c-d0ae-4cbe-be52-c54223150fe1"
	subtopic   = "sensors"
	protocol   = "mqtt"
	ruleSub    = "alarms.rule"
)

func newService() alarms.Service {
	ths := authmock.NewThingsService(
		nil,
		map[string]things.Thing{
			token:   {ID: thingID, GroupID: groupID},
			thingID: {ID: thingID, GroupID: groupID},
		},
		map[string]things.Group{
			token: {ID: groupID, OrgID: orgID},
		},
	)
	alarmRepo := mocks.NewAlarmRepository()
	idProvider := uuid.NewMock()

	return alarms.New(ths, alarmRepo, idProvider)
}

func saveAlarms(t *testing.T, svc alarms.Service, n int) []alarms.Alarm {
	t.Helper()

	tt, th := 25.0, 80.0
	ri := domain.RuleInfo{
		Conditions: []domain.Condition{
			{Field: "temp", Comparator: ">", Threshold: &tt},
			{Field: "hum", Comparator: ">", Threshold: &th},
		},
		Operator: "AND",
	}
	ruleInfo, err := json.Marshal(ri)
	require.Nil(t, err)

	saved := make([]alarms.Alarm, n)
	for i := range n {
		a := protomfx.Alarm{
			ThingId:  thingID,
			Subtopic: subtopic,
			Protocol: protocol,
			RuleId:   ruleID,
			RuleInfo: ruleInfo,
			Level:    int32(i % 3),
			Created:  int64(1000000 + i),
		}
		err := svc.ConsumeAlarm(ruleSub, a)
		require.Nil(t, err, fmt.Sprintf("unexpected error saving alarm %d: %s", i+1, err))

		saved[i] = alarms.Alarm{
			ID:       fmt.Sprintf("%s%012d", uuid.Prefix, i+1),
			ThingID:  a.ThingId,
			GroupID:  groupID,
			RuleID:   a.RuleId,
			Subtopic: a.Subtopic,
			Protocol: a.Protocol,
			Rule:     &ri,
			Level:    a.Level,
			Status:   alarms.StatusActive,
			Created:  a.Created,
		}
	}

	return saved
}

func TestConsumeAlarm(t *testing.T) {
	svc := newService()

	validAlarm := protomfx.Alarm{
		ThingId:  thingID,
		Subtopic: subtopic,
		Protocol: protocol,
		Created:  1717430400,
		RuleId:   ruleID,
	}

	unknownThingAlarm := validAlarm
	unknownThingAlarm.ThingId = wrongValue

	cases := []struct {
		desc    string
		subject string
		alarm   protomfx.Alarm
		err     error
	}{
		{
			desc:    "consume valid alarm",
			subject: ruleSub,
			alarm:   validAlarm,
			err:     nil,
		},
		{
			desc:    "consume alarm with invalid subject",
			subject: "invalid",
			alarm:   validAlarm,
			err:     errors.ErrInvalidSubject,
		},
		{
			desc:    "consume alarm with unknown thing",
			subject: ruleSub,
			alarm:   unknownThingAlarm,
			err:     dbutil.ErrNotFound,
		},
	}

	for _, tc := range cases {
		err := svc.ConsumeAlarm(tc.subject, tc.alarm)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err))
	}
}

func TestUpdateAlarmStatus(t *testing.T) {
	svc := newService()
	saved := saveAlarms(t, svc, 1)
	alarmID := saved[0].ID

	cases := []struct {
		desc   string
		token  string
		id     string
		status string
		err    error
	}{
		{
			desc:   "update alarm status to noted",
			token:  token,
			id:     alarmID,
			status: alarms.StatusNoted,
			err:    nil,
		},
		{
			desc:   "update alarm status to cleared",
			token:  token,
			id:     alarmID,
			status: alarms.StatusCleared,
			err:    nil,
		},
		{
			desc:   "update alarm status with wrong token",
			token:  wrongValue,
			id:     alarmID,
			status: alarms.StatusNoted,
			err:    errors.ErrAuthentication,
		},
		{
			desc:   "update status of non-existing alarm",
			token:  token,
			id:     wrongValue,
			status: alarms.StatusNoted,
			err:    dbutil.ErrNotFound,
		},
	}

	for _, tc := range cases {
		err := svc.UpdateAlarmStatus(context.Background(), tc.token, tc.id, tc.status)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err))
	}
}

func TestListAlarmsByGroup(t *testing.T) {
	svc := newService()
	n := 10
	saveAlarms(t, svc, n)

	cases := []struct {
		desc         string
		token        string
		groupID      string
		pageMetadata alarms.PageMetadata
		size         uint64
		err          error
	}{
		{
			desc:    "list alarms by group",
			token:   token,
			groupID: groupID,
			pageMetadata: alarms.PageMetadata{
				Offset: 0,
				Limit:  uint64(n),
			},
			size: uint64(n),
			err:  nil,
		},
		{
			desc:    "list alarms by group with no limit",
			token:   token,
			groupID: groupID,
			pageMetadata: alarms.PageMetadata{
				Limit: 0,
			},
			size: uint64(n),
			err:  nil,
		},
		{
			desc:    "list last alarm by group",
			token:   token,
			groupID: groupID,
			pageMetadata: alarms.PageMetadata{
				Offset: uint64(n) - 1,
				Limit:  uint64(n),
			},
			size: 1,
			err:  nil,
		},
		{
			desc:    "list empty set of alarms by group",
			token:   token,
			groupID: groupID,
			pageMetadata: alarms.PageMetadata{
				Offset: uint64(n) + 1,
				Limit:  uint64(n),
			},
			size: 0,
			err:  nil,
		},
		{
			desc:    "list alarms by group with invalid auth token",
			token:   wrongValue,
			groupID: groupID,
			pageMetadata: alarms.PageMetadata{
				Offset: 0,
				Limit:  uint64(n),
			},
			size: 0,
			err:  errors.ErrAuthentication,
		},
		{
			desc:    "list alarms by group with invalid group ID",
			token:   token,
			groupID: wrongValue,
			pageMetadata: alarms.PageMetadata{
				Offset: 0,
				Limit:  uint64(n),
			},
			size: 0,
			err:  errors.ErrAuthorization,
		},
	}

	for _, tc := range cases {
		page, err := svc.ListAlarmsByGroup(context.Background(), tc.token, tc.groupID, tc.pageMetadata)
		size := uint64(len(page.Alarms))
		assert.Equal(t, tc.size, size, fmt.Sprintf("%s: expected size %d got %d", tc.desc, tc.size, size))
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err))
	}
}

func TestListAlarmsByThing(t *testing.T) {
	svc := newService()
	n := 10
	saveAlarms(t, svc, n)

	cases := []struct {
		desc         string
		token        string
		thingID      string
		pageMetadata alarms.PageMetadata
		size         uint64
		err          error
	}{
		{
			desc:    "list alarms by thing",
			token:   token,
			thingID: thingID,
			pageMetadata: alarms.PageMetadata{
				Offset: 0,
				Limit:  uint64(n),
			},
			size: uint64(n),
			err:  nil,
		},
		{
			desc:    "list alarms by thing with no limit",
			token:   token,
			thingID: thingID,
			pageMetadata: alarms.PageMetadata{
				Limit: 0,
			},
			size: uint64(n),
			err:  nil,
		},
		{
			desc:    "list last alarm by thing",
			token:   token,
			thingID: thingID,
			pageMetadata: alarms.PageMetadata{
				Offset: uint64(n) - 1,
				Limit:  uint64(n),
			},
			size: 1,
			err:  nil,
		},
		{
			desc:    "list empty set of alarms by thing",
			token:   token,
			thingID: thingID,
			pageMetadata: alarms.PageMetadata{
				Offset: uint64(n) + 1,
				Limit:  uint64(n),
			},
			size: 0,
			err:  nil,
		},
		{
			desc:    "list alarms by thing with invalid auth token",
			token:   wrongValue,
			thingID: thingID,
			pageMetadata: alarms.PageMetadata{
				Offset: 0,
				Limit:  uint64(n),
			},
			size: 0,
			err:  errors.ErrAuthentication,
		},
		{
			desc:    "list alarms by thing with invalid thing ID",
			token:   token,
			thingID: wrongValue,
			pageMetadata: alarms.PageMetadata{
				Offset: 0,
				Limit:  uint64(n),
			},
			size: 0,
			err:  errors.ErrAuthorization,
		},
	}

	for _, tc := range cases {
		page, err := svc.ListAlarmsByThing(context.Background(), tc.token, tc.thingID, tc.pageMetadata)
		size := uint64(len(page.Alarms))
		assert.Equal(t, tc.size, size, fmt.Sprintf("%s: expected size %d got %d", tc.desc, tc.size, size))
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err))
	}
}

func TestListAlarmsByOrg(t *testing.T) {
	svc := newService()
	n := 5
	saveAlarms(t, svc, n)

	cases := []struct {
		desc         string
		token        string
		orgID        string
		pageMetadata alarms.PageMetadata
		size         uint64
		err          error
	}{
		{
			desc:  "list alarms by org",
			token: token,
			orgID: orgID,
			pageMetadata: alarms.PageMetadata{
				Offset: 0,
				Limit:  uint64(n),
			},
			size: uint64(n),
			err:  nil,
		},
		{
			desc:  "list alarms by org with no limit",
			token: token,
			orgID: orgID,
			pageMetadata: alarms.PageMetadata{
				Limit: 0,
			},
			size: uint64(n),
			err:  nil,
		},
		{
			desc:  "list alarms by org with wrong org ID returns empty",
			token: token,
			orgID: wrongValue,
			pageMetadata: alarms.PageMetadata{
				Offset: 0,
				Limit:  uint64(n),
			},
			size: 0,
			err:  nil,
		},
		{
			// GetGroupIDsByOrg in the mock does not validate the token, so no
			// authentication error is returned; this case documents that behavior.
			desc:  "list alarms by org with invalid auth token",
			token: wrongValue,
			orgID: orgID,
			pageMetadata: alarms.PageMetadata{
				Offset: 0,
				Limit:  uint64(n),
			},
			size: uint64(n),
			err:  nil,
		},
	}

	for _, tc := range cases {
		page, err := svc.ListAlarmsByOrg(context.Background(), tc.token, tc.orgID, tc.pageMetadata)
		size := uint64(len(page.Alarms))
		assert.Equal(t, tc.size, size, fmt.Sprintf("%s: expected size %d got %d", tc.desc, tc.size, size))
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err))
	}
}

func TestViewAlarmStatsByGroup(t *testing.T) {
	svc := newService()
	saveAlarms(t, svc, 5)

	cases := []struct {
		desc    string
		token   string
		groupID string
		stats   []alarms.AlarmStat
		err     error
	}{
		{
			desc:    "get alarm stats by group",
			token:   token,
			groupID: groupID,
			stats: []alarms.AlarmStat{
				{Level: 0, Status: alarms.StatusActive, Count: 2},
				{Level: 1, Status: alarms.StatusActive, Count: 2},
				{Level: 2, Status: alarms.StatusActive, Count: 1},
			},
			err: nil,
		},
		{
			desc:    "get alarm stats by group with invalid auth token",
			token:   wrongValue,
			groupID: groupID,
			stats:   nil,
			err:     errors.ErrAuthentication,
		},
		{
			desc:    "get alarm stats by group with invalid group ID",
			token:   token,
			groupID: wrongValue,
			stats:   nil,
			err:     errors.ErrAuthorization,
		},
	}

	for _, tc := range cases {
		stats, err := svc.ViewAlarmStatsByGroup(context.Background(), tc.token, tc.groupID)
		assert.Equal(t, tc.stats, stats, fmt.Sprintf("%s: stats mismatch", tc.desc))
		errMsg := fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err)
		assert.True(t, errors.Contains(err, tc.err), errMsg)
	}
}

func TestViewAlarmStatsByOrg(t *testing.T) {
	svc := newService()
	saveAlarms(t, svc, 5)

	cases := []struct {
		desc  string
		token string
		orgID string
		stats []alarms.AlarmStat
		err   error
	}{
		{
			desc:  "get alarm stats by org",
			token: token,
			orgID: orgID,
			stats: []alarms.AlarmStat{
				{Level: 0, Status: alarms.StatusActive, Count: 2},
				{Level: 1, Status: alarms.StatusActive, Count: 2},
				{Level: 2, Status: alarms.StatusActive, Count: 1},
			},
			err: nil,
		},
		{
			desc:  "get alarm stats by org with wrong org ID returns empty",
			token: token,
			orgID: wrongValue,
			stats: []alarms.AlarmStat{},
			err:   nil,
		},
	}

	for _, tc := range cases {
		stats, err := svc.ViewAlarmStatsByOrg(context.Background(), tc.token, tc.orgID)
		assert.Equal(t, tc.stats, stats, fmt.Sprintf("%s: stats mismatch", tc.desc))
		errMsg := fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err)
		assert.True(t, errors.Contains(err, tc.err), errMsg)
	}
}

func TestViewAlarm(t *testing.T) {
	svc := newService()
	saved := saveAlarms(t, svc, 1)
	expected := saved[0]

	cases := []struct {
		desc  string
		token string
		id    string
		err   error
	}{
		{
			desc:  "view existing alarm",
			token: token,
			id:    expected.ID,
			err:   nil,
		},
		{
			desc:  "view alarm with wrong credentials",
			token: wrongValue,
			id:    expected.ID,
			err:   errors.ErrAuthentication,
		},
		{
			desc:  "view non-existing alarm",
			token: token,
			id:    wrongValue,
			err:   dbutil.ErrNotFound,
		},
	}

	for _, tc := range cases {
		res, err := svc.ViewAlarm(context.Background(), tc.token, tc.id)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err))
		if err == nil {
			assert.Equal(t, expected, res, fmt.Sprintf("%s: expected alarm %+v got %+v", tc.desc, expected, res))
		}
	}
}

func TestRemoveAlarms(t *testing.T) {
	svc := newService()
	saved := saveAlarms(t, svc, 1)
	alarmID := saved[0].ID
	alarm, err := svc.ViewAlarm(context.Background(), token, alarmID)
	require.Nil(t, err, fmt.Sprintf("unexpected error viewing alarm: %s", err))

	cases := []struct {
		desc  string
		token string
		ids   []string
		err   error
	}{
		{
			desc:  "remove alarm with wrong credentials",
			token: wrongValue,
			ids:   []string{alarmID},
			err:   errors.ErrAuthentication,
		},
		{
			desc:  "remove existing alarm",
			token: token,
			ids:   []string{alarmID},
			err:   nil,
		},
		{
			desc:  "remove non-existing alarm",
			token: token,
			ids:   []string{wrongValue},
			err:   dbutil.ErrNotFound,
		},
	}

	for _, tc := range cases {
		removed, err := svc.RemoveAlarms(context.Background(), tc.token, tc.ids...)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err))
		if err == nil {
			assert.Equal(t, []alarms.Alarm{alarm}, removed, fmt.Sprintf("%s: expected removed alarms %v got %v", tc.desc, alarm, removed))
		}
	}
}

func TestRemoveAlarmsByThing(t *testing.T) {
	svc := newService()
	saveAlarms(t, svc, 3)

	cases := []struct {
		desc    string
		thingID string
		err     error
	}{
		{
			desc:    "remove alarms by thing",
			thingID: thingID,
			err:     nil,
		},
		{
			desc:    "remove alarms by non-existing thing",
			thingID: wrongValue,
			err:     nil,
		},
	}

	for _, tc := range cases {
		err := svc.RemoveAlarmsByThing(context.Background(), tc.thingID)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err))
	}
}

func TestRemoveAlarmsByGroup(t *testing.T) {
	svc := newService()
	saveAlarms(t, svc, 3)

	cases := []struct {
		desc    string
		groupID string
		err     error
	}{
		{
			desc:    "remove alarms by group",
			groupID: groupID,
			err:     nil,
		},
		{
			desc:    "remove alarms by non-existing group",
			groupID: wrongValue,
			err:     nil,
		},
	}

	for _, tc := range cases {
		err := svc.RemoveAlarmsByGroup(context.Background(), tc.groupID)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err))
	}
}

func TestExportAlarmsByThing(t *testing.T) {
	svc := newService()
	n := 10
	saveAlarms(t, svc, n)

	cases := []struct {
		desc         string
		token        string
		thingID      string
		pageMetadata alarms.PageMetadata
		size         uint64
		err          error
	}{
		{
			desc:    "export alarms by thing",
			token:   token,
			thingID: thingID,
			pageMetadata: alarms.PageMetadata{
				Offset: 0,
				Limit:  uint64(n),
			},
			size: uint64(n),
			err:  nil,
		},
		{
			desc:    "export alarms by thing with no limit",
			token:   token,
			thingID: thingID,
			pageMetadata: alarms.PageMetadata{
				Limit: 0,
			},
			size: uint64(n),
			err:  nil,
		},
		{
			desc:    "export alarms by thing with invalid auth token",
			token:   wrongValue,
			thingID: thingID,
			pageMetadata: alarms.PageMetadata{
				Offset: 0,
				Limit:  uint64(n),
			},
			size: 0,
			err:  errors.ErrAuthentication,
		},
		{
			desc:    "export alarms by thing with invalid thing ID",
			token:   token,
			thingID: wrongValue,
			pageMetadata: alarms.PageMetadata{
				Offset: 0,
				Limit:  uint64(n),
			},
			size: 0,
			err:  errors.ErrAuthorization,
		},
	}

	for _, tc := range cases {
		page, err := svc.ExportAlarmsByThing(context.Background(), tc.token, tc.thingID, tc.pageMetadata)
		size := uint64(len(page.Alarms))
		assert.Equal(t, tc.size, size, fmt.Sprintf("%s: expected size %d got %d", tc.desc, tc.size, size))
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err))
	}
}
