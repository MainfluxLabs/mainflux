// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/MainfluxLabs/mainflux/consumers"
	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/pkg/messaging"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
)

// PageMetadata contains page metadata that helps navigation.
type PageMetadata struct {
	Total     uint64    `json:"total,omitempty"`
	Offset    uint64    `json:"offset,omitempty"`
	Limit     uint64    `json:"limit,omitempty"`
	Order     string    `json:"order,omitempty"`
	Dir       string    `json:"dir,omitempty"`
	Name      string    `json:"name,omitempty"`
	InputType string    `json:"input_type,omitempty"`
	Status    string    `json:"status,omitempty"`
	From      time.Time `json:"from,omitempty"`
	To        time.Time `json:"to,omitempty"`
}

// Service specifies an API that must be fullfiled by the domain service
// implementation, and all of its decorators (e.g. logging & metrics).
// All methods that accept a token parameter use it to identify and authorize
// the user performing the operation.
type Service interface {
	ServiceScripts
	ServiceRules

	consumers.MessageConsumer
	consumers.AlarmConsumer
}

// ServiceScripts manages Lua scripts as a group-scoped resource. Scripts are not
// currently invoked anywhere; a follow-up wires them into rule conditions.
type ServiceScripts interface {
	// CreateScripts persists multiple Lua scripts.
	CreateScripts(ctx context.Context, token, groupID string, scripts ...LuaScript) ([]LuaScript, error)

	// ListScriptsByGroup retrieves a list of scripts belonging to a specific Group.
	ListScriptsByGroup(ctx context.Context, token, groupID string, pm PageMetadata) (LuaScriptsPage, error)

	// ViewScript retrieves a specific Script by its ID.
	ViewScript(ctx context.Context, token, id string) (LuaScript, error)

	// UpdateScript updates the Script identified by the provided ID.
	UpdateScript(ctx context.Context, token string, script LuaScript) error

	// RemoveScripts removes the Scripts identified by the provided IDs and returns the removed ones.
	RemoveScripts(ctx context.Context, token string, ids ...string) ([]LuaScript, error)

	// RemoveScriptsByGroup removes all Scripts belonging to a specific Group.
	RemoveScriptsByGroup(ctx context.Context, groupID string) error
}

type ServiceRules interface {
	// CreateRules creates rules.
	CreateRules(ctx context.Context, token, groupID string, rules ...Rule) ([]Rule, error)

	// ListRulesByThing retrieves a paginated list of rules by thing.
	ListRulesByThing(ctx context.Context, token, thingID string, pm PageMetadata) (RulesPage, error)

	// ListRulesByGroup retrieves a paginated list of rules by group.
	ListRulesByGroup(ctx context.Context, token, groupID string, pm PageMetadata) (RulesPage, error)

	// ListThingIDsByRule retrieves a list of thing IDs attached to the given rule ID.
	ListThingIDsByRule(ctx context.Context, token, ruleID string) ([]string, error)

	// ViewRule retrieves a specific rule by its ID.
	ViewRule(ctx context.Context, token, id string) (Rule, error)

	// UpdateRule updates the rule identified by the provided ID.
	UpdateRule(ctx context.Context, token string, rule Rule) error

	// AssignThings assigns one or more things to a specific rule.
	AssignThings(ctx context.Context, token, ruleID string, thingIDs ...string) error

	// UnassignThings unassigns one or more things from a specific rule and returns the IDs of the unassigned ones.
	UnassignThings(ctx context.Context, token, ruleID string, thingIDs ...string) ([]string, error)

	// RemoveRules removes the rules identified with the provided IDs and returns the removed ones.
	RemoveRules(ctx context.Context, token string, ids ...string) ([]Rule, error)

	// RemoveRulesByGroup removes the rules identified with the provided IDs.
	RemoveRulesByGroup(ctx context.Context, groupID string) error

	// UnassignRulesFromThing unassigns all rules from the given thing.
	UnassignRulesFromThing(ctx context.Context, thingID string) error

	// ListRunsByThing retrieves a list of Rule Runs associated with a specific Thing.
	ListRunsByThing(ctx context.Context, token, thingID string, pm PageMetadata) (RuleRunsPage, error)

	// ListRunsByRule retrieves a list of Rule Runs associated with a specific Rule.
	ListRunsByRule(ctx context.Context, token, ruleID string, pm PageMetadata) (RuleRunsPage, error)

	// RemoveRuns removes the Rule Runs identified by the provided IDs and returns the removed ones.
	RemoveRuns(ctx context.Context, token string, ids ...string) ([]RuleRun, error)

	// RemoveRunsByThing removes all Rule Runs associated with a specific Thing.
	RemoveRunsByThing(ctx context.Context, thingID string) error
}

