// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package postgres

import (
	"testing"

	mfreaders "github.com/MainfluxLabs/mainflux/pkg/readers"
	"github.com/MainfluxLabs/mainflux/readers"
	"github.com/stretchr/testify/assert"
)

func TestBuildJSONPath(t *testing.T) {
	cases := []struct {
		desc  string
		field string
		index int
		res   string
	}{
		{
			desc:  "single field",
			field: "temperature",
			index: 0,
			res:   "payload #>> CAST(:agg_path_0 AS text[])",
		},
		{
			desc:  "nested field by its name or path",
			field: "sensor.temperature",
			index: 1,
			res: "CASE WHEN jsonb_exists(payload, CAST(:agg_field_1 AS text)) " +
				"THEN payload->>CAST(:agg_field_1 AS text) " +
				"ELSE payload #>> CAST(:agg_path_1 AS text[]) END",
		},
	}

	for _, tc := range cases {
		t.Run(tc.desc, func(t *testing.T) {
			result := buildJSONPath("payload", tc.field, tc.index)
			assert.Equal(t, tc.res, result)
		})
	}
}

func TestBuildJSONSelect(t *testing.T) {
	cases := []struct {
		desc      string
		aggFields []string
		resPart   string
	}{
		{
			desc:      "empty fields",
			aggFields: []string{},
			resPart:   "CAST('{}' AS jsonb) as payload",
		},
		{
			desc:      "single field",
			aggFields: []string{"temperature"},
			resPart:   "jsonb_build_object(CAST(:agg_field_0 AS text), ia.agg_value_0)",
		},
		{
			desc:      "multiple fields",
			aggFields: []string{"temperature", "humidity"},
			resPart: "jsonb_build_object(CAST(:agg_field_0 AS text), ia.agg_value_0, " +
				"CAST(:agg_field_1 AS text), ia.agg_value_1)",
		},
	}

	for _, tc := range cases {
		t.Run(tc.desc, func(t *testing.T) {
			result := buildJSONSelect(tc.aggFields)
			assert.Contains(t, result, tc.resPart)
			assert.Contains(t, result, "ia.max_time as created")
		})
	}
}

func TestBuildTruncTimeExpression(t *testing.T) {
	cases := []struct {
		desc         string
		intervalVal  uint64
		intervalUnit string
		timeColumn   string
		resPart      string
	}{
		{
			desc:         "single hour",
			intervalVal:  1,
			intervalUnit: "hour",
			timeColumn:   "time",
			resPart:      "(time - mod(mod(time - 0, 3600000000000) + 3600000000000, 3600000000000))",
		},
		{
			desc:         "multiple hours",
			intervalVal:  5,
			intervalUnit: "hour",
			timeColumn:   "time",
			resPart:      "(time - mod(mod(time - 0, 18000000000000) + 18000000000000, 18000000000000))",
		},
		{
			desc:         "single day",
			intervalVal:  1,
			intervalUnit: "day",
			timeColumn:   "created",
			resPart:      "(created - mod(mod(created - 0, 86400000000000) + 86400000000000, 86400000000000))",
		},
		{
			desc:         "single week starts on Monday",
			intervalVal:  1,
			intervalUnit: "week",
			timeColumn:   "time",
			resPart:      "(time - mod(mod(time - 345600000000000, 604800000000000) + 604800000000000, 604800000000000))",
		},
		{
			desc:         "multiple weeks start on Monday",
			intervalVal:  2,
			intervalUnit: "week",
			timeColumn:   "created",
			resPart:      "(created - mod(mod(created - 345600000000000, 1209600000000000) + 1209600000000000, 1209600000000000))",
		},
		{
			desc:         "single millisecond",
			intervalVal:  1,
			intervalUnit: "millisecond",
			timeColumn:   "time",
			resPart:      "(time - mod(mod(time - 0, 1000000) + 1000000, 1000000))",
		},
		{
			desc:         "single month",
			intervalVal:  1,
			intervalUnit: "month",
			timeColumn:   "time",
			resPart:      "date_trunc('month', to_timestamp(time / 1000000000))",
		},
		{
			desc:         "multiple months",
			intervalVal:  3,
			intervalUnit: "month",
			timeColumn:   "created",
			resPart:      "interval '3 months'",
		},
	}

	for _, tc := range cases {
		t.Run(tc.desc, func(t *testing.T) {
			result := buildTruncTimeExpression(tc.intervalVal, tc.intervalUnit, tc.timeColumn)
			assert.Contains(t, result, tc.resPart)
		})
	}
}

