// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package postgres

import (
	"context"
	"fmt"

	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	mfreaders "github.com/MainfluxLabs/mainflux/pkg/readers"
	mfjson "github.com/MainfluxLabs/mainflux/pkg/transformers/json"
	"github.com/MainfluxLabs/mainflux/readers"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jmoiron/sqlx"
)

type jsonRepository struct {
	db         dbutil.Database
	aggregator *aggregationService
}

func NewJSONRepository(db dbutil.Database) readers.JSONMessageRepository {
	return &jsonRepository{
		db:         db,
		aggregator: newAggregationService(db),
	}
}

func (jr *jsonRepository) Retrieve(ctx context.Context, rpm readers.JSONPageMetadata) (readers.JSONMessagesPage, error) {
	return jr.readAll(ctx, rpm)
}

func (jr *jsonRepository) readAll(ctx context.Context, rpm readers.JSONPageMetadata) (readers.JSONMessagesPage, error) {
	page := readers.JSONMessagesPage{
		JSONPageMetadata: rpm,
		MessagesPage: readers.MessagesPage{
			Messages: []readers.Message{},
			Total:    0,
		},
	}

	params := jr.buildQueryParams(rpm)

	if rpm.AggType != "" && rpm.AggInterval != "" {
		messages, total, err := jr.aggregator.readAggregatedJSONMessages(ctx, rpm)
		if err != nil {
			return page, err
		}
		page.Messages = messages
		page.Total = total

		return page, nil
	}

	messages, err := jr.readMessages(ctx, rpm, params)
	if err != nil {
		return page, err
	}
	page.Messages = messages

	if rpm.NoTotal {
		return page, nil
	}

	condition := jr.fmtCondition(rpm)
	query := fmt.Sprintf(`SELECT COUNT(*) FROM json %s;`, condition)
	total, err := dbutil.Total(ctx, jr.db, query, params)
	if err != nil {
		return page, err
	}
	page.Total = total

	return page, nil
}

func (jr *jsonRepository) readMessages(ctx context.Context, rpm readers.JSONPageMetadata, params map[string]any) ([]readers.Message, error) {
	olq := dbutil.GetOffsetLimitQuery(rpm.Limit)
	dq := dbutil.GetDirQuery(rpm.Dir)
	condition := jr.fmtCondition(rpm)

	query := fmt.Sprintf(
		`SELECT created, subtopic, thing_id, protocol, payload, lat, lon
		FROM json %s ORDER BY created %s, thing_id %s, subtopic %s, payload_hash %s %s;`,
		condition,
		dq,
		dq,
		dq,
		dq,
		olq,
	)
	rows, err := jr.db.NamedQueryContext(ctx, query, params)
	if err != nil {
		if pgErr, ok := err.(*pgconn.PgError); ok && pgErr.Code == pgerrcode.UndefinedTable {
			return []readers.Message{}, nil
		}
		return nil, errors.Wrap(readers.ErrReadMessages, err)
	}

	if rows == nil {
		return []readers.Message{}, nil
	}
	defer rows.Close()

	return jr.scanMessages(rows)
}

func (jr *jsonRepository) scanMessages(rows *sqlx.Rows) ([]readers.Message, error) {
	var messages []readers.Message

	for rows.Next() {
		msg := mfjson.Message{}
		if err := rows.StructScan(&msg); err != nil {
			return nil, errors.Wrap(readers.ErrReadMessages, err)
		}

		m, err := msg.ToMap()
		if err != nil {
			return nil, errors.Wrap(readers.ErrReadMessages, err)
		}
		messages = append(messages, m)
	}

	return messages, nil
}

func (jr *jsonRepository) fmtCondition(rpm readers.JSONPageMetadata) string {
	return dbutil.BuildWhereClause(mfreaders.JSONConditions(rpm)...)
}

func (jr *jsonRepository) buildQueryParams(rpm readers.JSONPageMetadata) map[string]any {
	return mfreaders.JSONQueryParams(rpm)
}

func (jr *jsonRepository) Backup(ctx context.Context, rpm readers.JSONPageMetadata) (readers.JSONMessagesPage, error) {
	return jr.readAll(ctx, rpm)
}