const (
	// subjectAlarms represents subject used to publish messages that trigger an alarm.
	subjectAlarms = "alarms"
	// subjectSMTP represents subject used to publish messages that trigger an SMTP notification.
	subjectSMTP = "smtp"
	// subjectWebhooks represents subject used to publish messages that trigger webhook forwarding.
	subjectWebhooks = "webhooks"
)

// Publisher specifies the minimal publishing capability the rules service needs.
type Publisher interface {
	messaging.AlarmPublisher
	messaging.NotificationPublisher
	messaging.WebhookPublisher
}

type rulesService struct {
	rules       Repository
	scriptCache ScriptCache
	things      domain.ThingsClient
	pub         Publisher
	idProvider  uuid.IDProvider
	logger      logger.Logger
}

var _ Service = (*rulesService)(nil)

// New instantiates the rules service implementation.
func New(rules Repository, scriptCache ScriptCache, things domain.ThingsClient, pub Publisher, idp uuid.IDProvider, logger logger.Logger) Service {
	return &rulesService{
		rules:       rules,
		scriptCache: scriptCache,
		things:      things,
		pub:         pub,
		idProvider:  idp,
		logger:      logger,
	}
}

func (rs *rulesService) CreateRules(ctx context.Context, token, groupID string, rules ...Rule) ([]Rule, error) {
	err := rs.things.CanUserAccessGroup(ctx, domain.UserAccessReq{Token: token, ID: groupID, Action: domain.GroupEditor})
	if err != nil {
		return []Rule{}, err
	}

	var thingIDs []string
	for _, rule := range rules {
		thingIDs = append(thingIDs, rule.Input.ThingIDs...)
	}

	if len(thingIDs) > 0 {
		ar := domain.UserAccessThingsReq{
			Token:   token,
			IDs:     thingIDs,
			GroupID: groupID,
			Action:  domain.GroupEditor,
		}
		if err := rs.things.CanUserAccessThings(ctx, ar); err != nil {
			return []Rule{}, err
		}
	}

	for i := range rules {
		rules[i].GroupID = groupID

		if err := rs.authorizeScripts(ctx, groupID, rules[i].Conditions); err != nil {
			return []Rule{}, err
		}

		id, err := rs.idProvider.ID()
		if err != nil {
			return []Rule{}, err
		}
		rules[i].ID = id
	}

	return rs.rules.Save(ctx, rules...)
}

// authorizeScripts checks that every script condition references a script that
// exists and belongs to groupID (the rule's group).
func (rs *rulesService) authorizeScripts(ctx context.Context, groupID string, conditions []Condition) error {
	for _, c := range conditions {
		if c.Type != domain.ConditionTypeScript {
			continue
		}

		script, err := rs.rules.RetrieveScriptByID(ctx, c.ScriptID)
		if err != nil {
			return err
		}

		if script.GroupID != groupID {
			return errors.ErrAuthorization
		}
	}

	return nil
}

func (rs *rulesService) ListRulesByThing(ctx context.Context, token, thingID string, pm PageMetadata) (RulesPage, error) {
	err := rs.things.CanUserAccessThing(ctx, domain.UserAccessReq{Token: token, ID: thingID, Action: domain.GroupViewer})
	if err != nil {
		return RulesPage{}, err
	}

	rules, err := rs.rules.RetrieveByThing(ctx, thingID, pm)
	if err != nil {
		return RulesPage{}, err
	}

	return rules, nil
}

func (rs *rulesService) ListRulesByGroup(ctx context.Context, token, groupID string, pm PageMetadata) (RulesPage, error) {
	err := rs.things.CanUserAccessGroup(ctx, domain.UserAccessReq{Token: token, ID: groupID, Action: domain.GroupViewer})
	if err != nil {
		return RulesPage{}, err
	}

	rules, err := rs.rules.RetrieveByGroup(ctx, groupID, pm)
	if err != nil {
		return RulesPage{}, err
	}

	return rules, nil
}