func TestBuildTimeJoinCondition(t *testing.T) {
	qp := queryParams{
		aggValue:    1,
		aggInterval: "hour",
		timeColumn:  "time",
	}

	result := buildTimeJoinCondition(qp)

	assert.Contains(t, result, "ti.interval_time")
	assert.Contains(t, result, "m.time")
}

func TestBuildTimeIntervals(t *testing.T) {
	cases := []struct {
		desc        string
		qp          queryParams
		resPart     string
		notContains string
	}{
		{
			desc: "with limit",
			qp: queryParams{
				table:       mfreaders.SenMLTable,
				timeColumn:  mfreaders.SenMLOrder,
				aggValue:    1,
				aggInterval: "hour",
				limit:       100,
				dir:         "desc",
			},
			resPart: "LIMIT 100",
		},
		{
			desc: "without limit",
			qp: queryParams{
				table:       mfreaders.SenMLTable,
				timeColumn:  mfreaders.SenMLOrder,
				aggValue:    1,
				aggInterval: "hour",
				limit:       0,
				dir:         "asc",
			},
			notContains: "LIMIT",
		},
		{
			desc: "with condition",
			qp: queryParams{
				table:       mfreaders.SenMLTable,
				timeColumn:  mfreaders.SenMLOrder,
				condition:   "WHERE thing_id = :thing_id",
				aggValue:    1,
				aggInterval: "hour",
			},
			resPart: "WHERE thing_id = :thing_id",
		},
	}

	for _, tc := range cases {
		t.Run(tc.desc, func(t *testing.T) {
			result := buildTimeIntervals(tc.qp)
			assert.Contains(t, result, "SELECT DISTINCT")
			assert.Contains(t, result, tc.qp.table)
			switch {
			case tc.notContains != "":
				assert.NotContains(t, result, tc.notContains)
			case tc.resPart != "":
				assert.Contains(t, result, tc.resPart)
			}
		})
	}
}

func TestNewAggStrategy(t *testing.T) {
	max := sqlAggFunc("MAX")
	min := sqlAggFunc("MIN")
	avg := sqlAggFunc("AVG")
	count := sqlAggFunc("COUNT")
	sum := sqlAggFunc("SUM")
	first := firstStrategy{}
	last := lastStrategy{}

	cases := []struct {
		desc    string
		aggType string
		res     interface{}
	}{
		{
			desc:    "max",
			aggType: readers.AggregationMax,
			res:     max,
		},
		{
			desc:    "min",
			aggType: readers.AggregationMin,
			res:     min,
		},
		{
			desc:    "avg",
			aggType: readers.AggregationAvg,
			res:     avg,
		},
		{
			desc:    "count",
			aggType: readers.AggregationCount,
			res:     count,
		},
		{
			desc:    "sum",
			aggType: readers.AggregationSum,
			res:     sum,
		},
		{
			desc:    "first",
			aggType: readers.AggregationFirst,
			res:     first,
		},
		{
			desc:    "last",
			aggType: readers.AggregationLast,
			res:     last,
		},
		{
			desc:    "invalid",
			aggType: "invalid",
			res:     nil,
		},
		{
			desc:    "empty",
			aggType: "",
			res:     nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.desc, func(t *testing.T) {
			result := newAggStrategy(tc.aggType)
			switch {
			case tc.res == nil:
				assert.Nil(t, result)
			default:
				assert.Equal(t, tc.res, result)
			}
		})
	}
}

func TestSqlAggFuncSelectedFields(t *testing.T) {
	cases := []struct {
		desc    string
		fn      sqlAggFunc
		qp      queryParams
		resPart string
	}{
		{
			desc: "senml max",
			fn:   sqlAggFunc("MAX"),
			qp: queryParams{
				table: mfreaders.SenMLTable,
			},
			resPart: "ia.agg_value as value",
		},
		{
			desc: "senml sum",
			fn:   sqlAggFunc("SUM"),
			qp: queryParams{
				table: mfreaders.SenMLTable,
			},
			resPart: "ia.agg_value as value",
		},
		{
			desc: "json table",
			fn:   sqlAggFunc("MAX"),
			qp: queryParams{
				table:     mfreaders.JSONTable,
				aggFields: []string{"temperature"},
			},
			resPart: "jsonb_build_object",
		},
		{
			desc: "json table empty fields",
			fn:   sqlAggFunc("MAX"),
			qp: queryParams{
				table:     mfreaders.JSONTable,
				aggFields: []string{},
			},
			resPart: "CAST('{}' AS jsonb)",
		},
	}

	for _, tc := range cases {
		t.Run(tc.desc, func(t *testing.T) {
			result := tc.fn.selectedFields(tc.qp)
			assert.Contains(t, result, tc.resPart)
		})
	}
}

