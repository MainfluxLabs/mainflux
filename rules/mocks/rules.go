// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package mocks

import (
	"context"
	"slices"
	"sync"

	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"github.com/MainfluxLabs/mainflux/rules"
)

var _ rules.Repository = (*ruleRepositoryMock)(nil)

type ruleRepositoryMock struct {
	mu              sync.Mutex
	rules           map[string]rules.Rule
	ruleAssignments map[string][]string // thingID -> []ruleID
	scripts         map[string]rules.LuaScript
	scriptRuns      map[string]rules.ScriptRun
	runs            map[string]rules.RuleRun
}

// NewRuleRepository creates in-memory rule repository used for testing.
func NewRuleRepository() rules.Repository {
	return &ruleRepositoryMock{
		rules:           make(map[string]rules.Rule),
		ruleAssignments: make(map[string][]string),
		scripts:         make(map[string]rules.LuaScript),
		scriptRuns:      make(map[string]rules.ScriptRun),
		runs:            make(map[string]rules.RuleRun),
	}
}

func (rrm *ruleRepositoryMock) Save(_ context.Context, rs ...rules.Rule) ([]rules.Rule, error) {
	rrm.mu.Lock()
	defer rrm.mu.Unlock()

	for _, r := range rs {
		rrm.rules[r.ID] = r

		for _, thingID := range r.Input.ThingIDs {
			rrm.ruleAssignments[thingID] = append(rrm.ruleAssignments[thingID], r.ID)
		}
	}

	return rs, nil
}

func (rrm *ruleRepositoryMock) RetrieveByID(_ context.Context, id string) (rules.Rule, error) {
	rrm.mu.Lock()
	defer rrm.mu.Unlock()

	r, ok := rrm.rules[id]
	if !ok {
		return rules.Rule{}, dbutil.ErrNotFound
	}

	r.Input.ThingIDs = rrm.thingIDsByRule(id)

	return r, nil
}

func (rrm *ruleRepositoryMock) thingIDsByRule(ruleID string) []string {
	var thingIDs []string
	for thingID, ruleIDs := range rrm.ruleAssignments {
		if slices.Contains(ruleIDs, ruleID) {
			thingIDs = append(thingIDs, thingID)
		}
	}
	return thingIDs
}

func (rrm *ruleRepositoryMock) RetrieveByThing(_ context.Context, thingID string, pm rules.PageMetadata) (rules.RulesPage, error) {
	rrm.mu.Lock()
	defer rrm.mu.Unlock()

	ruleIDs := rrm.ruleAssignments[thingID]

	var all, items []rules.Rule
	first := uint64(pm.Offset) + 1
	last := first + pm.Limit

	for _, ruleID := range ruleIDs {
		r, ok := rrm.rules[ruleID]
		if !ok {
			continue
		}
		if pm.InputType != "" && r.Input.Type != pm.InputType {
			continue
		}
		r.Input.ThingIDs = rrm.thingIDsByRule(ruleID)
		all = append(all, r)
		id := uuid.ParseID(r.ID)
		if pm.Limit == 0 || (id >= first && id < last) {
			items = append(items, r)
		}
	}

	return rules.RulesPage{
		Total: uint64(len(all)),
		Rules: items,
	}, nil
}

func (rrm *ruleRepositoryMock) RetrieveByThingAndInputType(_ context.Context, thingID, inputType string) ([]rules.Rule, error) {
	rrm.mu.Lock()
	defer rrm.mu.Unlock()

	var items []rules.Rule
	for _, ruleID := range rrm.ruleAssignments[thingID] {
		r, ok := rrm.rules[ruleID]
		if !ok {
			continue
		}
		if r.Input.Type != inputType {
			continue
		}
		items = append(items, r)
	}

	return items, nil
}

func (rrm *ruleRepositoryMock) RetrieveByGroup(_ context.Context, groupID string, pm rules.PageMetadata) (rules.RulesPage, error) {
	rrm.mu.Lock()
	defer rrm.mu.Unlock()

	var all, items []rules.Rule
	first := uint64(pm.Offset) + 1
	last := first + pm.Limit

	for _, r := range rrm.rules {
		if r.GroupID == groupID && (pm.InputType == "" || r.Input.Type == pm.InputType) {
			r.Input.ThingIDs = rrm.thingIDsByRule(r.ID)
			all = append(all, r)
			id := uuid.ParseID(r.ID)
			if pm.Limit == 0 || (id >= first && id < last) {
				items = append(items, r)
			}
		}
	}

	return rules.RulesPage{
		Total: uint64(len(all)),
		Rules: items,
	}, nil
}

func (rrm *ruleRepositoryMock) Update(_ context.Context, r rules.Rule) error {
	rrm.mu.Lock()
	defer rrm.mu.Unlock()

	if _, ok := rrm.rules[r.ID]; !ok {
		return dbutil.ErrNotFound
	}

	rrm.rules[r.ID] = r

	return nil
}

func (rrm *ruleRepositoryMock) AssignThings(_ context.Context, ruleID string, thingIDs ...string) error {
	rrm.mu.Lock()
	defer rrm.mu.Unlock()

	if _, ok := rrm.rules[ruleID]; !ok {
		return dbutil.ErrNotFound
	}

	for _, thingID := range thingIDs {
		if slices.Contains(rrm.ruleAssignments[thingID], ruleID) {
			return dbutil.ErrConflict
		}
		rrm.ruleAssignments[thingID] = append(rrm.ruleAssignments[thingID], ruleID)
	}

	return nil
}

func (rrm *ruleRepositoryMock) UnassignThings(_ context.Context, ruleID string, thingIDs ...string) ([]string, error) {
	rrm.mu.Lock()
	defer rrm.mu.Unlock()

	var unassigned []string
	for _, thingID := range thingIDs {
		if !slices.Contains(rrm.ruleAssignments[thingID], ruleID) {
			continue
		}

		var filtered []string
		for _, id := range rrm.ruleAssignments[thingID] {
			if id != ruleID {
				filtered = append(filtered, id)
			}
		}
		rrm.ruleAssignments[thingID] = filtered
		unassigned = append(unassigned, thingID)
	}

	return unassigned, nil
}

func (rrm *ruleRepositoryMock) Remove(_ context.Context, ids ...string) ([]rules.Rule, error) {
	rrm.mu.Lock()
	defer rrm.mu.Unlock()

	var removed []rules.Rule
	for _, id := range ids {
		r, ok := rrm.rules[id]
		if !ok {
			continue
		}
		delete(rrm.rules, id)
		rrm.unassignThingsFromRule(id)
		removed = append(removed, r)
	}

	return removed, nil
}

func (rrm *ruleRepositoryMock) RemoveByGroup(_ context.Context, groupID string) error {
	rrm.mu.Lock()
	defer rrm.mu.Unlock()

	for id, r := range rrm.rules {
		if r.GroupID == groupID {
			delete(rrm.rules, id)
			rrm.unassignThingsFromRule(id)
		}
	}

	return nil
}

func (rrm *ruleRepositoryMock) UnassignRulesFromThing(_ context.Context, thingID string) error {
	rrm.mu.Lock()
	defer rrm.mu.Unlock()

	delete(rrm.ruleAssignments, thingID)

	return nil
}

func (rrm *ruleRepositoryMock) unassignThingsFromRule(ruleID string) {
	for thingID, ruleIDs := range rrm.ruleAssignments {
		var filtered []string
		for _, id := range ruleIDs {
			if id != ruleID {
				filtered = append(filtered, id)
			}
		}
		rrm.ruleAssignments[thingID] = filtered
	}
}
