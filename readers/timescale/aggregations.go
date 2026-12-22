// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package timescale

import (
	"context"
	"fmt"
	"strings"

	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	mfreaders "github.com/MainfluxLabs/mainflux/pkg/readers"
	"github.com/MainfluxLabs/mainflux/pkg/transformers/json"
	"github.com/MainfluxLabs/mainflux/pkg/transformers/senml"
	"github.com/MainfluxLabs/mainflux/readers"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jmoiron/sqlx"
)

const (
	jsonOperator = "->"
	textOperator = "->>"
)

type aggregationService struct {
	db dbutil.Database
}

func newAggregationService(db dbutil.Database) *aggregationService {
	return &aggregationService{db: db}
}

func (as *aggregationService) readAggregatedJSONMessages(ctx context.Context, rpm readers.JSONPageMetadata) ([]readers.Message, uint64, error) {
	params := mfreaders.JSONQueryParams(rpm)
	condition := dbutil.BuildWhereClause(mfreaders.JSONConditions(rpm)...)
	bucket := timeBucketExpr(rpm.AggValue, rpm.AggInterval, mfreaders.JSONOrder)
	aggExpr := jsonAggExpr(rpm.AggType, rpm.AggFields)
	if aggExpr == "" {
		return []readers.Message{}, 0, nil
	}

	selectFields := jsonSelectFields(rpm.AggFields, rpm.AggType)
	having := jsonFilterNullFields(rpm.AggFields, rpm.AggType)

	dir := dbutil.GetDirQuery(rpm.Dir)
	olq := dbutil.GetOffsetLimitQuery(rpm.Limit)

	subquery := fmt.Sprintf(`SELECT %s AS bucket, %s%s
          FROM %s %s
          GROUP BY bucket
          HAVING %s`,
		bucket, aggExpr, jsonBucketColumns(rpm.AggType), mfreaders.JSONTable, condition, having)

	query := fmt.Sprintf(`SELECT %s FROM (%s ORDER BY bucket %s) agg %s;`, selectFields, subquery, dir, olq)

	messages, err := as.executeAggQuery(ctx, query, params, mfreaders.JSONTable)
	if err != nil {
		return []readers.Message{}, 0, err
	}

	if rpm.NoTotal {
		return messages, 0, nil
	}

	total, err := as.countAgg(ctx, subquery, params)
	if err != nil {
		return []readers.Message{}, 0, err
	}

	return messages, total, nil
}

func (as *aggregationService) readAggregatedSenMLMessages(ctx context.Context, rpm readers.SenMLPageMetadata) ([]readers.Message, uint64, error) {
	params := mfreaders.SenMLQueryParams(rpm)

	condition := dbutil.BuildWhereClause(mfreaders.SenMLConditions(rpm)...)
	bucket := timeBucketExpr(rpm.AggValue, rpm.AggInterval, mfreaders.SenMLOrder)
	aggFunc := sqlAggFunc(rpm.AggType)
	if aggFunc == "" && !isFirstLast(rpm.AggType) {
		return []readers.Message{}, 0, nil
	}
	dir := dbutil.GetDirQuery(rpm.Dir)
	olq := dbutil.GetOffsetLimitQuery(rpm.Limit)

	subquery := senmlAggSubquery(aggFunc, condition, bucket)
	if isFirstLast(rpm.AggType) {
		subquery = senmlFirstLastSubquery(rpm.AggType, condition, bucket)
	}

	query := fmt.Sprintf(`%s ORDER BY %s %s %s;`, subquery, bucket, dir, olq)

	messages, err := as.executeAggQuery(ctx, query, params, mfreaders.SenMLTable)
	if err != nil {
		return []readers.Message{}, 0, err
	}

	if rpm.NoTotal {
		return messages, 0, nil
	}

	total, err := as.countAgg(ctx, subquery, params)
	if err != nil {
		return []readers.Message{}, 0, err
	}

	return messages, total, nil
}

func senmlAggSubquery(aggFunc, condition, bucket string) string {
	return fmt.Sprintf(`SELECT
          MAX(time) AS time, MAX(CAST(subtopic AS text)) AS subtopic,
          MAX(CAST(thing_id AS text)) AS thing_id, MAX(CAST(protocol AS text)) AS protocol,
          '' AS name, '' AS unit,
          %s(value) AS value,
          CAST(NULL AS text) AS string_value, CAST(NULL AS bool) AS bool_value, CAST(NULL AS text) AS data_value,
          CAST(NULL AS float) AS sum, MAX(update_time) AS update_time
          FROM %s %s
          GROUP BY %s
          HAVING MAX(value) IS NOT NULL`,
		aggFunc, mfreaders.SenMLTable, condition, bucket)
}