func TestFirstLastSelectedFields(t *testing.T) {
	cases := []struct {
		desc      string
		aggFields []string
		resPart   string
	}{
		{
			desc:      "single field",
			aggFields: []string{"temperature"},
			resPart: "jsonb_build_object(CAST(:agg_field_0 AS text), " +
				"ia.agg_payload #>> CAST(:agg_path_0 AS text[]))",
		},
		{
			desc:      "nested field by its name or path",
			aggFields: []string{"temperature.value"},
			resPart: "jsonb_build_object(CAST(:agg_field_0 AS text), " +
				"CASE WHEN jsonb_exists(ia.agg_payload, CAST(:agg_field_0 AS text)) " +
				"THEN ia.agg_payload->>CAST(:agg_field_0 AS text) " +
				"ELSE ia.agg_payload #>> CAST(:agg_path_0 AS text[]) END)",
		},
	}

	for _, tc := range cases {
		t.Run(tc.desc, func(t *testing.T) {
			result := firstLastSelectedFields(queryParams{aggFields: tc.aggFields})
			assert.Contains(t, result, tc.resPart)
		})
	}
}

func TestSqlAggFuncAggregateExpr(t *testing.T) {
	cases := []struct {
		desc    string
		fn      sqlAggFunc
		qp      queryParams
		resPart string
		isEmpty bool
	}{
		{
			desc: "empty agg fields",
			fn:   sqlAggFunc("MAX"),
			qp: queryParams{
				aggFields: []string{},
			},
			isEmpty: true,
		},
		{
			desc: "senml max",
			fn:   sqlAggFunc("MAX"),
			qp: queryParams{
				table:     mfreaders.SenMLTable,
				aggFields: []string{"value"},
			},
			resPart: "MAX(m.value) as agg_value",
		},
		{
			desc: "senml min",
			fn:   sqlAggFunc("MIN"),
			qp: queryParams{
				table:     mfreaders.SenMLTable,
				aggFields: []string{"value"},
			},
			resPart: "MIN(m.value) as agg_value",
		},
		{
			desc: "senml avg",
			fn:   sqlAggFunc("AVG"),
			qp: queryParams{
				table:     mfreaders.SenMLTable,
				aggFields: []string{"value"},
			},
			resPart: "AVG(m.value) as agg_value",
		},
		{
			desc: "senml count",
			fn:   sqlAggFunc("COUNT"),
			qp: queryParams{
				table:     mfreaders.SenMLTable,
				aggFields: []string{"value"},
			},
			resPart: "COUNT(m.value) as agg_value",
		},
		{
			desc: "senml sum",
			fn:   sqlAggFunc("SUM"),
			qp: queryParams{
				table:     mfreaders.SenMLTable,
				aggFields: []string{"value"},
			},
			resPart: "SUM(m.value) as agg_value",
		},
		{
			desc: "json max",
			fn:   sqlAggFunc("MAX"),
			qp: queryParams{
				table:     mfreaders.JSONTable,
				aggFields: []string{"temperature"},
			},
			resPart: "MAX(CAST(m.payload #>> CAST(:agg_path_0 AS text[]) as FLOAT)) as agg_value_0",
		},
		{
			desc: "json min",
			fn:   sqlAggFunc("MIN"),
			qp: queryParams{
				table:     mfreaders.JSONTable,
				aggFields: []string{"temperature"},
			},
			resPart: "MIN(CAST(m.payload #>> CAST(:agg_path_0 AS text[]) as FLOAT)) as agg_value_0",
		},
		{
			desc: "json avg",
			fn:   sqlAggFunc("AVG"),
			qp: queryParams{
				table:     mfreaders.JSONTable,
				aggFields: []string{"temperature"},
			},
			resPart: "AVG(CAST(m.payload #>> CAST(:agg_path_0 AS text[]) as FLOAT)) as agg_value_0",
		},
		{
			desc: "json count",
			fn:   sqlAggFunc("COUNT"),
			qp: queryParams{
				table:     mfreaders.JSONTable,
				aggFields: []string{"temperature"},
			},
			resPart: "COUNT(m.payload #>> CAST(:agg_path_0 AS text[])) as agg_value_0",
		},
		{
			desc: "json sum",
			fn:   sqlAggFunc("SUM"),
			qp: queryParams{
				table:     mfreaders.JSONTable,
				aggFields: []string{"temperature"},
			},
			resPart: "SUM(CAST(m.payload #>> CAST(:agg_path_0 AS text[]) as FLOAT)) as agg_value_0",
		},
	}

	for _, tc := range cases {
		t.Run(tc.desc, func(t *testing.T) {
			result := tc.fn.aggregateExpr(tc.qp)
			if tc.isEmpty {
				assert.Empty(t, result)
			} else {
				assert.Contains(t, result, tc.resPart)
			}
		})
	}
}

