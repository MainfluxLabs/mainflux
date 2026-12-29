package tracing

import (
	"context"

	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/rules"
	"github.com/opentracing/opentracing-go"
)

const (
	saveScript             = "save_script"
	retrieveScriptByID     = "retrieve_script_by_id"
	retrieveScriptsByGroup = "retrieve_scripts_by_group"
	updateScript           = "update_script"
	removeScripts          = "remove_scripts"
	removeScriptsByGroup   = "remove_scripts_by_group"
)

func (rpm ruleRepositoryMiddleware) SaveScripts(ctx context.Context, scripts ...rules.LuaScript) ([]rules.LuaScript, error) {
	span := dbutil.CreateSpan(ctx, rpm.tracer, saveScript)
	defer span.Finish()
	ctx = opentracing.ContextWithSpan(ctx, span)

	return rpm.repo.SaveScripts(ctx, scripts...)
}

func (rpm ruleRepositoryMiddleware) RetrieveScriptByID(ctx context.Context, id string) (rules.LuaScript, error) {
	span := dbutil.CreateSpan(ctx, rpm.tracer, retrieveScriptByID)
	defer span.Finish()
	ctx = opentracing.ContextWithSpan(ctx, span)

	return rpm.repo.RetrieveScriptByID(ctx, id)
}

func (rpm ruleRepositoryMiddleware) RetrieveScriptsByGroup(ctx context.Context, groupID string, pm rules.PageMetadata) (rules.LuaScriptsPage, error) {
	span := dbutil.CreateSpan(ctx, rpm.tracer, retrieveScriptsByGroup)
	defer span.Finish()
	ctx = opentracing.ContextWithSpan(ctx, span)

	return rpm.repo.RetrieveScriptsByGroup(ctx, groupID, pm)
}

func (rpm ruleRepositoryMiddleware) UpdateScript(ctx context.Context, script rules.LuaScript) error {
	span := dbutil.CreateSpan(ctx, rpm.tracer, updateScript)
	defer span.Finish()
	ctx = opentracing.ContextWithSpan(ctx, span)

	return rpm.repo.UpdateScript(ctx, script)
}

func (rpm ruleRepositoryMiddleware) RemoveScripts(ctx context.Context, ids ...string) ([]rules.LuaScript, error) {
	span := dbutil.CreateSpan(ctx, rpm.tracer, removeScripts)
	defer span.Finish()
	ctx = opentracing.ContextWithSpan(ctx, span)

	return rpm.repo.RemoveScripts(ctx, ids...)
}

func (rpm ruleRepositoryMiddleware) RemoveScriptsByGroup(ctx context.Context, groupID string) ([]string, error) {
	span := dbutil.CreateSpan(ctx, rpm.tracer, removeScriptsByGroup)
	defer span.Finish()
	ctx = opentracing.ContextWithSpan(ctx, span)

	return rpm.repo.RemoveScriptsByGroup(ctx, groupID)
}
