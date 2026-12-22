// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package http

import (
	"context"
	"net/http"

	"github.com/MainfluxLabs/mainflux/consumers/commands"
	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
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

func removeThingCommandsEndpoint(svc commands.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(removeThingCommandsReq)
		if err := req.validate(); err != nil {
			return nil, err
		}

		if err := svc.RemoveThingCommands(ctx, req.token, req.thingID, req.pageMetadata); err != nil {
			return nil, err
		}

		return apiutil.EmptyRes{StatusCode: http.StatusNoContent}, nil
	}
}

func removeGroupCommandsEndpoint(svc commands.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(removeGroupCommandsReq)
		if err := req.validate(); err != nil {
			return nil, err
		}

		if err := svc.RemoveGroupCommands(ctx, req.token, req.groupID, req.pageMetadata); err != nil {
			return nil, err
		}

		return apiutil.EmptyRes{StatusCode: http.StatusNoContent}, nil
	}
}
