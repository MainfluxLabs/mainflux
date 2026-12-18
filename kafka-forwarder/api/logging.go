// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

//go:build !test

package api

import (
	"context"
	"errors"
	"fmt"
	"time"

	forwarder "github.com/MainfluxLabs/mainflux/kafka-forwarder"
	log "github.com/MainfluxLabs/mainflux/logger"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
)

var _ forwarder.Service = (*loggingMiddleware)(nil)

type loggingMiddleware struct {
	logger log.Logger
	svc    forwarder.Service
}

func LoggingMiddleware(svc forwarder.Service, logger log.Logger) forwarder.Service {
	return &loggingMiddleware{
		logger: logger,
		svc:    svc,
	}
}

func (lm *loggingMiddleware) Forward(ctx context.Context, msgs []protomfx.Message) (errs []error) {
	defer func(begin time.Time) {
		message := fmt.Sprintf("Method forward for %d messages took %s to complete", len(msgs), time.Since(begin))
		if err := errors.Join(errs...); err != nil {
			lm.logger.Warn(fmt.Sprintf("%s with error: %s.", message, err))
			return
		}
		lm.logger.Info(fmt.Sprintf("%s without errors.", message))
	}(time.Now())

	return lm.svc.Forward(ctx, msgs)
}
