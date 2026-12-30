package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/MainfluxLabs/mainflux/consumers/alarms"
	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/gofrs/uuid"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5/pgconn"
)

var _ alarms.AlarmRepository = (*alarmRepository)(nil)

type alarmRepository struct {
	db dbutil.Database
}

func NewAlarmRepository(db dbutil.Database) alarms.AlarmRepository {
	return &alarmRepository{
		db: db,
	}
}

func (ar *alarmRepository) Save(ctx context.Context, alarms ...alarms.Alarm) error {
	tx, err := ar.db.BeginTxx(ctx, nil)
	if err != nil {
		return errors.Wrap(dbutil.ErrCreateEntity, err)
	}
	defer tx.Rollback()

	q := `INSERT INTO alarms (id, thing_id, group_id, rule_id, script_id, subtopic, protocol, rule, level, status, created)
	      VALUES (:id, :thing_id, :group_id, :rule_id, :script_id, :subtopic, :protocol, :rule, :level, :status, :created);`

	dbAlarms := make([]dbAlarm, 0, len(alarms))
	for _, alarm := range alarms {
		dbAlarm, err := toDBAlarm(alarm)
		if err != nil {
			return errors.Wrap(dbutil.ErrCreateEntity, err)
		}

		dbAlarms = append(dbAlarms, dbAlarm)
	}

	if err := dbutil.NamedExecBatch(ctx, tx, q, dbAlarms); err != nil {
		pgErr, ok := err.(*pgconn.PgError)
		if ok {
			switch pgErr.Code {
			case pgerrcode.InvalidTextRepresentation:
				return errors.Wrap(dbutil.ErrMalformedEntity, err)
			case pgerrcode.UniqueViolation:
				return errors.Wrap(dbutil.ErrConflict, err)
			case pgerrcode.StringDataRightTruncationWarning:
				return errors.Wrap(dbutil.ErrMalformedEntity, err)
			}
		}
		return errors.Wrap(dbutil.ErrCreateEntity, err)
	}

	if err = tx.Commit(); err != nil {
		return errors.Wrap(dbutil.ErrCreateEntity, err)
	}
	return nil
}

func (ar *alarmRepository) UpdateStatus(ctx context.Context, id, status string) error {
	q := `UPDATE alarms SET status = :status WHERE id = :id;`

	dba := dbAlarm{ID: id, Status: status}
	res, err := ar.db.NamedExecContext(ctx, q, dba)
	if err != nil {
		return errors.Wrap(dbutil.ErrUpdateEntity, err)
	}

	cnt, err := res.RowsAffected()
	if err != nil {
		return errors.Wrap(dbutil.ErrUpdateEntity, err)
	}
	if cnt == 0 {
		return dbutil.ErrNotFound
	}

	return nil
}

