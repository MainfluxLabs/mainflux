// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package postgres_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/MainfluxLabs/mainflux/pkg/cron"
	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"github.com/MainfluxLabs/mainflux/pyscripts"
	"github.com/MainfluxLabs/mainflux/pyscripts/postgres"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	idp       = uuid.New()
	scheduler = cron.Scheduler{Frequency: cron.MinutelyFreq, Minute: 5, TimeZone: "UTC"}
)

func cleanUp(t *testing.T) {
	_, err := db.Exec("TRUNCATE scripts, script_runs CASCADE")
	require.Nil(t, err, fmt.Sprintf("unexpected cleanup error: %s", err))
}

func newScript(t *testing.T, groupID, name, source string) pyscripts.Script {
	id, err := idp.ID()
	require.Nil(t, err, fmt.Sprintf("unexpected id error: %s", err))

	return pyscripts.Script{
		ID:       id,
		GroupID:  groupID,
		Name:     name,
		Source:   source,
		Checksum: pyscripts.Checksum(source),
	}
}

func TestSaveScripts(t *testing.T) {
	cleanUp(t)
	repo := postgres.NewScriptRepository(dbutil.NewDatabase(db))
	ctx := context.Background()

	groupID, err := idp.ID()
	require.Nil(t, err, fmt.Sprintf("unexpected id error: %s", err))

	s := newScript(t, groupID, "a", "1 + 1")
	scheduled := newScript(t, groupID, "b", "1 + 1")
	scheduled.Scheduler = scheduler

	cases := []struct {
		desc   string
		script pyscripts.Script
		err    error
	}{
		{
			desc:   "save a new script",
			script: s,
			err:    nil,
		},
		{
			desc:   "save a script with a scheduler",
			script: scheduled,
			err:    nil,
		},
		{
			desc:   "save a script with a conflicting id",
			script: s,
			err:    dbutil.ErrConflict,
		},
	}

	for _, tc := range cases {
		saved, err := repo.SaveScripts(ctx, tc.script)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err))
		if tc.err == nil {
			require.Len(t, saved, 1, tc.desc)
			assert.False(t, saved[0].CreatedAt.IsZero(), fmt.Sprintf("%s: expected created_at to be set", tc.desc))
			got, err := repo.RetrieveScriptByID(ctx, tc.script.ID)
			require.Nil(t, err, fmt.Sprintf("%s: unexpected retrieve error: %s", tc.desc, err))
			assert.Equal(t, tc.script.Scheduler, got.Scheduler, fmt.Sprintf("%s: expected scheduler to round-trip", tc.desc))
		}
	}
}

func TestRetrieveScriptByID(t *testing.T) {
	cleanUp(t)
	repo := postgres.NewScriptRepository(dbutil.NewDatabase(db))
	ctx := context.Background()

	groupID, err := idp.ID()
	require.Nil(t, err, fmt.Sprintf("unexpected id error: %s", err))

	s := newScript(t, groupID, "a", "1 + 1")
	scheduled := newScript(t, groupID, "b", "1 + 1")
	scheduled.Scheduler = scheduler
	weekly := newScript(t, groupID, "c", "1 + 1")
	weekly.Scheduler = cron.Scheduler{Frequency: cron.WeeklyFreq, Week: cron.Week{Days: []string{"MON", "FRI"}, Time: "09:30"}, TimeZone: "Europe/Belgrade"}
	_, err = repo.SaveScripts(ctx, s, scheduled, weekly)
	require.Nil(t, err, fmt.Sprintf("unexpected save error: %s", err))

	nonexistent, err := idp.ID()
	require.Nil(t, err, fmt.Sprintf("unexpected id error: %s", err))

	cases := []struct {
		desc   string
		id     string
		script pyscripts.Script
		err    error
	}{
		{
			desc:   "retrieve an existing script",
			id:     s.ID,
			script: s,
			err:    nil,
		},
		{
			desc:   "retrieve a script with a scheduler",
			id:     scheduled.ID,
			script: scheduled,
			err:    nil,
		},
		{
			desc:   "retrieve a script with a weekly scheduler",
			id:     weekly.ID,
			script: weekly,
			err:    nil,
		},
		{
			desc: "retrieve a non-existent script",
			id:   nonexistent,
			err:  dbutil.ErrNotFound,
		},
		{
			desc: "retrieve with a malformed id",
			id:   "not-a-uuid",
			err:  dbutil.ErrMalformedEntity,
		},
	}

	for _, tc := range cases {
		got, err := repo.RetrieveScriptByID(ctx, tc.id)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err))
		if tc.err == nil {
			assert.Equal(t, tc.script.ID, got.ID, fmt.Sprintf("%s: expected script %s", tc.desc, tc.script.ID))
			assert.Equal(t, tc.script.Checksum, got.Checksum, fmt.Sprintf("%s: expected checksum to round-trip", tc.desc))
			assert.Equal(t, tc.script.Scheduler, got.Scheduler, fmt.Sprintf("%s: expected scheduler to round-trip", tc.desc))
		}
	}
}

