// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package pyscripts

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"reflect"
	"sync"
	"time"

	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/authn"
	"github.com/MainfluxLabs/mainflux/pkg/cron"
	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"golang.org/x/time/rate"
)

const (
	groupRate  = rate.Limit(2)
	groupBurst = 10

	retiredHold = 2 * time.Second
)

type workerLimiter struct {
	limiters sync.Map // groupID -> *rate.Limiter
	busy     sync.Map // groupID or "user:"+subject -> struct{} while it holds a worker
}

// allow admits one worker job for the group and the token's user, and returns
// the func that ends it. Each holds at most one worker at a time, so neither a
// group nor a user with many groups can occupy the pool shared with everyone.
// The token has already been verified by the group access check, so its
// subject identifies the user.
func (wl *workerLimiter) allow(groupID, token string) (func(), bool) {
	keys := []string{groupID}
	if user := authn.EmailFromToken(token); user != "" {
		keys = append(keys, "user:"+user)
	}

	release := func(keys []string) {
		for _, k := range keys {
			wl.busy.Delete(k)
		}
	}

	for i, k := range keys {
		if _, held := wl.busy.LoadOrStore(k, struct{}{}); held {
			release(keys[:i])
			return nil, false
		}
	}

	l, _ := wl.limiters.LoadOrStore(groupID, rate.NewLimiter(groupRate, groupBurst))
	if !l.(*rate.Limiter).Allow() {
		release(keys)
		return nil, false
	}

	return func() { release(keys) }, true
}

func (wl *workerLimiter) remove(groupID string) {
	wl.limiters.Delete(groupID)
}

// Service specifies an API that must be fulfilled by the domain service
// implementation, and all of its decorators (e.g. logging & metrics).
// All methods that accept a token parameter use it to identify and authorize
// the user performing the operation.
type Service interface {
	// CreateScripts persists multiple Python scripts.
	CreateScripts(ctx context.Context, token, groupID string, scripts ...Script) ([]Script, error)

	// ListScriptsByGroup retrieves a list of scripts belonging to a specific Group.
	ListScriptsByGroup(ctx context.Context, token, groupID string, pm PageMetadata) (ScriptsPage, error)

	// ViewScript retrieves a specific Script by its ID.
	ViewScript(ctx context.Context, token, id string) (Script, error)

	// UpdateScript updates the Script identified by the provided ID.
	UpdateScript(ctx context.Context, token string, script Script) error

	// RemoveScripts removes the Scripts identified by the provided IDs.
	RemoveScripts(ctx context.Context, token string, ids ...string) error

	// RemoveScriptsByGroup removes all Scripts belonging to a specific Group.
	RemoveScriptsByGroup(ctx context.Context, groupID string) error

	// RunScript executes the Script identified by the provided ID and records the run.
	RunScript(ctx context.Context, token, id string, in Input) (ScriptRun, error)

	// ListRunsByScript retrieves a list of Runs belonging to a specific Script.
	ListRunsByScript(ctx context.Context, token, scriptID string, pm PageMetadata) (ScriptRunsPage, error)

	// RemoveRuns removes the Runs identified by the provided IDs.
	RemoveRuns(ctx context.Context, token string, ids ...string) error

	// LoadAndScheduleTasks loads the Scripts that have a scheduler and schedules their runs.
	LoadAndScheduleTasks(ctx context.Context) error
}

type pyscriptsService struct {
	scripts             ScriptRepository
	runner              Runner
	maxScriptSize       int
	maxScheduledScripts int
	things              domain.ThingsClient
	idProvider          uuid.IDProvider
	logger              logger.Logger
	workerLimiter       workerLimiter
	scheduler           *cron.ScheduleManager
}

var _ Service = (*pyscriptsService)(nil)

// New instantiates the pyscripts service implementation.
func New(scripts ScriptRepository, run Runner, things domain.ThingsClient, idp uuid.IDProvider, logger logger.Logger, maxScriptSize, maxScheduledScripts int) Service {
	return &pyscriptsService{
		scripts:             scripts,
		runner:              run,
		things:              things,
		idProvider:          idp,
		logger:              logger,
		maxScriptSize:       maxScriptSize,
		maxScheduledScripts: maxScheduledScripts,
		scheduler:           cron.NewScheduleManager(),
	}
}

