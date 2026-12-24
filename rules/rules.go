package rules

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/pkg/messaging"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
)

const (
	InputTypeMessage = "message"
	InputTypeAlarm   = "alarm"
)

type InputConfig map[string]any

func (c InputConfig) Subtopic() string {
	s, _ := c["subtopic"].(string)
	return s
}

type Input struct {
	Type     string      `json:"type"`
	ThingIDs []string    `json:"thing_ids"`
	Config   InputConfig `json:"config,omitempty"`
}

type Rule struct {
	ID          string
	GroupID     string
	Name        string
	Description string
	Input       Input
	Conditions  []Condition
	Operator    string
	Actions     []Action
	// LastLocation is set only by RetrieveByThingAndInputType, for the given thing.
	LastLocation *domain.Point
}

// hasCrossingCondition reports whether the rule has an enter or exit geofence condition.
func (r Rule) hasCrossingCondition() bool {
	for _, condition := range r.Conditions {
		if condition.Type != domain.ConditionTypeGeofence {
			continue
		}
		if condition.Mode == domain.GeofenceModeEnter || condition.Mode == domain.GeofenceModeExit {
			return true
		}
	}

	return false
}

type Condition = domain.Condition

type Action struct {
	ID    string `json:"id"`
	Type  string `json:"type"`
	Level int32  `json:"level,omitempty"`
}

type RulesPage struct {
	Total uint64
	Rules []Rule
}

const (
	ActionTypeSMTP    = "smtp"
	ActionTypeSMPP    = "smpp"
	ActionTypeAlarm   = "alarm"
	ActionTypeWebhook = "webhook"

	OperatorAND = "AND"
	OperatorOR  = "OR"

	ComparatorEQ  = "=="
	ComparatorGTE = ">="
	ComparatorLTE = "<="
	ComparatorGT  = ">"
	ComparatorLT  = "<"
)

// locationTransition holds the location of a record and the location reported before it.
type locationTransition struct {
	current  *domain.Point
	previous *domain.Point
}

// runRule runs the actions of rule when the message fires it and returns the run details.
func (rs *rulesService) runRule(ctx context.Context, msg *protomfx.Message, payload []byte, parsedPayload any, rule Rule) (RuleRunDetails, bool, error) {
	conditions, triggered, err := rs.evaluateMessagePayload(ctx, msg, parsedPayload, rule)
	details := RuleRunDetails{Conditions: conditions}
	if err != nil {
		// An error without a failed condition belongs to the payload.
		if !details.failed() {
			details.Error = err.Error()
		}
		return details, false, err
	}
	if !triggered {
		return details, false, nil
	}

	ruleInfo, err := json.Marshal(domain.RuleInfo{Conditions: rule.Conditions, Operator: rule.Operator})
	if err != nil {
		details.Error = err.Error()
		return details, true, err
	}

	for _, action := range rule.Actions {
		var err error
		switch action.Type {
		case ActionTypeAlarm:
			err = rs.pub.PublishAlarm(fmt.Sprintf("%s.%s", subjectAlarms, domain.AlarmOriginRule), protomfx.Alarm{
				ThingId:  msg.ThingId,
				Subtopic: msg.Subtopic,
				Protocol: msg.Protocol,
				Created:  msg.Created,
				Level:    action.Level,
				RuleId:   rule.ID,
				RuleInfo: ruleInfo,
			})
		case ActionTypeSMTP, ActionTypeSMPP:
			notification := protomfx.Notification{
				Source: &protomfx.Notification_Message{
					Message: msg,
				},
				RuleId:   rule.ID,
				RuleInfo: ruleInfo,
			}
			err = rs.pub.PublishNotification(fmt.Sprintf("%s.%s", action.Type, action.ID), notification)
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
			result.Error = err.Error()
			details.Actions = append(details.Actions, result)
			return details, true, err
		}
		details.Actions = append(details.Actions, result)
	}

	return details, true, nil
}

// evaluateAlarmPayload evaluates an alarm-input rule's conditions against payload
func evaluateAlarmPayload(payload any, conditions []Condition, operator string, contentType string) ([]RuleRunCondition, bool, error) {
	switch data := payload.(type) {
	case []any:
		for _, item := range data {
			obj, ok := item.(map[string]any)
			if !ok {
				continue
			}
			results, triggered, err := evaluateAlarmConditions(obj, conditions, operator, contentType)
			if err != nil || triggered {
				return results, triggered, err
			}
		}
		return nil, false, nil
	case map[string]any:
		return evaluateAlarmConditions(data, conditions, operator, contentType)
	default:
		return nil, false, errors.ErrInvalidPayload
	}
}

