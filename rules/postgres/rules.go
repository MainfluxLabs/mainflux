package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/rules"
	"github.com/gofrs/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jmoiron/sqlx"

	"github.com/jackc/pgerrcode"
)

var _ rules.Repository = (*ruleRepository)(nil)

type ruleRepository struct {
	db dbutil.Database
}

// NewRuleRepository instantiates a PostgreSQL implementation of rule repository.
func NewRuleRepository(db dbutil.Database) rules.Repository {
	return &ruleRepository{
		db: db,
	}
}

func (rr ruleRepository) Save(ctx context.Context, rls ...rules.Rule) ([]rules.Rule, error) {
	tx, err := rr.db.BeginTxx(ctx, nil)
	if err != nil {
		return []rules.Rule{}, errors.Wrap(dbutil.ErrCreateEntity, err)
	}
	defer tx.Rollback()

	rq := `INSERT INTO rules (id, group_id, name, description, input_type, input_config, conditions, operator, actions)
		VALUES (:id, :group_id, :name, :description, :input_type, :input_config, :conditions, :operator, :actions);`

	dbrs := make([]dbRule, 0, len(rls))
	for _, rule := range rls {
		dbr, err := toDBRule(rule)
		if err != nil {
			return []rules.Rule{}, errors.Wrap(dbutil.ErrCreateEntity, err)
		}

		dbrs = append(dbrs, dbr)
	}

	if err := dbutil.NamedExecBatch(ctx, tx, rq, dbrs); err != nil {
		pgErr, ok := err.(*pgconn.PgError)
		if ok {
			switch pgErr.Code {
			case pgerrcode.InvalidTextRepresentation:
				return []rules.Rule{}, errors.Wrap(dbutil.ErrMalformedEntity, err)
			case pgerrcode.UniqueViolation:
				return []rules.Rule{}, errors.Wrap(dbutil.ErrConflict, err)
			case pgerrcode.StringDataRightTruncationWarning:
				return []rules.Rule{}, errors.Wrap(dbutil.ErrMalformedEntity, err)
			}
		}
		return []rules.Rule{}, errors.Wrap(dbutil.ErrCreateEntity, err)
	}

	var rulesThings []map[string]any
	for _, rule := range rls {
		rulesThings = append(rulesThings, toDBRulesThings(rule.ID, rule.Input.ThingIDs)...)
	}

	if err := insertRulesThings(ctx, tx, rulesThings); err != nil {
		return []rules.Rule{}, errors.Wrap(dbutil.ErrCreateEntity, err)
	}

	if err = tx.Commit(); err != nil {
		return []rules.Rule{}, errors.Wrap(dbutil.ErrCreateEntity, err)
	}

	return rls, nil
}

func (rr ruleRepository) RetrieveByGroup(ctx context.Context, groupID string, pm rules.PageMetadata) (rules.RulesPage, error) {
	if _, err := uuid.FromString(groupID); err != nil {
		return rules.RulesPage{}, errors.Wrap(dbutil.ErrNotFound, err)
	}

	gq := "group_id = :group_id"
	oq := dbutil.GetOrderQuery(pm.Order, pm.Dir, rules.RuleOrderFields, "id")
	olq := dbutil.GetOffsetLimitQuery(pm.Limit)
	nq, name := dbutil.GetNameQuery(pm.Name)
	itq := ""
	if pm.InputType != "" {
		itq = "input_type = :input_type"
	}
	whereClause := dbutil.BuildWhereClause(gq, nq, itq)

	q := fmt.Sprintf(`SELECT id, group_id, name, description, input_type, input_config, conditions, operator, actions
		FROM rules %s
		ORDER BY %s %s;`, whereClause, oq, olq)

	qc := fmt.Sprintf(`SELECT COUNT(*) FROM rules %s;`, whereClause)

	params := map[string]any{
		"group_id":   groupID,
		"name":       name,
		"input_type": pm.InputType,
		"limit":      pm.Limit,
		"offset":     pm.Offset,
	}

	return rr.retrieveRules(ctx, q, qc, params)
}

