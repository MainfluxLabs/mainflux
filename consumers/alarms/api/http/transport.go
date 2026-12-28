package http

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/MainfluxLabs/mainflux"
	"github.com/MainfluxLabs/mainflux/consumers/alarms"
	log "github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
	"github.com/MainfluxLabs/mainflux/pkg/authn"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"github.com/go-kit/kit/endpoint"
	kitot "github.com/go-kit/kit/tracing/opentracing"
	kithttp "github.com/go-kit/kit/transport/http"
	"github.com/go-zoo/bone"
	"github.com/opentracing/opentracing-go"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

const (
	convertKey    = "convert"
	jsonFormat    = "json"
	csvFormat     = "csv"
	timeFormatKey = "time_format"
	levelKey      = "level"
	protocolKey   = "protocol"
	subtopicKey   = "subtopic"
)

// MakeHandler returns a HTTP handler for Alarm API endpoints.
func MakeHandler(tracer opentracing.Tracer, svc alarms.Service, ac domain.AuthClient, logger log.Logger) http.Handler {
	opts := []kithttp.ServerOption{
		kithttp.ServerErrorEncoder(apiutil.LoggingErrorEncoder(logger, encodeError)),
		kithttp.ServerBefore(authn.HTTPTokenToContext),
	}

	r := bone.New()

	withIdentity := authn.IdentityMiddleware(ac, logger)

	r.Get("/things/:id/alarms", kithttp.NewServer(
		endpoint.Chain(
			kitot.TraceServer(tracer, "list_alarms_by_thing"),
			withIdentity,
		)(listAlarmsByThingEndpoint(svc)),
		decodeListAlarmsByThing,
		encodeResponse,
		opts...,
	))

	r.Get("/groups/:id/alarms", kithttp.NewServer(
		endpoint.Chain(
			kitot.TraceServer(tracer, "list_alarms_by_group"),
			withIdentity,
		)(listAlarmsByGroupEndpoint(svc)),
		decodeListGroupAlarms,
		encodeResponse,
		opts...,
	))

	r.Get("/orgs/:id/alarms", kithttp.NewServer(
		endpoint.Chain(
			kitot.TraceServer(tracer, "list_alarms_by_org"),
			withIdentity,
		)(listAlarmsByOrgEndpoint(svc)),
		decodeListAlarmsByOrg,
		encodeResponse,
		opts...,
	))

	r.Get("/groups/:id/alarms/stats", kithttp.NewServer(
		endpoint.Chain(
			kitot.TraceServer(tracer, "view_alarm_stats_by_group"),
			withIdentity,
		)(viewAlarmStatsByGroupEndpoint(svc)),
		decodeViewAlarmStatsByGroup,
		encodeResponse,
		opts...,
	))

	r.Get("/orgs/:id/alarms/stats", kithttp.NewServer(
		endpoint.Chain(
			kitot.TraceServer(tracer, "view_alarm_stats_by_org"),
			withIdentity,
		)(viewAlarmStatsByOrgEndpoint(svc)),
		decodeViewAlarmStatsByOrg,
		encodeResponse,
		opts...,
	))

	r.Get("/alarms/:id", kithttp.NewServer(
		endpoint.Chain(
			kitot.TraceServer(tracer, "view_alarm"),
			withIdentity,
		)(viewAlarmEndpoint(svc)),
		decodeViewAlarm,
		encodeResponse,
		opts...,
	))

	r.Patch("/alarms/:id", kithttp.NewServer(
		endpoint.Chain(
			kitot.TraceServer(tracer, "update_alarm_status"),
			withIdentity,
		)(updateAlarmStatusEndpoint(svc)),
		decodeUpdateAlarmStatus,
		encodeResponse,
		opts...,
	))

	r.Patch("/alarms", kithttp.NewServer(
		endpoint.Chain(
			kitot.TraceServer(tracer, "remove_alarms"),
			withIdentity,
		)(removeAlarmsEndpoint(svc)),
		decodeRemoveAlarms,
		encodeResponse,
		opts...,
	))

	r.Get("/things/:id/alarms/export", kithttp.NewServer(
		endpoint.Chain(
			kitot.TraceServer(tracer, "export_alarms_by_thing"),
			withIdentity,
		)(exportAlarmsByThingEndpoint(svc)),
		decodeExportAlarmsByThing,
		encodeFileResponse,
		opts...,
	))

	r.GetFunc("/health", mainflux.Health("alarms"))
	r.Handle("/metrics", promhttp.Handler())

	return r
}

func buildPageMetadata(r *http.Request) (alarms.PageMetadata, error) {
	base, err := apiutil.BuildPageMetadata(r)
	if err != nil {
		return alarms.PageMetadata{}, err
	}

	levels, err := readLevelsQuery(r)
	if err != nil {
		return alarms.PageMetadata{}, err
	}

	s, err := apiutil.ReadStringQuery(r, apiutil.StatusKey, "")
	if err != nil {
		return alarms.PageMetadata{}, err
	}

	p, err := apiutil.ReadStringQuery(r, protocolKey, "")
	if err != nil {
		return alarms.PageMetadata{}, err
	}

	su, err := apiutil.ReadStringQuery(r, subtopicKey, "")
	if err != nil {
		return alarms.PageMetadata{}, err
	}

	from, err := apiutil.ReadIntQuery(r, apiutil.FromKey, 0)
	if err != nil {
		return alarms.PageMetadata{}, err
	}

	to, err := apiutil.ReadIntQuery(r, apiutil.ToKey, 0)
	if err != nil {
		return alarms.PageMetadata{}, err
	}

	pm := alarms.PageMetadata{
		Offset:   base.Offset,
		Limit:    base.Limit,
		Order:    base.Order,
		Dir:      base.Dir,
		Levels:   levels,
		Status:   s,
		Protocol: p,
		Subtopic: su,
		From:     from,
		To:       to,
	}

	return pm, nil
}

