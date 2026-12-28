// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package messages

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
	"github.com/MainfluxLabs/mainflux/pkg/authn"
	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/readers"
	"github.com/go-kit/kit/endpoint"
	kitot "github.com/go-kit/kit/tracing/opentracing"
	kithttp "github.com/go-kit/kit/transport/http"
	"github.com/go-zoo/bone"
	"github.com/opentracing/opentracing-go"
)

const (
	octetStreamContentType = "application/octet-stream"
	subtopicKey            = "subtopic"
	protocolKey            = "protocol"
	vKey                   = "v"
	vsKey                  = "vs"
	vdKey                  = "vd"
	vbKey                  = "vb"
	comparatorKey          = "comparator"
	convertKey             = "convert"
	keyValKey              = "key_val"
	aggIntervalKey         = "agg_interval"
	aggValueKey            = "agg_value"
	aggTypeKey             = "agg_type"
	aggFieldKey            = "agg_field"
	noTotalKey             = "no_total"
	thingIDKey             = "thing_id"
	thingIDParamKey        = "thingID"
	timeFormatKey          = "time_format"
	areaKey                = "area"
	jsonFormat             = "json"
	csvFormat              = "csv"
)

func MakeHandler(svc readers.Service, ac domain.AuthClient, mux *bone.Mux, tracer opentracing.Tracer, logger logger.Logger) *bone.Mux {
	opts := []kithttp.ServerOption{
		kithttp.ServerErrorEncoder(apiutil.LoggingErrorEncoder(logger, encodeError)),
		kithttp.ServerBefore(authn.HTTPTokenToContext),
	}

	withIdentity := authn.IdentityMiddleware(ac, logger)

	mux.Get("/json", kithttp.NewServer(
		endpoint.Chain(
			kitot.TraceServer(tracer, "list_json_messages"),
			withIdentity,
		)(listJSONMessagesEndpoint(svc)),
		decodeListJSONMessages,
		encodeResponse,
		opts...,
	))

	mux.Get("/senml", kithttp.NewServer(
		endpoint.Chain(
			kitot.TraceServer(tracer, "list_senml_messages"),
			withIdentity,
		)(listSenMLMessagesEndpoint(svc)),
		decodeListSenMLMessages,
		encodeResponse,
		opts...,
	))

	mux.Post("/json/search", kithttp.NewServer(
		endpoint.Chain(
			kitot.TraceServer(tracer, "search_json_messages"),
			withIdentity,
		)(searchJSONMessagesEndpoint(svc)),
		decodeSearchJSONMessages,
		encodeResponse,
		opts...,
	))

	mux.Post("/senml/search", kithttp.NewServer(
		endpoint.Chain(
			kitot.TraceServer(tracer, "search_senml_messages"),
			withIdentity,
		)(searchSenMLMessagesEndpoint(svc)),
		decodeSearchSenMLMessages,
		encodeResponse,
		opts...,
	))

	mux.Get("/groups/:id/messages/stats", kithttp.NewServer(
		endpoint.Chain(
			kitot.TraceServer(tracer, "view_message_stats_by_group"),
			withIdentity,
		)(viewMessageStatsByGroupEndpoint(svc)),
		decodeViewMessageStatsByGroup,
		encodeResponse,
		opts...,
	))

	mux.Get("/orgs/:id/messages/stats", kithttp.NewServer(
		endpoint.Chain(
			kitot.TraceServer(tracer, "view_message_stats_by_org"),
			withIdentity,
		)(viewMessageStatsByOrgEndpoint(svc)),
		decodeViewMessageStatsByOrg,
		encodeResponse,
		opts...,
	))

	mux.Delete("/json", kithttp.NewServer(
		endpoint.Chain(
			kitot.TraceServer(tracer, "delete_all_json_messages"),
			withIdentity,
		)(deleteAllJSONMessagesEndpoint(svc)),
		decodeDeleteAllJSONMessages,
		encodeResponse,
		opts...,
	))

	mux.Delete("/json/:thingID", kithttp.NewServer(
		endpoint.Chain(
			kitot.TraceServer(tracer, "delete_json_messages"),
			withIdentity,
		)(deleteJSONMessagesEndpoint(svc)),
		decodeDeleteJSONMessages,
		encodeResponse,
		opts...,
	))

	mux.Delete("/senml", kithttp.NewServer(
		endpoint.Chain(
			kitot.TraceServer(tracer, "delete_all_senml_messages"),
			withIdentity,
		)(deleteAllSenMLMessagesEndpoint(svc)),
		decodeDeleteAllSenMLMessages,
		encodeResponse,
		opts...,
	))

	mux.Delete("/senml/:thingID", kithttp.NewServer(
		endpoint.Chain(
			kitot.TraceServer(tracer, "delete_senml_messages"),
			withIdentity,
		)(deleteSenMLMessagesEndpoint(svc)),
		decodeDeleteSenMLMessages,
		encodeResponse,
		opts...,
	))

	mux.Get("/json/export", kithttp.NewServer(
		endpoint.Chain(
			kitot.TraceServer(tracer, "export_json_messages"),
			withIdentity,
		)(exportJSONMessagesEndpoint(svc)),
		decodeExportJSONMessages,
		encodeFileResponse,
		opts...,
	))

	mux.Get("/senml/export", kithttp.NewServer(
		endpoint.Chain(
			kitot.TraceServer(tracer, "export_senml_messages"),
			withIdentity,
		)(exportSenMLMessagesEndpoint(svc)),
		decodeExportSenMLMessages,
		encodeFileResponse,
		opts...,
	))

	return mux
}

