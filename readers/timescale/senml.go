// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package timescale

import (
	"context"
	"fmt"

	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	mfreaders "github.com/MainfluxLabs/mainflux/pkg/readers"
	"github.com/MainfluxLabs/mainflux/pkg/transformers/senml"
	"github.com/MainfluxLabs/mainflux/readers"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jmoiron/sqlx"
)

var _ readers.SenMLMessageRepository = (*senmlRepository)(nil)

type senmlRepository struct {
	db         dbutil.Database
	aggregator *aggregationService
}

// NewSenMLRepository returns new TimescaleDB SenML repository.
func NewSenMLRepository(db dbutil.Database) readers.SenMLMessageRepository {
	return &senmlRepository{
		db:         db,
		aggregator: newAggregationService(db),
	}
}

func (sr *senmlRepository) Retrieve(ctx context.Context, rpm readers.SenMLPageMetadata) (readers.SenMLMessagesPage, error) {
	return sr.readAll(ctx, rpm)
}

func (sr *senmlRepository) Backup(ctx context.Context, rpm readers.SenMLPageMetadata) (readers.SenMLMessagesPage, error) {
	backup := rpm
	backup.Limit = 0
	backup.Offset = 0
	return sr.readAll(ctx, backup)
}

func (sr *senmlRepository) RetrieveCounts(ctx context.Context, thingIDs []string, q readers.MessageStatsQuery) ([]readers.MessageCount, error) {
	if len(thingIDs) == 0 {
		return []readers.MessageCount{}, nil
	}

	type messageCount struct {
		Time     int64  `db:"time"`
		Protocol string `db:"protocol"`
		ThingID  string `db:"thing_id"`
		Count    uint64 `db:"count"`
	}

	bucket := timeBucketExpr(q.AggValue, q.AggInterval, mfreaders.SenMLOrder)
	// Calendar buckets are timestamps, so they are converted to nanoseconds.
	if _, _, ok := mfreaders.FixedIntervalNs(q.AggValue, q.AggInterval); !ok {
		bucket = fmt.Sprintf("(EXTRACT(EPOCH FROM %s) * 1000000000)::BIGINT", bucket)
	}
	query := mfreaders.MessageCountsQuery(
		mfreaders.SenMLTable,
		mfreaders.SenMLOrder,
		mfreaders.SenMLThingIDType,
		bucket,
	)

	var rows []messageCount
	if err := sr.db.SelectContext(ctx, &rows, query, thingIDs, q.From, q.To); err != nil {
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

func (sr *senmlRepository) RemoveByThing(ctx context.Context, thingID string) error {
	q := `DELETE FROM senml WHERE thing_id = :thing_id;`
	params := map[string]any{"thing_id": thingID}

	if _, err := sr.db.NamedExecContext(ctx, q, params); err != nil {
		return handlePgError(err, errors.ErrDeleteMessages)
	}

	return nil
}

func (sr *senmlRepository) Remove(ctx context.Context, rpm readers.SenMLPageMetadata) error {
	condition := sr.fmtCondition(rpm)
	q := fmt.Sprintf("DELETE FROM %s %s", mfreaders.SenMLTable, condition)
	params := sr.buildQueryParams(rpm)

	if _, err := sr.db.NamedExecContext(ctx, q, params); err != nil {
		return handlePgError(err, errors.ErrDeleteMessages)
	}

	return nil
}

func (sr *senmlRepository) Restore(ctx context.Context, messages ...readers.Message) error {
	q := `INSERT INTO senml (subtopic, thing_id, protocol,
          name, unit, value, string_value, bool_value, data_value, sum,
          time, update_time, lat, lon)
          VALUES (:subtopic, :thing_id, :protocol, :name, :unit,
          :value, :string_value, :bool_value, :data_value, :sum,
          :time, :update_time, :lat, :lon);`

	senmlMsgs := make([]senml.Message, 0, len(messages))
	for _, msg := range messages {
		senmlMsg, ok := msg.(senml.Message)
		if !ok {
			return errors.Wrap(errors.ErrSaveMessages, errors.ErrInvalidMessage)
		}

		senmlMsgs = append(senmlMsgs, senmlMsg)
	}

	tx, err := sr.db.BeginTxx(ctx, nil)
	if err != nil {
		return errors.Wrap(errors.ErrSaveMessages, err)
	}

	if err := dbutil.NamedExecBatch(ctx, tx, q, senmlMsgs); err != nil {
		if rbErr := tx.Rollback(); rbErr != nil {
			return errors.Wrap(errors.ErrSaveMessages, err)
		}
		return handlePgError(err, errors.ErrSaveMessages)
	}

	if err := tx.Commit(); err != nil {
		return errors.Wrap(errors.ErrSaveMessages, err)
	}

	return nil
}

func (sr *senmlRepository) readAll(ctx context.Context, rpm readers.SenMLPageMetadata) (readers.SenMLMessagesPage, error) {
	page := readers.SenMLMessagesPage{
		SenMLPageMetadata: rpm,
		MessagesPage: readers.MessagesPage{
			Messages: []readers.Message{},
			Total:    0,
		},
	}

	params := sr.buildQueryParams(rpm)

	if rpm.AggType != "" && rpm.AggInterval != "" {
		messages, total, err := sr.aggregator.readAggregatedSenMLMessages(ctx, rpm)
		if err != nil {
			return page, err
		}
		page.Messages = messages
		page.Total = total

		return page, nil
	}

	messages, err := sr.readMessages(ctx, rpm, params)
	if err != nil {
		return page, err
	}
	page.Messages = messages

	if rpm.NoTotal {
		return page, nil
	}

	condition := sr.fmtCondition(rpm)
	q := fmt.Sprintf(`SELECT COUNT(*) FROM %s %s;`, mfreaders.SenMLTable, condition)
	total, err := dbutil.Total(ctx, sr.db, q, params)
	if err != nil {
		return page, err
	}
	page.Total = total

	return page, nil
}

func (sr *senmlRepository) readMessages(ctx context.Context, rpm readers.SenMLPageMetadata, params map[string]any) ([]readers.Message, error) {
	olq := dbutil.GetOffsetLimitQuery(rpm.Limit)
	dq := dbutil.GetDirQuery(rpm.Dir)
	condition := sr.fmtCondition(rpm)

	q := fmt.Sprintf(
		`SELECT subtopic, thing_id, protocol, name, unit, value, string_value, bool_value,
		data_value, sum, time, update_time, lat, lon
		FROM %s %s ORDER BY time %s, thing_id %s, subtopic %s, name %s %s;`,
		mfreaders.SenMLTable,
		condition,
		dq,
		dq,
		dq,
		dq,
		olq,
	)
	rows, err := sr.db.NamedQueryContext(ctx, q, params)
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

	return sr.scanMessages(rows)
}

func (sr *senmlRepository) scanMessages(rows *sqlx.Rows) ([]readers.Message, error) {
	var messages []readers.Message

	for rows.Next() {
		msg := senml.Message{}
		if err := rows.StructScan(&msg); err != nil {
			return nil, errors.Wrap(readers.ErrReadMessages, err)
		}
		messages = append(messages, msg)
	}

	return messages, nil
}

func (sr *senmlRepository) fmtCondition(rpm readers.SenMLPageMetadata) string {
	return dbutil.BuildWhereClause(mfreaders.SenMLConditions(rpm)...)
}

func (sr *senmlRepository) buildQueryParams(rpm readers.SenMLPageMetadata) map[string]any {
	return mfreaders.SenMLQueryParams(rpm)
}

func handlePgError(err error, wrapErr error) error {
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
