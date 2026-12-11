// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package tracing

import (
	"context"

	"github.com/MainfluxLabs/mainflux/consumers/commands"
	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/opentracing/opentracing-go"
)

const (
	saveCommand                 = "save_command"
	retrieveCommandsByRecipient = "retrieve_commands_by_recipient"
)

var _ commands.CommandRepository = (*commandRepositoryMiddleware)(nil)

type commandRepositoryMiddleware struct {
	tracer opentracing.Tracer
	repo   commands.CommandRepository
}

// CommandRepositoryMiddleware tracks request and their latency, and adds spans
// to context.
func CommandRepositoryMiddleware(tracer opentracing.Tracer, repo commands.CommandRepository) commands.CommandRepository {
	return commandRepositoryMiddleware{
		tracer: tracer,
		repo:   repo,
	}
}

func (crm commandRepositoryMiddleware) Save(ctx context.Context, cmd commands.Command) error {
	span := dbutil.CreateSpan(ctx, crm.tracer, saveCommand)
	defer span.Finish()
	ctx = opentracing.ContextWithSpan(ctx, span)

	return crm.repo.Save(ctx, cmd)
}

func (crm commandRepositoryMiddleware) RetrieveByRecipient(ctx context.Context, recipientType, recipientID string, pm commands.PageMetadata) (commands.CommandsPage, error) {
	span := dbutil.CreateSpan(ctx, crm.tracer, retrieveCommandsByRecipient)
	defer span.Finish()
	ctx = opentracing.ContextWithSpan(ctx, span)

	return crm.repo.RetrieveByRecipient(ctx, recipientType, recipientID, pm)
}
