// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package grpc

import (
	"context"
	"encoding/json"

	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	"github.com/MainfluxLabs/mainflux/pkg/protoutil"
	senmlmsg "github.com/MainfluxLabs/mainflux/pkg/transformers/senml"
	"github.com/MainfluxLabs/mainflux/readers"
	kitot "github.com/go-kit/kit/tracing/opentracing"
	kitgrpc "github.com/go-kit/kit/transport/grpc"
	"github.com/opentracing/opentracing-go"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var _ protomfx.ReadersServiceServer = (*grpcServer)(nil)

type grpcServer struct {
	listJSONMessages  kitgrpc.Handler
	listSenMLMessages kitgrpc.Handler
}

// NewServer returns new ReadersServiceServer instance.
func NewServer(tracer opentracing.Tracer, svc readers.Service) protomfx.ReadersServiceServer {
	return &grpcServer{
		listJSONMessages: kitgrpc.NewServer(
			kitot.TraceServer(tracer, "list_json_messages")(listJSONMessagesEndpoint(svc)),
			decodeListJSONMessagesRequest,
			encodeListJSONMessagesResponse,
		),
		listSenMLMessages: kitgrpc.NewServer(
			kitot.TraceServer(tracer, "list_senml_messages")(listSenMLMessagesEndpoint(svc)),
			decodeListSenMLMessagesRequest,
			encodeListSenMLMessagesResponse,
		),
	}
}

func (gs *grpcServer) ListJSONMessages(ctx context.Context, req *protomfx.ListJSONMessagesReq) (*protomfx.ListJSONMessagesRes, error) {
	_, res, err := gs.listJSONMessages.ServeGRPC(ctx, req)
	if err != nil {
		return nil, encodeError(err)
	}
	return res.(*protomfx.ListJSONMessagesRes), nil
}

func (gs *grpcServer) ListSenMLMessages(ctx context.Context, req *protomfx.ListSenMLMessagesReq) (*protomfx.ListSenMLMessagesRes, error) {
	_, res, err := gs.listSenMLMessages.ServeGRPC(ctx, req)
	if err != nil {
		return nil, encodeError(err)
	}
	return res.(*protomfx.ListSenMLMessagesRes), nil
}

type messagesPageMetadataReq interface {
	GetOffset() uint64
	GetLimit() uint64
	GetSubtopic() string
	GetThingId() string
	GetProtocol() string
	GetFrom() int64
	GetTo() int64
	GetAggInterval() string
	GetAggValue() uint64
	GetAggType() string
	GetAggFields() []string
	GetDir() string
	GetArea() []*protomfx.Location
}

func decodeMessagesPageMetadata(req messagesPageMetadataReq) domain.MessagesPageMetadata {
	return domain.MessagesPageMetadata{
		Offset:      req.GetOffset(),
		Limit:       req.GetLimit(),
		Subtopic:    req.GetSubtopic(),
		ThingID:     req.GetThingId(),
		Protocol:    req.GetProtocol(),
		From:        req.GetFrom(),
		To:          req.GetTo(),
		AggInterval: req.GetAggInterval(),
		AggValue:    req.GetAggValue(),
		AggType:     req.GetAggType(),
		AggFields:   req.GetAggFields(),
		Dir:         req.GetDir(),
		Area:        decodeArea(req.GetArea()),
	}
}

func decodeArea(locations []*protomfx.Location) domain.Area {
	var area domain.Area
	for _, location := range locations {
		area = append(area, domain.Point{Lat: location.GetLat(), Lon: location.GetLon()})
	}

	return area
}

func decodeListJSONMessagesRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(*protomfx.ListJSONMessagesReq)
	return listJSONMessagesReq{
		thingKey: domain.ThingKey{Value: req.GetThingKey().GetValue(), Type: req.GetThingKey().GetType()},
		pm: domain.JSONPageMetadata{
			MessagesPageMetadata: decodeMessagesPageMetadata(req),
			KeyValues:            decodeKeyValues(req.GetKeyValues()),
			Comparator:           req.GetComparator(),
		},
	}, nil
}

func decodeKeyValues(kvs []*protomfx.KeyValue) []domain.KeyValue {
	var res []domain.KeyValue
	for _, kv := range kvs {
		res = append(res, domain.KeyValue{Key: kv.GetKey(), Value: kv.GetValue()})
	}

	return res
}

func decodeListSenMLMessagesRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(*protomfx.ListSenMLMessagesReq)
	return listSenMLMessagesReq{
		thingKey: domain.ThingKey{Value: req.GetThingKey().GetValue(), Type: req.GetThingKey().GetType()},
		pm: domain.SenMLPageMetadata{
			MessagesPageMetadata: decodeMessagesPageMetadata(req),
			Name:                 req.GetName(),
			Value:                req.GetValue(),
			Comparator:           req.GetComparator(),
			BoolValue:            req.GetBoolValue(),
			StringValue:          req.GetStringValue(),
			DataValue:            req.GetDataValue(),
		},
	}, nil
}

func encodeListJSONMessagesResponse(_ context.Context, grpcRes any) (any, error) {
	res := grpcRes.(listJSONMessagesRes)
	msgs := make([]*protomfx.Message, 0, len(res.page.Messages))
	for _, m := range res.page.Messages {
		msgMap, ok := m.(map[string]any)
		if !ok {
			continue
		}

		msgs = append(msgs, protoutil.JSONMapMessageToProto(msgMap))
	}

	return &protomfx.ListJSONMessagesRes{
		Total:    res.page.Total,
		Messages: msgs,
	}, nil
}

func encodeListSenMLMessagesResponse(_ context.Context, grpcRes any) (any, error) {
	res := grpcRes.(listSenMLMessagesRes)
	msgs := make([]*protomfx.Message, 0, len(res.page.Messages))
	for _, m := range res.page.Messages {
		sm, ok := m.(senmlmsg.Message)
		if !ok {
			continue
		}
		payload, err := json.Marshal(sm)
		if err != nil {
			continue
		}
		msgs = append(msgs, &protomfx.Message{
			ThingId:     sm.ThingID,
			Subtopic:    sm.Subtopic,
			Protocol:    sm.Protocol,
			ContentType: "application/senml+json",
			Records: []*protomfx.Record{
				{
					Payload: payload,
					Time:    sm.Time,
				},
			},
		})
	}

	return &protomfx.ListSenMLMessagesRes{
		Total:    res.page.Total,
		Messages: msgs,
	}, nil
}

func encodeError(err error) error {
	if _, ok := status.FromError(err); ok {
		return err
	}

	switch {
	case err == nil:
		return nil
	case err == apiutil.ErrInvalidQueryParams,
		err == apiutil.ErrInvalidComparator:
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Contains(err, errors.ErrAuthentication):
		return status.Error(codes.Unauthenticated, err.Error())
	case errors.Contains(err, errors.ErrAuthorization):
		return status.Error(codes.PermissionDenied, err.Error())
	case errors.Contains(err, dbutil.ErrNotFound):
		return status.Error(codes.NotFound, err.Error())
	default:
		return status.Error(codes.Internal, "internal server error")
	}
}
