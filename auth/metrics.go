// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"context"
	"net/url"

	"github.com/MainfluxLabs/mainflux/pkg/errors"
)

const (
	MetricsQuery      = "query"
	MetricsQueryRange = "query_range"
)

var ErrMetricsUnavailable = errors.New("metrics store unavailable")

type MetricsResult struct {
	StatusCode int
	Body       []byte
}

type MetricsReader interface {
	Read(ctx context.Context, endpoint string, params url.Values) (MetricsResult, error)
}

type Metrics interface {
	QueryMetrics(ctx context.Context, token, endpoint string, params url.Values) (MetricsResult, error)
}

func (svc service) QueryMetrics(ctx context.Context, token, endpoint string, params url.Values) (MetricsResult, error) {
	if err := svc.Authorize(ctx, AuthzReq{Token: token, Subject: PlatformSub}); err != nil {
		return MetricsResult{}, err
	}

	return svc.metrics.Read(ctx, endpoint, params)
}