func TestRetrieveScriptsByGroup(t *testing.T) {
	cleanUp(t)
	repo := postgres.NewScriptRepository(dbutil.NewDatabase(db))
	ctx := context.Background()

	groupID, err := idp.ID()
	require.Nil(t, err, fmt.Sprintf("unexpected id error: %s", err))
	otherGroup, err := idp.ID()
	require.Nil(t, err, fmt.Sprintf("unexpected id error: %s", err))

	for i := 0; i < 5; i++ {
		_, err := repo.SaveScripts(ctx, newScript(t, groupID, fmt.Sprintf("script-%d", i), "1 + 1"))
		require.Nil(t, err, fmt.Sprintf("unexpected save error: %s", err))
	}
	_, err = repo.SaveScripts(ctx, newScript(t, otherGroup, "elsewhere", "1 + 1"))
	require.Nil(t, err, fmt.Sprintf("unexpected save error: %s", err))

	cases := []struct {
		desc    string
		groupID string
		pm      pyscripts.PageMetadata
		total   uint64
		size    int
	}{
		{
			desc:    "retrieve all scripts in a group",
			groupID: groupID,
			pm:      pyscripts.PageMetadata{Limit: 10},
			total:   5,
			size:    5,
		},
		{
			desc:    "retrieve scripts with a limit",
			groupID: groupID,
			pm:      pyscripts.PageMetadata{Limit: 2},
			total:   5,
			size:    2,
		},
		{
			desc:    "retrieve scripts with an offset",
			groupID: groupID,
			pm:      pyscripts.PageMetadata{Offset: 4, Limit: 10},
			total:   5,
			size:    1,
		},
		{
			desc:    "retrieve scripts filtered by name",
			groupID: groupID,
			pm:      pyscripts.PageMetadata{Name: "script-1", Limit: 10},
			total:   1,
			size:    1,
		},
		{
			desc:    "retrieve scripts of another group",
			groupID: otherGroup,
			pm:      pyscripts.PageMetadata{Limit: 10},
			total:   1,
			size:    1,
		},
	}

	for _, tc := range cases {
		page, err := repo.RetrieveScriptsByGroup(ctx, tc.groupID, tc.pm)
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error: %s", tc.desc, err))
		assert.Equal(t, tc.total, page.Total, fmt.Sprintf("%s: expected total %d got %d", tc.desc, tc.total, page.Total))
		assert.Len(t, page.Scripts, tc.size, fmt.Sprintf("%s: expected %d scripts got %d", tc.desc, tc.size, len(page.Scripts)))
	}
}

