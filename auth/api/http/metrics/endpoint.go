// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package metrics

import (
	"context"

	"github.com/MainfluxLabs/mainflux/auth"
	"github.com/go-kit/kit/endpoint"
)

func queryMetricsEndpoint(svc auth.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(queryMetricsReq)
		if err := req.validate(); err != nil {
			return nil, err
		}

		res, err := svc.QueryMetrics(ctx, req.token, req.endpoint, req.params)
		if err != nil {
			return nil, err
		}

		return queryMetricsRes{statusCode: res.StatusCode, body: res.Body}, nil
	}
}
