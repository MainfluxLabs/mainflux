// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package readers

import (
	"cmp"
	"context"
	"slices"
	"sync"

	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"golang.org/x/sync/errgroup"
)

// JSONSearchResult holds the outcome of one query of a JSON messages search.
type JSONSearchResult struct {
	Page JSONMessagesPage
	Err  error
}

// SenMLSearchResult holds the outcome of one query of a SenML messages search.
type SenMLSearchResult struct {
	Page SenMLMessagesPage
	Err  error
}

type Backup struct {
	JSONMessages  JSONMessagesPage
	SenMLMessages SenMLMessagesPage
}

// Service specifies an API that must be fullfiled by the domain service
// implementation, and all of its decorators (e.g. logging & metrics).
type Service interface {
	// ListJSONMessages retrieves the json messages with given filters.
	ListJSONMessages(ctx context.Context, token string, key domain.ThingKey, rpm JSONPageMetadata) (JSONMessagesPage, error)

	// ListSenMLMessages retrieves the senml messages with given filters.
	ListSenMLMessages(ctx context.Context, token string, key domain.ThingKey, rpm SenMLPageMetadata) (SenMLMessagesPage, error)

	// SearchJSONMessages retrieves the json messages of every query and checks access to each thing once.
	SearchJSONMessages(ctx context.Context, token string, rpms []JSONPageMetadata) []JSONSearchResult

	// SearchSenMLMessages retrieves the senml messages of every query and checks access to each thing once.
	SearchSenMLMessages(ctx context.Context, token string, rpms []SenMLPageMetadata) []SenMLSearchResult

	// ViewMessageStatsByGroup retrieves the message counts of group things.
	ViewMessageStatsByGroup(ctx context.Context, token, groupID string, q MessageStatsQuery) ([]MessageStat, error)

	// ViewMessageStatsByOrg retrieves the message counts of the things
	// in the org groups the user can access.
	ViewMessageStatsByOrg(ctx context.Context, token, orgID string, q MessageStatsQuery) ([]MessageStat, error)

	// ExportJSONMessages retrieves the json messages with given filters, intended for exporting.
	ExportJSONMessages(ctx context.Context, token string, rpm JSONPageMetadata) (JSONMessagesPage, error)

	// ExportSenMLMessages retrieves the senml messages with given filters, intended for exporting.
	ExportSenMLMessages(ctx context.Context, token string, rpm SenMLPageMetadata) (SenMLMessagesPage, error)

	// Backup backups all json and senml messages.
	Backup(ctx context.Context, token string) (Backup, error)

	// Restore restores json and senml messages.
	Restore(ctx context.Context, token string, backup Backup) error

	// DeleteJSONMessages deletes the json messages by thing ID within a time range.
	DeleteJSONMessages(ctx context.Context, token string, rpm JSONPageMetadata) error

	// DeleteSenMLMessages deletes the senml messages by thing ID within a time range.
	DeleteSenMLMessages(ctx context.Context, token string, rpm SenMLPageMetadata) error

	// DeleteAllJSONMessages deletes the senml messages within a time range, requires admin privileges.
	DeleteAllJSONMessages(ctx context.Context, token string, rpm JSONPageMetadata) error

	// DeleteAllSenMLMessages deletes the senml messages within a time range, requires admin privileges.
	DeleteAllSenMLMessages(ctx context.Context, token string, rpm SenMLPageMetadata) error

	// RemoveMessagesByThing removes all messages related to the specified thing, identified by the provided thing ID.
	RemoveMessagesByThing(ctx context.Context, thingID string) error
}

type readersService struct {
	authc  domain.AuthClient
	thingc domain.ThingsClient
	json   JSONMessageRepository
	senml  SenMLMessageRepository
}

func New(auth domain.AuthClient, things domain.ThingsClient, json JSONMessageRepository, senml SenMLMessageRepository) Service {
	return &readersService{
		authc:  auth,
		thingc: things,
		json:   json,
		senml:  senml,
	}
}

