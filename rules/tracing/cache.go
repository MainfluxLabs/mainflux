// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package tracing

import (
	"context"

	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/rules"
	"github.com/opentracing/opentracing-go"
)

const (
	saveScriptToCache       = "save_script_to_cache"
	retrieveScriptFromCache = "retrieve_script_from_cache"
	removeScriptsFromCache  = "remove_scripts_from_cache"
	retrieveScriptVersion   = "retrieve_script_version_from_cache"
)

var _ rules.ScriptCache = (*scriptCacheMiddleware)(nil)

type scriptCacheMiddleware struct {
	tracer opentracing.Tracer
	cache  rules.ScriptCache
}

// ScriptCacheMiddleware tracks request and their latency, and adds spans
// to context.
func ScriptCacheMiddleware(tracer opentracing.Tracer, cache rules.ScriptCache) rules.ScriptCache {
	return scriptCacheMiddleware{
		tracer: tracer,
		cache:  cache,
	}
}

func (scm scriptCacheMiddleware) Save(ctx context.Context, script rules.LuaScript, version uint64) error {
	span := dbutil.CreateSpan(ctx, scm.tracer, saveScriptToCache)
	defer span.Finish()
	ctx = opentracing.ContextWithSpan(ctx, span)

	return scm.cache.Save(ctx, script, version)
}

func (scm scriptCacheMiddleware) Retrieve(ctx context.Context, id string) (rules.LuaScript, error) {
	span := dbutil.CreateSpan(ctx, scm.tracer, retrieveScriptFromCache)
	defer span.Finish()
	ctx = opentracing.ContextWithSpan(ctx, span)

	return scm.cache.Retrieve(ctx, id)
}

func (scm scriptCacheMiddleware) Version(ctx context.Context, id string) (uint64, error) {
	span := dbutil.CreateSpan(ctx, scm.tracer, retrieveScriptVersion)
	defer span.Finish()
	ctx = opentracing.ContextWithSpan(ctx, span)

	return scm.cache.Version(ctx, id)
}

func (scm scriptCacheMiddleware) Remove(ctx context.Context, ids ...string) error {
	span := dbutil.CreateSpan(ctx, scm.tracer, removeScriptsFromCache)
	defer span.Finish()
	ctx = opentracing.ContextWithSpan(ctx, span)

	return scm.cache.Remove(ctx, ids...)
}