func TestUpdateScript(t *testing.T) {
	cleanUp(t)
	repo := postgres.NewScriptRepository(dbutil.NewDatabase(db))
	ctx := context.Background()

	groupID, err := idp.ID()
	require.Nil(t, err, fmt.Sprintf("unexpected id error: %s", err))

	s := newScript(t, groupID, "a", "1 + 1")
	_, err = repo.SaveScripts(ctx, s)
	require.Nil(t, err, fmt.Sprintf("unexpected save error: %s", err))

	updated := s
	updated.Name = "renamed"
	updated.Source = "2 + 2"
	updated.Checksum = pyscripts.Checksum(updated.Source)

	withScheduler := updated
	withScheduler.Scheduler = scheduler

	missing := newScript(t, groupID, "missing", "1 + 1")

	cases := []struct {
		desc   string
		script pyscripts.Script
		err    error
	}{
		{
			desc:   "update an existing script",
			script: updated,
			err:    nil,
		},
		{
			desc:   "update the scheduler of a script",
			script: withScheduler,
			err:    nil,
		},
		{
			desc:   "clear the scheduler of a script",
			script: updated,
			err:    nil,
		},
		{
			desc:   "update a non-existent script",
			script: missing,
			err:    dbutil.ErrNotFound,
		},
	}

	for _, tc := range cases {
		err := repo.UpdateScript(ctx, tc.script)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err))
		if tc.err == nil {
			got, err := repo.RetrieveScriptByID(ctx, tc.script.ID)
			require.Nil(t, err, fmt.Sprintf("%s: unexpected retrieve error: %s", tc.desc, err))
			assert.Equal(t, tc.script.Source, got.Source, fmt.Sprintf("%s: expected updated source", tc.desc))
			assert.Equal(t, tc.script.Checksum, got.Checksum, fmt.Sprintf("%s: expected updated checksum", tc.desc))
			assert.Equal(t, tc.script.Scheduler, got.Scheduler, fmt.Sprintf("%s: expected updated scheduler", tc.desc))
		}
	}
}

func TestClearScheduler(t *testing.T) {
	cleanUp(t)
	repo := postgres.NewScriptRepository(dbutil.NewDatabase(db))
	ctx := context.Background()

	groupID, err := idp.ID()
	require.Nil(t, err, fmt.Sprintf("unexpected id error: %s", err))

	once := cron.Scheduler{Frequency: cron.OnceFreq, DateTime: "2027-01-01 08:00", TimeZone: "UTC"}
	fired := newScript(t, groupID, "a", "1 + 1")
	fired.Scheduler = once
	changed := newScript(t, groupID, "b", "1 + 1")
	changed.Scheduler = scheduler
	_, err = repo.SaveScripts(ctx, fired, changed)
	require.Nil(t, err, fmt.Sprintf("unexpected save error: %s", err))

	missing, err := idp.ID()
	require.Nil(t, err, fmt.Sprintf("unexpected id error: %s", err))

	cases := []struct {
		desc      string
		id        string
		scheduler cron.Scheduler
		stored    cron.Scheduler
	}{
		{
			desc:      "clear the scheduler that fired",
			id:        fired.ID,
			scheduler: once,
			stored:    cron.Scheduler{},
		},
		{
			desc:      "keep a scheduler that changed since it fired",
			id:        changed.ID,
			scheduler: once,
			stored:    scheduler,
		},
		{
			desc:      "clear the scheduler of a non-existent script",
			id:        missing,
			scheduler: once,
		},
	}

	for _, tc := range cases {
		err := repo.ClearScheduler(ctx, tc.id, tc.scheduler)
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error: %s", tc.desc, err))
		if tc.id == missing {
			continue
		}
		got, err := repo.RetrieveScriptByID(ctx, tc.id)
		require.Nil(t, err, fmt.Sprintf("%s: unexpected retrieve error: %s", tc.desc, err))
		assert.Equal(t, tc.stored, got.Scheduler, fmt.Sprintf("%s: expected scheduler %v got %v", tc.desc, tc.stored, got.Scheduler))
		assert.Equal(t, "1 + 1", got.Source, fmt.Sprintf("%s: expected source to be kept", tc.desc))
	}
}