func (ps *pyscriptsService) CreateScripts(ctx context.Context, token, groupID string, scripts ...Script) ([]Script, error) {
	if err := ps.things.CanUserAccessGroup(ctx, domain.UserAccessReq{Token: token, ID: groupID, Action: domain.GroupEditor}); err != nil {
		return []Script{}, err
	}

	done, ok := ps.workerLimiter.allow(groupID, token)
	if !ok {
		return []Script{}, ErrRateLimited
	}

	saved, err := ps.saveScripts(ctx, groupID, scripts)
	done()
	if err != nil {
		return []Script{}, err
	}

	for _, s := range saved {
		if err := ps.scheduleTask(s); err != nil {
			return []Script{}, err
		}
	}

	return saved, nil
}

func (ps *pyscriptsService) saveScripts(ctx context.Context, groupID string, scripts []Script) ([]Script, error) {
	if err := ps.prepareScripts(ctx, groupID, scripts); err != nil {
		return nil, err
	}

	scheduled := 0
	for _, s := range scripts {
		if s.Scheduler.Frequency != "" {
			scheduled++
		}
	}

	if err := ps.checkScheduledLimit(ctx, groupID, scheduled); err != nil {
		return nil, err
	}

	return ps.scripts.SaveScripts(ctx, scripts...)
}

func (ps *pyscriptsService) checkScheduledLimit(ctx context.Context, groupID string, added int) error {
	if added == 0 {
		return nil
	}

	count, err := ps.scripts.RetrieveScheduledCountByGroup(ctx, groupID)
	if err != nil {
		return err
	}

	if count+uint64(added) > uint64(ps.maxScheduledScripts) {
		return ErrScheduledLimit
	}

	return nil
}

func (ps *pyscriptsService) prepareScripts(ctx context.Context, groupID string, scripts []Script) error {
	for i := range scripts {
		if err := ps.validateSource(ctx, scripts[i].Source); err != nil {
			return err
		}

		id, err := ps.idProvider.ID()
		if err != nil {
			return err
		}

		scripts[i].ID = id
		scripts[i].GroupID = groupID
		scripts[i].Checksum = Checksum(scripts[i].Source)
	}

	return nil
}

func (ps *pyscriptsService) ListScriptsByGroup(ctx context.Context, token, groupID string, pm PageMetadata) (ScriptsPage, error) {
	if err := ps.things.CanUserAccessGroup(ctx, domain.UserAccessReq{Token: token, ID: groupID, Action: domain.GroupViewer}); err != nil {
		return ScriptsPage{}, err
	}

	return ps.scripts.RetrieveScriptsByGroup(ctx, groupID, pm)
}

func (ps *pyscriptsService) ViewScript(ctx context.Context, token, id string) (Script, error) {
	script, err := ps.scripts.RetrieveScriptByID(ctx, id)
	if err != nil {
		return Script{}, err
	}

	if err := ps.things.CanUserAccessGroup(ctx, domain.UserAccessReq{Token: token, ID: script.GroupID, Action: domain.GroupViewer}); err != nil {
		return Script{}, err
	}

	return script, nil
}

func (ps *pyscriptsService) UpdateScript(ctx context.Context, token string, script Script) error {
	existing, err := ps.scripts.RetrieveScriptByID(ctx, script.ID)
	if err != nil {
		return err
	}

	if err := ps.things.CanUserAccessGroup(ctx, domain.UserAccessReq{Token: token, ID: existing.GroupID, Action: domain.GroupEditor}); err != nil {
		return err
	}

	done, ok := ps.workerLimiter.allow(existing.GroupID, token)
	if !ok {
		return ErrRateLimited
	}

	script.GroupID = existing.GroupID
	script.Checksum = Checksum(script.Source)

	err = ps.updateScript(ctx, existing, script)
	done()
	if err != nil {
		return err
	}

	ps.unscheduleTask(script.ID)

	return ps.scheduleTask(script)
}

func (ps *pyscriptsService) updateScript(ctx context.Context, existing, script Script) error {
	if err := ps.validateSource(ctx, script.Source); err != nil {
		return err
	}

	added := 0
	if existing.Scheduler.Frequency == "" && script.Scheduler.Frequency != "" {
		added = 1
	}

	if err := ps.checkScheduledLimit(ctx, script.GroupID, added); err != nil {
		return err
	}

	return ps.scripts.UpdateScript(ctx, script)
}

func (ps *pyscriptsService) RemoveScripts(ctx context.Context, token string, ids ...string) error {
	groupIDs, err := ps.scripts.RetrieveGroupIDsByScripts(ctx, ids...)
	if err != nil {
		return err
	}

	if err := ps.canEditGroups(ctx, token, groupIDs); err != nil {
		return err
	}

	if err := ps.scripts.RemoveScripts(ctx, ids...); err != nil {
		return err
	}

	for _, id := range ids {
		ps.unscheduleTask(id)
	}

	return nil
}

