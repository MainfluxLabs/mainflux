// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package messages

import (
	"strings"

	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	mfreaders "github.com/MainfluxLabs/mainflux/pkg/readers"
	"github.com/MainfluxLabs/mainflux/readers"
)

const (
	maxLimitSize = 1000
	// maxStatsBuckets limits the number of buckets of one message stats request.
	maxStatsBuckets = 1000
)

type listSenMLMessagesReq struct {
	token    string
	thingKey domain.ThingKey
	pageMeta readers.SenMLPageMetadata
}

func (req listSenMLMessagesReq) validate() error {
	err := apiutil.ValidateThingKey(req.thingKey)
	if req.token == "" && err != nil {
		return apiutil.ErrMissingAuth
	}

	if req.pageMeta.Limit > maxLimitSize {
		return apiutil.ErrLimitSize
	}

	if err := validateDir(req.pageMeta.Dir); err != nil {
		return err
	}

	if req.pageMeta.Comparator != "" &&
		req.pageMeta.Comparator != mfreaders.EqualKey &&
		req.pageMeta.Comparator != mfreaders.LowerThanKey &&
		req.pageMeta.Comparator != mfreaders.LowerThanEqualKey &&
		req.pageMeta.Comparator != mfreaders.GreaterThanKey &&
		req.pageMeta.Comparator != mfreaders.GreaterThanEqualKey {
		return apiutil.ErrInvalidComparator
	}

	if err := validateAggregation(
		req.pageMeta.AggType,
		req.pageMeta.AggInterval,
		req.pageMeta.AggValue,
		req.pageMeta.AggFields,
	); err != nil {
		return err
	}

	if err := mfreaders.ValidateArea(req.pageMeta.Area); err != nil {
		return err
	}

	return nil
}

type listJSONMessagesReq struct {
	token    string
	thingKey domain.ThingKey
	pageMeta readers.JSONPageMetadata
}

func (req listJSONMessagesReq) validate() error {
	err := apiutil.ValidateThingKey(req.thingKey)
	if req.token == "" && err != nil {
		return apiutil.ErrMissingAuth
	}

	if req.pageMeta.Limit > maxLimitSize {
		return apiutil.ErrLimitSize
	}

	if err := validateDir(req.pageMeta.Dir); err != nil {
		return err
	}

	if err := validateAggregation(
		req.pageMeta.AggType,
		req.pageMeta.AggInterval,
		req.pageMeta.AggValue,
		req.pageMeta.AggFields,
	); err != nil {
		return err
	}

	if err := mfreaders.ValidateArea(req.pageMeta.Area); err != nil {
		return err
	}

	if err := validatePayloadFilter(req.pageMeta); err != nil {
		return err
	}

	return nil
}

type exportSenMLMessagesReq struct {
	token         string
	convertFormat string
	timeFormat    string
	pageMeta      readers.SenMLPageMetadata
}

func (req exportSenMLMessagesReq) validate() error {
	if req.token == "" {
		return apiutil.ErrBearerToken
	}

	if req.convertFormat != jsonFormat && req.convertFormat != csvFormat {
		return apiutil.ErrInvalidQueryParams
	}

	if err := validateAggregation(
		req.pageMeta.AggType,
		req.pageMeta.AggInterval,
		req.pageMeta.AggValue,
		req.pageMeta.AggFields,
	); err != nil {
		return err
	}

	if err := mfreaders.ValidateArea(req.pageMeta.Area); err != nil {
		return err
	}

	if err := validateDir(req.pageMeta.Dir); err != nil {
		return err
	}

	return nil
}

type exportJSONMessagesReq struct {
	token         string
	convertFormat string
	timeFormat    string
	pageMeta      readers.JSONPageMetadata
}

func (req exportJSONMessagesReq) validate() error {
	if req.token == "" {
		return apiutil.ErrBearerToken
	}

	if req.convertFormat != jsonFormat && req.convertFormat != csvFormat {
		return apiutil.ErrInvalidQueryParams
	}

	if err := validateAggregation(
		req.pageMeta.AggType,
		req.pageMeta.AggInterval,
		req.pageMeta.AggValue,
		req.pageMeta.AggFields,
	); err != nil {
		return err
	}

	if err := mfreaders.ValidateArea(req.pageMeta.Area); err != nil {
		return err
	}

	if err := validateDir(req.pageMeta.Dir); err != nil {
		return err
	}

	return nil
}