func (rs *readersService) ListJSONMessages(ctx context.Context, token string, key domain.ThingKey, rpm JSONPageMetadata) (JSONMessagesPage, error) {
	switch {
	case rpm.ThingID != "":
		err := rs.thingc.CanUserAccessThing(ctx, domain.UserAccessReq{Token: token, ID: rpm.ThingID, Action: domain.GroupViewer})
		if err != nil {
			return JSONMessagesPage{}, err
		}
	case key.Value != "":
		pc, err := rs.getPubConfigByKey(ctx, key)
		if err != nil {
			return JSONMessagesPage{}, err
		}
		rpm.ThingID = pc.ThingID
	default:
		if err := rs.canAccessPlatform(ctx, token); err != nil {
			return JSONMessagesPage{}, err
		}
	}

	return rs.json.Retrieve(ctx, rpm)
}

func (rs *readersService) ListSenMLMessages(ctx context.Context, token string, key domain.ThingKey, rpm SenMLPageMetadata) (SenMLMessagesPage, error) {
	switch {
	case rpm.ThingID != "":
		err := rs.thingc.CanUserAccessThing(ctx, domain.UserAccessReq{Token: token, ID: rpm.ThingID, Action: domain.GroupViewer})
		if err != nil {
			return SenMLMessagesPage{}, err
		}
	case key.Value != "":
		pc, err := rs.getPubConfigByKey(ctx, key)
		if err != nil {
			return SenMLMessagesPage{}, err
		}
		rpm.ThingID = pc.ThingID
	default:
		if err := rs.canAccessPlatform(ctx, token); err != nil {
			return SenMLMessagesPage{}, err
		}
	}

	return rs.senml.Retrieve(ctx, rpm)
}

func (rs *readersService) SearchJSONMessages(ctx context.Context, token string, rpms []JSONPageMetadata) []JSONSearchResult {
	thingIDs := make([]string, len(rpms))
	for i, rpm := range rpms {
		thingIDs[i] = rpm.ThingID
	}
	accessErrs := rs.canAccessThings(ctx, token, thingIDs)

	results := make([]JSONSearchResult, len(rpms))
	runConcurrently(len(rpms), func(i int) {
		if err := accessErrs[rpms[i].ThingID]; err != nil {
			results[i].Err = err
			return
		}
		results[i].Page, results[i].Err = rs.json.Retrieve(ctx, rpms[i])
	})

	return results
}

func (rs *readersService) SearchSenMLMessages(ctx context.Context, token string, rpms []SenMLPageMetadata) []SenMLSearchResult {
	thingIDs := make([]string, len(rpms))
	for i, rpm := range rpms {
		thingIDs[i] = rpm.ThingID
	}
	accessErrs := rs.canAccessThings(ctx, token, thingIDs)

	results := make([]SenMLSearchResult, len(rpms))
	runConcurrently(len(rpms), func(i int) {
		if err := accessErrs[rpms[i].ThingID]; err != nil {
			results[i].Err = err
			return
		}
		results[i].Page, results[i].Err = rs.senml.Retrieve(ctx, rpms[i])
	})

	return results
}

func (rs *readersService) ViewMessageStatsByGroup(ctx context.Context, token, groupID string, q MessageStatsQuery) ([]MessageStat, error) {
	ar := domain.UserAccessReq{Token: token, ID: groupID, Action: domain.GroupViewer}
	thingIDs, err := rs.thingc.GetThingIDsByGroup(ctx, ar)
	if err != nil {
		return nil, err
	}

	return rs.getMessageStats(ctx, thingIDs, q)
}

func (rs *readersService) ViewMessageStatsByOrg(ctx context.Context, token, orgID string, q MessageStatsQuery) ([]MessageStat, error) {
	ar := domain.OrgAccessReq{OrgID: orgID, Token: token}
	thingIDs, err := rs.thingc.GetThingIDsByOrg(ctx, ar)
	if err != nil {
		return nil, err
	}

	return rs.getMessageStats(ctx, thingIDs, q)
}