func (ar *alarmRepository) RetrieveByID(ctx context.Context, id string) (alarms.Alarm, error) {
	q := `SELECT id, thing_id, group_id, rule_id, script_id, subtopic, protocol, rule, level, status, created FROM alarms WHERE id = $1;`

	var dba dbAlarm
	if err := ar.db.QueryRowxContext(ctx, q, id).StructScan(&dba); err != nil {
		pgErr, ok := err.(*pgconn.PgError)
		if err == sql.ErrNoRows || ok && pgerrcode.InvalidTextRepresentation == pgErr.Code {
			return alarms.Alarm{}, errors.Wrap(dbutil.ErrNotFound, err)
		}
		return alarms.Alarm{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}

	return toAlarm(dba)
}

func (ar *alarmRepository) RetrieveByThing(ctx context.Context, thingID string, pm alarms.PageMetadata) (alarms.AlarmsPage, error) {
	if _, err := uuid.FromString(thingID); err != nil {
		return alarms.AlarmsPage{}, errors.Wrap(dbutil.ErrNotFound, err)
	}

	oq := dbutil.GetOrderQuery(pm.Order, pm.Dir, alarms.AlarmOrderFields, "id")
	olq := dbutil.GetOffsetLimitQuery(pm.Limit)

	sq, subtopic := dbutil.GetLikeQuery("subtopic", pm.Subtopic)
	whereClause := dbutil.BuildWhereClause("thing_id = :thing_id", levelsQuery(pm.Levels), statusQuery(pm.Status), protocolQuery(pm.Protocol), sq, timeRangeQuery(pm.From, pm.To))

	q := fmt.Sprintf(`SELECT id, thing_id, group_id, rule_id, script_id, subtopic, protocol, rule, level, status, created
	                  FROM alarms %s ORDER BY %s %s;`, whereClause, oq, olq)
	qc := fmt.Sprintf(`SELECT COUNT(*) FROM alarms %s;`, whereClause)

	params := map[string]any{
		"thing_id": thingID,
		"limit":    pm.Limit,
		"offset":   pm.Offset,
		"levels":   pm.Levels,
		"status":   pm.Status,
		"protocol": pm.Protocol,
		"subtopic": subtopic,
		"from":     pm.From,
		"to":       pm.To,
	}

	return ar.retrieve(ctx, q, qc, params)
}

func (ar *alarmRepository) RetrieveByGroup(ctx context.Context, groupID string, pm alarms.PageMetadata) (alarms.AlarmsPage, error) {
	if _, err := uuid.FromString(groupID); err != nil {
		return alarms.AlarmsPage{}, errors.Wrap(dbutil.ErrNotFound, err)
	}

	oq := dbutil.GetOrderQuery(pm.Order, pm.Dir, alarms.AlarmOrderFields, "id")
	olq := dbutil.GetOffsetLimitQuery(pm.Limit)

	sq, subtopic := dbutil.GetLikeQuery("subtopic", pm.Subtopic)
	whereClause := dbutil.BuildWhereClause("group_id = :group_id", levelsQuery(pm.Levels), statusQuery(pm.Status), protocolQuery(pm.Protocol), sq, timeRangeQuery(pm.From, pm.To))

	q := fmt.Sprintf(`SELECT id, thing_id, group_id, rule_id, script_id, subtopic, protocol, rule, level, status, created
	                  FROM alarms %s ORDER BY %s %s;`, whereClause, oq, olq)
	qc := fmt.Sprintf(`SELECT COUNT(*) FROM alarms %s;`, whereClause)

	params := map[string]any{
		"group_id": groupID,
		"limit":    pm.Limit,
		"offset":   pm.Offset,
		"levels":   pm.Levels,
		"status":   pm.Status,
		"protocol": pm.Protocol,
		"subtopic": subtopic,
		"from":     pm.From,
		"to":       pm.To,
	}

	return ar.retrieve(ctx, q, qc, params)
}

func (ar *alarmRepository) RetrieveByGroups(ctx context.Context, groupIDs []string, pm alarms.PageMetadata) (alarms.AlarmsPage, error) {
	if len(groupIDs) == 0 {
		return alarms.AlarmsPage{}, nil
	}

	oq := dbutil.GetOrderQuery(pm.Order, pm.Dir, alarms.AlarmOrderFields, "id")
	olq := dbutil.GetOffsetLimitQuery(pm.Limit)

	sq, subtopic := dbutil.GetLikeQuery("subtopic", pm.Subtopic)
	whereClause := dbutil.BuildWhereClause(dbutil.GetGroupIDsQuery(groupIDs), levelsQuery(pm.Levels), statusQuery(pm.Status), protocolQuery(pm.Protocol), sq, timeRangeQuery(pm.From, pm.To))

	query := fmt.Sprintf(`SELECT id, thing_id, group_id, rule_id, script_id, subtopic, protocol, rule, level, status, created FROM alarms %s ORDER BY %s %s;`, whereClause, oq, olq)
	cquery := fmt.Sprintf(`SELECT COUNT(*) FROM alarms %s;`, whereClause)

	params := map[string]any{
		"limit":     pm.Limit,
		"offset":    pm.Offset,
		"group_ids": groupIDs,
		"levels":    pm.Levels,
		"status":    pm.Status,
		"protocol":  pm.Protocol,
		"subtopic":  subtopic,
		"from":      pm.From,
		"to":        pm.To,
	}

	return ar.retrieve(ctx, query, cquery, params)
}

func (ar *alarmRepository) RetrieveStatsByGroups(ctx context.Context, groupIDs []string) ([]alarms.AlarmStat, error) {
	if len(groupIDs) == 0 {
		return []alarms.AlarmStat{}, nil
	}

	type alarmStat struct {
		Level  int32  `db:"level"`
		Status string `db:"status"`
		Count  uint64 `db:"count"`
	}

	whereClause := dbutil.BuildWhereClause(dbutil.GetGroupIDsQuery(groupIDs))
	query := fmt.Sprintf(`SELECT level, status, COUNT(*) AS count FROM alarms %s
		GROUP BY level, status ORDER BY level, status;`, whereClause)

	var rows []alarmStat
	if err := ar.db.SelectContext(ctx, &rows, query); err != nil {
		return nil, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}

	stats := make([]alarms.AlarmStat, 0, len(rows))
	for _, row := range rows {
		stat := alarms.AlarmStat{
			Level:  row.Level,
			Status: row.Status,
			Count:  row.Count,
		}
		stats = append(stats, stat)
	}

	return stats, nil
}

func (ar *alarmRepository) UpdateGroup(ctx context.Context, thingID, groupID string) error {
	q := `UPDATE alarms SET group_id = :group_id WHERE thing_id = :thing_id;`

	dba := dbAlarm{ThingID: thingID, GroupID: groupID}
	if _, err := ar.db.NamedExecContext(ctx, q, dba); err != nil {
		return errors.Wrap(dbutil.ErrUpdateEntity, err)
	}

	return nil
}

func (ar *alarmRepository) Remove(ctx context.Context, ids ...string) ([]alarms.Alarm, error) {
	q := `DELETE FROM alarms WHERE id = ANY(:ids)
		RETURNING id, thing_id, group_id, rule_id, script_id, subtopic, protocol, rule, level, status, created;`

	params := map[string]any{
		"ids": ids,
	}

	rows, err := ar.db.NamedQueryContext(ctx, q, params)
	if err != nil {
		return nil, errors.Wrap(dbutil.ErrRemoveEntity, err)
	}
	defer rows.Close()

	var als []alarms.Alarm
	for rows.Next() {
		dba := dbAlarm{}
		if err := rows.StructScan(&dba); err != nil {
			return nil, errors.Wrap(dbutil.ErrRemoveEntity, err)
		}

		alarm, err := toAlarm(dba)
		if err != nil {
			return nil, errors.Wrap(dbutil.ErrRemoveEntity, err)
		}

		als = append(als, alarm)
	}

	if err := rows.Err(); err != nil {
		return nil, errors.Wrap(dbutil.ErrRemoveEntity, err)
	}

	return als, nil
}

func (ar *alarmRepository) RemoveByThing(ctx context.Context, thingID string) error {
	q := `DELETE FROM alarms WHERE thing_id = :thing_id;`

	dba := dbAlarm{ThingID: thingID}
	if _, err := ar.db.NamedExecContext(ctx, q, dba); err != nil {
		return errors.Wrap(dbutil.ErrRemoveEntity, err)
	}

	return nil
}

func (ar *alarmRepository) RemoveByGroup(ctx context.Context, groupID string) error {
	q := `DELETE FROM alarms WHERE group_id = :group_id;`

	dba := dbAlarm{GroupID: groupID}
	if _, err := ar.db.NamedExecContext(ctx, q, dba); err != nil {
		return errors.Wrap(dbutil.ErrRemoveEntity, err)
	}

	return nil
}

func (ar *alarmRepository) ExportByThing(ctx context.Context, thingID string, pm alarms.PageMetadata) (alarms.AlarmsPage, error) {
	if _, err := uuid.FromString(thingID); err != nil {
		return alarms.AlarmsPage{}, errors.Wrap(dbutil.ErrNotFound, err)
	}

	oq := dbutil.GetOrderQuery(pm.Order, pm.Dir, alarms.AlarmOrderFields, "id")
	whereClause := dbutil.BuildWhereClause("thing_id = :thing_id")

	q := fmt.Sprintf(`SELECT id, thing_id, group_id, rule_id, script_id, subtopic, protocol, rule, level, status, created
	                  FROM alarms %s ORDER BY %s;`, whereClause, oq)
	qc := fmt.Sprintf(`SELECT COUNT(*) FROM alarms %s;`, whereClause)

	params := map[string]any{
		"thing_id": thingID,
	}

	return ar.retrieve(ctx, q, qc, params)
}

func (ar *alarmRepository) retrieve(ctx context.Context, query, cquery string, params map[string]any) (alarms.AlarmsPage, error) {
	rows, err := ar.db.NamedQueryContext(ctx, query, params)
	if err != nil {
		return alarms.AlarmsPage{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}
	defer rows.Close()

	var items []alarms.Alarm
	for rows.Next() {
		var dba dbAlarm
		if err := rows.StructScan(&dba); err != nil {
			return alarms.AlarmsPage{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
		}

		alarm, err := toAlarm(dba)
		if err != nil {
			return alarms.AlarmsPage{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
		}

		items = append(items, alarm)
	}

	total, err := dbutil.Total(ctx, ar.db, cquery, params)
	if err != nil {
		return alarms.AlarmsPage{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}

	page := alarms.AlarmsPage{
		Alarms: items,
		Total:  total,
	}

	return page, nil
}

type dbAlarm struct {
	ID       string         `db:"id"`
	ThingID  string         `db:"thing_id"`
	GroupID  string         `db:"group_id"`
	RuleID   sql.NullString `db:"rule_id"`
	ScriptID sql.NullString `db:"script_id"`
	Subtopic string         `db:"subtopic"`
	Protocol string         `db:"protocol"`
	Rule     []byte         `db:"rule"`
	Level    int32          `db:"level"`
	Status   string         `db:"status"`
	Created  int64          `db:"created"`
}

func toDBAlarm(alarm alarms.Alarm) (dbAlarm, error) {
	rule, err := json.Marshal(alarm.Rule)
	if err != nil {
		return dbAlarm{}, err
	}

	return dbAlarm{
		ID:       alarm.ID,
		ThingID:  alarm.ThingID,
		GroupID:  alarm.GroupID,
		RuleID:   sql.NullString{String: alarm.RuleID, Valid: alarm.RuleID != ""},
		ScriptID: sql.NullString{String: alarm.ScriptID, Valid: alarm.ScriptID != ""},
		Subtopic: alarm.Subtopic,
		Protocol: alarm.Protocol,
		Rule:     rule,
		Level:    alarm.Level,
		Status:   alarm.Status,
		Created:  alarm.Created,
	}, nil
}

func toAlarm(dbAlarm dbAlarm) (alarms.Alarm, error) {
	var ruleInfo *domain.RuleInfo
	if len(dbAlarm.Rule) > 0 && string(dbAlarm.Rule) != "null" {
		ruleInfo = &domain.RuleInfo{}
		if err := json.Unmarshal(dbAlarm.Rule, ruleInfo); err != nil {
			return alarms.Alarm{}, errors.Wrap(dbutil.ErrMalformedEntity, err)
		}
	}

	return alarms.Alarm{
		ID:       dbAlarm.ID,
		ThingID:  dbAlarm.ThingID,
		GroupID:  dbAlarm.GroupID,
		RuleID:   dbAlarm.RuleID.String,
		ScriptID: dbAlarm.ScriptID.String,
		Subtopic: dbAlarm.Subtopic,
		Protocol: dbAlarm.Protocol,
		Rule:     ruleInfo,
		Level:    dbAlarm.Level,
		Status:   dbAlarm.Status,
		Created:  dbAlarm.Created,
	}, nil
}

func levelsQuery(levels []int32) string {
	if len(levels) == 0 {
		return ""
	}
	return "level = ANY(:levels)"
}

func statusQuery(status string) string {
	if status == "" {
		return ""
	}
	return "status = :status"
}

func protocolQuery(protocol string) string {
	if protocol == "" {
		return ""
	}
	return "protocol = :protocol"
}

func timeRangeQuery(from, to int64) string {
	var parts []string
	if from > 0 {
		parts = append(parts, "created >= :from")
	}
	if to > 0 {
		parts = append(parts, "created < :to")
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, " AND ")
}