func decodeListJSONMessages(_ context.Context, r *http.Request) (any, error) {
	thingID, err := apiutil.ReadStringQuery(r, thingIDKey, "")
	if err != nil {
		return nil, err
	}

	pageMeta, err := BuildJSONPageMetadata(r)
	if err != nil {
		return nil, err
	}

	comparator, err := apiutil.ReadStringQuery(r, comparatorKey, "")
	if err != nil {
		return nil, err
	}

	offset, err := apiutil.ReadUintQuery(r, apiutil.OffsetKey, apiutil.DefOffset)
	if err != nil {
		return nil, err
	}

	limit, err := apiutil.ReadLimitQuery(r, apiutil.LimitKey, apiutil.DefLimit)
	if err != nil {
		return nil, err
	}

	pageMeta.Offset = offset
	pageMeta.Limit = limit
	pageMeta.ThingID = thingID
	pageMeta.KeyValues = readKeyValuesQuery(r)
	pageMeta.Comparator = comparator

	return listJSONMessagesReq{
		token:    apiutil.ExtractBearerToken(r),
		thingKey: apiutil.ExtractThingKey(r),
		pageMeta: pageMeta,
	}, nil
}

// readKeyValuesQuery splits every key_val entry at its first colon into a key and a value.
func readKeyValuesQuery(r *http.Request) []readers.KeyValue {
	var keyValues []readers.KeyValue
	for _, entry := range r.URL.Query()[keyValKey] {
		key, value, _ := strings.Cut(entry, domain.KeyValueSeparator)
		keyValues = append(keyValues, readers.KeyValue{Key: key, Value: value})
	}

	return keyValues
}

func decodeListSenMLMessages(_ context.Context, r *http.Request) (any, error) {
	thingID, err := apiutil.ReadStringQuery(r, thingIDKey, "")
	if err != nil {
		return nil, err
	}

	pageMeta, err := BuildSenMLPageMetadata(r)
	if err != nil {
		return nil, err
	}

	offset, err := apiutil.ReadUintQuery(r, apiutil.OffsetKey, apiutil.DefOffset)
	if err != nil {
		return nil, err
	}

	limit, err := apiutil.ReadLimitQuery(r, apiutil.LimitKey, apiutil.DefLimit)
	if err != nil {
		return nil, err
	}

	pageMeta.Offset = offset
	pageMeta.Limit = limit
	pageMeta.ThingID = thingID

	return listSenMLMessagesReq{
		token:    apiutil.ExtractBearerToken(r),
		thingKey: apiutil.ExtractThingKey(r),
		pageMeta: pageMeta,
	}, nil
}

func decodeViewMessageStatsByGroup(_ context.Context, r *http.Request) (any, error) {
	query, err := buildMessageStatsQuery(r)
	if err != nil {
		return nil, err
	}

	return viewMessageStatsByGroupReq{
		token:   apiutil.ExtractBearerToken(r),
		groupID: bone.GetValue(r, apiutil.IDKey),
		query:   query,
	}, nil
}

func decodeViewMessageStatsByOrg(_ context.Context, r *http.Request) (any, error) {
	query, err := buildMessageStatsQuery(r)
	if err != nil {
		return nil, err
	}

	return viewMessageStatsByOrgReq{
		token: apiutil.ExtractBearerToken(r),
		orgID: bone.GetValue(r, apiutil.IDKey),
		query: query,
	}, nil
}