func (ps *pyscriptsService) RemoveScriptsByGroup(ctx context.Context, groupID string) error {
	page, err := ps.scripts.RetrieveScriptsByGroup(ctx, groupID, PageMetadata{})
	if err != nil {
		return err
	}

	if err := ps.scripts.RemoveScriptsByGroup(ctx, groupID); err != nil {
		return err
	}

	for _, s := range page.Scripts {
		ps.unscheduleTask(s.ID)
	}

	// The group is gone, so drop its rate-limiter entry rather than leaking it for
	// the process lifetime. This runs on the GroupRemoved event, which is how a
	// deleted group's scripts are cleaned up too.
	ps.workerLimiter.remove(groupID)

	return nil
}

func (ps *pyscriptsService) RunScript(ctx context.Context, token, id string, in Input) (ScriptRun, error) {
	script, err := ps.scripts.RetrieveScriptByID(ctx, id)
	if err != nil {
		return ScriptRun{}, err
	}

	// Running a script executes code inside the service, so it is an edit-level
	// action rather than a read, even though it leaves the script unchanged.
	if err := ps.things.CanUserAccessGroup(ctx, domain.UserAccessReq{Token: token, ID: script.GroupID, Action: domain.GroupEditor}); err != nil {
		return ScriptRun{}, err
	}

	done, ok := ps.workerLimiter.allow(script.GroupID, token)
	if !ok {
		return ScriptRun{}, ErrRateLimited
	}

	return ps.run(ctx, script, in, done)
}

func (ps *pyscriptsService) run(ctx context.Context, script Script, in Input, done func()) (ScriptRun, error) {

	// A run that retired its worker keeps the group's slot for retiredHold, so
	// one group cannot retire workers faster than the pool respawns them.
	var res Result
	defer func() {
		switch {
		case res.Retired:
			time.AfterFunc(retiredHold, done)
		default:
			done()
		}
	}()

	res, err := ps.runner.Run(ctx, script.Source, in)
	if err != nil {
		return ScriptRun{}, err
	}

	runID, err := ps.idProvider.ID()
	if err != nil {
		return ScriptRun{}, err
	}

	run := toRun(runID, script, res)

	// The script has already executed, so its record is persisted on a context
	// detached from the request: a client that disconnected mid-run would
	// otherwise cancel the write and lose the only trace of what ran.
	saved, err := ps.scripts.SaveRuns(context.WithoutCancel(ctx), run)
	if err != nil {
		return ScriptRun{}, err
	}

	return saved[0], nil
}

func (ps *pyscriptsService) ListRunsByScript(ctx context.Context, token, scriptID string, pm PageMetadata) (ScriptRunsPage, error) {
	script, err := ps.scripts.RetrieveScriptByID(ctx, scriptID)
	if err != nil {
		return ScriptRunsPage{}, err
	}

	if err := ps.things.CanUserAccessGroup(ctx, domain.UserAccessReq{Token: token, ID: script.GroupID, Action: domain.GroupViewer}); err != nil {
		return ScriptRunsPage{}, err
	}

	return ps.scripts.RetrieveRunsByScript(ctx, scriptID, pm)
}

func (ps *pyscriptsService) RemoveRuns(ctx context.Context, token string, ids ...string) error {
	groupIDs, err := ps.scripts.RetrieveGroupIDsByRuns(ctx, ids...)
	if err != nil {
		return err
	}

	if err := ps.canEditGroups(ctx, token, groupIDs); err != nil {
		return err
	}

	return ps.scripts.RemoveRuns(ctx, ids...)
}

func (ps *pyscriptsService) LoadAndScheduleTasks(ctx context.Context) error {
	scripts, err := ps.scripts.RetrieveScheduledScripts(ctx)
	if err != nil {
		return err
	}

	for _, s := range scripts {
		ps.restoreTask(s)
	}

	go func() {
		<-ctx.Done()
		ps.scheduler.Stop()
	}()

	return nil
}

func (ps *pyscriptsService) restoreTask(s Script) {
	if s.Scheduler.Frequency == cron.OnceFreq {
		scheduledDateTime, err := cron.ParseTime(cron.DateTimeLayout, s.Scheduler.DateTime, s.Scheduler.TimeZone)
		if err != nil {
			ps.logger.Error(fmt.Sprintf("skipping script %s with invalid one-time schedule: %s", s.ID, err))
			return
		}

		if !scheduledDateTime.After(time.Now()) {
			ps.logger.Info(fmt.Sprintf("skipping past one-time script %s scheduled at %s", s.ID, scheduledDateTime))
			ps.clearScheduler(s.ID, s.Scheduler)
			return
		}
	}

	if err := ps.scheduleTask(s); err != nil {
		ps.logger.Error(fmt.Sprintf("skipping script %s that could not be scheduled: %s", s.ID, err))
	}
}

