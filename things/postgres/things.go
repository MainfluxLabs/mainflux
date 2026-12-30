// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/things"
	"github.com/gofrs/uuid"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5/pgconn"
)

var _ things.ThingRepository = (*thingRepository)(nil)

type thingRepository struct {
	db dbutil.Database
}

// NewThingRepository instantiates a PostgreSQL implementation of thing
// repository.
func NewThingRepository(db dbutil.Database) things.ThingRepository {
	return &thingRepository{
		db: db,
	}
}

func (tr thingRepository) Save(ctx context.Context, ths ...things.Thing) ([]things.Thing, error) {
	tx, err := tr.db.BeginTxx(ctx, nil)
	if err != nil {
		return []things.Thing{}, errors.Wrap(dbutil.ErrCreateEntity, err)
	}
	defer tx.Rollback()

	q := `INSERT INTO things (id, group_id, profile_id, name, type,
			key, external_key, default_lat, default_lon, metadata)
		  VALUES (:id, :group_id, :profile_id, :name, :type,
			:key, :external_key, :default_lat, :default_lon, :metadata);`

	dbths := make([]dbThing, 0, len(ths))
	for _, thing := range ths {
		dbth, err := toDBThing(thing)
		if err != nil {
			return []things.Thing{}, errors.Wrap(dbutil.ErrCreateEntity, err)
		}

		dbths = append(dbths, dbth)
	}

	if err := dbutil.NamedExecBatch(ctx, tx, q, dbths); err != nil {
		pgErr, ok := err.(*pgconn.PgError)
		if ok {
			switch pgErr.Code {
			case pgerrcode.InvalidTextRepresentation:
				return []things.Thing{}, errors.Wrap(dbutil.ErrMalformedEntity, err)
			case pgerrcode.UniqueViolation:
				return []things.Thing{}, errors.Wrap(dbutil.ErrConflict, err)
			case pgerrcode.StringDataRightTruncationDataException:
				return []things.Thing{}, errors.Wrap(dbutil.ErrMalformedEntity, err)
			}
		}

		return []things.Thing{}, errors.Wrap(dbutil.ErrCreateEntity, err)
	}

	if err = tx.Commit(); err != nil {
		return []things.Thing{}, errors.Wrap(dbutil.ErrCreateEntity, err)
	}

	return ths, nil
}

func (tr thingRepository) Update(ctx context.Context, t things.Thing) error {
	return tr.update(ctx, t)
}

func (tr thingRepository) UpdateGroupAndProfile(ctx context.Context, t things.Thing) error {
	return tr.update(ctx, t)
}