func buildMessageStatsQuery(r *http.Request) (readers.MessageStatsQuery, error) {
	from, err := apiutil.ReadIntQuery(r, apiutil.FromKey, 0)
	if err != nil {
		return readers.MessageStatsQuery{}, err
	}

	to, err := apiutil.ReadIntQuery(r, apiutil.ToKey, 0)
	if err != nil {
		return readers.MessageStatsQuery{}, err
	}

	aggInterval, err := apiutil.ReadStringQuery(r, aggIntervalKey, "")
	if err != nil {
		return readers.MessageStatsQuery{}, err
	}

	aggValue, err := apiutil.ReadUintQuery(r, aggValueKey, 1)
	if err != nil {
		return readers.MessageStatsQuery{}, err
	}

	return readers.MessageStatsQuery{
		From:        from,
		To:          to,
		AggInterval: aggInterval,
		AggValue:    aggValue,
	}, nil
}

func decodeSearchJSONMessages(_ context.Context, r *http.Request) (any, error) {
	if r.Body == nil {
		return nil, errors.ErrMalformedEntity
	}

	var jpms []readers.JSONPageMetadata
	if err := json.NewDecoder(r.Body).Decode(&jpms); err != nil {
		return nil, errors.Wrap(errors.ErrMalformedEntity, err)
	}

	return searchJSONMessagesReq{
		token:             apiutil.ExtractBearerToken(r),
		jsonPageMetadatas: jpms,
	}, nil
}

func decodeSearchSenMLMessages(_ context.Context, r *http.Request) (any, error) {
	if r.Body == nil {
		return nil, errors.ErrMalformedEntity
	}

	var spms []readers.SenMLPageMetadata
	if err := json.NewDecoder(r.Body).Decode(&spms); err != nil {
		return nil, errors.Wrap(errors.ErrMalformedEntity, err)
	}

	return searchSenMLMessagesReq{
		token:              apiutil.ExtractBearerToken(r),
		senmlPageMetadatas: spms,
	}, nil
}

func decodeDeleteAllJSONMessages(_ context.Context, r *http.Request) (any, error) {
	subtopic, err := apiutil.ReadStringQuery(r, subtopicKey, "")
	if err != nil {
		return nil, err
	}

	protocol, err := apiutil.ReadStringQuery(r, protocolKey, "")
	if err != nil {
		return nil, err
	}

	from, err := apiutil.ReadIntQuery(r, apiutil.FromKey, 0)
	if err != nil {
		return nil, err
	}

	to, err := apiutil.ReadIntQuery(r, apiutil.ToKey, 0)
	if err != nil {
		return nil, err
	}

	area, err := readAreaQuery(r)
	if err != nil {
		return nil, err
	}

	req := deleteAllJSONMessagesReq{
		token: apiutil.ExtractBearerToken(r),
		pageMeta: readers.JSONPageMetadata{
			MessagesPageMetadata: readers.MessagesPageMetadata{
				Subtopic: subtopic,
				Protocol: protocol,
				From:     from,
				To:       to,
				Area:     area,
			},
		},
	}

	return req, nil
}

func decodeDeleteJSONMessages(_ context.Context, r *http.Request) (any, error) {
	thingID := bone.GetValue(r, thingIDParamKey)

	subtopic, err := apiutil.ReadStringQuery(r, subtopicKey, "")
	if err != nil {
		return nil, err
	}

	protocol, err := apiutil.ReadStringQuery(r, protocolKey, "")
	if err != nil {
		return nil, err
	}

	from, err := apiutil.ReadIntQuery(r, apiutil.FromKey, 0)
	if err != nil {
		return nil, err
	}

	to, err := apiutil.ReadIntQuery(r, apiutil.ToKey, 0)
	if err != nil {
		return nil, err
	}

	area, err := readAreaQuery(r)
	if err != nil {
		return nil, err
	}

	req := deleteJSONMessagesReq{
		token: apiutil.ExtractBearerToken(r),
		pageMeta: readers.JSONPageMetadata{
			MessagesPageMetadata: readers.MessagesPageMetadata{
				ThingID:  thingID,
				Subtopic: subtopic,
				Protocol: protocol,
				From:     from,
				To:       to,
				Area:     area,
			},
		},
	}

	return req, nil
}

func decodeDeleteAllSenMLMessages(_ context.Context, r *http.Request) (any, error) {
	from, err := apiutil.ReadIntQuery(r, apiutil.FromKey, 0)
	if err != nil {
		return nil, err
	}

	to, err := apiutil.ReadIntQuery(r, apiutil.ToKey, 0)
	if err != nil {
		return nil, err
	}

	area, err := readAreaQuery(r)
	if err != nil {
		return nil, err
	}

	req := deleteAllSenMLMessagesReq{
		token: apiutil.ExtractBearerToken(r),
		pageMeta: readers.SenMLPageMetadata{
			MessagesPageMetadata: readers.MessagesPageMetadata{
				From: from,
				To:   to,
				Area: area,
			},
		},
	}

	return req, nil
}