func (rs *rulesService) ListThingIDsByRule(ctx context.Context, token, ruleID string) ([]string, error) {
	rule, err := rs.rules.RetrieveByID(ctx, ruleID)
	if err != nil {
		return []string{}, err
	}

	if err := rs.things.CanUserAccessGroup(ctx, domain.UserAccessReq{Token: token, ID: rule.GroupID, Action: domain.GroupViewer}); err != nil {
		return []string{}, err
	}

	return rule.Input.ThingIDs, nil
}

func (rs *rulesService) ViewRule(ctx context.Context, token, id string) (Rule, error) {
	rule, err := rs.rules.RetrieveByID(ctx, id)
	if err != nil {
		return Rule{}, err
	}

	if err := rs.things.CanUserAccessGroup(ctx, domain.UserAccessReq{Token: token, ID: rule.GroupID, Action: domain.GroupViewer}); err != nil {
		return Rule{}, err
	}

	return rule, nil
}

func (rs *rulesService) UpdateRule(ctx context.Context, token string, rule Rule) error {
	r, err := rs.rules.RetrieveByID(ctx, rule.ID)
	if err != nil {
		return err
	}

	if err := rs.things.CanUserAccessGroup(ctx, domain.UserAccessReq{Token: token, ID: r.GroupID, Action: domain.GroupEditor}); err != nil {
		return err
	}

	if err := rs.authorizeScripts(ctx, r.GroupID, rule.Conditions); err != nil {
		return err
	}

	return rs.rules.Update(ctx, rule)
}

func (rs *rulesService) AssignThings(ctx context.Context, token, ruleID string, thingIDs ...string) error {
	rule, err := rs.rules.RetrieveByID(ctx, ruleID)
	if err != nil {
		return err
	}

	ar := domain.UserAccessThingsReq{
		Token:   token,
		IDs:     thingIDs,
		GroupID: rule.GroupID,
		Action:  domain.GroupEditor,
	}
	if err := rs.things.CanUserAccessThings(ctx, ar); err != nil {
		return err
	}

	return rs.rules.AssignThings(ctx, ruleID, thingIDs...)
}

func (rs *rulesService) UnassignThings(ctx context.Context, token, ruleID string, thingIDs ...string) ([]string, error) {
	rule, err := rs.rules.RetrieveByID(ctx, ruleID)
	if err != nil {
		return nil, err
	}

	if err := rs.things.CanUserAccessGroup(ctx, domain.UserAccessReq{Token: token, ID: rule.GroupID, Action: domain.GroupEditor}); err != nil {
		return nil, err
	}

	return rs.rules.UnassignThings(ctx, ruleID, thingIDs...)
}

func (rs *rulesService) RemoveRules(ctx context.Context, token string, ids ...string) ([]Rule, error) {
	for _, id := range ids {
		rule, err := rs.rules.RetrieveByID(ctx, id)
		if err != nil {
			return nil, err
		}

		if err := rs.things.CanUserAccessGroup(ctx, domain.UserAccessReq{Token: token, ID: rule.GroupID, Action: domain.GroupEditor}); err != nil {
			return nil, err
		}
	}

	return rs.rules.Remove(ctx, ids...)
}

func (rs *rulesService) RemoveRulesByGroup(ctx context.Context, groupID string) error {
	return rs.rules.RemoveByGroup(ctx, groupID)
}

func (rs *rulesService) UnassignRulesFromThing(ctx context.Context, thingID string) error {
	return rs.rules.UnassignRulesFromThing(ctx, thingID)
}

func (rs *rulesService) CreateScripts(ctx context.Context, token, groupID string, scripts ...LuaScript) ([]LuaScript, error) {
	err := rs.things.CanUserAccessGroup(ctx, domain.UserAccessReq{Token: token, ID: groupID, Action: domain.GroupEditor})
	if err != nil {
		return []LuaScript{}, err
	}

	for i := range scripts {
		scripts[i].GroupID = groupID

		id, err := rs.idProvider.ID()
		if err != nil {
			return []LuaScript{}, err
		}
		scripts[i].ID = id
	}

	return rs.rules.SaveScripts(ctx, scripts...)
}