func TestRetrieveScheduledScripts(t *testing.T) {
	cleanUp(t)
	repo := postgres.NewScriptRepository(dbutil.NewDatabase(db))
	ctx := context.Background()

	groupID, err := idp.ID()
	require.Nil(t, err, fmt.Sprintf("unexpected id error: %s", err))

	plain := newScript(t, groupID, "a", "1 + 1")
	scheduled := newScript(t, groupID, "b", "1 + 1")
	scheduled.Scheduler = scheduler
	_, err = repo.SaveScripts(ctx, plain, scheduled)
	require.Nil(t, err, fmt.Sprintf("unexpected save error: %s", err))

	cases := []struct {
		desc string
		ids  []string
	}{
		{
			desc: "retrieve only scheduled scripts",
			ids:  []string{scheduled.ID},
		},
	}

	for _, tc := range cases {
		scripts, err := repo.RetrieveScheduledScripts(ctx)
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error: %s", tc.desc, err))
		var ids []string
		for _, s := range scripts {
			ids = append(ids, s.ID)
			assert.Equal(t, scheduler, s.Scheduler, fmt.Sprintf("%s: expected scheduler to round-trip", tc.desc))
		}
		assert.ElementsMatch(t, tc.ids, ids, fmt.Sprintf("%s: expected scripts %v got %v", tc.desc, tc.ids, ids))
	}
}

func TestRetrieveScheduledCountByGroup(t *testing.T) {
	cleanUp(t)
	repo := postgres.NewScriptRepository(dbutil.NewDatabase(db))
	ctx := context.Background()

	groupID, err := idp.ID()
	require.Nil(t, err, fmt.Sprintf("unexpected id error: %s", err))
	otherGroupID, err := idp.ID()
	require.Nil(t, err, fmt.Sprintf("unexpected id error: %s", err))
	emptyGroupID, err := idp.ID()
	require.Nil(t, err, fmt.Sprintf("unexpected id error: %s", err))

	var scripts []pyscripts.Script
	for i := range 3 {
		s := newScript(t, groupID, fmt.Sprintf("scheduled-%d", i), "1 + 1")
		s.Scheduler = scheduler
		scripts = append(scripts, s)
	}
	other := newScript(t, otherGroupID, "other", "1 + 1")
	other.Scheduler = scheduler
	scripts = append(scripts, newScript(t, groupID, "plain", "1 + 1"), other)
	_, err = repo.SaveScripts(ctx, scripts...)
	require.Nil(t, err, fmt.Sprintf("unexpected save error: %s", err))

	cases := []struct {
		desc    string
		groupID string
		count   uint64
	}{
		{
			desc:    "count scheduled scripts of a group",
			groupID: groupID,
			count:   3,
		},
		{
			desc:    "count scheduled scripts of another group",
			groupID: otherGroupID,
			count:   1,
		},
		{
			desc:    "count scheduled scripts of a group without scripts",
			groupID: emptyGroupID,
			count:   0,
		},
	}

	for _, tc := range cases {
		count, err := repo.RetrieveScheduledCountByGroup(ctx, tc.groupID)
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error: %s", tc.desc, err))
		assert.Equal(t, tc.count, count, fmt.Sprintf("%s: expected %d got %d", tc.desc, tc.count, count))
	}

	require.Nil(t, repo.ClearScheduler(ctx, scripts[0].ID, scheduler))
	count, err := repo.RetrieveScheduledCountByGroup(ctx, groupID)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	assert.Equal(t, uint64(2), count, "expected a cleared scheduler not to be counted")
}