func senmlFirstLastSubquery(aggType, condition, bucket string) string {
	query := `SELECT
          first(time, time) AS time,
          first(subtopic, time) AS subtopic,
          first(thing_id, time) AS thing_id,
          first(protocol, time) AS protocol,
          first(name, time) AS name,
          COALESCE(first(unit, time), '') AS unit,
          first(value, time) AS value,
          first(string_value, time) AS string_value,
          first(bool_value, time) AS bool_value,
          first(data_value, time) AS data_value,
          first(sum, time) AS sum,
          COALESCE(first(update_time, time), 0) AS update_time,
          first(lat, time) AS lat,
          first(lon, time) AS lon
          FROM %s %s
          GROUP BY %s`

	if aggType == readers.AggregationLast {
		query = `SELECT
          last(time, time) AS time,
          last(subtopic, time) AS subtopic,
          last(thing_id, time) AS thing_id,
          last(protocol, time) AS protocol,
          last(name, time) AS name,
          COALESCE(last(unit, time), '') AS unit,
          last(value, time) AS value,
          last(string_value, time) AS string_value,
          last(bool_value, time) AS bool_value,
          last(data_value, time) AS data_value,
          last(sum, time) AS sum,
          COALESCE(last(update_time, time), 0) AS update_time,
          last(lat, time) AS lat,
          last(lon, time) AS lon
          FROM %s %s
          GROUP BY %s`
	}

	return fmt.Sprintf(query, mfreaders.SenMLTable, condition, bucket)
}

func (as *aggregationService) countAgg(ctx context.Context, subquery string, params map[string]any) (uint64, error) {
	cq := fmt.Sprintf(`SELECT COUNT(*) FROM (%s) agg;`, subquery)
	return dbutil.Total(ctx, as.db, cq, params)
}

func (as *aggregationService) executeAggQuery(ctx context.Context, query string, params map[string]any, table string) ([]readers.Message, error) {
	rows, err := as.db.NamedQueryContext(ctx, query, params)
	if err != nil {
		if pgErr, ok := err.(*pgconn.PgError); ok && pgErr.Code == pgerrcode.UndefinedTable {
			return []readers.Message{}, nil
		}
		return []readers.Message{}, errors.Wrap(readers.ErrReadMessages, err)
	}

	if rows == nil {
		return []readers.Message{}, nil
	}
	defer rows.Close()

	return scanAggregatedMessages(rows, table)
}

func scanAggregatedMessages(rows *sqlx.Rows, table string) ([]readers.Message, error) {
	messages := []readers.Message{}

	switch table {
	case mfreaders.SenMLTable:
		for rows.Next() {
			msg := senml.Message{}
			if err := rows.StructScan(&msg); err != nil {
				return nil, errors.Wrap(readers.ErrReadMessages, err)
			}
			messages = append(messages, msg)
		}
	default:
		for rows.Next() {
			msg := json.Message{}
			if err := rows.StructScan(&msg); err != nil {
				return nil, errors.Wrap(readers.ErrReadMessages, err)
			}
			m, err := msg.ToMap()
			if err != nil {
				return nil, errors.Wrap(readers.ErrReadMessages, err)
			}
			messages = append(messages, m)
		}
	}

	return messages, nil
}

// timeBucketExpr builds the time_bucket() expression used to group rows.
// Fixed-duration units bucket directly on the raw nanosecond bigint column
// using TimescaleDB's integer time_bucket overload, avoiding a per-row
// to_timestamp() cast and letting Timescale bucket on the native hypertable
// partitioning column. Calendar units (month/year) have no fixed duration,
// so they fall back to bucketing on a converted timestamptz.
func timeBucketExpr(intervalVal uint64, intervalUnit, timeColumn string) string {
	if widthNs, ok := fixedIntervalNs(intervalVal, intervalUnit); ok {
		return fmt.Sprintf("time_bucket(%d, %s)", widthNs, timeColumn)
	}

	interval := fmt.Sprintf("%d %s", intervalVal, intervalUnit)
	return fmt.Sprintf("time_bucket('%s', to_timestamp(%s / 1000000000))", interval, timeColumn)
}

func fixedIntervalNs(intervalVal uint64, intervalUnit string) (uint64, bool) {
	const nanosPerSecond = 1_000_000_000

	var unitNs uint64
	switch intervalUnit {
	case mfreaders.MicrosecondInterval:
		unitNs = 1_000
	case mfreaders.MillisecondInterval:
		unitNs = 1_000_000
	case mfreaders.SecondInterval:
		unitNs = nanosPerSecond
	case mfreaders.MinuteInterval:
		unitNs = 60 * nanosPerSecond
	case mfreaders.HourInterval:
		unitNs = 3600 * nanosPerSecond
	case mfreaders.DayInterval:
		unitNs = 24 * 3600 * nanosPerSecond
	case mfreaders.WeekInterval:
		unitNs = 7 * 24 * 3600 * nanosPerSecond
	default:
		return 0, false
	}

	return intervalVal * unitNs, true
}

func sqlAggFunc(aggType string) string {
	switch aggType {
	case readers.AggregationMax:
		return strings.ToUpper(readers.AggregationMax)
	case readers.AggregationMin:
		return strings.ToUpper(readers.AggregationMin)
	case readers.AggregationAvg:
		return strings.ToUpper(readers.AggregationAvg)
	case readers.AggregationCount:
		return strings.ToUpper(readers.AggregationCount)
	default:
		return ""
	}
}

