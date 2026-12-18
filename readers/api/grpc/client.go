// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package grpc

import (
	"context"
	"encoding/json"
	"time"

	"github.com/MainfluxLabs/mainflux/pkg/domain"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	"github.com/MainfluxLabs/mainflux/pkg/protoutil"
	senmlmsg "github.com/MainfluxLabs/mainflux/pkg/transformers/senml"
	"github.com/go-kit/kit/endpoint"
	kitot "github.com/go-kit/kit/tracing/opentracing"
	kitgrpc "github.com/go-kit/kit/transport/grpc"
	"github.com/opentracing/opentracing-go"
	"google.golang.org/grpc"
)

var _ domain.ReadersClient = (*grpcClient)(nil)

type grpcClient struct {
	timeout           time.Duration
	listJSONMessages  endpoint.Endpoint
	listSenMLMessages endpoint.Endpoint
}

// NewClient returns new gRPC client instance implementing domain.ReadersClient.
func NewClient(conn *grpc.ClientConn, tracer opentracing.Tracer, timeout time.Duration) domain.ReadersClient {
	svcName := "protomfx.ReadersService"

	return &grpcClient{
		timeout: timeout,
		listJSONMessages: kitot.TraceClient(tracer, "list_json_messages")(kitgrpc.NewClient(
			conn,
			svcName,
			"ListJSONMessages",
			encodeListJSONMessagesRequest,
			decodeListJSONMessagesResponse,
			protomfx.ListJSONMessagesRes{},
		).Endpoint()),
		listSenMLMessages: kitot.TraceClient(tracer, "list_senml_messages")(kitgrpc.NewClient(
			conn,
			svcName,
			"ListSenMLMessages",
			encodeListSenMLMessagesRequest,
			decodeListSenMLMessagesResponse,
			protomfx.ListSenMLMessagesRes{},
		).Endpoint()),
	}
}

func (c grpcClient) ListJSONMessages(ctx context.Context, key domain.ThingKey, pm domain.JSONPageMetadata) (domain.JSONMessagesPage, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	res, err := c.listJSONMessages(ctx, listJSONMessagesReq{thingKey: key, pm: pm})
	if err != nil {
		return domain.JSONMessagesPage{}, err
	}

	r := res.(listJSONMessagesRes)
	return r.page, nil
}

func (c grpcClient) ListSenMLMessages(ctx context.Context, key domain.ThingKey, pm domain.SenMLPageMetadata) (domain.SenMLMessagesPage, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	res, err := c.listSenMLMessages(ctx, listSenMLMessagesReq{thingKey: key, pm: pm})
	if err != nil {
		return domain.SenMLMessagesPage{}, err
	}

	r := res.(listSenMLMessagesRes)
	return r.page, nil
}

func encodeListJSONMessagesRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(listJSONMessagesReq)
	return &protomfx.ListJSONMessagesReq{
		ThingKey:    &protomfx.ThingKey{Value: req.thingKey.Value, Type: req.thingKey.Type},
		Offset:      req.pm.Offset,
		Limit:       req.pm.Limit,
		Subtopic:    req.pm.Subtopic,
		ThingId:     req.pm.ThingID,
		Protocol:    req.pm.Protocol,
		From:        req.pm.From,
		To:          req.pm.To,
		AggInterval: req.pm.AggInterval,
		AggValue:    req.pm.AggValue,
		AggType:     req.pm.AggType,
		AggFields:   req.pm.AggFields,
		Dir:         req.pm.Dir,
		Comparator:  req.pm.Comparator,
		KeyValues:   encodeKeyValues(req.pm.KeyValues),
		Area:        encodeArea(req.pm.Area),
	}, nil
}

func encodeArea(area domain.Area) []*protomfx.Location {
	var locations []*protomfx.Location
	for _, point := range area {
		locations = append(locations, &protomfx.Location{Lat: point.Lat, Lon: point.Lon})
	}

	return locations
}

func encodeKeyValues(kvs []domain.KeyValue) []*protomfx.KeyValue {
	var res []*protomfx.KeyValue
	for _, kv := range kvs {
		res = append(res, &protomfx.KeyValue{Key: kv.Key, Value: kv.Value})
	}

	return res
}

func encodeListSenMLMessagesRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(listSenMLMessagesReq)
	return &protomfx.ListSenMLMessagesReq{
		ThingKey:    &protomfx.ThingKey{Value: req.thingKey.Value, Type: req.thingKey.Type},
		Offset:      req.pm.Offset,
		Limit:       req.pm.Limit,
		Subtopic:    req.pm.Subtopic,
		ThingId:     req.pm.ThingID,
		Protocol:    req.pm.Protocol,
		Name:        req.pm.Name,
		Value:       req.pm.Value,
		Comparator:  req.pm.Comparator,
		BoolValue:   req.pm.BoolValue,
		StringValue: req.pm.StringValue,
		DataValue:   req.pm.DataValue,
		From:        req.pm.From,
		To:          req.pm.To,
		AggInterval: req.pm.AggInterval,
		AggValue:    req.pm.AggValue,
		AggType:     req.pm.AggType,
		AggFields:   req.pm.AggFields,
		Dir:         req.pm.Dir,
		Area:        encodeArea(req.pm.Area),
	}, nil
}

func decodeListJSONMessagesResponse(_ context.Context, grpcRes any) (any, error) {
	res := grpcRes.(*protomfx.ListJSONMessagesRes)
	msgs := make([]domain.Message, 0, len(res.GetMessages()))
	for _, pm := range res.GetMessages() {
		msgMap, err := protoutil.ProtoJSONMessageToMap(pm)
		if err != nil {
			return nil, err
		}

		msgs = append(msgs, msgMap)
	}

	return listJSONMessagesRes{
		page: domain.JSONMessagesPage{
			MessagesPage: domain.MessagesPage{
				Total:    res.GetTotal(),
				Messages: msgs,
			},
		},
	}, nil
}

func decodeListSenMLMessagesResponse(_ context.Context, grpcRes any) (any, error) {
	res := grpcRes.(*protomfx.ListSenMLMessagesRes)

	msgs := make([]domain.Message, 0, len(res.GetMessages()))
	for _, pm := range res.GetMessages() {
		for _, record := range pm.GetRecords() {
			var sm senmlmsg.Message
			if err := json.Unmarshal(record.GetPayload(), &sm); err != nil {
				continue
			}
			msgs = append(msgs, sm)
		}
	}

	return listSenMLMessagesRes{
		page: domain.SenMLMessagesPage{
			MessagesPage: domain.MessagesPage{
				Total:    res.GetTotal(),
				Messages: msgs,
			},
		},
	}, nil
}
