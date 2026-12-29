// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package metrics

import (
	"context"
	"net/http"

	"github.com/MainfluxLabs/mainflux/auth"
	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
	"github.com/MainfluxLabs/mainflux/pkg/authn"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/go-kit/kit/endpoint"
	kitot "github.com/go-kit/kit/tracing/opentracing"
	kithttp "github.com/go-kit/kit/transport/http"
	"github.com/go-zoo/bone"
	"github.com/opentracing/opentracing-go"
)

func MakeHandler(svc auth.Service, ac auth.Authn, mux *bone.Mux, tracer opentracing.Tracer, logger logger.Logger) *bone.Mux {
	opts := []kithttp.ServerOption{
		kithttp.ServerErrorEncoder(apiutil.LoggingErrorEncoder(logger, encodeError)),
		kithttp.ServerBefore(authn.HTTPTokenToContext),
	}

	withIdentity := authn.IdentityMiddleware(ac, logger)

	mux.Get("/metrics/query", kithttp.NewServer(
		endpoint.Chain(
			kitot.TraceServer(tracer, "query_metrics"),
			withIdentity,
		)(queryMetricsEndpoint(svc)),
		decodeQueryMetrics(auth.MetricsQuery),
		encodeResponse,
		opts...,
	))

	mux.Get("/metrics/query_range", kithttp.NewServer(
		endpoint.Chain(
			kitot.TraceServer(tracer, "query_metrics_range"),
			withIdentity,
		)(queryMetricsEndpoint(svc)),
		decodeQueryMetrics(auth.MetricsQueryRange),
		encodeResponse,
		opts...,
	))

	return mux
}

func decodeQueryMetrics(endpoint string) kithttp.DecodeRequestFunc {
	return func(_ context.Context, r *http.Request) (any, error) {
		return queryMetricsReq{
			token:    apiutil.ExtractBearerToken(r),
			endpoint: endpoint,
			params:   r.URL.Query(),
		}, nil
	}
}

func encodeResponse(_ context.Context, w http.ResponseWriter, response any) error {
	res := response.(queryMetricsRes)
	w.Header().Set("Content-Type", apiutil.ContentTypeJSON)
	w.WriteHeader(res.statusCode)
	_, err := w.Write(res.body)
	return err
}

func encodeError(_ context.Context, err error, w http.ResponseWriter) {
	if errors.Contains(err, auth.ErrMetricsUnavailable) {
		w.Header().Set("Content-Type", apiutil.ContentTypeJSON)
		w.WriteHeader(http.StatusServiceUnavailable)
		apiutil.WriteErrorResponse(err, w)
		return
	}

	apiutil.EncodeError(err, w)
	apiutil.WriteErrorResponse(err, w)
}