func decodeDeleteSenMLMessages(_ context.Context, r *http.Request) (any, error) {
	thingID := bone.GetValue(r, thingIDParamKey)

	subtopic, err := apiutil.ReadStringQuery(r, subtopicKey, "")
	if err != nil {
		return nil, err
	}

	protocol, err := apiutil.ReadStringQuery(r, protocolKey, "")
	if err != nil {
		return nil, err
	}

	from, err := apiutil.ReadIntQuery(r, apiutil.FromKey, 0)
	if err != nil {
		return nil, err
	}

	to, err := apiutil.ReadIntQuery(r, apiutil.ToKey, 0)
	if err != nil {
		return nil, err
	}

	area, err := readAreaQuery(r)
	if err != nil {
		return nil, err
	}

	req := deleteSenMLMessagesReq{
		token: apiutil.ExtractBearerToken(r),
		pageMeta: readers.SenMLPageMetadata{
			MessagesPageMetadata: readers.MessagesPageMetadata{
				ThingID:  thingID,
				Subtopic: subtopic,
				Protocol: protocol,
				From:     from,
				To:       to,
				Area:     area,
			},
		},
	}

	return req, nil
}

func decodeExportJSONMessages(_ context.Context, r *http.Request) (any, error) {
	thingID, err := apiutil.ReadStringQuery(r, thingIDKey, "")
	if err != nil {
		return nil, err
	}

	convertFormat, err := apiutil.ReadStringQuery(r, convertKey, jsonFormat)
	if err != nil {
		return nil, err
	}

	timeFormat, err := apiutil.ReadStringQuery(r, timeFormatKey, "")
	if err != nil {
		return nil, err
	}

	pageMeta, err := BuildJSONPageMetadata(r)
	if err != nil {
		return nil, err
	}

	pageMeta.ThingID = thingID

	return exportJSONMessagesReq{
		token:         apiutil.ExtractBearerToken(r),
		convertFormat: convertFormat,
		timeFormat:    timeFormat,
		pageMeta:      pageMeta,
	}, nil
}

func decodeExportSenMLMessages(_ context.Context, r *http.Request) (any, error) {
	thingID, err := apiutil.ReadStringQuery(r, thingIDKey, "")
	if err != nil {
		return nil, err
	}

	convertFormat, err := apiutil.ReadStringQuery(r, convertKey, jsonFormat)
	if err != nil {
		return nil, err
	}

	timeFormat, err := apiutil.ReadStringQuery(r, timeFormatKey, "")
	if err != nil {
		return nil, err
	}

	pageMeta, err := BuildSenMLPageMetadata(r)
	if err != nil {
		return nil, err
	}

	pageMeta.ThingID = thingID

	return exportSenMLMessagesReq{
		token:         apiutil.ExtractBearerToken(r),
		convertFormat: convertFormat,
		timeFormat:    timeFormat,
		pageMeta:      pageMeta,
	}, nil
}

func encodeResponse(_ context.Context, w http.ResponseWriter, response any) error {
	w.Header().Set("Content-Type", apiutil.ContentTypeJSON)

	if ar, ok := response.(apiutil.Response); ok {
		for k, v := range ar.Headers() {
			w.Header().Set(k, v)
		}

		w.WriteHeader(ar.Code())

		if ar.Empty() {
			return nil
		}
	}

	return json.NewEncoder(w).Encode(response)
}

func encodeFileResponse(_ context.Context, w http.ResponseWriter, response any) error {
	w.Header().Set("Content-Type", octetStreamContentType)

	if ar, ok := response.(exportFileRes); ok {
		for k, v := range ar.Headers() {
			w.Header().Set(k, v)
		}

		w.WriteHeader(ar.Code())

		if ar.Empty() {
			return nil
		}

		w.Write(ar.file)
	}

	return nil
}

func encodeError(_ context.Context, err error, w http.ResponseWriter) {
	switch {
	case errors.Contains(err, dbutil.ErrScanMetadata):
		w.WriteHeader(http.StatusUnprocessableEntity)
	case errors.Contains(err, readers.ErrReadMessages):
		w.WriteHeader(http.StatusInternalServerError)
	default:
		apiutil.EncodeError(err, w)
	}

	apiutil.WriteErrorResponse(err, w)
}