// evaluateAlarmConditions evaluates every condition of an alarm-input rule against a single
// payload object and reduces the results under the rule's operator.
func evaluateAlarmConditions(payloadMap map[string]any, conditions []Condition, operator, contentType string) ([]RuleRunCondition, bool, error) {
	results := make([]RuleRunCondition, 0, len(conditions))

	for _, condition := range conditions {
		met, err := evaluateThreshold(payloadMap, condition, contentType)
		if err != nil {
			results = append(results, RuleRunCondition{Type: condition.Type, Error: err.Error()})
			return results, false, err
		}
		results = append(results, RuleRunCondition{Type: condition.Type, Met: met})
	}

	return results, evaluateOperator(results, operator), nil
}

// evaluateMessagePayload evaluates a message-input rule against each payload object and returns
// the results of the first object that fires the rule or else has a failed condition.
func (rs *rulesService) evaluateMessagePayload(ctx context.Context, msg *protomfx.Message, parsedPayload any, rule Rule) ([]RuleRunCondition, bool, error) {
	locationsByRecord := findLocationTransitions(msg.Records, rule.LastLocation)

	switch data := parsedPayload.(type) {
	case []any:
		var failed []RuleRunCondition
		for i, item := range data {
			obj, ok := item.(map[string]any)
			if !ok {
				continue
			}
			locations := locationsAt(locationsByRecord, i)
			results, triggered, err := rs.evaluateMessageConditions(ctx, msg, obj, locations, rule)
			if err != nil || triggered {
				return results, triggered, err
			}
			if failed == nil && (RuleRunDetails{Conditions: results}).failed() {
				failed = results
			}
		}
		return failed, false, nil
	case map[string]any:
		locations := locationsAt(locationsByRecord, 0)
		return rs.evaluateMessageConditions(ctx, msg, data, locations, rule)
	default:
		return nil, false, errors.ErrInvalidPayload
	}
}

// findLocationTransitions returns the current and previous location of each record, compared by
// record time. The oldest located record follows lastLocation. Records with the same time and
// location, such as the records of one SenML reading, share the previous location.
func findLocationTransitions(records []*protomfx.Record, lastLocation *domain.Point) []locationTransition {
	locations := make([]locationTransition, len(records))
	previous := lastLocation
	var current *domain.Point
	var currentTime int64

	for _, i := range timeOrder(records) {
		record := records[i]
		location := recordLocation(record)
		if location == nil {
			continue
		}

		isSameReading := current != nil && record.Time == currentTime && *location == *current
		if !isSameReading {
			if current != nil {
				previous = current
			}
			current = location
			currentTime = record.Time
		}

		locations[i] = locationTransition{
			current:  location,
			previous: previous,
		}
	}

	return locations
}

// timeOrder returns the record indexes from the oldest to the newest record.
// Records with the same time keep their order.
func timeOrder(records []*protomfx.Record) []int {
	order := make([]int, len(records))
	for i := range order {
		order[i] = i
	}

	slices.SortStableFunc(order, func(a, b int) int {
		return cmp.Compare(records[a].Time, records[b].Time)
	})

	return order
}

// locationsAt returns the locations of the record behind the payload item at index.
// A payload item without a matching record, such as an item of a raw array payload, has none.
func locationsAt(locationsByRecord []locationTransition, index int) locationTransition {
	if index >= len(locationsByRecord) {
		return locationTransition{}
	}

	return locationsByRecord[index]
}

// latestLocation returns the location of the newest located record.
func latestLocation(records []*protomfx.Record) *domain.Point {
	for _, i := range slices.Backward(timeOrder(records)) {
		if location := recordLocation(records[i]); location != nil {
			return location
		}
	}

	return nil
}

func recordLocation(record *protomfx.Record) *domain.Point {
	location := record.GetLocation()
	if location == nil {
		return nil
	}

	return &domain.Point{Lat: location.Lat, Lon: location.Lon}
}

