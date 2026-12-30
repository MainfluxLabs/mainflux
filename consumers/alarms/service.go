package alarms

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/MainfluxLabs/mainflux/consumers"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
)

// PageMetadata contains page metadata that helps navigation.
type PageMetadata struct {
	Total    uint64  `json:"total,omitempty"`
	Offset   uint64  `json:"offset,omitempty"`
	Limit    uint64  `json:"limit,omitempty"`
	Order    string  `json:"order,omitempty"`
	Dir      string  `json:"dir,omitempty"`
	Levels   []int32 `json:"levels,omitempty"`
	Status   string  `json:"status,omitempty"`
	Protocol string  `json:"protocol,omitempty"`
	Subtopic string  `json:"subtopic,omitempty"`
	From     int64   `json:"from,omitempty"`
	To       int64   `json:"to,omitempty"`
}

// Service specifies an API that must be fullfiled by the domain service
// implementation, and all of its decorators (e.g. logging & metrics).
// All methods that accept a token parameter use it to identify and authorize
// the user performing the operation.
type Service interface {
	// ListAlarmsByGroup retrieves data about a subset of alarms
	// related to a certain group, identified by the provided group ID.
	ListAlarmsByGroup(ctx context.Context, token, groupID string, pm PageMetadata) (AlarmsPage, error)

	// ListAlarmsByThing retrieves data about a subset of alarms
	// related to a certain thing, identified by the provided thing ID.
	ListAlarmsByThing(ctx context.Context, token, thingID string, pm PageMetadata) (AlarmsPage, error)

	// ListAlarmsByOrg retrieves data about a subset of alarms
	// related to a certain organization, identified by the provided organization ID.
	ListAlarmsByOrg(ctx context.Context, token, orgID string, pm PageMetadata) (AlarmsPage, error)

	// ViewAlarmStatsByGroup retrieves the number of alarms per level and status
	// of the group identified by the provided group ID.
	ViewAlarmStatsByGroup(ctx context.Context, token, groupID string) ([]AlarmStat, error)

	// ViewAlarmStatsByOrg retrieves the number of alarms per level and status
	// of the organization groups the user can access.
	ViewAlarmStatsByOrg(ctx context.Context, token, orgID string) ([]AlarmStat, error)

	// ViewAlarm retrieves data about the alarm identified by the provided ID.
	ViewAlarm(ctx context.Context, token, id string) (Alarm, error)

	// RemoveAlarms removes alarms identified with the provided IDs and returns the removed alarms.
	RemoveAlarms(ctx context.Context, token string, id ...string) ([]Alarm, error)

	// UpdateAlarmStatus updates the status of the alarm identified by the provided ID.
	UpdateAlarmStatus(ctx context.Context, token, id, status string) error

	// UpdateAlarmsGroup updates the group ID of alarms related to the given thing ID.
	UpdateAlarmsGroup(ctx context.Context, thingID, groupID string) error

	// RemoveAlarmsByThing removes alarms related to the specified thing,
	// identified by the provided thing ID.
	RemoveAlarmsByThing(ctx context.Context, thingID string) error

	// RemoveAlarmsByGroup removes alarms related to the specified group,
	// identified by the provided group ID.
	RemoveAlarmsByGroup(ctx context.Context, groupID string) error

	// ExportAlarmsByThing retrieves a subset of alarms related to the specified thing
	// identified by the provided thing ID, intended for exporting.
	ExportAlarmsByThing(ctx context.Context, token, thingID string, pm PageMetadata) (AlarmsPage, error)

	consumers.AlarmConsumer
}

type alarmService struct {
	things     domain.ThingsClient
	alarms     AlarmRepository
	idProvider uuid.IDProvider
}

var _ Service = (*alarmService)(nil)

func New(things domain.ThingsClient, alarms AlarmRepository, idp uuid.IDProvider) Service {
	return &alarmService{
		things:     things,
		alarms:     alarms,
		idProvider: idp,
	}
}

func (as *alarmService) ListAlarmsByGroup(ctx context.Context, token, groupID string, pm PageMetadata) (AlarmsPage, error) {
	err := as.things.CanUserAccessGroup(ctx, domain.UserAccessReq{Token: token, ID: groupID, Action: domain.GroupViewer})
	if err != nil {
		return AlarmsPage{}, err
	}

	alarms, err := as.alarms.RetrieveByGroup(ctx, groupID, pm)
	if err != nil {
		return AlarmsPage{}, err
	}

	return alarms, nil
}

func (as *alarmService) ListAlarmsByThing(ctx context.Context, token, thingID string, pm PageMetadata) (AlarmsPage, error) {
	err := as.things.CanUserAccessThing(ctx, domain.UserAccessReq{Token: token, ID: thingID, Action: domain.GroupViewer})
	if err != nil {
		return AlarmsPage{}, err
	}

	alarms, err := as.alarms.RetrieveByThing(ctx, thingID, pm)
	if err != nil {
		return AlarmsPage{}, err
	}

	return alarms, nil
}

func (as *alarmService) ListAlarmsByOrg(ctx context.Context, token string, orgID string, pm PageMetadata) (AlarmsPage, error) {
	groupIDs, err := as.things.GetGroupIDsByOrg(ctx, domain.OrgAccessReq{OrgID: orgID, Token: token})
	if err != nil {
		return AlarmsPage{}, err
	}

	return as.alarms.RetrieveByGroups(ctx, groupIDs, pm)
}