func (rs *readersService) getMessageStats(ctx context.Context, thingIDs []string, q MessageStatsQuery) ([]MessageStat, error) {
	if len(thingIDs) == 0 {
		return []MessageStat{}, nil
	}

	var senmlCounts, jsonCounts []MessageCount
	var g errgroup.Group

	g.Go(func() error {
		counts, err := rs.senml.RetrieveCounts(ctx, thingIDs, q)
		senmlCounts = counts
		return err
	})

	g.Go(func() error {
		counts, err := rs.json.RetrieveCounts(ctx, thingIDs, q)
		jsonCounts = counts
		return err
	})

	if err := g.Wait(); err != nil {
		return nil, err
	}

	return mergeMessageCounts(senmlCounts, jsonCounts), nil
}

type messageStatKey struct {
	time     int64
	protocol string
	thingID  string
}

// mergeMessageCounts joins the senml and json counts of each bucket, protocol and thing.
func mergeMessageCounts(senmlCounts, jsonCounts []MessageCount) []MessageStat {
	stats := make(map[messageStatKey]MessageStat, len(senmlCounts)+len(jsonCounts))
	for _, count := range senmlCounts {
		key := messageStatKey{
			time:     count.Time,
			protocol: count.Protocol,
			thingID:  count.ThingID,
		}
		stat := stats[key]
		stat.SenML = count.Count
		stats[key] = stat
	}
	for _, count := range jsonCounts {
		key := messageStatKey{
			time:     count.Time,
			protocol: count.Protocol,
			thingID:  count.ThingID,
		}
		stat := stats[key]
		stat.JSON = count.Count
		stats[key] = stat
	}

	merged := make([]MessageStat, 0, len(stats))
	for key, stat := range stats {
		stat.Time = key.time
		stat.Protocol = key.protocol
		stat.ThingID = key.thingID
		merged = append(merged, stat)
	}
	slices.SortFunc(merged, func(a, b MessageStat) int {
		return cmp.Or(
			cmp.Compare(a.Time, b.Time),
			cmp.Compare(a.ThingID, b.ThingID),
			cmp.Compare(a.Protocol, b.Protocol),
		)
	})

	return merged
}

func (rs *readersService) ExportJSONMessages(ctx context.Context, token string, rpm JSONPageMetadata) (JSONMessagesPage, error) {
	switch {
	case rpm.ThingID != "":
		err := rs.thingc.CanUserAccessThing(ctx, domain.UserAccessReq{Token: token, ID: rpm.ThingID, Action: domain.GroupViewer})
		if err != nil {
			return JSONMessagesPage{}, err
		}
	default:
		if err := rs.canAccessPlatform(ctx, token); err != nil {
			return JSONMessagesPage{}, err
		}
	}

	return rs.json.Backup(ctx, rpm)
}

func (rs *readersService) ExportSenMLMessages(ctx context.Context, token string, rpm SenMLPageMetadata) (SenMLMessagesPage, error) {
	switch {
	case rpm.ThingID != "":
		err := rs.thingc.CanUserAccessThing(ctx, domain.UserAccessReq{Token: token, ID: rpm.ThingID, Action: domain.GroupViewer})
		if err != nil {
			return SenMLMessagesPage{}, err
		}
	default:
		if err := rs.canAccessPlatform(ctx, token); err != nil {
			return SenMLMessagesPage{}, err
		}
	}

	return rs.senml.Backup(ctx, rpm)
}

func (rs *readersService) Backup(ctx context.Context, token string) (Backup, error) {
	if err := rs.canAccessPlatform(ctx, token); err != nil {
		return Backup{}, err
	}

	backupMeta := MessagesPageMetadata{
		Limit:  0,
		Offset: 0,
		Dir:    apiutil.AscDir,
	}

	json, err := rs.json.Backup(ctx, JSONPageMetadata{MessagesPageMetadata: backupMeta})
	if err != nil {
		return Backup{}, err
	}

	senml, err := rs.senml.Backup(ctx, SenMLPageMetadata{MessagesPageMetadata: backupMeta})
	if err != nil {
		return Backup{}, err
	}

	return Backup{
		JSONMessages:  json,
		SenMLMessages: senml,
	}, nil
}

