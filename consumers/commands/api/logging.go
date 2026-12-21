// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

//go:build !test
// +build !test

package api

import (
	"context"
	"fmt"
	"time"

	"github.com/MainfluxLabs/mainflux/consumers/commands"
	log "github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/authn"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
)

var _ commands.Service = (*loggingMiddleware)(nil)

type loggingMiddleware struct {
	logger log.Logger
	svc    commands.Service
}

// LoggingMiddleware adds logging facilities to the core service.
func LoggingMiddleware(svc commands.Service, logger log.Logger) commands.Service {
	return &loggingMiddleware{logger, svc}
}

func (lm *loggingMiddleware) ListCommandsByThing(ctx context.Context, token, thingID string, pm commands.PageMetadata) (response commands.CommandsPage, err error) {
	defer func(begin time.Time) {
		email := authn.EmailFromToken(token)
		message := fmt.Sprintf(
			"Method list_commands_by_thing by user %s, thing id %s took %s to complete",
			email, thingID, time.Since(begin),
		)
		if err != nil {
			lm.logger.Warn(fmt.Sprintf("%s with error: %s.", message, err))
			return
		}
		lm.logger.Info(fmt.Sprintf("%s without errors.", message))
	}(time.Now())

	return lm.svc.ListCommandsByThing(ctx, token, thingID, pm)
}

func (lm *loggingMiddleware) ListCommandsByGroup(ctx context.Context, token, groupID string, pm commands.PageMetadata) (response commands.CommandsPage, err error) {
	defer func(begin time.Time) {
		email := authn.EmailFromToken(token)
		message := fmt.Sprintf(
			"Method list_commands_by_group by user %s, group id %s took %s to complete",
			email, groupID, time.Since(begin),
		)
		if err != nil {
			lm.logger.Warn(fmt.Sprintf("%s with error: %s.", message, err))
			return
		}
		lm.logger.Info(fmt.Sprintf("%s without errors.", message))
	}(time.Now())

	return lm.svc.ListCommandsByGroup(ctx, token, groupID, pm)
}

func (lm *loggingMiddleware) RemoveThingCommands(ctx context.Context, token, thingID string, pm commands.PageMetadata) (err error) {
	defer func(begin time.Time) {
		email := authn.EmailFromToken(token)
		message := fmt.Sprintf(
			"Method remove_thing_commands by user %s, thing id %s took %s to complete",
			email, thingID, time.Since(begin),
		)
		if err != nil {
			lm.logger.Warn(fmt.Sprintf("%s with error: %s.", message, err))
			return
		}
		lm.logger.Info(fmt.Sprintf("%s without errors.", message))
	}(time.Now())

	return lm.svc.RemoveThingCommands(ctx, token, thingID, pm)
}

func (lm *loggingMiddleware) RemoveGroupCommands(ctx context.Context, token, groupID string, pm commands.PageMetadata) (err error) {
	defer func(begin time.Time) {
		email := authn.EmailFromToken(token)
		message := fmt.Sprintf(
			"Method remove_group_commands by user %s, group id %s took %s to complete",
			email, groupID, time.Since(begin),
		)
		if err != nil {
			lm.logger.Warn(fmt.Sprintf("%s with error: %s.", message, err))
			return
		}
		lm.logger.Info(fmt.Sprintf("%s without errors.", message))
	}(time.Now())

	return lm.svc.RemoveGroupCommands(ctx, token, groupID, pm)
}

func (lm *loggingMiddleware) RemoveCommandsByThing(ctx context.Context, thingID string) (err error) {
	defer func(begin time.Time) {
		message := fmt.Sprintf(
			"Method remove_commands_by_thing for thing id %s took %s to complete",
			thingID, time.Since(begin),
		)
		if err != nil {
			lm.logger.Warn(fmt.Sprintf("%s with error: %s.", message, err))
			return
		}
		lm.logger.Info(fmt.Sprintf("%s without errors.", message))
	}(time.Now())

	return lm.svc.RemoveCommandsByThing(ctx, thingID)
}

func (lm *loggingMiddleware) RemoveCommandsByGroup(ctx context.Context, groupID string, thingIDs []string) (err error) {
	defer func(begin time.Time) {
		message := fmt.Sprintf(
			"Method remove_commands_by_group for group id %s took %s to complete",
			groupID, time.Since(begin),
		)
		if err != nil {
			lm.logger.Warn(fmt.Sprintf("%s with error: %s.", message, err))
			return
		}
		lm.logger.Info(fmt.Sprintf("%s without errors.", message))
	}(time.Now())

	return lm.svc.RemoveCommandsByGroup(ctx, groupID, thingIDs)
}

func (lm *loggingMiddleware) ConsumeCommand(subject string, cmd protomfx.Command) (err error) {
	defer func(begin time.Time) {
		message := fmt.Sprintf(
			"Method consume_command for subject %s took %s to complete",
			subject, time.Since(begin),
		)
		if err != nil {
			lm.logger.Warn(fmt.Sprintf("%s with error: %s.", message, err))
			return
		}
		lm.logger.Info(fmt.Sprintf("%s without errors.", message))
	}(time.Now())

	return lm.svc.ConsumeCommand(subject, cmd)
}
