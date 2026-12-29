// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0
package http

import (
	"net/http"

	"github.com/MainfluxLabs/mainflux"
	"github.com/MainfluxLabs/mainflux/auth"
	"github.com/MainfluxLabs/mainflux/auth/api/http/backup"
	"github.com/MainfluxLabs/mainflux/auth/api/http/invites"
	"github.com/MainfluxLabs/mainflux/auth/api/http/keys"
	"github.com/MainfluxLabs/mainflux/auth/api/http/memberships"
	"github.com/MainfluxLabs/mainflux/auth/api/http/metrics"
	"github.com/MainfluxLabs/mainflux/auth/api/http/orgs"
	"github.com/MainfluxLabs/mainflux/auth/api/http/sessions"
	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/go-zoo/bone"
	"github.com/opentracing/opentracing-go"
)

// MakeHandler returns a HTTP handler for API endpoints.
func MakeHandler(svc auth.Service, ac auth.Authn, tracer opentracing.Tracer, logger logger.Logger) http.Handler {
	mux := bone.New()
	mux = orgs.MakeHandler(svc, ac, mux, tracer, logger)
	mux = keys.MakeHandler(svc, ac, mux, tracer, logger)
	mux = memberships.MakeHandler(svc, ac, mux, tracer, logger)
	mux = invites.MakeHandler(svc, ac, mux, tracer, logger)
	mux = backup.MakeHandler(svc, ac, mux, tracer, logger)
	mux = sessions.MakeHandler(svc, ac, mux, tracer, logger)
	mux = metrics.MakeHandler(svc, ac, mux, tracer, logger)

	mux.GetFunc("/health", mainflux.Health("auth"))
	return mux
}
