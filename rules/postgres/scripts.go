package postgres

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/rules"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5/pgconn"
)

func (rr ruleRepository) SaveScripts(ctx context.Context, scripts ...rules.LuaScript) ([]rules.LuaScript, error) {
	tx, err := rr.db.BeginTxx(ctx, nil)
	if err != nil {
		return []rules.LuaScript{}, errors.Wrap(dbutil.ErrCreateEntity, err)
	}
	defer tx.Rollback()

	query := `
		INSERT INTO lua_scripts (id, group_id, script, name, description) 
		VALUES (:id, :group_id, :script, :name, :description);
	`

	dbScripts := make([]dbLuaScript, 0, len(scripts))
	for _, script := range scripts {
		dbScript := toDBLuaScript(script)
		dbScripts = append(dbScripts, dbScript)
	}

	if err := dbutil.NamedExecBatch(ctx, tx, query, dbScripts); err != nil {
		pgErr, ok := err.(*pgconn.PgError)
		if ok {
			switch pgErr.Code {
			case pgerrcode.InvalidTextRepresentation:
				return []rules.LuaScript{}, errors.Wrap(dbutil.ErrMalformedEntity, err)
			case pgerrcode.UniqueViolation:
				return []rules.LuaScript{}, errors.Wrap(dbutil.ErrConflict, err)
			case pgerrcode.StringDataRightTruncationWarning:
				return []rules.LuaScript{}, errors.Wrap(dbutil.ErrMalformedEntity, err)
			}
		}

		return []rules.LuaScript{}, errors.Wrap(dbutil.ErrCreateEntity, err)
	}

	if err = tx.Commit(); err != nil {
		return []rules.LuaScript{}, errors.Wrap(dbutil.ErrCreateEntity, err)
	}
	return scripts, nil
}

