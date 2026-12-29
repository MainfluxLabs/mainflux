// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package readers

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
)

const (
	JSONTable        = "json"
	JSONOrder        = "created"
	JSONThingIDType  = "text"
	SenMLTable       = "senml"
	SenMLOrder       = "time"
	SenMLThingIDType = "uuid"

	// EqualKey represents the equal comparison operator key.
	EqualKey = "eq"
	// LowerThanKey represents the lower-than comparison operator key.
	LowerThanKey = "lt"
	// LowerThanEqualKey represents the lower-than-or-equal comparison operator key.
	LowerThanEqualKey = "le"
	// GreaterThanKey represents the greater-than-or-equal comparison operator key.
	GreaterThanKey = "gt"
	// GreaterThanEqualKey represents the greater-than-or-equal comparison operator key.
	GreaterThanEqualKey = "ge"
	// StartsWithKey represents the case-insensitive starts-with comparison operator key.
	StartsWithKey = "starts_with"
	// ContainsKey represents the case-insensitive contains comparison operator key.
	ContainsKey = "contains"

	// MicrosecondInterval represents the microsecond aggregation interval unit.
	MicrosecondInterval = "microsecond"
	// MillisecondInterval represents the millisecond aggregation interval unit.
	MillisecondInterval = "millisecond"
	// SecondInterval represents the second aggregation interval unit.
	SecondInterval = "second"
	// MinuteInterval represents the minute aggregation interval unit.
	MinuteInterval = "minute"
	// HourInterval represents the hour aggregation interval unit.
	HourInterval = "hour"
	// DayInterval represents the day aggregation interval unit.
	DayInterval = "day"
	// WeekInterval represents the week aggregation interval unit.
	WeekInterval = "week"
	// MonthInterval represents the month aggregation interval unit.
	MonthInterval = "month"
	// YearInterval represents the year aggregation interval unit.
	YearInterval = "year"
)

const (
	anyPayloadPath  = "'strict $.**'"
	jsonScalarTypes = "('string', 'number', 'boolean')"
	nonNullNodeCond = "jsonb_typeof(node) <> 'null'"

	keyValuesKeyParam   = "key_val_key_%d"
	keyValuesValueParam = "key_val_value_%d"
	keyValuesKeyPath    = "CAST(:" + keyValuesKeyParam + " AS jsonpath)"
	keyValuesValueBind  = ":" + keyValuesValueParam

	aggFieldParam = "agg_field_%d"
	aggPathParam  = "agg_path_%d"
	// AggFieldBind is the text bind of the aggregation field with the given index.
	AggFieldBind = "CAST(:" + aggFieldParam + " AS text)"
	// AggPathBind is the JSON path bind of the aggregation field with the given index.
	AggPathBind = "CAST(:" + aggPathParam + " AS text[])"

	// MaxKeyValues is the maximum number of key-value pairs in one JSON messages query.
	MaxKeyValues = 10

	// areaScale makes the fixed tolerance of Postgres geometric operators negligible.
	areaScale = 1000
)

var (
	// ErrInvalidKey indicates a malformed JSON payload key.
	ErrInvalidKey = errors.New("invalid key")

	likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
)

func BaseConditions(pm domain.MessagesPageMetadata, timeColumn string) []string {
	var conds []string
	if pm.Subtopic != "" {
		conds = append(conds, "subtopic = :subtopic")
	}
	if pm.ThingID != "" {
		conds = append(conds, "thing_id = :thing_id")
	}
	if pm.Protocol != "" {
		conds = append(conds, "protocol = :protocol")
	}
	if pm.From != 0 {
		conds = append(conds, fmt.Sprintf("%s >= :from", timeColumn))
	}
	if pm.To != 0 {
		conds = append(conds, fmt.Sprintf("%s < :to", timeColumn))
	}
	if len(pm.Area) > 0 {
		conds = append(conds, "lat BETWEEN :min_lat AND :max_lat")
		conds = append(conds, "lon BETWEEN :min_lon AND :max_lon")
		conds = append(conds, fmt.Sprintf(
			"CAST(:area AS polygon) @> point(lon * %d, lat * %d)",
			areaScale,
			areaScale,
		))
	}

	return conds
}

func BaseQueryParams(pm domain.MessagesPageMetadata) map[string]any {
	params := map[string]any{
		"limit":    pm.Limit,
		"offset":   pm.Offset,
		"subtopic": pm.Subtopic,
		"thing_id": pm.ThingID,
		"protocol": pm.Protocol,
		"from":     pm.From,
		"to":       pm.To,
	}

	if len(pm.Area) > 0 {
		minLat, maxLat, minLon, maxLon := pm.Area.Bounds()
		params["min_lat"] = minLat
		params["max_lat"] = maxLat
		params["min_lon"] = minLon
		params["max_lon"] = maxLon
		params["area"] = areaParam(pm.Area)
	}

	return params
}

