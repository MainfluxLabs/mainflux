// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package events

import (
	"context"

	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/events"
	"github.com/MainfluxLabs/mainflux/rules"
)

type eventStore struct {
	rules.Service
	things domain.ThingsClient
	pub    events.Publisher
}

// NewEventStoreMiddleware returns a rules service that publishes an event
// for every successful state-changing operation.
func NewEventStoreMiddleware(svc rules.Service, things domain.ThingsClient, pub events.Publisher) rules.Service {
	return eventStore{
		Service: svc,
		things:  things,
		pub:     pub,
	}
}

func (es eventStore) CreateRules(ctx context.Context, token, groupID string, rls ...rules.Rule) ([]rules.Rule, error) {
	created, err := es.Service.CreateRules(ctx, token, groupID, rls...)
	if err != nil {
		return created, err
	}

	orgID := es.orgIDsByGroups(ctx, groupID)[groupID]
	for _, rule := range created {
		es.pub.Publish(ctx, events.Event{
			Action: events.RuleCreated{
				ID:          rule.ID,
				Name:        rule.Name,
				Description: rule.Description,
				ThingIDs:    rule.Input.ThingIDs,
			},
			GroupID: rule.GroupID,
			OrgID:   orgID,
		})
	}

	return created, nil
}

func (es eventStore) UpdateRule(ctx context.Context, token string, rule rules.Rule) error {
	// The lookup error is ignored so that the update returns its own error.
	existing, _ := es.Service.ViewRule(ctx, token, rule.ID)

	if err := es.Service.UpdateRule(ctx, token, rule); err != nil {
		return err
	}

	es.pub.Publish(ctx, events.Event{
		Action: events.RuleUpdated{
			ID:          rule.ID,
			Name:        rule.Name,
			Description: rule.Description,
		},
		GroupID: existing.GroupID,
		OrgID:   es.orgIDsByGroups(ctx, existing.GroupID)[existing.GroupID],
	})

	return nil
}

func (es eventStore) AssignThings(ctx context.Context, token, ruleID string, thingIDs ...string) error {
	// The lookup error is ignored so that the assignment returns its own error.
	rule, _ := es.Service.ViewRule(ctx, token, ruleID)

	if err := es.Service.AssignThings(ctx, token, ruleID, thingIDs...); err != nil {
		return err
	}

	es.pub.Publish(ctx, events.Event{
		Action: events.RuleThingsAssigned{
			ID:       ruleID,
			ThingIDs: thingIDs,
		},
		GroupID: rule.GroupID,
		OrgID:   es.orgIDsByGroups(ctx, rule.GroupID)[rule.GroupID],
	})

	return nil
}

func (es eventStore) UnassignThings(ctx context.Context, token, ruleID string, thingIDs ...string) ([]string, error) {
	// The lookup error is ignored so that the unassignment returns its own error.
	rule, _ := es.Service.ViewRule(ctx, token, ruleID)

	unassigned, err := es.Service.UnassignThings(ctx, token, ruleID, thingIDs...)
	if err != nil {
		return unassigned, err
	}

	if len(unassigned) == 0 {
		return unassigned, nil
	}

	es.pub.Publish(ctx, events.Event{
		Action: events.RuleThingsUnassigned{
			ID:       ruleID,
			ThingIDs: unassigned,
		},
		GroupID: rule.GroupID,
		OrgID:   es.orgIDsByGroups(ctx, rule.GroupID)[rule.GroupID],
	})

	return unassigned, nil
}

func (es eventStore) RemoveRules(ctx context.Context, token string, ids ...string) ([]rules.Rule, error) {
	removed, err := es.Service.RemoveRules(ctx, token, ids...)
	if err != nil {
		return removed, err
	}

	groupIDs := make([]string, 0, len(removed))
	for _, rule := range removed {
		groupIDs = append(groupIDs, rule.GroupID)
	}

	orgIDs := es.orgIDsByGroups(ctx, groupIDs...)
	for _, rule := range removed {
		es.pub.Publish(ctx, events.Event{
			Action:  events.RuleRemoved{ID: rule.ID},
			GroupID: rule.GroupID,
			OrgID:   orgIDs[rule.GroupID],
		})
	}

	return removed, nil
}

func (es eventStore) CreateScripts(ctx context.Context, token, groupID string, scripts ...rules.LuaScript) ([]rules.LuaScript, error) {
	created, err := es.Service.CreateScripts(ctx, token, groupID, scripts...)
	if err != nil {
		return created, err
	}

	orgID := es.orgIDsByGroups(ctx, groupID)[groupID]
	for _, script := range created {
		es.pub.Publish(ctx, events.Event{
			Action: events.ScriptCreated{
				ID:          script.ID,
				Name:        script.Name,
				Description: script.Description,
			},
			GroupID: script.GroupID,
			OrgID:   orgID,
		})
	}

	return created, nil
}

func (es eventStore) UpdateScript(ctx context.Context, token string, script rules.LuaScript) error {
	// The lookup error is ignored so that the update returns its own error.
	existing, _ := es.Service.ViewScript(ctx, token, script.ID)

	if err := es.Service.UpdateScript(ctx, token, script); err != nil {
		return err
	}

	es.pub.Publish(ctx, events.Event{
		Action: events.ScriptUpdated{
			ID:          script.ID,
			Name:        script.Name,
			Description: script.Description,
		},
		GroupID: existing.GroupID,
		OrgID:   es.orgIDsByGroups(ctx, existing.GroupID)[existing.GroupID],
	})

	return nil
}

func (es eventStore) RemoveScripts(ctx context.Context, token string, ids ...string) ([]rules.LuaScript, error) {
	removed, err := es.Service.RemoveScripts(ctx, token, ids...)
	if err != nil {
		return removed, err
	}

	groupIDs := make([]string, 0, len(removed))
	for _, script := range removed {
		groupIDs = append(groupIDs, script.GroupID)
	}

	orgIDs := es.orgIDsByGroups(ctx, groupIDs...)
	for _, script := range removed {
		es.pub.Publish(ctx, events.Event{
			Action:  events.ScriptRemoved{ID: script.ID},
			GroupID: script.GroupID,
			OrgID:   orgIDs[script.GroupID],
		})
	}

	return removed, nil
}

func (es eventStore) RemoveRuns(ctx context.Context, token string, ids ...string) ([]rules.RuleRun, error) {
	removed, err := es.Service.RemoveRuns(ctx, token, ids...)
	if err != nil {
		return removed, err
	}

	groupIDs := make([]string, 0, len(removed))
	for _, run := range removed {
		groupIDs = append(groupIDs, run.GroupID)
	}

	orgIDs := es.orgIDsByGroups(ctx, groupIDs...)
	for _, run := range removed {
		es.pub.Publish(ctx, events.Event{
			Action:  events.RuleRunRemoved{ID: run.ID},
			GroupID: run.GroupID,
			OrgID:   orgIDs[run.GroupID],
		})
	}

	return removed, nil
}

// orgIDsByGroups looks up the org of each distinct group once; a failed lookup only leaves the org out.
func (es eventStore) orgIDsByGroups(ctx context.Context, groupIDs ...string) map[string]string {
	orgIDs := make(map[string]string)
	for _, groupID := range groupIDs {
		if _, ok := orgIDs[groupID]; ok {
			continue
		}

		group, err := es.things.GetGroup(ctx, groupID)
		if err != nil {
			orgIDs[groupID] = ""
			continue
		}
		orgIDs[groupID] = group.OrgID
	}

	return orgIDs
}