func (rs *readersService) Restore(ctx context.Context, token string, backup Backup) error {
	if err := rs.canAccessPlatform(ctx, token); err != nil {
		return err
	}

	if err := rs.json.Restore(ctx, backup.JSONMessages.Messages...); err != nil {
		return err
	}

	if err := rs.senml.Restore(ctx, backup.SenMLMessages.Messages...); err != nil {
		return err
	}

	return nil
}

func (rs *readersService) DeleteJSONMessages(ctx context.Context, token string, rpm JSONPageMetadata) error {
	err := rs.thingc.CanUserAccessThing(ctx, domain.UserAccessReq{Token: token, ID: rpm.ThingID, Action: domain.GroupAdmin})
	if err != nil {
		return err
	}

	return rs.json.Remove(ctx, rpm)
}

func (rs *readersService) DeleteSenMLMessages(ctx context.Context, token string, rpm SenMLPageMetadata) error {
	err := rs.thingc.CanUserAccessThing(ctx, domain.UserAccessReq{Token: token, ID: rpm.ThingID, Action: domain.GroupAdmin})
	if err != nil {
		return err
	}

	return rs.senml.Remove(ctx, rpm)
}

func (rs *readersService) DeleteAllJSONMessages(ctx context.Context, token string, rpm JSONPageMetadata) error {
	if err := rs.canAccessPlatform(ctx, token); err != nil {
		return err
	}

	return rs.json.Remove(ctx, rpm)
}

func (rs *readersService) DeleteAllSenMLMessages(ctx context.Context, token string, rpm SenMLPageMetadata) error {
	if err := rs.canAccessPlatform(ctx, token); err != nil {
		return err
	}

	return rs.senml.Remove(ctx, rpm)
}

func (rs *readersService) RemoveMessagesByThing(ctx context.Context, thingID string) error {
	if err := rs.json.RemoveByThing(ctx, thingID); err != nil {
		return err
	}

	return rs.senml.RemoveByThing(ctx, thingID)
}

func (rs *readersService) canAccessPlatform(ctx context.Context, token string) error {
	if err := rs.authc.Authorize(ctx, domain.AuthzReq{Token: token, Subject: domain.PlatformSub}); err != nil {
		return err
	}

	return nil
}

// canAccessThings checks access to all distinct things at once.
// An empty thing ID requires platform access.
// A failed batch is checked per thing, so that each thing receives its own error.
func (rs *readersService) canAccessThings(ctx context.Context, token string, thingIDs []string) map[string]error {
	errsByID := make(map[string]error, len(thingIDs))
	var distinctIDs []string
	for _, id := range thingIDs {
		if _, ok := errsByID[id]; ok {
			continue
		}
		errsByID[id] = nil
		if id == "" {
			errsByID[id] = rs.canAccessPlatform(ctx, token)
			continue
		}
		distinctIDs = append(distinctIDs, id)
	}

	if len(distinctIDs) == 0 {
		return errsByID
	}

	ar := domain.UserAccessThingsReq{Token: token, IDs: distinctIDs, Action: domain.GroupViewer}
	if err := rs.thingc.CanUserAccessThings(ctx, ar); err == nil {
		return errsByID
	}

	errs := make([]error, len(distinctIDs))
	runConcurrently(len(distinctIDs), func(i int) {
		req := domain.UserAccessReq{Token: token, ID: distinctIDs[i], Action: domain.GroupViewer}
		errs[i] = rs.thingc.CanUserAccessThing(ctx, req)
	})
	for i, id := range distinctIDs {
		errsByID[id] = errs[i]
	}

	return errsByID
}

func runConcurrently(n int, fn func(i int)) {
	sem := make(chan struct{}, apiutil.ConcurrencyLimit)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			fn(i)
		}()
	}
	wg.Wait()
}

func (rs *readersService) getPubConfigByKey(ctx context.Context, key domain.ThingKey) (domain.PubConfigInfo, error) {
	return rs.thingc.GetPubConfigByKey(ctx, key)
}