func (as *alarmService) ViewAlarmStatsByGroup(ctx context.Context, token, groupID string) ([]AlarmStat, error) {
	ar := domain.UserAccessReq{
		Token:  token,
		ID:     groupID,
		Action: domain.GroupViewer,
	}
	if err := as.things.CanUserAccessGroup(ctx, ar); err != nil {
		return nil, err
	}

	return as.alarms.RetrieveStatsByGroups(ctx, []string{groupID})
}

func (as *alarmService) ViewAlarmStatsByOrg(ctx context.Context, token, orgID string) ([]AlarmStat, error) {
	ar := domain.OrgAccessReq{
		OrgID: orgID,
		Token: token,
	}
	groupIDs, err := as.things.GetGroupIDsByOrg(ctx, ar)
	if err != nil {
		return nil, err
	}

	return as.alarms.RetrieveStatsByGroups(ctx, groupIDs)
}

func (as *alarmService) ViewAlarm(ctx context.Context, token, id string) (Alarm, error) {
	alarm, err := as.alarms.RetrieveByID(ctx, id)
	if err != nil {
		return Alarm{}, err
	}

	if err := as.things.CanUserAccessThing(ctx, domain.UserAccessReq{Token: token, ID: alarm.ThingID, Action: domain.GroupViewer}); err != nil {
		return Alarm{}, err
	}

	return alarm, nil
}

func (as *alarmService) UpdateAlarmStatus(ctx context.Context, token, id, status string) error {
	alarm, err := as.alarms.RetrieveByID(ctx, id)
	if err != nil {
		return err
	}

	if err := as.things.CanUserAccessThing(ctx, domain.UserAccessReq{Token: token, ID: alarm.ThingID, Action: domain.GroupEditor}); err != nil {
		return errors.Wrap(errors.ErrAuthorization, err)
	}

	return as.alarms.UpdateStatus(ctx, id, status)
}

func (as *alarmService) UpdateAlarmsGroup(ctx context.Context, thingID, groupID string) error {
	return as.alarms.UpdateGroup(ctx, thingID, groupID)
}

func (as *alarmService) RemoveAlarms(ctx context.Context, token string, ids ...string) ([]Alarm, error) {
	thingIDs := make([]string, 0, len(ids))
	for _, id := range ids {
		alarm, err := as.alarms.RetrieveByID(ctx, id)
		if err != nil {
			return nil, err
		}

		thingIDs = append(thingIDs, alarm.ThingID)
	}

	if err := as.things.CanUserAccessThings(ctx, domain.UserAccessThingsReq{Token: token, IDs: thingIDs, Action: domain.GroupEditor}); err != nil {
		return nil, errors.Wrap(errors.ErrAuthorization, err)
	}

	return as.alarms.Remove(ctx, ids...)
}

func (as *alarmService) RemoveAlarmsByThing(ctx context.Context, thingID string) error {
	return as.alarms.RemoveByThing(ctx, thingID)
}

func (as *alarmService) RemoveAlarmsByGroup(ctx context.Context, groupID string) error {
	return as.alarms.RemoveByGroup(ctx, groupID)
}

func (as *alarmService) ExportAlarmsByThing(ctx context.Context, token, thingID string, pm PageMetadata) (AlarmsPage, error) {
	err := as.things.CanUserAccessThing(ctx, domain.UserAccessReq{Token: token, ID: thingID, Action: domain.GroupViewer})
	if err != nil {
		return AlarmsPage{}, err
	}

	alarms, err := as.alarms.ExportByThing(ctx, thingID, pm)
	if err != nil {
		return AlarmsPage{}, err
	}

	return alarms, nil
}

func (as *alarmService) createAlarm(ctx context.Context, alarm *Alarm) error {
	grID, err := as.things.GetGroupIDByThing(ctx, alarm.ThingID)
	if err != nil {
		return err
	}
	alarm.GroupID = grID

	id, err := as.idProvider.ID()
	if err != nil {
		return err
	}
	alarm.ID = id

	return as.alarms.Save(ctx, *alarm)

}

func (as *alarmService) ConsumeAlarm(subject string, alarm protomfx.Alarm) error {
	ctx := context.Background()

	subParts := strings.Split(subject, ".")
	if len(subParts) < 2 {
		return errors.ErrInvalidSubject
	}
	originType := subParts[1]

	a := Alarm{
		ThingID:  alarm.ThingId,
		Subtopic: alarm.Subtopic,
		Protocol: alarm.Protocol,
		Level:    alarm.Level,
		Status:   StatusActive,
		Created:  alarm.Created,
	}

	// Temporary mapping: originID is carried in alarm.RuleId for both rules and scripts.
	switch originType {
	case domain.AlarmOriginRule:
		a.RuleID = alarm.RuleId
		if len(alarm.RuleInfo) > 0 {
			var ri domain.RuleInfo
			if err := json.Unmarshal(alarm.RuleInfo, &ri); err != nil {
				return err
			}
			a.Rule = &ri
		}
	case domain.AlarmOriginScript:
		a.ScriptID = alarm.RuleId
	default:
		return fmt.Errorf("invalid subject origin type: %s", originType)
	}

	return as.createAlarm(ctx, &a)
}