func (rr ruleRepository) RetrieveByThing(ctx context.Context, thingID string, pm rules.PageMetadata) (rules.RulesPage, error) {
	if _, err := uuid.FromString(thingID); err != nil {
		return rules.RulesPage{}, errors.Wrap(dbutil.ErrNotFound, err)
	}

	oq := dbutil.GetOrderQuery(pm.Order, pm.Dir, rules.RuleOrderFields, "id")
	olq := dbutil.GetOffsetLimitQuery(pm.Limit)
	nq, name := dbutil.GetNameQuery(pm.Name)

	tq := "rt.thing_id = :thing_id"
	itq := ""
	if pm.InputType != "" {
		itq = "r.input_type = :input_type"
	}

	joinClause := "JOIN rules_things rt ON rt.rule_id = r.id"
	whereClause := dbutil.BuildWhereClause(tq, nq, itq)

	q := fmt.Sprintf(`SELECT r.id, r.group_id, r.name, r.description,
		r.input_type, r.input_config, r.conditions, r.operator, r.actions
		FROM rules r %s %s
		ORDER BY %s %s;`, joinClause, whereClause, oq, olq)

	qc := fmt.Sprintf(`SELECT COUNT(*) FROM rules r %s %s;`, joinClause, whereClause)

	params := map[string]any{
		"thing_id":   thingID,
		"name":       name,
		"input_type": pm.InputType,
		"limit":      pm.Limit,
		"offset":     pm.Offset,
	}

	return rr.retrieveRules(ctx, q, qc, params)
}

func (rr ruleRepository) RetrieveByThingAndInputType(ctx context.Context, thingID, inputType string) ([]rules.Rule, error) {
	if _, err := uuid.FromString(thingID); err != nil {
		return nil, errors.Wrap(dbutil.ErrNotFound, err)
	}

	q := `SELECT r.id, r.group_id, r.name, r.description,
		r.input_type, r.input_config, r.conditions, r.operator, r.actions,
		rt.last_lat, rt.last_lon
		FROM rules r JOIN rules_things rt ON rt.rule_id = r.id
		WHERE rt.thing_id = $1 AND r.input_type = $2;`

	var dbRules []dbRule
	if err := rr.db.SelectContext(ctx, &dbRules, q, thingID, inputType); err != nil {
		return nil, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}

	items := make([]rules.Rule, 0, len(dbRules))
	for _, dbr := range dbRules {
		rule, err := toRule(dbr, nil)
		if err != nil {
			return nil, errors.Wrap(dbutil.ErrRetrieveEntity, err)
		}
		items = append(items, rule)
	}

	return items, nil
}