// areaParam writes the scaled area as a Postgres polygon, with longitude as x.
func areaParam(area domain.Area) string {
	points := make([]string, 0, len(area))
	for _, point := range area {
		lon := strconv.FormatFloat(point.Lon*areaScale, 'f', -1, 64)
		lat := strconv.FormatFloat(point.Lat*areaScale, 'f', -1, 64)
		points = append(points, fmt.Sprintf("(%s,%s)", lon, lat))
	}

	return fmt.Sprintf("(%s)", strings.Join(points, ","))
}

// ValidateArea accepts either no area or a valid area.
func ValidateArea(area domain.Area) error {
	if area != nil && !area.IsValid() {
		return apiutil.ErrInvalidQueryParams
	}

	return nil
}

// JSONConditions returns the SQL predicates common to every json read.
func JSONConditions(pm domain.JSONPageMetadata) []string {
	conds := BaseConditions(pm.MessagesPageMetadata, JSONOrder)
	return append(conds, keyValuesConditions(pm)...)
}

// JSONQueryParams returns the named parameters referenced by JSONConditions, AggFieldBind and
// AggPathBind.
func JSONQueryParams(pm domain.JSONPageMetadata) map[string]any {
	params := BaseQueryParams(pm.MessagesPageMetadata)

	for i, field := range pm.AggFields {
		params[fmt.Sprintf(aggFieldParam, i)] = field
		params[fmt.Sprintf(aggPathParam, i)] = strings.Split(field, ".")
	}

	for i, kv := range pm.KeyValues {
		params[fmt.Sprintf(keyValuesKeyParam, i)] = keyParam(kv.Key)
		if kv.Value != "" {
			params[fmt.Sprintf(keyValuesValueParam, i)] = valueParam(kv.Value, pm.Comparator)
		}
	}

	return params
}

// keyValuesConditions returns one predicate per key-value pair, so that every pair must match.
// A pair without a key matches its value against every payload node.
func keyValuesConditions(pm domain.JSONPageMetadata) []string {
	var conds []string
	for i, kv := range pm.KeyValues {
		path := fmt.Sprintf(keyValuesKeyPath, i)
		if kv.Key == "" {
			path = anyPayloadPath
		}

		nodeCond := nonNullNodeCond
		if kv.Value != "" {
			bind := fmt.Sprintf(keyValuesValueBind, i)
			nodeCond = valueCondition(pm.Comparator, kv.Value, bind)
		}

		conds = append(conds, anyPayloadNodeCondition(path, nodeCond))
	}

	return conds
}

// ParseKey converts a dot-separated JSON payload key into a strict JSON path.
// Arrays are only entered through an index: [n] for one item or [*] for any item.
func ParseKey(key string) (string, error) {
	var path strings.Builder
	path.WriteString("strict $")

	for _, part := range strings.Split(key, ".") {
		name, indexes, err := parseKeyPart(part)
		if err != nil {
			return "", err
		}

		quotedName, _ := json.Marshal(name)

		path.WriteString(".")
		path.Write(quotedName)
		path.WriteString(indexes)
	}

	return path.String(), nil
}

// parseKeyPart splits one dot-separated key part, into its field name
// and its JSON path index steps.
func parseKeyPart(part string) (string, string, error) {
	name, indexes, hasIndexes := strings.Cut(part, "[")
	if name == "" || strings.ContainsAny(name, "]\x00") {
		return "", "", ErrInvalidKey
	}

	if !hasIndexes {
		return name, "", nil
	}

	steps := "[" + indexes
	rest := steps
	for rest != "" {
		if !strings.HasPrefix(rest, "[") {
			return "", "", ErrInvalidKey
		}

		index, after, found := strings.Cut(rest[1:], "]")
		if !found {
			return "", "", ErrInvalidKey
		}

		if index != "*" && !isIndex(index) {
			return "", "", ErrInvalidKey
		}

		rest = after
	}

	return name, steps, nil
}

// isIndex reports whether index is a non-negative array position.
func isIndex(index string) bool {
	_, err := strconv.ParseUint(index, 10, 64)
	return err == nil
}

// keyParam returns the JSON path bound to a key parameter.
func keyParam(key string) any {
	path, err := ParseKey(key)
	if err != nil {
		return nil
	}

	return path
}

// anyPayloadNodeCondition matches messages where any jsonb node returned by
// the path satisfies nodeCond.
func anyPayloadNodeCondition(path, nodeCond string) string {
	return fmt.Sprintf("EXISTS (SELECT 1 FROM jsonb_path_query(payload, %s, '{}', true) AS node WHERE %s)", path, nodeCond)
}