func (jr *jsonRepository) RetrieveCounts(ctx context.Context, thingIDs []string, q readers.MessageStatsQuery) ([]readers.MessageCount, error) {
	if len(thingIDs) == 0 {
		return []readers.MessageCount{}, nil
	}

	type messageCount struct {
		Time     int64  `db:"time"`
		Protocol string `db:"protocol"`
		ThingID  string `db:"thing_id"`
		Count    uint64 `db:"count"`
	}

	bucket := buildTruncTimeExpression(q.AggValue, q.AggInterval, mfreaders.JSONOrder)
	// Calendar buckets are timestamps, so they are converted to nanoseconds.
	if _, _, ok := mfreaders.FixedIntervalNs(q.AggValue, q.AggInterval); !ok {
		bucket = fmt.Sprintf("(EXTRACT(EPOCH FROM %s) * 1000000000)::BIGINT", bucket)
	}
	query := mfreaders.MessageCountsQuery(
		mfreaders.JSONTable,
		mfreaders.JSONOrder,
		mfreaders.JSONThingIDType,
		bucket,
	)

	var rows []messageCount
	if err := jr.db.SelectContext(ctx, &rows, query, thingIDs, q.From, q.To); err != nil {
		if pgErr, ok := err.(*pgconn.PgError); ok && pgErr.Code == pgerrcode.UndefinedTable {
			return []readers.MessageCount{}, nil
		}
		return nil, errors.Wrap(readers.ErrReadMessages, err)
	}

	counts := make([]readers.MessageCount, 0, len(rows))
	for _, row := range rows {
		count := readers.MessageCount{
			Time:     row.Time,
			Protocol: row.Protocol,
			ThingID:  row.ThingID,
			Count:    row.Count,
		}
		counts = append(counts, count)
	}

	return counts, nil
}

func (jr *jsonRepository) RemoveByThing(ctx context.Context, thingID string) error {
	q := `DELETE FROM json WHERE thing_id = :thing_id;`
	params := map[string]any{"thing_id": thingID}

	if _, err := jr.db.NamedExecContext(ctx, q, params); err != nil {
		return jr.handlePgError(err, errors.ErrDeleteMessages)
	}

	return nil
}

func (jr *jsonRepository) Remove(ctx context.Context, rpm readers.JSONPageMetadata) error {
	condition := jr.fmtCondition(rpm)
	q := fmt.Sprintf("DELETE FROM json %s", condition)
	params := jr.buildQueryParams(rpm)

	if _, err := jr.db.NamedExecContext(ctx, q, params); err != nil {
		return jr.handlePgError(err, errors.ErrDeleteMessages)
	}

	return nil
}

func (jr *jsonRepository) handlePgError(err error, wrapErr error) error {
	pgErr, ok := err.(*pgconn.PgError)
	if ok {
		switch pgErr.Code {
		case pgerrcode.UndefinedTable:
			return errors.Wrap(wrapErr, err)
		case pgerrcode.InvalidTextRepresentation:
			return errors.Wrap(wrapErr, errors.ErrInvalidMessage)
		default:
			return errors.Wrap(wrapErr, err)
		}
	}
	return errors.Wrap(wrapErr, err)
}

func (jr *jsonRepository) Restore(ctx context.Context, messages ...readers.Message) error {
	q := `INSERT INTO json (subtopic, thing_id, protocol, payload, created, lat, lon)
          VALUES (:subtopic, :thing_id, :protocol, :payload, :created, :lat, :lon);`

	jsonMsgs := make([]mfjson.Message, 0, len(messages))
	for _, msg := range messages {
		jsonMsg, ok := msg.(mfjson.Message)
		if !ok {
			return errors.Wrap(errors.ErrSaveMessages, errors.ErrInvalidMessage)
		}

		jsonMsgs = append(jsonMsgs, jsonMsg)
	}

	tx, err := jr.db.BeginTxx(ctx, nil)
	if err != nil {
		return errors.Wrap(errors.ErrSaveMessages, err)
	}

	if err := dbutil.NamedExecBatch(ctx, tx, q, jsonMsgs); err != nil {
		if rbErr := tx.Rollback(); rbErr != nil {
			return errors.Wrap(errors.ErrSaveMessages, err)
		}
		return jr.handlePgError(err, errors.ErrSaveMessages)
	}

	if err := tx.Commit(); err != nil {
		return errors.Wrap(errors.ErrSaveMessages, err)
	}

	return nil
}