func (rr ruleRepository) RetrieveByID(ctx context.Context, id string) (rules.Rule, error) {
	q := `SELECT id, group_id, name, description, input_type, input_config, conditions, operator, actions
		FROM rules
		WHERE id = $1;`

	var dbr dbRule
	if err := rr.db.QueryRowxContext(ctx, q, id).StructScan(&dbr); err != nil {
		pgErr, ok := err.(*pgconn.PgError)
		if err == sql.ErrNoRows || ok && pgerrcode.InvalidTextRepresentation == pgErr.Code {
			return rules.Rule{}, errors.Wrap(dbutil.ErrNotFound, err)
		}
		return rules.Rule{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}

	var thingIDs []string
	if err := rr.db.SelectContext(ctx, &thingIDs, `SELECT thing_id FROM rules_things WHERE rule_id = $1;`, dbr.ID); err != nil {
		return rules.Rule{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}

	return toRule(dbr, thingIDs)
}

func (rr ruleRepository) Update(ctx context.Context, r rules.Rule) error {
	lq := `UPDATE rules_things
		SET last_lat = NULL, last_lon = NULL
		FROM rules
		WHERE rules_things.rule_id = rules.id AND rules.id = :id
		AND (rules.input_config <> CAST(:input_config AS JSONB)
			OR rules.conditions <> CAST(:conditions AS JSONB));`

	uq := `UPDATE rules
		SET name = :name, description = :description, input_type = :input_type,
		input_config = :input_config, conditions = :conditions, operator = :operator, actions = :actions
		WHERE id = :id;`

	dbr, err := toDBRule(r)
	if err != nil {
		return errors.Wrap(dbutil.ErrUpdateEntity, err)
	}

	tx, err := rr.db.BeginTxx(ctx, nil)
	if err != nil {
		return errors.Wrap(dbutil.ErrUpdateEntity, err)
	}
	defer tx.Rollback()

	if _, err := tx.NamedExecContext(ctx, lq, dbr); err != nil {
		return errors.Wrap(dbutil.ErrUpdateEntity, err)
	}

	res, err := tx.NamedExecContext(ctx, uq, dbr)
	if err != nil {
		pgErr, ok := err.(*pgconn.PgError)
		if ok {
			switch pgErr.Code {
			case pgerrcode.InvalidTextRepresentation, pgerrcode.StringDataRightTruncationDataException:
				return errors.Wrap(dbutil.ErrMalformedEntity, err)
			}
		}
		return errors.Wrap(dbutil.ErrUpdateEntity, err)
	}

	cnt, err := res.RowsAffected()
	if err != nil {
		return errors.Wrap(dbutil.ErrUpdateEntity, err)
	}
	if cnt == 0 {
		return dbutil.ErrNotFound
	}

	if err := tx.Commit(); err != nil {
		return errors.Wrap(dbutil.ErrUpdateEntity, err)
	}

	return nil
}

func (rr ruleRepository) Remove(ctx context.Context, ids ...string) ([]rules.Rule, error) {
	q := `DELETE FROM rules WHERE id = ANY(:ids)
		RETURNING id, group_id, name, description, input_type, input_config, conditions, operator, actions;`

	params := map[string]any{
		"ids": ids,
	}

	rows, err := rr.db.NamedQueryContext(ctx, q, params)
	if err != nil {
		return nil, errors.Wrap(dbutil.ErrRemoveEntity, err)
	}
	defer rows.Close()

	var rls []rules.Rule
	for rows.Next() {
		var dbr dbRule
		if err := rows.StructScan(&dbr); err != nil {
			return nil, errors.Wrap(dbutil.ErrRemoveEntity, err)
		}

		rule, err := toRule(dbr, nil)
		if err != nil {
			return nil, errors.Wrap(dbutil.ErrRemoveEntity, err)
		}

		rls = append(rls, rule)
	}

	if err := rows.Err(); err != nil {
		return nil, errors.Wrap(dbutil.ErrRemoveEntity, err)
	}

	return rls, nil
}

func (rr ruleRepository) RemoveByGroup(ctx context.Context, groupID string) error {
	q := `DELETE FROM rules WHERE group_id = :group_id;`

	dbr := dbRule{GroupID: groupID}
	if _, err := rr.db.NamedExecContext(ctx, q, dbr); err != nil {
		return errors.Wrap(dbutil.ErrRemoveEntity, err)
	}

	return nil
}

func (rr ruleRepository) UnassignRulesFromThing(ctx context.Context, thingID string) error {
	q := `DELETE FROM rules_things WHERE thing_id = :thing_id;`

	if _, err := rr.db.NamedExecContext(ctx, q, map[string]any{"thing_id": thingID}); err != nil {
		return errors.Wrap(dbutil.ErrRemoveEntity, err)
	}

	return nil
}

func (rr ruleRepository) UpdateLastLocation(ctx context.Context, thingID string, location domain.Point, ruleIDs ...string) error {
	q := `UPDATE rules_things
		SET last_lat = :last_lat, last_lon = :last_lon
		WHERE thing_id = :thing_id AND rule_id = ANY(:rule_ids);`

	params := map[string]any{
		"thing_id": thingID,
		"rule_ids": ruleIDs,
		"last_lat": location.Lat,
		"last_lon": location.Lon,
	}

	if _, err := rr.db.NamedExecContext(ctx, q, params); err != nil {
		return errors.Wrap(dbutil.ErrUpdateEntity, err)
	}

	return nil
}

func (rr ruleRepository) AssignThings(ctx context.Context, ruleID string, thingIDs ...string) error {
	tx, err := rr.db.BeginTxx(ctx, nil)
	if err != nil {
		return errors.Wrap(dbutil.ErrCreateEntity, err)
	}
	defer tx.Rollback()

	if err := insertRulesThings(ctx, tx, toDBRulesThings(ruleID, thingIDs)); err != nil {
		pgErr, ok := err.(*pgconn.PgError)
		if ok && pgErr.Code == pgerrcode.UniqueViolation {
			return errors.Wrap(dbutil.ErrConflict, err)
		}
		return errors.Wrap(dbutil.ErrCreateEntity, err)
	}

	if err = tx.Commit(); err != nil {
		return errors.Wrap(dbutil.ErrCreateEntity, err)
	}

	return nil
}

func (rr ruleRepository) UnassignThings(ctx context.Context, ruleID string, thingIDs ...string) ([]string, error) {
	q := `DELETE FROM rules_things WHERE rule_id = :rule_id AND thing_id = ANY(:thing_ids) RETURNING thing_id;`

	params := map[string]any{
		"rule_id":   ruleID,
		"thing_ids": thingIDs,
	}

	rows, err := rr.db.NamedQueryContext(ctx, q, params)
	if err != nil {
		return nil, errors.Wrap(dbutil.ErrRemoveEntity, err)
	}
	defer rows.Close()

	var unassigned []string
	for rows.Next() {
		var thingID string
		if err := rows.Scan(&thingID); err != nil {
			return nil, errors.Wrap(dbutil.ErrRemoveEntity, err)
		}

		unassigned = append(unassigned, thingID)
	}

	if err := rows.Err(); err != nil {
		return nil, errors.Wrap(dbutil.ErrRemoveEntity, err)
	}

	return unassigned, nil
}

func (rr ruleRepository) retrieveRules(ctx context.Context, query, cquery string, params map[string]any) (rules.RulesPage, error) {
	rows, err := rr.db.NamedQueryContext(ctx, query, params)
	if err != nil {
		return rules.RulesPage{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}
	defer rows.Close()

	var dbRules []dbRule
	for rows.Next() {
		var dbr dbRule
		if err = rows.StructScan(&dbr); err != nil {
			return rules.RulesPage{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
		}
		dbRules = append(dbRules, dbr)
	}

	ruleIDs := make([]string, len(dbRules))
	for i, dbr := range dbRules {
		ruleIDs[i] = dbr.ID
	}

	thingIDs, err := rr.fetchThingIDsByRules(ctx, ruleIDs)
	if err != nil {
		return rules.RulesPage{}, err
	}

	var items []rules.Rule
	for _, dbr := range dbRules {
		rule, err := toRule(dbr, thingIDs[dbr.ID])
		if err != nil {
			return rules.RulesPage{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
		}
		items = append(items, rule)
	}

	total, err := dbutil.Total(ctx, rr.db, cquery, params)
	if err != nil {
		return rules.RulesPage{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}

	return rules.RulesPage{
		Rules: items,
		Total: total,
	}, nil
}

func (rr ruleRepository) fetchThingIDsByRules(ctx context.Context, ruleIDs []string) (map[string][]string, error) {
	result := make(map[string][]string, len(ruleIDs))
	if len(ruleIDs) == 0 {
		return result, nil
	}

	type ruleThing struct {
		RuleID  string `db:"rule_id"`
		ThingID string `db:"thing_id"`
	}
	var rows []ruleThing
	if err := rr.db.SelectContext(ctx, &rows, `SELECT rule_id, thing_id FROM rules_things WHERE rule_id = ANY($1);`, ruleIDs); err != nil {
		return nil, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}

	for _, r := range rows {
		result[r.RuleID] = append(result[r.RuleID], r.ThingID)
	}

	return result, nil
}

func insertRulesThings(ctx context.Context, tx *sqlx.Tx, rulesThings []map[string]any) error {
	q := `INSERT INTO rules_things (rule_id, thing_id) VALUES (:rule_id, :thing_id);`

	return dbutil.NamedExecBatch(ctx, tx, q, rulesThings)
}

func toDBRulesThings(ruleID string, thingIDs []string) []map[string]any {
	rulesThings := make([]map[string]any, 0, len(thingIDs))
	for _, thingID := range thingIDs {
		rulesThings = append(rulesThings, map[string]any{
			"rule_id":  ruleID,
			"thing_id": thingID,
		})
	}

	return rulesThings
}

type dbRule struct {
	ID          string   `db:"id"`
	GroupID     string   `db:"group_id"`
	Name        string   `db:"name"`
	Description string   `db:"description"`
	InputType   string   `db:"input_type"`
	InputConfig []byte   `db:"input_config"`
	Conditions  []byte   `db:"conditions"`
	Operator    string   `db:"operator"`
	Actions     []byte   `db:"actions"`
	LastLat     *float64 `db:"last_lat"`
	LastLon     *float64 `db:"last_lon"`
}

func toDBRule(r rules.Rule) (dbRule, error) {
	inputConfig := []byte("{}")
	if len(r.Input.Config) > 0 {
		b, err := json.Marshal(r.Input.Config)
		if err != nil {
			return dbRule{}, errors.Wrap(dbutil.ErrMalformedEntity, err)
		}
		inputConfig = b
	}

	conditions, err := json.Marshal(r.Conditions)
	if err != nil {
		return dbRule{}, errors.Wrap(dbutil.ErrMalformedEntity, err)
	}

	actions, err := json.Marshal(r.Actions)
	if err != nil {
		return dbRule{}, errors.Wrap(dbutil.ErrMalformedEntity, err)
	}

	return dbRule{
		ID:          r.ID,
		GroupID:     r.GroupID,
		Name:        r.Name,
		Description: r.Description,
		InputType:   r.Input.Type,
		InputConfig: inputConfig,
		Conditions:  conditions,
		Operator:    r.Operator,
		Actions:     actions,
	}, nil
}

func toRule(dbr dbRule, thingIDs []string) (rules.Rule, error) {
	var conditions []rules.Condition
	if err := json.Unmarshal(dbr.Conditions, &conditions); err != nil {
		return rules.Rule{}, errors.Wrap(dbutil.ErrMalformedEntity, err)
	}

	var actions []rules.Action
	if err := json.Unmarshal(dbr.Actions, &actions); err != nil {
		return rules.Rule{}, errors.Wrap(dbutil.ErrMalformedEntity, err)
	}

	var inputConfig rules.InputConfig
	if err := json.Unmarshal(dbr.InputConfig, &inputConfig); err != nil {
		return rules.Rule{}, errors.Wrap(dbutil.ErrMalformedEntity, err)
	}

	var lastLocation *domain.Point
	if dbr.LastLat != nil && dbr.LastLon != nil {
		lastLocation = &domain.Point{Lat: *dbr.LastLat, Lon: *dbr.LastLon}
	}

	return rules.Rule{
		ID:           dbr.ID,
		GroupID:      dbr.GroupID,
		Name:         dbr.Name,
		Description:  dbr.Description,
		Input:        rules.Input{Type: dbr.InputType, ThingIDs: thingIDs, Config: inputConfig},
		Conditions:   conditions,
		Operator:     dbr.Operator,
		Actions:      actions,
		LastLocation: lastLocation,
	}, nil
}