func (tr thingRepository) RetrieveByID(ctx context.Context, id string) (things.Thing, error) {
	q := `SELECT group_id, profile_id, name, type, key,
			external_key, default_lat, default_lon, metadata
		FROM things
		WHERE id = $1;`

	dbth := dbThing{ID: id}

	if err := tr.db.QueryRowxContext(ctx, q, id).StructScan(&dbth); err != nil {
		pgErr, ok := err.(*pgconn.PgError)
		//  If there is no result or ID is in an invalid format, return ErrNotFound.
		if err == sql.ErrNoRows || ok && pgerrcode.InvalidTextRepresentation == pgErr.Code {
			return things.Thing{}, errors.Wrap(dbutil.ErrNotFound, err)
		}
		return things.Thing{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}

	return toThing(dbth)
}

func (tr thingRepository) RetrieveByKey(ctx context.Context, key things.ThingKey) (string, error) {
	query := `
		SELECT id FROM things WHERE %s = $1;	
	`
	switch key.Type {
	case things.KeyTypeInternal:
		query = fmt.Sprintf(query, "key")
	case things.KeyTypeExternal:
		query = fmt.Sprintf(query, "external_key")
	default:
		return "", apiutil.ErrInvalidThingKeyType
	}

	var id string
	if err := tr.db.QueryRowxContext(ctx, query, key.Value).Scan(&id); err != nil {
		if err == sql.ErrNoRows {
			return "", errors.Wrap(dbutil.ErrNotFound, err)
		}

		return "", errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}

	return id, nil
}

func (tr thingRepository) RetrieveGroupIDsByThings(ctx context.Context, ids []string) (map[string]string, error) {
	grIDs := make(map[string]string, len(ids))
	if len(ids) == 0 {
		return grIDs, nil
	}

	type thingGroup struct {
		ID      string `db:"id"`
		GroupID string `db:"group_id"`
	}

	query := `SELECT id, group_id FROM things WHERE id = ANY($1::uuid[]);`

	var rows []thingGroup
	if err := tr.db.SelectContext(ctx, &rows, query, ids); err != nil {
		pgErr, ok := err.(*pgconn.PgError)
		if ok && pgerrcode.InvalidTextRepresentation == pgErr.Code {
			return nil, errors.Wrap(dbutil.ErrNotFound, err)
		}
		return nil, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}

	for _, r := range rows {
		grIDs[r.ID] = r.GroupID
	}

	return grIDs, nil
}

func (tr thingRepository) RetrieveByGroups(ctx context.Context, groupIDs []string, pm things.PageMetadata) (things.ThingsPage, error) {
	if len(groupIDs) == 0 {
		return things.ThingsPage{}, nil
	}

	oq := dbutil.GetOrderQuery(pm.Order, pm.Dir, things.ThingOrderFields, "id")
	olq := dbutil.GetOffsetLimitQuery(pm.Limit)
	giq := dbutil.GetGroupIDsQuery(groupIDs)
	nq, name := dbutil.GetNameQuery(pm.Name)
	tq := typeQuery(pm.Type)
	m, mq, err := dbutil.GetMetadataQuery(pm.Metadata)
	if err != nil {
		return things.ThingsPage{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}

	whereClause := dbutil.BuildWhereClause(giq, nq, tq, mq)
	query := fmt.Sprintf(`SELECT id, group_id, profile_id, name, type,
			key, external_key, default_lat, default_lon, metadata
		FROM things %s
		ORDER BY %s %s`, whereClause, oq, olq)
	cquery := fmt.Sprintf(`SELECT COUNT(*) FROM things %s;`, whereClause)

	params := map[string]any{
		"name":     name,
		"type":     pm.Type,
		"metadata": m,
		"limit":    pm.Limit,
		"offset":   pm.Offset,
	}

	return tr.retrieve(ctx, query, cquery, params)
}

func (tr thingRepository) RetrieveIDsByGroups(ctx context.Context, groupIDs []string) ([]string, error) {
	if len(groupIDs) == 0 {
		return []string{}, nil
	}

	q := `SELECT id FROM things WHERE group_id = ANY($1::uuid[]);`

	var ids []string
	if err := tr.db.SelectContext(ctx, &ids, q, groupIDs); err != nil {
		pgErr, ok := err.(*pgconn.PgError)
		if ok && pgerrcode.InvalidTextRepresentation == pgErr.Code {
			return nil, errors.Wrap(dbutil.ErrMalformedEntity, err)
		}
		return nil, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}

	return ids, nil
}

func (tr thingRepository) BackupAll(ctx context.Context) ([]things.Thing, error) {
	query := `SELECT id, group_id, profile_id, name, type,
			key, external_key, default_lat, default_lon, metadata
		FROM things`

	var items []dbThing
	err := tr.db.SelectContext(ctx, &items, query)
	if err != nil {
		return nil, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}

	var ths []things.Thing
	for _, i := range items {
		th, err := toThing(i)
		if err != nil {
			return []things.Thing{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
		}

		ths = append(ths, th)
	}

	return ths, nil
}

func (tr thingRepository) RetrieveAll(ctx context.Context, pm things.PageMetadata) (things.ThingsPage, error) {
	oq := dbutil.GetOrderQuery(pm.Order, pm.Dir, things.ThingOrderFields, "id")
	olq := dbutil.GetOffsetLimitQuery(pm.Limit)
	nq, name := dbutil.GetNameQuery(pm.Name)
	tq := typeQuery(pm.Type)
	m, mq, err := dbutil.GetMetadataQuery(pm.Metadata)
	if err != nil {
		return things.ThingsPage{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}

	whereClause := dbutil.BuildWhereClause(nq, tq, mq)
	query := fmt.Sprintf(`SELECT id, group_id, profile_id, name, type,
			key, external_key, default_lat, default_lon, metadata
		FROM things %s
		ORDER BY %s %s`, whereClause, oq, olq)
	cquery := fmt.Sprintf(`SELECT COUNT(*) FROM things %s;`, whereClause)

	params := map[string]any{
		"name":     name,
		"type":     pm.Type,
		"metadata": m,
		"limit":    pm.Limit,
		"offset":   pm.Offset,
	}

	return tr.retrieve(ctx, query, cquery, params)
}

func (tr thingRepository) RetrieveStatsByGroups(ctx context.Context, groupIDs []string) ([]things.ThingStat, error) {
	if len(groupIDs) == 0 {
		return []things.ThingStat{}, nil
	}

	type thingStat struct {
		Type        string `db:"type"`
		ProfileID   string `db:"profile_id"`
		ProfileName string `db:"profile_name"`
		Count       uint64 `db:"count"`
	}

	query := `SELECT t.type, t.profile_id, p.name AS profile_name, COUNT(*) AS count
		FROM things t JOIN profiles p ON p.id = t.profile_id
		WHERE t.group_id = ANY($1::uuid[])
		GROUP BY t.type, t.profile_id, p.name ORDER BY t.type, p.name, t.profile_id;`

	var rows []thingStat
	if err := tr.db.SelectContext(ctx, &rows, query, groupIDs); err != nil {
		pgErr, ok := err.(*pgconn.PgError)
		if ok && pgerrcode.InvalidTextRepresentation == pgErr.Code {
			return nil, errors.Wrap(dbutil.ErrMalformedEntity, err)
		}
		return nil, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}

	stats := make([]things.ThingStat, 0, len(rows))
	for _, row := range rows {
		stat := things.ThingStat{
			Type:        row.Type,
			ProfileID:   row.ProfileID,
			ProfileName: row.ProfileName,
			Count:       row.Count,
		}
		stats = append(stats, stat)
	}

	return stats, nil
}

func (tr thingRepository) RetrieveByProfile(ctx context.Context, prID string, pm things.PageMetadata) (things.ThingsPage, error) {
	oq := dbutil.GetOrderQuery(pm.Order, pm.Dir, things.ThingOrderFields, "id")
	olq := dbutil.GetOffsetLimitQuery(pm.Limit)

	// Verify if UUID format is valid to avoid internal Postgres error
	if _, err := uuid.FromString(prID); err != nil {
		return things.ThingsPage{}, errors.Wrap(dbutil.ErrNotFound, err)
	}

	baseCondition := "profile_id = :profile_id"
	m, mq, err := dbutil.GetMetadataQuery(pm.Metadata)
	if err != nil {
		return things.ThingsPage{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}

	whereClause := dbutil.BuildWhereClause(baseCondition, mq)
	query := fmt.Sprintf(`SELECT id, group_id, profile_id, name, type,
			key, external_key, default_lat, default_lon, metadata
		FROM things %s
		ORDER BY %s %s;`, whereClause, oq, olq)
	cquery := fmt.Sprintf(`SELECT COUNT(*) FROM things %s;`, whereClause)

	params := map[string]any{
		"profile_id": prID,
		"metadata":   m,
		"limit":      pm.Limit,
		"offset":     pm.Offset,
	}

	return tr.retrieve(ctx, query, cquery, params)
}

func (tr thingRepository) Remove(ctx context.Context, ids ...string) error {
	q := `DELETE FROM things WHERE id = ANY(:ids);`
	params := map[string]any{
		"ids": ids,
	}

	if _, err := tr.db.NamedExecContext(ctx, q, params); err != nil {
		return errors.Wrap(dbutil.ErrRemoveEntity, err)
	}

	return nil
}

func (tr thingRepository) UpdateExternalKey(ctx context.Context, key, thingID string) error {
	query := `
		UPDATE things
		SET external_key = :key
		WHERE id = :thingID
	`

	params := map[string]any{
		"thingID": thingID,
		"key":     key,
	}

	res, err := tr.db.NamedExecContext(ctx, query, params)
	if err != nil {
		pgErr, ok := err.(*pgconn.PgError)
		if ok {
			switch pgErr.Code {
			case pgerrcode.InvalidTextRepresentation:
				return errors.Wrap(dbutil.ErrMalformedEntity, err)
			case pgerrcode.UniqueViolation:
				return errors.Wrap(dbutil.ErrConflict, err)
			}
		}

		return errors.Wrap(dbutil.ErrCreateEntity, err)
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

func (tr thingRepository) RemoveExternalKey(ctx context.Context, thingID string) error {
	query := `
		UPDATE things
		SET external_key = NULL
		WHERE id = :thingID
	`

	params := map[string]any{
		"thingID": thingID,
	}

	_, err := tr.db.NamedExecContext(ctx, query, params)
	if err != nil {
		pgErr, ok := err.(*pgconn.PgError)
		if ok {
			switch pgErr.Code {
			case pgerrcode.InvalidTextRepresentation:
				return errors.Wrap(dbutil.ErrMalformedEntity, err)
			}
		}

		return errors.Wrap(dbutil.ErrRemoveEntity, err)
	}

	return nil
}

func (tr thingRepository) retrieve(ctx context.Context, query, cquery string, params map[string]any) (things.ThingsPage, error) {
	rows, err := tr.db.NamedQueryContext(ctx, query, params)
	if err != nil {
		return things.ThingsPage{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}
	defer rows.Close()

	var items []things.Thing
	for rows.Next() {
		dbth := dbThing{}
		if err := rows.StructScan(&dbth); err != nil {
			return things.ThingsPage{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
		}

		th, err := toThing(dbth)
		if err != nil {
			return things.ThingsPage{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
		}

		items = append(items, th)
	}

	total, err := dbutil.Total(ctx, tr.db, cquery, params)
	if err != nil {
		return things.ThingsPage{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}

	page := things.ThingsPage{
		Things: items,
		Total:  total,
	}

	return page, nil
}

func (tr thingRepository) update(ctx context.Context, t things.Thing) error {
	var fields []string

	if t.Name != "" {
		fields = append(fields, "name = :name")
	}

	if t.Type != "" {
		fields = append(fields, "type = :type")
	}

	if t.Metadata != nil {
		fields = append(fields, "metadata = :metadata")
	}

	if t.ProfileID != "" {
		fields = append(fields, "profile_id = :profile_id")
	}

	if t.GroupID != "" {
		fields = append(fields, "group_id = :group_id")
	}

	if t.Key != "" {
		fields = append(fields, "key = :key")
	}

	if t.DefaultLocation != nil {
		fields = append(fields, "default_lat = :default_lat", "default_lon = :default_lon")
	}

	columns := strings.Join(fields, ",")
	q := fmt.Sprintf(`UPDATE things SET %s WHERE id = :id;`, columns)

	dbth, err := toDBThing(t)
	if err != nil {
		return errors.Wrap(dbutil.ErrUpdateEntity, err)
	}

	res, errdb := tr.db.NamedExecContext(ctx, q, dbth)
	if errdb != nil {
		pgErr, ok := errdb.(*pgconn.PgError)
		if ok {
			switch pgErr.Code {
			case pgerrcode.InvalidTextRepresentation:
				return errors.Wrap(dbutil.ErrMalformedEntity, errdb)
			case pgerrcode.StringDataRightTruncationDataException:
				return errors.Wrap(dbutil.ErrMalformedEntity, err)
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

type dbThing struct {
	ID          string         `db:"id"`
	GroupID     string         `db:"group_id"`
	ProfileID   string         `db:"profile_id"`
	Name        string         `db:"name"`
	Type        string         `db:"type"`
	Key         string         `db:"key"`
	ExternalKey sql.NullString `db:"external_key"`
	DefaultLat  *float64       `db:"default_lat"`
	DefaultLon  *float64       `db:"default_lon"`
	Metadata    []byte         `db:"metadata"`
}

func toDBThing(th things.Thing) (dbThing, error) {
	data := []byte("{}")
	if len(th.Metadata) > 0 {
		b, err := json.Marshal(th.Metadata)
		if err != nil {
			return dbThing{}, errors.Wrap(dbutil.ErrMalformedEntity, err)
		}
		data = b
	}

	var location things.Location
	if th.DefaultLocation != nil {
		location = *th.DefaultLocation
	}

	return dbThing{
		ID:          th.ID,
		GroupID:     th.GroupID,
		ProfileID:   th.ProfileID,
		Name:        th.Name,
		Type:        th.Type,
		Key:         th.Key,
		ExternalKey: sql.NullString{String: th.ExternalKey, Valid: len(th.ExternalKey) > 0},
		DefaultLat:  location.Lat,
		DefaultLon:  location.Lon,
		Metadata:    data,
	}, nil
}

func toThing(dbth dbThing) (things.Thing, error) {
	var metadata map[string]any
	if err := json.Unmarshal([]byte(dbth.Metadata), &metadata); err != nil {
		return things.Thing{}, errors.Wrap(dbutil.ErrMalformedEntity, err)
	}

	var defaultLocation *things.Location
	if dbth.DefaultLat != nil && dbth.DefaultLon != nil {
		defaultLocation = &things.Location{
			Lat: dbth.DefaultLat,
			Lon: dbth.DefaultLon,
		}
	}

	return things.Thing{
		ID:              dbth.ID,
		GroupID:         dbth.GroupID,
		ProfileID:       dbth.ProfileID,
		Name:            dbth.Name,
		Type:            dbth.Type,
		Key:             dbth.Key,
		ExternalKey:     dbth.ExternalKey.String,
		DefaultLocation: defaultLocation,
		Metadata:        metadata,
	}, nil
}

func typeQuery(thingType string) string {
	if thingType == "" {
		return ""
	}
	return "type = :type"
}