// evaluateMessageConditions evaluates every condition of a message-input rule against a
// single payload object and its record locations, running script conditions along the way,
// and reduces the results under the rule's operator.
func (rs *rulesService) evaluateMessageConditions(ctx context.Context, msg *protomfx.Message, payload map[string]any, locations locationTransition, rule Rule) ([]RuleRunCondition, bool, error) {
	results := make([]RuleRunCondition, 0, len(rule.Conditions))

	for _, condition := range rule.Conditions {
		if condition.Type == domain.ConditionTypeScript {
			results = append(results, rs.runScriptCondition(ctx, msg, payload, condition.ScriptID))
			continue
		}

		if condition.Type == domain.ConditionTypeGeofence {
			met := evaluateGeofence(condition, locations)
			results = append(results, RuleRunCondition{Type: condition.Type, Met: met})
			continue
		}

		met, err := evaluateThreshold(payload, condition, msg.ContentType)
		if err != nil {
			results = append(results, RuleRunCondition{Type: condition.Type, Error: err.Error()})
			return results, false, err
		}
		results = append(results, RuleRunCondition{Type: condition.Type, Met: met})
	}

	return results, evaluateOperator(results, rule.Operator), nil
}

// evaluateThreshold evaluates a single threshold condition against payload. A missing or
// non-numeric field is not met (false, nil); a field present but unparsable as a number
// is an error.
func evaluateThreshold(payload map[string]any, condition Condition, contentType string) (bool, error) {
	value := findPayloadParam(payload, condition.Field, contentType)
	if value == nil {
		return false, nil
	}

	var payloadValue float64
	switch v := value.(type) {
	case string:
		val, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return false, err
		}
		payloadValue = val
	case float64:
		payloadValue = v
	case int:
		payloadValue = float64(v)
	case int32:
		payloadValue = float64(v)
	case int64:
		payloadValue = float64(v)
	case uint:
		payloadValue = float64(v)
	case uint64:
		payloadValue = float64(v)
	default:
		return false, nil
	}

	return isConditionMet(condition.Comparator, payloadValue, *condition.Threshold), nil
}

// evaluateGeofence reports whether locations match the area of condition under its mode.
// A record without a position matches no mode.
// The enter and exit modes also need a previous position.
func evaluateGeofence(condition Condition, locations locationTransition) bool {
	if locations.current == nil {
		return false
	}

	isInside := condition.Area.Contains(locations.current.Lat, locations.current.Lon)
	switch condition.Mode {
	case domain.GeofenceModeInside:
		return isInside
	case domain.GeofenceModeOutside:
		return !isInside
	}

	if locations.previous == nil {
		return false
	}

	wasInside := condition.Area.Contains(locations.previous.Lat, locations.previous.Lon)
	if condition.Mode == domain.GeofenceModeEnter {
		return isInside && !wasInside
	}

	return !isInside && wasInside
}

// evaluateOperator combines per-condition results under the rule's operator (AND if unset).
func evaluateOperator(results []RuleRunCondition, operator string) bool {
	if operator == OperatorOR {
		for _, r := range results {
			if r.Met {
				return true
			}
		}
		return false
	}

	for _, r := range results {
		if !r.Met {
			return false
		}
	}
	return true
}

func isConditionMet(comparator string, val1, val2 float64) bool {
	switch comparator {
	case ComparatorEQ:
		return val1 == val2
	case ComparatorGTE:
		return val1 >= val2
	case ComparatorLTE:
		return val1 <= val2
	case ComparatorGT:
		return val1 > val2
	case ComparatorLT:
		return val1 < val2
	default:
		return false
	}
}

func findPayloadParam(payload map[string]any, param string, contentType string) any {
	switch contentType {
	case messaging.SenMLContentType:
		if name, ok := payload["name"].(string); ok && name == param {
			if value, exists := payload["value"]; exists {
				return value
			}
		}
		return nil
	case messaging.JSONContentType:
		return findParam(payload, param)
	default:
		return nil
	}
}

func findParam(payload map[string]any, param string) any {
	if param == "" {
		return nil
	}

	parts := strings.Split(param, ".")
	current := payload

	for _, key := range parts[:len(parts)-1] {
		nested, ok := current[key].(map[string]any)
		if !ok {
			return nil
		}
		current = nested
	}

	val, ok := current[parts[len(parts)-1]]
	if !ok {
		return nil
	}
	return val
}

// RuleOrderFields maps API-facing order keys to SQL column expressions for the rules table.
var RuleOrderFields = map[string]string{
	"id":   "id",
	"name": "LOWER(name)",
}