func (ps *pyscriptsService) scheduleTask(s Script) error {
	switch s.Scheduler.Frequency {
	case "":
		return nil
	case cron.OnceFreq:
		return ps.scheduler.ScheduleOneTimeTask(ps.createTask(s.ID, s.GroupID, s.Scheduler), s.Scheduler, s.ID)
	default:
		return ps.scheduler.ScheduleRepeatingTask(ps.createTask(s.ID, s.GroupID, s.Scheduler), s.Scheduler, s.ID)
	}
}

func (ps *pyscriptsService) unscheduleTask(id string) {
	ps.scheduler.RemoveCronEntry(id)
	ps.scheduler.RemoveTimer(id)
}

func (ps *pyscriptsService) createTask(id, groupID string, scheduler cron.Scheduler) func() {
	return func() {
		ctx := context.Background()

		done, ok := ps.workerLimiter.allow(groupID, "")
		if !ok {
			ps.logger.Warn(fmt.Sprintf("skipped scheduled run of script %s because its group is busy", id))
			if scheduler.Frequency == cron.OnceFreq {
				ps.clearScheduler(id, scheduler)
			}
			return
		}

		script, ok := ps.scheduledScript(ctx, id, scheduler)
		if !ok {
			done()
			return
		}

		if scheduler.Frequency == cron.OnceFreq {
			defer ps.clearScheduler(id, scheduler)
		}

		run, err := ps.run(ctx, script, Input{}, done)
		if err != nil {
			ps.logger.Error(fmt.Sprintf("failed to run scheduled script %s: %s", id, err))
			return
		}

		ps.logger.Info(fmt.Sprintf("scheduled run %s of script %s finished with status %s", run.ID, id, run.Status))
	}
}

func (ps *pyscriptsService) scheduledScript(ctx context.Context, id string, scheduler cron.Scheduler) (Script, bool) {
	script, err := ps.scripts.RetrieveScriptByID(ctx, id)
	if errors.Contains(err, dbutil.ErrNotFound) {
		ps.unscheduleTask(id)
		ps.logger.Info(fmt.Sprintf("unscheduled removed script %s", id))
		return Script{}, false
	}
	if err != nil {
		ps.logger.Error(fmt.Sprintf("failed to retrieve scheduled script %s: %s", id, err))
		return Script{}, false
	}

	if !reflect.DeepEqual(script.Scheduler, scheduler) {
		ps.unscheduleTask(id)
		ps.restoreTask(script)
		return Script{}, false
	}

	return script, true
}

func (ps *pyscriptsService) clearScheduler(id string, scheduler cron.Scheduler) {
	if err := ps.scripts.ClearScheduler(context.Background(), id, scheduler); err != nil {
		ps.logger.Error(fmt.Sprintf("failed to clear one-time schedule of script %s: %s", id, err))
	}
}

func (ps *pyscriptsService) canEditGroups(ctx context.Context, token string, groupIDs []string) error {
	for _, groupID := range groupIDs {
		if err := ps.things.CanUserAccessGroup(ctx, domain.UserAccessReq{Token: token, ID: groupID, Action: domain.GroupEditor}); err != nil {
			return err
		}
	}

	return nil
}

// validateSource enforces the size cap and rejects source that does not compile.
// Both are enforced here rather than only at the transport layer, so every
// caller is bound by them.
func (ps *pyscriptsService) validateSource(ctx context.Context, source string) error {
	if len(source) > ps.maxScriptSize {
		return ErrScriptSize
	}

	msg, err := ps.runner.Validate(ctx, source)
	if err != nil {
		return err
	}

	if msg != "" {
		return errors.Wrap(ErrScriptSyntax, errors.New(msg))
	}

	return nil
}

// Checksum returns the hex-encoded SHA-256 of a script source.
func Checksum(source string) string {
	sum := sha256.Sum256([]byte(source))
	return hex.EncodeToString(sum[:])
}

func toRun(id string, script Script, res Result) ScriptRun {
	run := ScriptRun{
		ID:             id,
		ScriptID:       script.ID,
		ScriptChecksum: script.Checksum,
		Value:          res.Value,
		Logs:           res.Logs,
		StartedAt:      res.StartedAt,
		FinishedAt:     res.FinishedAt,
		Status:         ScriptRunStatusSuccess,
		Error:          res.Error,
	}

	if res.Error != "" {
		run.Status = ScriptRunStatusFail
	}

	return run
}
