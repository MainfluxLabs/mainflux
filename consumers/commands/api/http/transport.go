// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package http

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/MainfluxLabs/mainflux"
	"github.com/MainfluxLabs/mainflux/consumers/commands"
	log "github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
	"github.com/MainfluxLabs/mainflux/pkg/authn"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/go-kit/kit/endpoint"
	kitot "github.com/go-kit/kit/tracing/opentracing"
	kithttp "github.com/go-kit/kit/transport/http"
	"github.com/go-zoo/bone"
	"github.com/opentracing/opentracing-go"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

const (
	protocolKey   = "protocol"
	subtopicKey   = "subtopic"
	senderTypeKey = "sender_type"
	senderIDKey   = "sender_id"
)

// MakeHandler returns a HTTP handler for API endpoints.
func MakeHandler(tracer opentracing.Tracer, svc commands.Service, ac domain.AuthClient, logger log.Logger) http.Handler {
	opts := []kithttp.ServerOption{
		kithttp.ServerErrorEncoder(apiutil.LoggingErrorEncoder(logger, encodeError)),
		kithttp.ServerBefore(authn.HTTPTokenToContext),
	}

	r := bone.New()

	withIdentity := authn.IdentityMiddleware(ac, logger)

	r.Get("/things/:id/commands", kithttp.NewServer(
		endpoint.Chain(
			kitot.TraceServer(tracer, "list_commands_by_thing"),
			withIdentity,
		)(listThingCommandsEndpoint(svc)),
		decodeListThingCommands,
		encodeResponse,
		opts...,
	))

	r.Get("/groups/:id/commands", kithttp.NewServer(
		endpoint.Chain(
			kitot.TraceServer(tracer, "list_commands_by_group"),
			withIdentity,
		)(listGroupCommandsEndpoint(svc)),
		decodeListGroupCommands,
		encodeResponse,
		opts...,
	))

	r.Delete("/things/:id/commands", kithttp.NewServer(
		endpoint.Chain(
			kitot.TraceServer(tracer, "remove_thing_commands"),
			withIdentity,
		)(removeThingCommandsEndpoint(svc)),
		decodeRemoveThingCommands,
		encodeResponse,
		opts...,
	))

	r.Delete("/groups/:id/commands", kithttp.NewServer(
		endpoint.Chain(
			kitot.TraceServer(tracer, "remove_group_commands"),
			withIdentity,
		)(removeGroupCommandsEndpoint(svc)),
		decodeRemoveGroupCommands,
		encodeResponse,
		opts...,
	))

	r.GetFunc("/health", mainflux.Health("commands"))
	r.Handle("/metrics", promhttp.Handler())

	return r
}

func decodeListThingCommands(_ context.Context, r *http.Request) (any, error) {
	pm, err := buildPageMetadata(r)
	if err != nil {
		return nil, err
	}

	req := listThingCommandsReq{
		token:        apiutil.ExtractBearerToken(r),
		thingID:      bone.GetValue(r, apiutil.IDKey),
		pageMetadata: pm,
	}

	return req, nil
}

func decodeListGroupCommands(_ context.Context, r *http.Request) (any, error) {
	pm, err := buildPageMetadata(r)
	if err != nil {
		return nil, err
	}

	req := listGroupCommandsReq{
		token:        apiutil.ExtractBearerToken(r),
		groupID:      bone.GetValue(r, apiutil.IDKey),
		pageMetadata: pm,
	}

	return req, nil
}

func decodeRemoveThingCommands(_ context.Context, r *http.Request) (any, error) {
	pm, err := buildFilterPageMetadata(r)
	if err != nil {
		return nil, err
	}

	req := removeThingCommandsReq{
		token:        apiutil.ExtractBearerToken(r),
		thingID:      bone.GetValue(r, apiutil.IDKey),
		pageMetadata: pm,
	}

	return req, nil
}

func decodeRemoveGroupCommands(_ context.Context, r *http.Request) (any, error) {
	pm, err := buildFilterPageMetadata(r)
	if err != nil {
		return nil, err
	}

	req := removeGroupCommandsReq{
		token:        apiutil.ExtractBearerToken(r),
		groupID:      bone.GetValue(r, apiutil.IDKey),
		pageMetadata: pm,
	}

	return req, nil
}

func buildPageMetadata(r *http.Request) (commands.PageMetadata, error) {
	base, err := apiutil.BuildPageMetadata(r)
	if err != nil {
		return commands.PageMetadata{}, err
	}

	filters, err := buildFilterPageMetadata(r)
	if err != nil {
		return commands.PageMetadata{}, err
	}

	return commands.PageMetadata{
		Offset:     base.Offset,
		Limit:      base.Limit,
		Dir:        base.Dir,
		Protocol:   filters.Protocol,
		Subtopic:   filters.Subtopic,
		SenderType: filters.SenderType,
		SenderID:   filters.SenderID,
		From:       filters.From,
		To:         filters.To,
	}, nil
}

// buildFilterPageMetadata reads the query parameters shared by listing and removing commands.
func buildFilterPageMetadata(r *http.Request) (commands.PageMetadata, error) {
	protocol, err := apiutil.ReadStringQuery(r, protocolKey, "")
	if err != nil {
		return commands.PageMetadata{}, err
	}

	subtopic, err := apiutil.ReadStringQuery(r, subtopicKey, "")
	if err != nil {
		return commands.PageMetadata{}, err
	}

	from, err := apiutil.ReadIntQuery(r, apiutil.FromKey, 0)
	if err != nil {
		return commands.PageMetadata{}, err
	}

	to, err := apiutil.ReadIntQuery(r, apiutil.ToKey, 0)
	if err != nil {
		return commands.PageMetadata{}, err
	}

	senderType, err := apiutil.ReadStringQuery(r, senderTypeKey, "")
	if err != nil {
		return commands.PageMetadata{}, err
	}

	senderID, err := apiutil.ReadStringQuery(r, senderIDKey, "")
	if err != nil {
		return commands.PageMetadata{}, err
	}

	return commands.PageMetadata{
		Protocol:   protocol,
		Subtopic:   subtopic,
		SenderType: senderType,
		SenderID:   senderID,
		From:       from,
		To:         to,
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

func encodeError(_ context.Context, err error, w http.ResponseWriter) {
	apiutil.EncodeError(err, w)
	apiutil.WriteErrorResponse(err, w)
}
