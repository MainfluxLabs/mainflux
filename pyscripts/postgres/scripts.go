// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/MainfluxLabs/mainflux/pkg/cron"
	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/pyscripts"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jmoiron/sqlx"
)

var _ pyscripts.ScriptRepository = (*scriptRepository)(nil)

type scriptRepository struct {
	db dbutil.Database
}

func NewScriptRepository(db dbutil.Database) pyscripts.ScriptRepository {
	return &scriptRepository{db: db}
}

func (sr scriptRepository) SaveScripts(ctx context.Context, scripts ...pyscripts.Script) ([]pyscripts.Script, error) {
	tx, err := sr.db.BeginTxx(ctx, nil)
	if err != nil {
		return []pyscripts.Script{}, errors.Wrap(dbutil.ErrCreateEntity, err)
	}
	defer tx.Rollback()

	query := `
		INSERT INTO scripts (id, group_id, name, description, source, checksum, scheduler)
		VALUES (:id, :group_id, :name, :description, :source, :checksum, :scheduler)
		RETURNING created_at, updated_at;
	`

	for i, script := range scripts {
		dbs, err := toDBScript(script)
		if err != nil {
			return []pyscripts.Script{}, errors.Wrap(dbutil.ErrCreateEntity, err)
		}

		rows, err := sqlx.NamedQueryContext(ctx, tx, query, dbs)
		if err != nil {
			return []pyscripts.Script{}, handlePgError(err, dbutil.ErrCreateEntity)
		}

		if !rows.Next() {
			rows.Close()
			return []pyscripts.Script{}, errors.Wrap(dbutil.ErrCreateEntity, rows.Err())
		}

		if err := rows.Scan(&scripts[i].CreatedAt, &scripts[i].UpdatedAt); err != nil {
			rows.Close()
			return []pyscripts.Script{}, errors.Wrap(dbutil.ErrCreateEntity, err)
		}

		if err := rows.Close(); err != nil {
			return []pyscripts.Script{}, errors.Wrap(dbutil.ErrCreateEntity, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return []pyscripts.Script{}, errors.Wrap(dbutil.ErrCreateEntity, err)
	}

	return scripts, nil
}

func (sr scriptRepository) RetrieveScriptByID(ctx context.Context, id string) (pyscripts.Script, error) {
	query := `
		SELECT id, group_id, name, description, source, checksum, scheduler, created_at, updated_at
		FROM scripts
		WHERE id = $1;
	`

	var dbs dbScript
	if err := sr.db.QueryRowxContext(ctx, query, id).StructScan(&dbs); err != nil {
		if err == sql.ErrNoRows {
			return pyscripts.Script{}, errors.Wrap(dbutil.ErrNotFound, err)
		}

		return pyscripts.Script{}, handlePgError(err, dbutil.ErrRetrieveEntity)
	}

	script, err := toScript(dbs)
	if err != nil {
		return pyscripts.Script{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}

	return script, nil
}

func (sr scriptRepository) RetrieveGroupIDsByScripts(ctx context.Context, ids ...string) ([]string, error) {
	query := `SELECT id, group_id FROM scripts WHERE id = ANY($1::uuid[]);`

	return sr.retrieveGroupIDs(ctx, query, ids)
}

func (sr scriptRepository) retrieveGroupIDs(ctx context.Context, query string, ids []string) ([]string, error) {
	var rows []struct {
		ID      string `db:"id"`
		GroupID string `db:"group_id"`
	}
	if err := sr.db.SelectContext(ctx, &rows, query, ids); err != nil {
		return nil, handlePgError(err, dbutil.ErrRetrieveEntity)
	}

	requested := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		requested[id] = struct{}{}
	}

	if len(rows) != len(requested) {
		return nil, dbutil.ErrNotFound
	}

	seen := make(map[string]struct{}, len(rows))
	groupIDs := []string{}
	for _, r := range rows {
		if _, ok := seen[r.GroupID]; !ok {
			seen[r.GroupID] = struct{}{}
			groupIDs = append(groupIDs, r.GroupID)
		}
	}

	return groupIDs, nil
}

func (sr scriptRepository) RetrieveScriptsByGroup(ctx context.Context, groupID string, pm pyscripts.PageMetadata) (pyscripts.ScriptsPage, error) {
	oq := dbutil.GetOrderQuery(pm.Order, pm.Dir, pyscripts.ScriptOrderFields, "id")
	olq := dbutil.GetOffsetLimitQuery(pm.Limit)

	gq := "group_id = :group_id"
	nq, name := dbutil.GetNameQuery(pm.Name)

	whereClause := dbutil.BuildWhereClause(gq, nq)

	query := fmt.Sprintf(`
		SELECT id, group_id, name, description, checksum, scheduler, created_at, updated_at
		FROM scripts %s ORDER BY %s %s;
	`, whereClause, oq, olq)

	queryCount := fmt.Sprintf(`SELECT COUNT(*) FROM scripts %s;`, whereClause)

	params := map[string]any{
		"group_id": groupID,
		"name":     name,
		"limit":    pm.Limit,
		"offset":   pm.Offset,
	}

	rows, err := sr.db.NamedQueryContext(ctx, query, params)
	if err != nil {
		return pyscripts.ScriptsPage{}, handlePgError(err, dbutil.ErrRetrieveEntity)
	}
	defer rows.Close()

	var scripts []pyscripts.Script
	for rows.Next() {
		var dbs dbScript
		if err := rows.StructScan(&dbs); err != nil {
			return pyscripts.ScriptsPage{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
		}

		script, err := toScript(dbs)
		if err != nil {
			return pyscripts.ScriptsPage{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
		}

		scripts = append(scripts, script)
	}

	total, err := dbutil.Total(ctx, sr.db, queryCount, params)
	if err != nil {
		return pyscripts.ScriptsPage{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}

	return pyscripts.ScriptsPage{Scripts: scripts, Total: total}, nil
}

func (sr scriptRepository) RetrieveScheduledScripts(ctx context.Context) ([]pyscripts.Script, error) {
	query := `
		SELECT id, group_id, name, description, checksum, scheduler, created_at, updated_at
		FROM scripts
		WHERE scheduler IS NOT NULL;
	`

	var dbss []dbScript
	if err := sr.db.SelectContext(ctx, &dbss, query); err != nil {
		return nil, handlePgError(err, dbutil.ErrRetrieveEntity)
	}

	var scripts []pyscripts.Script
	for _, dbs := range dbss {
		script, err := toScript(dbs)
		if err != nil {
			return nil, errors.Wrap(dbutil.ErrRetrieveEntity, err)
		}

		scripts = append(scripts, script)
	}

	return scripts, nil
}

func (sr scriptRepository) RetrieveScheduledCountByGroup(ctx context.Context, groupID string) (uint64, error) {
	query := `SELECT COUNT(*) FROM scripts WHERE group_id = :group_id AND scheduler IS NOT NULL;`

	params := map[string]any{"group_id": groupID}
	total, err := dbutil.Total(ctx, sr.db, query, params)
	if err != nil {
		return 0, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}

	return total, nil
}

func (sr scriptRepository) UpdateScript(ctx context.Context, script pyscripts.Script) error {
	query := `
		UPDATE scripts
		SET name = :name, description = :description, source = :source,
		    checksum = :checksum, scheduler = :scheduler, updated_at = NOW()
		WHERE id = :id;
	`

	dbs, err := toDBScript(script)
	if err != nil {
		return errors.Wrap(dbutil.ErrUpdateEntity, err)
	}

	res, err := sr.db.NamedExecContext(ctx, query, dbs)
	if err != nil {
		return handlePgError(err, dbutil.ErrUpdateEntity)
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

func (sr scriptRepository) ClearScheduler(ctx context.Context, id string, scheduler cron.Scheduler) error {
	query := `UPDATE scripts SET scheduler = NULL WHERE id = :id AND scheduler = CAST(:scheduler AS jsonb);`

	sch, err := json.Marshal(scheduler)
	if err != nil {
		return errors.Wrap(dbutil.ErrUpdateEntity, err)
	}

	params := map[string]any{"id": id, "scheduler": string(sch)}
	if _, err := sr.db.NamedExecContext(ctx, query, params); err != nil {
		return handlePgError(err, dbutil.ErrUpdateEntity)
	}

	return nil
}

func (sr scriptRepository) RemoveScripts(ctx context.Context, ids ...string) error {
	tx, err := sr.db.BeginTxx(ctx, nil)
	if err != nil {
		return errors.Wrap(dbutil.ErrRemoveEntity, err)
	}
	defer tx.Rollback()

	query := `DELETE FROM scripts WHERE id = :id;`

	for _, id := range ids {
		if _, err := tx.NamedExecContext(ctx, query, dbScript{ID: id}); err != nil {
			return errors.Wrap(dbutil.ErrRemoveEntity, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return errors.Wrap(dbutil.ErrRemoveEntity, err)
	}

	return nil
}

func (sr scriptRepository) RemoveScriptsByGroup(ctx context.Context, groupID string) error {
	query := `DELETE FROM scripts WHERE group_id = :group_id;`

	params := map[string]any{"group_id": groupID}
	if _, err := sr.db.NamedExecContext(ctx, query, params); err != nil {
		return errors.Wrap(dbutil.ErrRemoveEntity, err)
	}

	return nil
}

type dbScript struct {
	ID          string    `db:"id"`
	GroupID     string    `db:"group_id"`
	Name        string    `db:"name"`
	Description string    `db:"description"`
	Source      string    `db:"source"`
	Checksum    string    `db:"checksum"`
	Scheduler   []byte    `db:"scheduler"`
	CreatedAt   time.Time `db:"created_at"`
	UpdatedAt   time.Time `db:"updated_at"`
}

func toDBScript(s pyscripts.Script) (dbScript, error) {
	dbs := dbScript{
		ID:          s.ID,
		GroupID:     s.GroupID,
		Name:        s.Name,
		Description: s.Description,
		Source:      s.Source,
		Checksum:    s.Checksum,
	}

	if s.Scheduler.Frequency == "" {
		return dbs, nil
	}

	scheduler, err := json.Marshal(s.Scheduler)
	if err != nil {
		return dbScript{}, err
	}
	dbs.Scheduler = scheduler

	return dbs, nil
}

func toScript(dbs dbScript) (pyscripts.Script, error) {
	script := pyscripts.Script{
		ID:          dbs.ID,
		GroupID:     dbs.GroupID,
		Name:        dbs.Name,
		Description: dbs.Description,
		Source:      dbs.Source,
		Checksum:    dbs.Checksum,
		CreatedAt:   dbs.CreatedAt,
		UpdatedAt:   dbs.UpdatedAt,
	}

	if dbs.Scheduler == nil {
		return script, nil
	}

	if err := json.Unmarshal(dbs.Scheduler, &script.Scheduler); err != nil {
		return pyscripts.Script{}, err
	}

	return script, nil
}

func handlePgError(err error, wrapErr error) error {
	if pgErr, ok := err.(*pgconn.PgError); ok {
		switch pgErr.Code {
		case pgerrcode.InvalidTextRepresentation, pgerrcode.CharacterNotInRepertoire:
			return errors.Wrap(dbutil.ErrMalformedEntity, err)
		case pgerrcode.UniqueViolation:
			return errors.Wrap(dbutil.ErrConflict, err)
		case pgerrcode.ForeignKeyViolation:
			return errors.Wrap(dbutil.ErrNotFound, err)
		}
	}

	return errors.Wrap(wrapErr, err)
}