func (rr ruleRepository) RetrieveScriptByID(ctx context.Context, id string) (rules.LuaScript, error) {
	query := `
		SELECT id, group_id, script, name, description
		FROM lua_scripts
		WHERE id = $1;
	`

	var dbs dbLuaScript
	if err := rr.db.QueryRowxContext(ctx, query, id).StructScan(&dbs); err != nil {
		if err == sql.ErrNoRows {
			return rules.LuaScript{}, errors.Wrap(dbutil.ErrNotFound, err)
		}

		pgErr, ok := err.(*pgconn.PgError)
		if ok {
			switch pgErr.Code {
			case pgerrcode.InvalidTextRepresentation:
				return rules.LuaScript{}, errors.Wrap(dbutil.ErrMalformedEntity, err)
			}
		}
		return rules.LuaScript{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}

	return toLuaScript(dbs), nil
}

func (rr ruleRepository) RetrieveScriptsByGroup(ctx context.Context, groupID string, pm rules.PageMetadata) (rules.LuaScriptsPage, error) {
	oq := dbutil.GetOrderQuery(pm.Order, pm.Dir, rules.RuleOrderFields, "id")
	olq := dbutil.GetOffsetLimitQuery(pm.Limit)

	gq := "group_id = :group_id"
	nq, name := dbutil.GetNameQuery(pm.Name)

	whereClause := dbutil.BuildWhereClause(gq, nq)

	query := `
		SELECT id, group_id, script, name, description
		FROM lua_scripts %s ORDER BY %s %s;
	`

	queryCount := `SELECT COUNT(*) FROM lua_scripts %s;`

	query = fmt.Sprintf(query, whereClause, oq, olq)
	queryCount = fmt.Sprintf(queryCount, whereClause)

	params := map[string]any{
		"group_id": groupID,
		"name":     name,
		"limit":    pm.Limit,
		"offset":   pm.Offset,
	}

	rows, err := rr.db.NamedQueryContext(ctx, query, params)
	if err != nil {
		return rules.LuaScriptsPage{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}
	defer rows.Close()

	var scripts []rules.LuaScript
	for rows.Next() {
		var dba dbLuaScript
		if err = rows.StructScan(&dba); err != nil {
			return rules.LuaScriptsPage{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
		}

		scripts = append(scripts, toLuaScript(dba))
	}

	total, err := dbutil.Total(ctx, rr.db, queryCount, params)
	if err != nil {
		return rules.LuaScriptsPage{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}

	page := rules.LuaScriptsPage{
		Scripts: scripts,
		Total:   total,
	}

	return page, nil
}

func (rr ruleRepository) UpdateScript(ctx context.Context, script rules.LuaScript) error {
	query := `
		UPDATE lua_scripts
		SET script = :script, name = :name, description = :description
		WHERE id = :id;
	`

	dbScript := toDBLuaScript(script)

	res, errdb := rr.db.NamedExecContext(ctx, query, dbScript)
	if errdb != nil {
		pgErr, ok := errdb.(*pgconn.PgError)
		if ok {
			switch pgErr.Code {
			case pgerrcode.InvalidTextRepresentation,
				pgerrcode.StringDataRightTruncationDataException:
				return errors.Wrap(dbutil.ErrMalformedEntity, errdb)
			}
		}

		return errors.Wrap(dbutil.ErrUpdateEntity, errdb)
	}

	cnt, errdb := res.RowsAffected()
	if errdb != nil {
		return errors.Wrap(dbutil.ErrUpdateEntity, errdb)
	}

	if cnt == 0 {
		return dbutil.ErrNotFound
	}

	return nil
}

func (rr ruleRepository) RemoveScripts(ctx context.Context, ids ...string) ([]rules.LuaScript, error) {
	query := `
		DELETE FROM lua_scripts
		WHERE id = ANY(:ids)
		RETURNING id, group_id, script, name, description
	`

	params := map[string]any{
		"ids": ids,
	}

	rows, err := rr.db.NamedQueryContext(ctx, query, params)
	if err != nil {
		return nil, errors.Wrap(dbutil.ErrRemoveEntity, err)
	}
	defer rows.Close()

	var scripts []rules.LuaScript
	for rows.Next() {
		var dbs dbLuaScript
		if err := rows.StructScan(&dbs); err != nil {
			return nil, errors.Wrap(dbutil.ErrRemoveEntity, err)
		}

		scripts = append(scripts, toLuaScript(dbs))
	}

	if err := rows.Err(); err != nil {
		return nil, errors.Wrap(dbutil.ErrRemoveEntity, err)
	}

	return scripts, nil
}

func (rr ruleRepository) RemoveScriptsByGroup(ctx context.Context, groupID string) ([]string, error) {
	query := `
		DELETE FROM lua_scripts
		WHERE group_id = :group_id
		RETURNING id
	`

	params := map[string]any{"group_id": groupID}
	rows, err := rr.db.NamedQueryContext(ctx, query, params)
	if err != nil {
		return nil, errors.Wrap(dbutil.ErrRemoveEntity, err)
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, errors.Wrap(dbutil.ErrRemoveEntity, err)
		}

		ids = append(ids, id)
	}

	if err := rows.Err(); err != nil {
		return nil, errors.Wrap(dbutil.ErrRemoveEntity, err)
	}

	return ids, nil
}

type dbLuaScript struct {
	ID          string `db:"id"`
	GroupID     string `db:"group_id"`
	Script      string `db:"script"`
	Name        string `db:"name"`
	Description string `db:"description"`
}

func toDBLuaScript(script rules.LuaScript) dbLuaScript {
	return dbLuaScript{
		ID:          script.ID,
		GroupID:     script.GroupID,
		Script:      script.Script,
		Name:        script.Name,
		Description: script.Description,
	}
}

func toLuaScript(dbScript dbLuaScript) rules.LuaScript {
	return rules.LuaScript{
		ID:          dbScript.ID,
		GroupID:     dbScript.GroupID,
		Script:      dbScript.Script,
		Name:        dbScript.Name,
		Description: dbScript.Description,
	}
}
