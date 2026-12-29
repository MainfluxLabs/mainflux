// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

//go:build !test

package api

import (
	"context"
	"time"

	forwarder "github.com/MainfluxLabs/mainflux/kafka-forwarder"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	"github.com/go-kit/kit/metrics"
)

var _ forwarder.Service = (*metricsMiddleware)(nil)

type metricsMiddleware struct {
	counter metrics.Counter
	latency metrics.Histogram
	svc     forwarder.Service
}

func MetricsMiddleware(svc forwarder.Service, counter metrics.Counter, latency metrics.Histogram) forwarder.Service {
	return &metricsMiddleware{
		counter: counter,
		latency: latency,
		svc:     svc,
	}
}

func (mm *metricsMiddleware) Forward(ctx context.Context, msgs []protomfx.Message) []error {
	defer func(begin time.Time) {
		mm.counter.With("method", "forward").Add(1)
		mm.latency.With("method", "forward").Observe(time.Since(begin).Seconds())
	}(time.Now())

	return mm.svc.Forward(ctx, msgs)
}