type deleteAllSenMLMessagesReq struct {
	token    string
	thingKey domain.ThingKey
	pageMeta readers.SenMLPageMetadata
}

func (req deleteAllSenMLMessagesReq) validate() error {
	err := apiutil.ValidateThingKey(req.thingKey)
	if req.token == "" && err != nil {
		return apiutil.ErrMissingAuth
	}

	return mfreaders.ValidateArea(req.pageMeta.Area)
}

type deleteAllJSONMessagesReq struct {
	token    string
	thingKey domain.ThingKey
	pageMeta readers.JSONPageMetadata
}

func (req deleteAllJSONMessagesReq) validate() error {
	err := apiutil.ValidateThingKey(req.thingKey)
	if req.token == "" && err != nil {
		return apiutil.ErrMissingAuth
	}

	return mfreaders.ValidateArea(req.pageMeta.Area)
}

type deleteJSONMessagesReq struct {
	token    string
	pageMeta readers.JSONPageMetadata
}

func (req deleteJSONMessagesReq) validate() error {
	if req.token == "" {
		return apiutil.ErrBearerToken
	}

	if req.pageMeta.ThingID == "" {
		return apiutil.ErrMissingThingID
	}

	return mfreaders.ValidateArea(req.pageMeta.Area)
}

type deleteSenMLMessagesReq struct {
	token    string
	pageMeta readers.SenMLPageMetadata
}

func (req deleteSenMLMessagesReq) validate() error {
	if req.token == "" {
		return apiutil.ErrBearerToken
	}

	if req.pageMeta.ThingID == "" {
		return apiutil.ErrMissingThingID
	}

	return mfreaders.ValidateArea(req.pageMeta.Area)
}

type searchJSONMessagesReq struct {
	token             string
	jsonPageMetadatas []readers.JSONPageMetadata
}

func (req searchJSONMessagesReq) validate() error {
	if req.token == "" {
		return apiutil.ErrBearerToken
	}

	if len(req.jsonPageMetadatas) == 0 {
		return apiutil.ErrEmptyList
	}

	for i := range req.jsonPageMetadatas {
		if err := validateSearchParams(req.jsonPageMetadatas[i].MessagesPageMetadata); err != nil {
			return err
		}

		if err := validatePayloadFilter(req.jsonPageMetadatas[i]); err != nil {
			return err
		}
	}
	return nil
}

type searchSenMLMessagesReq struct {
	token              string
	senmlPageMetadatas []readers.SenMLPageMetadata
}

func (req searchSenMLMessagesReq) validate() error {
	if req.token == "" {
		return apiutil.ErrBearerToken
	}

	if len(req.senmlPageMetadatas) == 0 {
		return apiutil.ErrEmptyList
	}

	for i := range req.senmlPageMetadatas {
		if err := validateSearchParams(req.senmlPageMetadatas[i].MessagesPageMetadata); err != nil {
			return err
		}

		if req.senmlPageMetadatas[i].Comparator != "" &&
			req.senmlPageMetadatas[i].Comparator != mfreaders.EqualKey &&
			req.senmlPageMetadatas[i].Comparator != mfreaders.LowerThanKey &&
			req.senmlPageMetadatas[i].Comparator != mfreaders.LowerThanEqualKey &&
			req.senmlPageMetadatas[i].Comparator != mfreaders.GreaterThanKey &&
			req.senmlPageMetadatas[i].Comparator != mfreaders.GreaterThanEqualKey {
			return apiutil.ErrInvalidComparator
		}
	}
	return nil
}

type viewMessageStatsByGroupReq struct {
	token   string
	groupID string
	query   readers.MessageStatsQuery
}

func (req viewMessageStatsByGroupReq) validate() error {
	if req.token == "" {
		return apiutil.ErrBearerToken
	}

	if req.groupID == "" {
		return apiutil.ErrMissingGroupID
	}

	return validateMessageStatsQuery(req.query)
}

type viewMessageStatsByOrgReq struct {
	token string
	orgID string
	query readers.MessageStatsQuery
}

