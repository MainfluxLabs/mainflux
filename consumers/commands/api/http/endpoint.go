// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package http

import (
	"context"

	"github.com/MainfluxLabs/mainflux/consumers/commands"
	"github.com/go-kit/kit/endpoint"
)

func listThingCommandsEndpoint(svc commands.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(listThingCommandsReq)
		if err := req.validate(); err != nil {
			return nil, err
		}

		page, err := svc.ListCommandsByThing(ctx, req.token, req.thingID, req.pageMetadata)
		if err != nil {
			return nil, err
		}

		return buildCommandsPageRes(page, req.pageMetadata), nil
	}
}

func listGroupCommandsEndpoint(svc commands.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(listGroupCommandsReq)
		if err := req.validate(); err != nil {
			return nil, err
		}

		page, err := svc.ListCommandsByGroup(ctx, req.token, req.groupID, req.pageMetadata)
		if err != nil {
			return nil, err
		}

		return buildCommandsPageRes(page, req.pageMetadata), nil
	}
}