// valueCondition matches node against the bind parameter when node is a scalar. For an
// exact match on a numeric value, number nodes are also compared numerically.
func valueCondition(comparator, value, bind string) string {
	scalarCond := fmt.Sprintf("jsonb_typeof(node) IN %s", jsonScalarTypes)

	textEqualCond := fmt.Sprintf("node #>> '{}' = %s", bind)
	numberEqualCond := fmt.Sprintf(
		"jsonb_typeof(node) = 'number' AND CAST(node #>> '{}' AS numeric) = CAST(%s AS numeric)",
		bind,
	)

	var valueCond string
	switch {
	case comparator == StartsWithKey || comparator == ContainsKey:
		valueCond = fmt.Sprintf("node #>> '{}' ILIKE %s", bind)
	case isNumber(value):
		valueCond = fmt.Sprintf("(%s OR (%s))", textEqualCond, numberEqualCond)
	default:
		valueCond = textEqualCond
	}

	return fmt.Sprintf("%s AND %s", scalarCond, valueCond)
}

// isNumber reports whether value is a plain decimal number that PostgreSQL can
// cast to numeric. Hex, Inf and NaN pass strconv.ParseFloat but not this check.
func isNumber(value string) bool {
	hasOnlyNumberChars := strings.Trim(value, "0123456789+-.eE") == ""
	if !hasOnlyNumberChars {
		return false
	}

	_, err := strconv.ParseFloat(value, 64)
	return err == nil
}

func valueParam(value, comparator string) string {
	if comparator != StartsWithKey && comparator != ContainsKey {
		return value
	}

	pattern := likeEscaper.Replace(value)

	if comparator == StartsWithKey {
		return pattern + "%"
	}

	return "%" + pattern + "%"
}

// SenMLQueryParams returns the named parameters referenced by SenMLConditions.
func SenMLQueryParams(pm domain.SenMLPageMetadata) map[string]any {
	params := BaseQueryParams(pm.MessagesPageMetadata)
	params["name"] = pm.Name
	params["value"] = pm.Value
	params["bool_value"] = pm.BoolValue
	params["string_value"] = pm.StringValue
	params["data_value"] = pm.DataValue

	return params
}

// senmlConditions returns the SQL predicates common to every senml read,
// including the aggregated ones.
func SenMLConditions(pm domain.SenMLPageMetadata) []string {
	conds := BaseConditions(pm.MessagesPageMetadata, SenMLOrder)

	if pm.Name != "" {
		conds = append(conds, "name = :name")
	}
	if pm.Value != 0 {
		conds = append(conds, fmt.Sprintf("value %s :value", ComparatorSymbol(pm.Comparator)))
	}
	if pm.BoolValue {
		conds = append(conds, "bool_value = :bool_value")
	}
	if pm.StringValue != "" {
		conds = append(conds, "string_value = :string_value")
	}
	if pm.DataValue != "" {
		conds = append(conds, "data_value = :data_value")
	}

	return conds
}

// ComparatorSymbol converts a comparison operator key into its SQL symbol.
func ComparatorSymbol(key string) string {
	switch key {
	case EqualKey:
		return "="
	case LowerThanKey:
		return "<"
	case LowerThanEqualKey:
		return "<="
	case GreaterThanKey:
		return ">"
	case GreaterThanEqualKey:
		return ">="
	default:
		return "="
	}
}

// FixedIntervalNs returns the width and the offset in nanoseconds of fixed-duration buckets.
// Calendar units (month and year) have no fixed duration.
func FixedIntervalNs(intervalVal uint64, intervalUnit string) (uint64, int64, bool) {
	const (
		nanosPerSecond = 1_000_000_000
		nanosPerDay    = 24 * 3600 * nanosPerSecond
	)

	var unitNs uint64
	var offsetNs int64
	switch intervalUnit {
	case MicrosecondInterval:
		unitNs = 1_000
	case MillisecondInterval:
		unitNs = 1_000_000
	case SecondInterval:
		unitNs = nanosPerSecond
	case MinuteInterval:
		unitNs = 60 * nanosPerSecond
	case HourInterval:
		unitNs = 3600 * nanosPerSecond
	case DayInterval:
		unitNs = nanosPerDay
	case WeekInterval:
		unitNs = 7 * nanosPerDay
		// The epoch is a Thursday, so the offset moves the week start to Monday.
		offsetNs = 4 * nanosPerDay
	default:
		return 0, 0, false
	}

	return intervalVal * unitNs, offsetNs, true
}

// MessageCountsQuery returns the query that counts messages per bucket, protocol and thing.
// It takes the thing IDs, the start and the end of the time range as $1, $2 and $3.
func MessageCountsQuery(table, timeColumn, thingIDType, bucket string) string {
	return fmt.Sprintf(
		`SELECT %s AS time, COALESCE(protocol, '') AS protocol, thing_id, COUNT(*) AS count
		FROM %s
		WHERE thing_id = ANY($1::%s[]) AND %s >= $2 AND %s < $3
		GROUP BY 1, 2, 3
		ORDER BY 1;`,
		bucket,
		table,
		thingIDType,
		timeColumn,
		timeColumn,
	)
}