func (rs *rulesService) ListScriptsByGroup(ctx context.Context, token, groupID string, pm PageMetadata) (LuaScriptsPage, error) {
	err := rs.things.CanUserAccessGroup(ctx, domain.UserAccessReq{Token: token, ID: groupID, Action: domain.GroupViewer})
	if err != nil {
		return LuaScriptsPage{}, err
	}

	return rs.rules.RetrieveScriptsByGroup(ctx, groupID, pm)
}

func (rs *rulesService) ViewScript(ctx context.Context, token, id string) (LuaScript, error) {
	script, err := rs.rules.RetrieveScriptByID(ctx, id)
	if err != nil {
		return LuaScript{}, err
	}

	if err := rs.things.CanUserAccessGroup(ctx, domain.UserAccessReq{Token: token, ID: script.GroupID, Action: domain.GroupViewer}); err != nil {
		return LuaScript{}, err
	}

	return script, nil
}

func (rs *rulesService) UpdateScript(ctx context.Context, token string, script LuaScript) error {
	existingScript, err := rs.rules.RetrieveScriptByID(ctx, script.ID)
	if err != nil {
		return err
	}

	if err := rs.things.CanUserAccessGroup(ctx, domain.UserAccessReq{Token: token, ID: existingScript.GroupID, Action: domain.GroupEditor}); err != nil {
		return err
	}

	if err := rs.rules.UpdateScript(ctx, script); err != nil {
		return err
	}

	return rs.scriptCache.Remove(ctx, script.ID)
}

func (rs *rulesService) RemoveScripts(ctx context.Context, token string, ids ...string) ([]LuaScript, error) {
	for _, id := range ids {
		script, err := rs.rules.RetrieveScriptByID(ctx, id)
		if err != nil {
			return nil, err
		}

		if err := rs.things.CanUserAccessGroup(ctx, domain.UserAccessReq{Token: token, ID: script.GroupID, Action: domain.GroupEditor}); err != nil {
			return nil, err
		}
	}

	removed, err := rs.rules.RemoveScripts(ctx, ids...)
	if err != nil {
		return nil, err
	}

	removedIDs := make([]string, len(removed))
	for i, s := range removed {
		removedIDs[i] = s.ID
	}

	if err := rs.scriptCache.Remove(ctx, removedIDs...); err != nil {
		return nil, err
	}

	return removed, nil
}

func (rs *rulesService) RemoveScriptsByGroup(ctx context.Context, groupID string) error {
	ids, err := rs.rules.RemoveScriptsByGroup(ctx, groupID)
	if err != nil {
		return err
	}

	return rs.scriptCache.Remove(ctx, ids...)
}

func (rs *rulesService) ListRunsByThing(ctx context.Context, token, thingID string, pm PageMetadata) (RuleRunsPage, error) {
	if err := rs.things.CanUserAccessThing(ctx, domain.UserAccessReq{Token: token, ID: thingID, Action: domain.GroupViewer}); err != nil {
		return RuleRunsPage{}, err
	}

	return rs.rules.RetrieveRunsByThing(ctx, thingID, pm)
}

func (rs *rulesService) ListRunsByRule(ctx context.Context, token, ruleID string, pm PageMetadata) (RuleRunsPage, error) {
	rule, err := rs.rules.RetrieveByID(ctx, ruleID)
	if err != nil {
		return RuleRunsPage{}, err
	}

	if err := rs.things.CanUserAccessGroup(ctx, domain.UserAccessReq{Token: token, ID: rule.GroupID, Action: domain.GroupViewer}); err != nil {
		return RuleRunsPage{}, err
	}

	return rs.rules.RetrieveRunsByRule(ctx, ruleID, pm)
}

func (rs *rulesService) RemoveRuns(ctx context.Context, token string, ids ...string) ([]RuleRun, error) {
	runs, err := rs.rules.RetrieveRunsByIDs(ctx, ids...)
	if err != nil {
		return nil, err
	}

	thingIDs := make([]string, 0, len(runs))
	for _, run := range runs {
		thingIDs = append(thingIDs, run.ThingID)
	}

	if err := rs.things.CanUserAccessThings(ctx, domain.UserAccessThingsReq{Token: token, IDs: thingIDs, Action: domain.GroupEditor}); err != nil {
		return nil, err
	}

	return rs.rules.RemoveRuns(ctx, ids...)
}