func isFirstLast(aggType string) bool {
	return aggType == readers.AggregationFirst || aggType == readers.AggregationLast
}

func jsonBucketColumns(aggType string) string {
	if isFirstLast(aggType) {
		return ""
	}

	return fmt.Sprintf(`,
                  MAX(%s) AS max_time,
                  MAX(CAST(subtopic AS text)) AS subtopic,
                  MAX(CAST(thing_id AS text)) AS thing_id,
                  MAX(CAST(protocol AS text)) AS protocol`, mfreaders.JSONOrder)
}

func jsonAggExpr(aggType string, aggFields []string) string {
	if aggType == readers.AggregationFirst {
		jsonFirstAggExpr := `first(COALESCE(payload, CAST('{}' AS jsonb)), created) AS agg_payload,
                  first(created, created) AS agg_time,
                  first(subtopic, created) AS agg_subtopic,
                  first(thing_id, created) AS agg_thing_id,
                  first(protocol, created) AS agg_protocol,
                  first(lat, created) AS agg_lat,
                  first(lon, created) AS agg_lon`
		return jsonFirstAggExpr
	}

	if aggType == readers.AggregationLast {
		jsonLastAggExpr := `last(COALESCE(payload, CAST('{}' AS jsonb)), created) AS agg_payload,
                  last(created, created) AS agg_time,
                  last(subtopic, created) AS agg_subtopic,
                  last(thing_id, created) AS agg_thing_id,
                  last(protocol, created) AS agg_protocol,
                  last(lat, created) AS agg_lat,
                  last(lon, created) AS agg_lon`
		return jsonLastAggExpr
	}

	fn := sqlAggFunc(aggType)
	if fn == "" || len(aggFields) == 0 {
		return ""
	}

	var exprs []string
	for i, field := range aggFields {
		jsonPath := buildJSONPath("payload", field, i, textOperator)
		if fn == strings.ToUpper(readers.AggregationCount) {
			exprs = append(exprs, fmt.Sprintf("%s(%s) AS agg_value_%d", fn, jsonPath, i))
		} else {
			exprs = append(exprs, fmt.Sprintf("%s(CAST(%s AS FLOAT)) AS agg_value_%d", fn, jsonPath, i))
		}
	}
	return strings.Join(exprs, ", ")
}

func jsonSelectFields(aggFields []string, aggType string) string {
	if isFirstLast(aggType) {
		const head = `agg.agg_time AS created, agg.agg_subtopic AS subtopic,
          agg.agg_thing_id AS thing_id, agg.agg_protocol AS protocol,
          agg.agg_lat AS lat, agg.agg_lon AS lon,`
		if len(aggFields) == 0 {
			return head + " agg.agg_payload AS payload"
		}

		var pairs []string
		for i, field := range aggFields {
			jsonPath := buildJSONPath("agg.agg_payload", field, i, jsonOperator)
			pairs = append(pairs, fmt.Sprintf("%s, %s", fmt.Sprintf(mfreaders.AggFieldBind, i), jsonPath))
		}
		return fmt.Sprintf("%s\n          jsonb_build_object(%s) AS payload", head, strings.Join(pairs, ", "))
	}

	var pairs []string
	for i := range aggFields {
		pairs = append(pairs, fmt.Sprintf("%s, agg.agg_value_%d", fmt.Sprintf(mfreaders.AggFieldBind, i), i))
	}

	return fmt.Sprintf(`agg.max_time AS created, agg.subtopic, agg.thing_id, agg.protocol,
          jsonb_build_object(%s) AS payload`, strings.Join(pairs, ", "))
}

func jsonFilterNullFields(aggFields []string, aggType string) string {
	if len(aggFields) == 0 {
		return "1=1"
	}

	var conditions []string
	for i, field := range aggFields {
		jsonPath := buildJSONPath("payload", field, i, textOperator)
		expr := fmt.Sprintf("CAST(%s AS FLOAT)", jsonPath)
		if isFirstLast(aggType) {
			expr = jsonPath
		}

		conditions = append(conditions, fmt.Sprintf("MAX(%s) IS NOT NULL", expr))
	}
	return strings.Join(conditions, " OR ")
}

// buildJSONPath returns the value at the dot-separated field of the JSON source.
// Profile data filters store a nested field under its dot-separated name, so an existing key
// with that name takes precedence over the path.
// The operator selects whether the value is returned as JSON or as text.
func buildJSONPath(source, field string, index int, operator string) string {
	pathOperator := "#>"
	if operator == textOperator {
		pathOperator = "#>>"
	}
	path := fmt.Sprintf("%s %s %s", source, pathOperator, fmt.Sprintf(mfreaders.AggPathBind, index))
	if !strings.Contains(field, ".") {
		return path
	}

	field = fmt.Sprintf(mfreaders.AggFieldBind, index)
	key := fmt.Sprintf("%s%s%s", source, operator, field)
	return fmt.Sprintf("CASE WHEN jsonb_exists(%s, %s) THEN %s ELSE %s END",
		source, field, key, path)
}
