// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package messages

import (
	"context"
	"net/http"

	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/readers"
	"github.com/go-kit/kit/endpoint"
)

func listJSONMessagesEndpoint(svc readers.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(listJSONMessagesReq)
		if err := req.validate(); err != nil {
			return nil, err
		}

		page, err := svc.ListJSONMessages(ctx, req.token, req.thingKey, req.pageMeta)
		if err != nil {
			return nil, err
		}

		var total *uint64
		if !req.pageMeta.NoTotal {
			total = &page.Total
		}

		return listJSONMessagesRes{
			JSONPageMetadata: req.pageMeta,
			Total:            total,
			Messages:         page.Messages,
		}, nil
	}
}

func listSenMLMessagesEndpoint(svc readers.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(listSenMLMessagesReq)
		if err := req.validate(); err != nil {
			return nil, err
		}

		page, err := svc.ListSenMLMessages(ctx, req.token, req.thingKey, req.pageMeta)
		if err != nil {
			return nil, err
		}

		var total *uint64
		if !req.pageMeta.NoTotal {
			total = &page.Total
		}

		return listSenMLMessagesRes{
			SenMLPageMetadata: req.pageMeta,
			Total:             total,
			Messages:          page.Messages,
		}, nil
	}
}

func searchJSONMessagesEndpoint(svc readers.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(searchJSONMessagesReq)
		if err := req.validate(); err != nil {
			return nil, err
		}

		results := svc.SearchJSONMessages(ctx, req.token, req.jsonPageMetadatas)
		items := make([]searchJSONResultItem, len(results))
		for i, result := range results {
			if result.Err != nil {
				items[i] = searchJSONResultItem{Error: result.Err.Error()}
				continue
			}

			var total *uint64
			if !req.jsonPageMetadatas[i].NoTotal {
				total = &result.Page.Total
			}
			items[i] = searchJSONResultItem{Total: total, Messages: result.Page.Messages}
		}

		return searchJSONMessagesRes(items), nil
	}
}

func searchSenMLMessagesEndpoint(svc readers.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(searchSenMLMessagesReq)
		if err := req.validate(); err != nil {
			return nil, err
		}

		results := svc.SearchSenMLMessages(ctx, req.token, req.senmlPageMetadatas)
		items := make([]searchSenMLResultItem, len(results))
		for i, result := range results {
			if result.Err != nil {
				items[i] = searchSenMLResultItem{Error: result.Err.Error()}
				continue
			}

			var total *uint64
			if !req.senmlPageMetadatas[i].NoTotal {
				total = &result.Page.Total
			}
			items[i] = searchSenMLResultItem{Total: total, Messages: result.Page.Messages}
		}

		return searchSenMLMessagesRes(items), nil
	}
}

func deleteAllJSONMessagesEndpoint(svc readers.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(deleteAllJSONMessagesReq)
		if err := req.validate(); err != nil {
			return nil, err
		}

		if err := svc.DeleteAllJSONMessages(ctx, req.token, req.pageMeta); err != nil {
			return nil, err
		}

		return apiutil.EmptyRes{StatusCode: http.StatusNoContent}, nil
	}
}

func deleteJSONMessagesEndpoint(svc readers.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(deleteJSONMessagesReq)
		if err := req.validate(); err != nil {
			return nil, err
		}

		if err := svc.DeleteJSONMessages(ctx, req.token, req.pageMeta); err != nil {
			return nil, err
		}

		return apiutil.EmptyRes{StatusCode: http.StatusNoContent}, nil
	}
}

func deleteAllSenMLMessagesEndpoint(svc readers.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(deleteAllSenMLMessagesReq)
		if err := req.validate(); err != nil {
			return nil, err
		}

		if err := svc.DeleteAllSenMLMessages(ctx, req.token, req.pageMeta); err != nil {
			return nil, err
		}

		return apiutil.EmptyRes{StatusCode: http.StatusNoContent}, nil
	}
}

func deleteSenMLMessagesEndpoint(svc readers.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(deleteSenMLMessagesReq)
		if err := req.validate(); err != nil {
			return nil, err
		}

		if err := svc.DeleteSenMLMessages(ctx, req.token, req.pageMeta); err != nil {
			return nil, err
		}

		return apiutil.EmptyRes{StatusCode: http.StatusNoContent}, nil
	}
}

func exportJSONMessagesEndpoint(svc readers.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(exportJSONMessagesReq)

		if err := req.validate(); err != nil {
			return nil, err
		}

		page, err := svc.ExportJSONMessages(ctx, req.token, req.pageMeta)
		if err != nil {
			return nil, err
		}

		var data []byte
		switch req.convertFormat {
		case jsonFormat:
			if data, err = ConvertJSONToJSONFile(page, req.timeFormat); err != nil {
				return nil, errors.Wrap(errors.ErrBackupMessages, err)
			}
		default:
			if data, err = ConvertJSONToCSVFile(page, req.timeFormat); err != nil {
				return nil, errors.Wrap(errors.ErrBackupMessages, err)
			}
		}

		return exportFileRes{
			file: data,
		}, nil
	}
}

func exportSenMLMessagesEndpoint(svc readers.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(exportSenMLMessagesReq)

		if err := req.validate(); err != nil {
			return nil, err
		}

		page, err := svc.ExportSenMLMessages(ctx, req.token, req.pageMeta)
		if err != nil {
			return nil, err
		}

		var data []byte
		switch req.convertFormat {
		case jsonFormat:
			if data, err = ConvertSenMLToJSONFile(page, req.timeFormat); err != nil {
				return nil, errors.Wrap(errors.ErrBackupMessages, err)
			}
		default:
			if data, err = ConvertSenMLToCSVFile(page, req.timeFormat); err != nil {
				return nil, errors.Wrap(errors.ErrBackupMessages, err)
			}
		}

		return exportFileRes{
			file: data,
		}, nil
	}
}

func viewMessageStatsByGroupEndpoint(svc readers.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(viewMessageStatsByGroupReq)
		if err := req.validate(); err != nil {
			return nil, err
		}

		stats, err := svc.ViewMessageStatsByGroup(ctx, req.token, req.groupID, req.query)
		if err != nil {
			return nil, err
		}

		return buildMessageStatsResponse(req.query, stats), nil
	}
}

func viewMessageStatsByOrgEndpoint(svc readers.Service) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		req := request.(viewMessageStatsByOrgReq)
		if err := req.validate(); err != nil {
			return nil, err
		}

		stats, err := svc.ViewMessageStatsByOrg(ctx, req.token, req.orgID, req.query)
		if err != nil {
			return nil, err
		}

		return buildMessageStatsResponse(req.query, stats), nil
	}
}

func buildMessageStatsResponse(q readers.MessageStatsQuery, stats []readers.MessageStat) messageStatsRes {
	res := messageStatsRes{
		From:        q.From,
		To:          q.To,
		AggInterval: q.AggInterval,
		AggValue:    q.AggValue,
		Counts:      make([]messageStatRes, 0, len(stats)),
	}

	for _, stat := range stats {
		statRes := messageStatRes{
			Time:     stat.Time,
			Protocol: stat.Protocol,
			ThingID:  stat.ThingID,
			SenML:    stat.SenML,
			JSON:     stat.JSON,
		}
		res.Counts = append(res.Counts, statRes)
	}

	return res
}