func (rs *rulesService) RemoveRunsByThing(ctx context.Context, thingID string) error {
	return rs.rules.RemoveRunsByThing(ctx, thingID)
}

func (rs *rulesService) ConsumeMessage(_ string, msg protomfx.Message) error {
	ctx := context.Background()

	body, err := messaging.ToPayload(msg)
	if err != nil {
		return err
	}

	var payload any
	if err := json.Unmarshal(body, &payload); err != nil {
		return err
	}

	rls, err := rs.rules.RetrieveByThingAndInputType(ctx, msg.ThingId, InputTypeMessage)
	if err != nil {
		return err
	}

	var crossingRuleIDs []string
	for _, rule := range rls {
		if sub := rule.Input.Config.Subtopic(); sub != "" && sub != msg.Subtopic {
			continue
		}

		if rule.hasCrossingCondition() {
			crossingRuleIDs = append(crossingRuleIDs, rule.ID)
		}

		startedAt := time.Now()
		details, fired, err := rs.runRule(ctx, &msg, body, payload, rule)
		if err != nil {
			rs.logger.Error(fmt.Sprintf("processing rule with id %s failed with error: %v", rule.ID, err))
		}
		if fired || details.failed() {
			rs.saveRun(ctx, rule.ID, msg.ThingId, startedAt, details)
		}
	}

	location := latestLocation(msg.Records)
	if location == nil || len(crossingRuleIDs) == 0 {
		return nil
	}

	return rs.rules.UpdateLastLocation(ctx, msg.ThingId, *location, crossingRuleIDs...)
}

func (rs *rulesService) ConsumeAlarm(_ string, alarm protomfx.Alarm) error {
	ctx := context.Background()

	rls, err := rs.rules.RetrieveByThingAndInputType(ctx, alarm.ThingId, InputTypeAlarm)
	if err != nil {
		return err
	}

	body := map[string]any{
		"input_type": InputTypeAlarm,
		"level":      alarm.Level,
		"rule_id":    alarm.RuleId,
	}
	if len(alarm.RuleInfo) > 0 {
		body["rule_info"] = json.RawMessage(alarm.RuleInfo)
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}

	msg := protomfx.Message{
		ThingId:  alarm.ThingId,
		Subtopic: alarm.Subtopic,
		Protocol: alarm.Protocol,
		Created:  alarm.Created,
	}

	for _, rule := range rls {
		if sub := rule.Input.Config.Subtopic(); sub != "" && sub != alarm.Subtopic {
			continue
		}

		startedAt := time.Now()
		conditions, triggered, err := evaluateAlarmPayload(body, rule.Conditions, rule.Operator, messaging.JSONContentType)
		details := RuleRunDetails{Conditions: conditions}
		if err != nil {
			rs.logger.Error(fmt.Sprintf("evaluating alarm rule with id %s failed with error: %v", rule.ID, err))
			// An error without a failed condition belongs to the payload.
			if !details.failed() {
				details.Error = err.Error()
			}
			rs.saveRun(ctx, rule.ID, alarm.ThingId, startedAt, details)
			continue
		}
		if !triggered {
			continue
		}

		for _, action := range rule.Actions {
			var err error
			switch action.Type {
			case ActionTypeSMTP, ActionTypeSMPP:
				subject := fmt.Sprintf("%s.%s", action.Type, action.ID)
				notification := protomfx.Notification{
					Source: &protomfx.Notification_Alarm{
						Alarm: &alarm,
					},
				}
				err = rs.pub.PublishNotification(subject, notification)
			case ActionTypeWebhook:
				webhook := protomfx.Webhook{
					ThingId: msg.ThingId,
					Payload: payload,
					Created: msg.Created,
				}
				err = rs.pub.PublishWebhook(subjectWebhooks, webhook)
			default:
				continue
			}

			result := RuleRunAction{Type: action.Type, ID: action.ID}
			if err != nil {
				rs.logger.Error(fmt.Sprintf("processing alarm rule with id %s failed with error: %v", rule.ID, err))
				result.Error = err.Error()
			}
			details.Actions = append(details.Actions, result)
		}

		rs.saveRun(ctx, rule.ID, alarm.ThingId, startedAt, details)
	}

	return nil
}

type Repository interface {
	RepositoryRules
	RepositoryScripts
	RepositoryRuns
}