func readLevelsQuery(r *http.Request) ([]int32, error) {
	value, err := apiutil.ReadStringQuery(r, levelKey, "0")
	if err != nil {
		return nil, err
	}

	var levels []int32
	for part := range strings.SplitSeq(value, ",") {
		level, err := strconv.ParseInt(part, 10, 32)
		if err != nil {
			return nil, apiutil.ErrInvalidQueryParams
		}

		if level == 0 {
			continue
		}

		levels = append(levels, int32(level))
	}

	return levels, nil
}

func decodeListAlarmsByThing(_ context.Context, r *http.Request) (any, error) {
	pm, err := buildPageMetadata(r)
	if err != nil {
		return nil, err
	}

	return listAlarmsByThingReq{
		token:        apiutil.ExtractBearerToken(r),
		thingID:      bone.GetValue(r, apiutil.IDKey),
		pageMetadata: pm,
	}, nil
}

func decodeListGroupAlarms(_ context.Context, r *http.Request) (any, error) {
	pm, err := buildPageMetadata(r)
	if err != nil {
		return nil, err
	}

	return listAlarmsByGroupReq{
		token:        apiutil.ExtractBearerToken(r),
		groupID:      bone.GetValue(r, apiutil.IDKey),
		pageMetadata: pm,
	}, nil
}

func decodeListAlarmsByOrg(_ context.Context, r *http.Request) (any, error) {
	pm, err := buildPageMetadata(r)
	if err != nil {
		return nil, err
	}

	return listAlarmsByOrgReq{
		token:        apiutil.ExtractBearerToken(r),
		orgID:        bone.GetValue(r, apiutil.IDKey),
		pageMetadata: pm,
	}, nil
}

func decodeViewAlarmStatsByGroup(_ context.Context, r *http.Request) (any, error) {
	return viewAlarmStatsByGroupReq{
		token:   apiutil.ExtractBearerToken(r),
		groupID: bone.GetValue(r, apiutil.IDKey),
	}, nil
}

func decodeViewAlarmStatsByOrg(_ context.Context, r *http.Request) (any, error) {
	return viewAlarmStatsByOrgReq{
		token: apiutil.ExtractBearerToken(r),
		orgID: bone.GetValue(r, apiutil.IDKey),
	}, nil
}

func decodeViewAlarm(_ context.Context, r *http.Request) (any, error) {
	return alarmReq{
		token: apiutil.ExtractBearerToken(r),
		id:    bone.GetValue(r, apiutil.IDKey),
	}, nil
}

func decodeUpdateAlarmStatus(_ context.Context, r *http.Request) (any, error) {
	if !strings.Contains(r.Header.Get("Content-Type"), apiutil.ContentTypeJSON) {
		return nil, apiutil.ErrUnsupportedContentType
	}

	req := updateAlarmStatusReq{
		token: apiutil.ExtractBearerToken(r),
		id:    bone.GetValue(r, apiutil.IDKey),
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return nil, errors.Wrap(errors.ErrMalformedEntity, err)
	}

	return req, nil
}

func decodeRemoveAlarms(_ context.Context, r *http.Request) (any, error) {
	if !strings.Contains(r.Header.Get("Content-Type"), apiutil.ContentTypeJSON) {
		return nil, apiutil.ErrUnsupportedContentType
	}

	req := removeAlarmsReq{
		token: apiutil.ExtractBearerToken(r),
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return nil, errors.Wrap(errors.ErrMalformedEntity, err)
	}

	return req, nil
}

func decodeExportAlarmsByThing(_ context.Context, r *http.Request) (any, error) {
	convertFormat, err := apiutil.ReadStringQuery(r, convertKey, jsonFormat)
	if err != nil {
		return nil, err
	}

	timeFormat, err := apiutil.ReadStringQuery(r, timeFormatKey, "")
	if err != nil {
		return nil, err
	}

	pm, err := buildPageMetadata(r)
	if err != nil {
		return nil, err
	}

	return exportAlarmsByThingReq{
		token:         apiutil.ExtractBearerToken(r),
		thingID:       bone.GetValue(r, apiutil.IDKey),
		convertFormat: convertFormat,
		timeFormat:    timeFormat,
		pageMetadata:  pm,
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
	w.Header().Set("Content-Type", apiutil.ContentTypeOctetStream)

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
	case errors.Contains(err, uuid.ErrGeneratingID):
		w.WriteHeader(http.StatusInternalServerError)
	default:
		apiutil.EncodeError(err, w)
	}

	apiutil.WriteErrorResponse(err, w)
}
