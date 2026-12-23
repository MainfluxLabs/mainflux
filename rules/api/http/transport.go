// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package http

import (
	"net/http"

	"github.com/MainfluxLabs/mainflux"
	log "github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/rules"
	httprules "github.com/MainfluxLabs/mainflux/rules/api/http/rules"
	httpscripts "github.com/MainfluxLabs/mainflux/rules/api/http/scripts"
	"github.com/go-zoo/bone"
	"github.com/opentracing/opentracing-go"
)

// MakeHandler returns a HTTP handler for Rule API endpoints.
func MakeHandler(tracer opentracing.Tracer, svc rules.Service, ac domain.AuthClient, logger log.Logger) http.Handler {
	mux := bone.New()
	mux = httprules.MakeHandler(svc, ac, mux, tracer, logger)
	mux = httpscripts.MakeHandler(svc, ac, mux, tracer, logger)

	mux.GetFunc("/health", mainflux.Health("rules"))

	return mux
}