// buildMessagesPageMetadata reads the query parameters shared by all message formats.
func buildMessagesPageMetadata(r *http.Request) (readers.MessagesPageMetadata, error) {
	subtopic, err := apiutil.ReadStringQuery(r, subtopicKey, "")
	if err != nil {
		return readers.MessagesPageMetadata{}, err
	}

	protocol, err := apiutil.ReadStringQuery(r, protocolKey, "")
	if err != nil {
		return readers.MessagesPageMetadata{}, err
	}

	from, err := apiutil.ReadIntQuery(r, apiutil.FromKey, 0)
	if err != nil {
		return readers.MessagesPageMetadata{}, err
	}

	to, err := apiutil.ReadIntQuery(r, apiutil.ToKey, 0)
	if err != nil {
		return readers.MessagesPageMetadata{}, err
	}

	ai, err := apiutil.ReadStringQuery(r, aggIntervalKey, "")
	if err != nil {
		return readers.MessagesPageMetadata{}, err
	}

	av, err := apiutil.ReadUintQuery(r, aggValueKey, 1)
	if err != nil {
		return readers.MessagesPageMetadata{}, err
	}

	at, err := apiutil.ReadStringQuery(r, aggTypeKey, "")
	if err != nil {
		return readers.MessagesPageMetadata{}, err
	}

	af, err := apiutil.ReadStringArrayQuery(r, aggFieldKey)
	if err != nil {
		return readers.MessagesPageMetadata{}, err
	}

	d, err := apiutil.ReadStringQuery(r, apiutil.DirKey, apiutil.DescDir)
	if err != nil {
		return readers.MessagesPageMetadata{}, err
	}

	nt, err := apiutil.ReadBoolQuery(r, noTotalKey, false)
	if err != nil {
		return readers.MessagesPageMetadata{}, err
	}

	area, err := readAreaQuery(r)
	if err != nil {
		return readers.MessagesPageMetadata{}, err
	}

	return readers.MessagesPageMetadata{
		Subtopic:    subtopic,
		Protocol:    protocol,
		From:        from,
		To:          to,
		AggInterval: ai,
		AggValue:    av,
		AggType:     at,
		AggFields:   af,
		Dir:         d,
		NoTotal:     nt,
		Area:        area,
	}, nil
}

// readAreaQuery reads one area point from each area query parameter.
func readAreaQuery(r *http.Request) (domain.Area, error) {
	var area domain.Area
	for _, value := range r.URL.Query()[areaKey] {
		point, err := domain.ParsePoint(value)
		if err != nil {
			return nil, apiutil.ErrInvalidQueryParams
		}

		area = append(area, point)
	}

	return area, nil
}

func BuildJSONPageMetadata(r *http.Request) (readers.JSONPageMetadata, error) {
	rm, err := buildMessagesPageMetadata(r)
	if err != nil {
		return readers.JSONPageMetadata{}, err
	}

	return readers.JSONPageMetadata{MessagesPageMetadata: rm}, nil
}

func BuildSenMLPageMetadata(r *http.Request) (readers.SenMLPageMetadata, error) {
	rm, err := buildMessagesPageMetadata(r)
	if err != nil {
		return readers.SenMLPageMetadata{}, err
	}

	name, err := apiutil.ReadStringQuery(r, apiutil.NameKey, "")
	if err != nil {
		return readers.SenMLPageMetadata{}, err
	}

	v, err := apiutil.ReadFloatQuery(r, vKey, 0)
	if err != nil {
		return readers.SenMLPageMetadata{}, err
	}

	comparator, err := apiutil.ReadStringQuery(r, comparatorKey, "")
	if err != nil {
		return readers.SenMLPageMetadata{}, err
	}

	vs, err := apiutil.ReadStringQuery(r, vsKey, "")
	if err != nil {
		return readers.SenMLPageMetadata{}, err
	}

	vd, err := apiutil.ReadStringQuery(r, vdKey, "")
	if err != nil {
		return readers.SenMLPageMetadata{}, err
	}

	vb, err := apiutil.ReadBoolQuery(r, vbKey, false)
	if err != nil && err != apiutil.ErrNotFoundParam {
		return readers.SenMLPageMetadata{}, err
	}

	return readers.SenMLPageMetadata{
		MessagesPageMetadata: rm,
		Name:                 name,
		Value:                v,
		Comparator:           comparator,
		StringValue:          vs,
		DataValue:            vd,
		BoolValue:            vb,
	}, nil
}
