// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package tracing

import (
	"context"

	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/readers"
	"github.com/opentracing/opentracing-go"
)

const (
	retrieveJSONMessages      = "retrieve_json_messages"
	backupJSONMessages        = "backup_json_messages"
	restoreJSONMessages       = "restore_json_messages"
	removeJSONMessages        = "remove_json_messages"
	removeJSONMessagesByThing = "remove_json_messages_by_thing"
	retrieveJSONMessageCounts = "retrieve_json_message_counts"
)

var _ readers.JSONMessageRepository = (*jsonRepositoryMiddleware)(nil)

type jsonRepositoryMiddleware struct {
	tracer opentracing.Tracer
	repo   readers.JSONMessageRepository
}

func JSONRepositoryMiddleware(tracer opentracing.Tracer, repo readers.JSONMessageRepository) readers.JSONMessageRepository {
	return jsonRepositoryMiddleware{
		tracer: tracer,
		repo:   repo,
	}
}

func (jrm jsonRepositoryMiddleware) Retrieve(ctx context.Context, rpm readers.JSONPageMetadata) (readers.JSONMessagesPage, error) {
	span := dbutil.CreateSpan(ctx, jrm.tracer, retrieveJSONMessages)
	defer span.Finish()
	ctx = opentracing.ContextWithSpan(ctx, span)

	return jrm.repo.Retrieve(ctx, rpm)
}

func (jrm jsonRepositoryMiddleware) Backup(ctx context.Context, rpm readers.JSONPageMetadata) (readers.JSONMessagesPage, error) {
	span := dbutil.CreateSpan(ctx, jrm.tracer, backupJSONMessages)
	defer span.Finish()
	ctx = opentracing.ContextWithSpan(ctx, span)

	return jrm.repo.Backup(ctx, rpm)
}

func (jrm jsonRepositoryMiddleware) Restore(ctx context.Context, messages ...readers.Message) error {
	span := dbutil.CreateSpan(ctx, jrm.tracer, restoreJSONMessages)
	defer span.Finish()
	ctx = opentracing.ContextWithSpan(ctx, span)

	return jrm.repo.Restore(ctx, messages...)
}

func (jrm jsonRepositoryMiddleware) Remove(ctx context.Context, rpm readers.JSONPageMetadata) error {
	span := dbutil.CreateSpan(ctx, jrm.tracer, removeJSONMessages)
	defer span.Finish()
	ctx = opentracing.ContextWithSpan(ctx, span)

	return jrm.repo.Remove(ctx, rpm)
}

func (jrm jsonRepositoryMiddleware) RemoveByThing(ctx context.Context, thingID string) error {
	span := dbutil.CreateSpan(ctx, jrm.tracer, removeJSONMessagesByThing)
	defer span.Finish()
	ctx = opentracing.ContextWithSpan(ctx, span)

	return jrm.repo.RemoveByThing(ctx, thingID)
}

func (jrm jsonRepositoryMiddleware) RetrieveCounts(ctx context.Context, thingIDs []string, q readers.MessageStatsQuery) ([]readers.MessageCount, error) {
	span := dbutil.CreateSpan(ctx, jrm.tracer, retrieveJSONMessageCounts)
	defer span.Finish()
	ctx = opentracing.ContextWithSpan(ctx, span)

	return jrm.repo.RetrieveCounts(ctx, thingIDs, q)
}