func TestRetrieveGroupIDsByScripts(t *testing.T) {
	cleanUp(t)
	repo := postgres.NewScriptRepository(dbutil.NewDatabase(db))
	ctx := context.Background()

	groupA, err := idp.ID()
	require.Nil(t, err, fmt.Sprintf("unexpected id error: %s", err))
	groupB, err := idp.ID()
	require.Nil(t, err, fmt.Sprintf("unexpected id error: %s", err))
	missingID, err := idp.ID()
	require.Nil(t, err, fmt.Sprintf("unexpected id error: %s", err))

	a1 := newScript(t, groupA, "a1", "1 + 1")
	a2 := newScript(t, groupA, "a2", "1 + 1")
	b1 := newScript(t, groupB, "b1", "1 + 1")
	_, err = repo.SaveScripts(ctx, a1, a2, b1)
	require.Nil(t, err, fmt.Sprintf("unexpected save error: %s", err))

	cases := []struct {
		desc     string
		ids      []string
		groupIDs []string
		err      error
	}{
		{
			desc:     "retrieve group ids of scripts in one group",
			ids:      []string{a1.ID, a2.ID},
			groupIDs: []string{groupA},
			err:      nil,
		},
		{
			desc:     "retrieve group ids of scripts in two groups",
			ids:      []string{a1.ID, b1.ID, a2.ID},
			groupIDs: []string{groupA, groupB},
			err:      nil,
		},
		{
			desc:     "retrieve group ids with a repeated script id",
			ids:      []string{b1.ID, b1.ID},
			groupIDs: []string{groupB},
			err:      nil,
		},
		{
			desc: "retrieve group ids when one script does not exist",
			ids:  []string{a1.ID, missingID},
			err:  dbutil.ErrNotFound,
		},
		{
			desc: "retrieve group ids with a malformed script id",
			ids:  []string{a1.ID, "not-a-uuid"},
			err:  dbutil.ErrMalformedEntity,
		},
	}

	for _, tc := range cases {
		groupIDs, err := repo.RetrieveGroupIDsByScripts(ctx, tc.ids...)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.err, err))
		assert.ElementsMatch(t, tc.groupIDs, groupIDs, fmt.Sprintf("%s: unexpected group ids", tc.desc))
	}
}

func TestRemoveScripts(t *testing.T) {
	cleanUp(t)
	repo := postgres.NewScriptRepository(dbutil.NewDatabase(db))
	ctx := context.Background()

	groupID, err := idp.ID()
	require.Nil(t, err, fmt.Sprintf("unexpected id error: %s", err))

	s := newScript(t, groupID, "a", "1 + 1")
	_, err = repo.SaveScripts(ctx, s)
	require.Nil(t, err, fmt.Sprintf("unexpected save error: %s", err))

	err = repo.RemoveScripts(ctx, s.ID)
	require.Nil(t, err, fmt.Sprintf("unexpected remove error: %s", err))

	_, err = repo.RetrieveScriptByID(ctx, s.ID)
	assert.True(t, errors.Contains(err, dbutil.ErrNotFound), "expected script to be removed")

	// Removing a non-existent id is a no-op, not an error.
	err = repo.RemoveScripts(ctx, s.ID)
	assert.Nil(t, err, "expected removing a missing script to be a no-op")
}

func TestRemoveScriptsByGroup(t *testing.T) {
	cleanUp(t)
	repo := postgres.NewScriptRepository(dbutil.NewDatabase(db))
	ctx := context.Background()

	groupID, err := idp.ID()
	require.Nil(t, err, fmt.Sprintf("unexpected id error: %s", err))
	otherGroup, err := idp.ID()
	require.Nil(t, err, fmt.Sprintf("unexpected id error: %s", err))

	for i := 0; i < 3; i++ {
		_, err := repo.SaveScripts(ctx, newScript(t, groupID, fmt.Sprintf("s-%d", i), "1 + 1"))
		require.Nil(t, err, fmt.Sprintf("unexpected save error: %s", err))
	}
	keep := newScript(t, otherGroup, "keep", "1 + 1")
	_, err = repo.SaveScripts(ctx, keep)
	require.Nil(t, err, fmt.Sprintf("unexpected save error: %s", err))

	err = repo.RemoveScriptsByGroup(ctx, groupID)
	require.Nil(t, err, fmt.Sprintf("unexpected remove-by-group error: %s", err))

	page, err := repo.RetrieveScriptsByGroup(ctx, groupID, pyscripts.PageMetadata{Limit: 10})
	require.Nil(t, err, fmt.Sprintf("unexpected retrieve error: %s", err))
	assert.Equal(t, uint64(0), page.Total, "expected the group's scripts to be removed")

	// Another group's scripts are untouched.
	page, err = repo.RetrieveScriptsByGroup(ctx, otherGroup, pyscripts.PageMetadata{Limit: 10})
	require.Nil(t, err, fmt.Sprintf("unexpected retrieve error: %s", err))
	assert.Equal(t, uint64(1), page.Total, "expected other group's scripts to remain")
}