func (req viewMessageStatsByOrgReq) validate() error {
	if req.token == "" {
		return apiutil.ErrBearerToken
	}

	if req.orgID == "" {
		return apiutil.ErrMissingOrgID
	}

	return validateMessageStatsQuery(req.query)
}

func validateMessageStatsQuery(q readers.MessageStatsQuery) error {
	if q.From <= 0 || q.To <= q.From {
		return apiutil.ErrInvalidQueryParams
	}

	if q.AggValue == 0 || !isValidAggInterval(q.AggInterval, q.AggValue) {
		return errors.Wrap(apiutil.ErrInvalidQueryParams, apiutil.ErrInvalidAggInterval)
	}

	widthNs, _, isFixed := mfreaders.FixedIntervalNs(q.AggValue, q.AggInterval)
	if !isFixed {
		return nil
	}

	bucketCount := uint64(q.To-q.From) / widthNs
	if bucketCount > maxStatsBuckets {
		return apiutil.ErrInvalidQueryParams
	}

	return nil
}

func validateSearchParams(pm readers.MessagesPageMetadata) error {
	if pm.Limit > maxLimitSize {
		return apiutil.ErrLimitSize
	}

	if err := validateDir(pm.Dir); err != nil {
		return err
	}

	if err := mfreaders.ValidateArea(pm.Area); err != nil {
		return err
	}

	return validateAggregation(pm.AggType, pm.AggInterval, pm.AggValue, pm.AggFields)
}

func validateAggregation(aggType, aggInterval string, aggValue uint64, aggFields []string) error {
	if aggInterval == "" || aggType == "" {
		return nil
	}

	for _, field := range aggFields {
		if field == "" || strings.ContainsRune(field, 0) {
			return apiutil.ErrInvalidQueryParams
		}
	}

	if !isValidAggInterval(aggInterval, aggValue) {
		return apiutil.ErrInvalidAggInterval
	}

	switch aggType {
	case readers.AggregationMin, readers.AggregationMax, readers.AggregationAvg, readers.AggregationCount,
		readers.AggregationSum, readers.AggregationFirst, readers.AggregationLast:
		return nil
	default:
		return apiutil.ErrInvalidAggType
	}
}

func validatePayloadFilter(pm readers.JSONPageMetadata) error {
	if len(pm.KeyValues) > mfreaders.MaxKeyValues {
		return apiutil.ErrInvalidQueryParams
	}

	hasValue := false
	for _, kv := range pm.KeyValues {
		if kv.Key == "" && kv.Value == "" {
			return apiutil.ErrInvalidQueryParams
		}

		if kv.Key != "" {
			if _, err := mfreaders.ParseKey(kv.Key); err != nil {
				return apiutil.ErrInvalidQueryParams
			}
		}

		if kv.Value != "" {
			hasValue = true
		}
	}

	if !hasValue {
		if pm.Comparator != "" {
			return apiutil.ErrInvalidQueryParams
		}

		return nil
	}

	switch pm.Comparator {
	case "", mfreaders.EqualKey, mfreaders.StartsWithKey, mfreaders.ContainsKey:
		return nil
	default:
		return apiutil.ErrInvalidComparator
	}
}

func validateDir(dir string) error {
	if dir == "" || dir == apiutil.AscDir || dir == apiutil.DescDir {
		return nil
	}
	return apiutil.ErrInvalidDirection
}

func isValidAggInterval(aggInterval string, aggValue uint64) bool {
	var maxValue uint64

	switch aggInterval {
	case mfreaders.MicrosecondInterval:
		maxValue = 1000
	case mfreaders.MillisecondInterval:
		maxValue = 1000
	case mfreaders.SecondInterval:
		maxValue = 60
	case mfreaders.MinuteInterval:
		maxValue = 60
	case mfreaders.HourInterval:
		maxValue = 24
	case mfreaders.DayInterval:
		maxValue = 31
	case mfreaders.WeekInterval:
		maxValue = 52
	case mfreaders.MonthInterval:
		maxValue = 12
	case mfreaders.YearInterval:
		maxValue = 10
	default:
		return false
	}

	return aggValue <= maxValue
}