func TestBaseConditions(t *testing.T) {
	cases := []struct {
		desc       string
		subtopic   string
		thingID    string
		protocol   string
		from       int64
		to         int64
		timeColumn string
		res        []string
	}{
		{
			desc:       "empty filter",
			timeColumn: "time",
			res:        nil,
		},
		{
			desc:       "all fields",
			subtopic:   "sub",
			thingID:    "thing",
			protocol:   "mqtt",
			from:       1000,
			to:         2000,
			timeColumn: "time",
			res: []string{
				"subtopic = :subtopic",
				"thing_id = :thing_id",
				"protocol = :protocol",
				"time >= :from",
				"time < :to",
			},
		},
		{
			desc:       "partial fields",
			thingID:    "thing",
			from:       1000,
			timeColumn: "created",
			res: []string{
				"thing_id = :thing_id",
				"created >= :from",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.desc, func(t *testing.T) {
			result := mfreaders.BaseConditions(readers.MessagesPageMetadata{
				Subtopic: tc.subtopic,
				ThingID:  tc.thingID,
				Protocol: tc.protocol,
				From:     tc.from,
				To:       tc.to,
			}, tc.timeColumn)
			assert.Equal(t, tc.res, result)
		})
	}
}

func TestJsonConditions(t *testing.T) {
	pm := readers.JSONPageMetadata{
		MessagesPageMetadata: readers.MessagesPageMetadata{
			Subtopic: "test",
			ThingID:  "thing1",
			From:     1000,
		},
	}

	result := mfreaders.BaseConditions(pm.MessagesPageMetadata, mfreaders.JSONOrder)

	assert.Contains(t, result, "subtopic = :subtopic")
	assert.Contains(t, result, "thing_id = :thing_id")
	assert.Contains(t, result, "created >= :from")
}

func TestSenmlConditions(t *testing.T) {
	cases := []struct {
		desc    string
		pm      readers.SenMLPageMetadata
		resPart string
	}{
		{
			desc: "with name",
			pm: readers.SenMLPageMetadata{
				Name: "temperature",
			},
			resPart: "name = :name",
		},
		{
			desc: "with value",
			pm: readers.SenMLPageMetadata{
				Value:      5.0,
				Comparator: "gt",
			},
			resPart: "value > :value",
		},
		{
			desc: "with bool value",
			pm: readers.SenMLPageMetadata{
				BoolValue: true,
			},
			resPart: "bool_value = :bool_value",
		},
		{
			desc: "with string value",
			pm: readers.SenMLPageMetadata{
				StringValue: "test",
			},
			resPart: "string_value = :string_value",
		},
		{
			desc: "with data value",
			pm: readers.SenMLPageMetadata{
				DataValue: "data",
			},
			resPart: "data_value = :data_value",
		},
	}

	for _, tc := range cases {
		t.Run(tc.desc, func(t *testing.T) {
			result := mfreaders.SenMLConditions(tc.pm)
			assert.Contains(t, result, tc.resPart)
		})
	}
}

func TestBuildAggQuery(t *testing.T) {
	qp := queryParams{
		table:            mfreaders.SenMLTable,
		timeColumn:       mfreaders.SenMLOrder,
		aggValue:         1,
		aggInterval:      "hour",
		aggFields:        []string{"value"},
		aggType:          readers.AggregationMax,
		conditionForJoin: "AND thing_id = :thing_id",
		dir:              "desc",
	}
	strategy := sqlAggFunc("MAX")

	result := buildAggQuery(qp, strategy)

	assert.Contains(t, result, "WITH time_intervals AS")
	assert.Contains(t, result, "interval_aggs AS")
	assert.Contains(t, result, "MAX(m.value) as agg_value")
	assert.Contains(t, result, "LEFT JOIN senml m ON")
	assert.Contains(t, result, "ORDER BY ia.interval_time")
}

func TestBuildAggCountQuery(t *testing.T) {
	qp := queryParams{
		table:            mfreaders.SenMLTable,
		timeColumn:       mfreaders.SenMLOrder,
		aggValue:         1,
		aggInterval:      "hour",
		aggFields:        []string{"value"},
		conditionForJoin: "AND thing_id = :thing_id",
	}

	result := buildAggCountQuery(qp)

	assert.Contains(t, result, "WITH time_intervals AS")
	assert.Contains(t, result, "SELECT COUNT(*) FROM")
	assert.Contains(t, result, "LEFT JOIN senml m ON")
}