type RepositoryScripts interface {
	// SaveScripts persists multiple Lua scripts.
	SaveScripts(ctx context.Context, scripts ...LuaScript) ([]LuaScript, error)

	// RetrieveScriptByID retrieves a single Lua script denoted by ID.
	RetrieveScriptByID(ctx context.Context, id string) (LuaScript, error)

	// RetrieveScriptsByGroup retrieves a list of Lua scripts belonging to a specific Group.
	RetrieveScriptsByGroup(ctx context.Context, groupID string, pm PageMetadata) (LuaScriptsPage, error)

	// UpdateScript updates the script denoted by script.ID.
	UpdateScript(ctx context.Context, script LuaScript) error

	// RemoveScripts removes Lua scripts with the provided ids and returns the removed ones.
	RemoveScripts(ctx context.Context, ids ...string) ([]LuaScript, error)

	// RemoveScriptsByGroup removes all Lua scripts belonging to a specific Group and returns the IDs of the removed ones.
	RemoveScriptsByGroup(ctx context.Context, groupID string) ([]string, error)
}

type RepositoryRules interface {
	// Save persists multiple rules. Rules are saved using a transaction.
	// If one rule fails then none will be saved.
	// Successful operation is indicated by a non-nil error response.
	Save(ctx context.Context, rules ...Rule) ([]Rule, error)

	// RetrieveByID retrieves a rule having the provided ID.
	RetrieveByID(ctx context.Context, id string) (Rule, error)

	// RetrieveByThing retrieves rules assigned to a certain thing,
	// identified by a given thing ID.
	RetrieveByThing(ctx context.Context, thingID string, pm PageMetadata) (RulesPage, error)

	// RetrieveByThingAndInputType retrieves all rules of the given input type assigned to
	// the given thing, with the last location of the thing for each rule.
	RetrieveByThingAndInputType(ctx context.Context, thingID, inputType string) ([]Rule, error)

	// RetrieveByGroup retrieves rules related to a certain group,
	// identified by a given group ID.
	RetrieveByGroup(ctx context.Context, groupID string, pm PageMetadata) (RulesPage, error)

	// Update performs an update to the existing rule. The last locations of the rule
	// are removed when its conditions or input change.
	// A non-nil error is returned to indicate operation failure.
	Update(ctx context.Context, r Rule) error

	// AssignThings assigns one or more things to a specific rule.
	AssignThings(ctx context.Context, ruleID string, thingIDs ...string) error

	// UnassignThings unassigns one or more things from a specific rule and returns the IDs of the unassigned ones.
	UnassignThings(ctx context.Context, ruleID string, thingIDs ...string) ([]string, error)

	// Remove removes rules having the provided IDs and returns the removed ones.
	Remove(ctx context.Context, ids ...string) ([]Rule, error)

	// RemoveByGroup removes rules related to a certain group,
	// identified by a given group ID.
	RemoveByGroup(ctx context.Context, groupID string) error

	// UnassignRulesFromThing unassigns all rules from the given thing.
	UnassignRulesFromThing(ctx context.Context, thingID string) error

	// UpdateLastLocation updates the last location of the given thing for each of the given rules.
	UpdateLastLocation(ctx context.Context, thingID string, location domain.Point, ruleIDs ...string) error
}

type RepositoryRuns interface {
	// SaveRuns persists multiple rule runs.
	SaveRuns(ctx context.Context, runs ...RuleRun) ([]RuleRun, error)

	// RetrieveRunsByIDs retrieves the rule runs identified by the provided IDs.
	RetrieveRunsByIDs(ctx context.Context, ids ...string) ([]RuleRun, error)

	// RetrieveRunsByThing retrieves a list of rule runs by Thing ID.
	RetrieveRunsByThing(ctx context.Context, thingID string, pm PageMetadata) (RuleRunsPage, error)

	// RetrieveRunsByRule retrieves a list of rule runs by Rule ID.
	RetrieveRunsByRule(ctx context.Context, ruleID string, pm PageMetadata) (RuleRunsPage, error)

	// RemoveRuns removes one or more rule runs by IDs and returns the removed ones.
	RemoveRuns(ctx context.Context, ids ...string) ([]RuleRun, error)

	// RemoveRunsByThing removes all rule runs associated with a specific Thing.
	RemoveRunsByThing(ctx context.Context, thingID string) error
}
