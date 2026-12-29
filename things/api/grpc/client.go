// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package grpc

import (
	"context"
	"time"

	"github.com/MainfluxLabs/mainflux/pkg/domain"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	"github.com/MainfluxLabs/mainflux/pkg/protoutil"
	"github.com/go-kit/kit/endpoint"
	kitot "github.com/go-kit/kit/tracing/opentracing"
	kitgrpc "github.com/go-kit/kit/transport/grpc"
	"github.com/opentracing/opentracing-go"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/emptypb"
)

var _ domain.ThingsClient = (*grpcClient)(nil)

type grpcClient struct {
	timeout                     time.Duration
	getPubConfigByKey           endpoint.Endpoint
	getConfigByThing            endpoint.Endpoint
	canUserAccessThing          endpoint.Endpoint
	canUserAccessThings         endpoint.Endpoint
	canUserAccessProfile        endpoint.Endpoint
	canUserAccessGroup          endpoint.Endpoint
	canThingAccessGroup         endpoint.Endpoint
	canThingCommand             endpoint.Endpoint
	canThingGroupCommand        endpoint.Endpoint
	identify                    endpoint.Endpoint
	getGroupIDByThing           endpoint.Endpoint
	getGroupIDByProfile         endpoint.Endpoint
	getGroupIDsByOrg            endpoint.Endpoint
	getThingIDsByProfile        endpoint.Endpoint
	getThingIDsByGroup          endpoint.Endpoint
	getThingIDsByOrg            endpoint.Endpoint
	createGroupMemberships      endpoint.Endpoint
	removeGroupMembershipsByOrg endpoint.Endpoint
	getGroup                    endpoint.Endpoint
	getKeyByThingID             endpoint.Endpoint
	getGroupIDsByThings         endpoint.Endpoint
}

// NewClient returns new gRPC client instance implementing domain.Client.
func NewClient(conn *grpc.ClientConn, tracer opentracing.Tracer, timeout time.Duration) domain.ThingsClient {
	svcName := "protomfx.ThingsService"

	return &grpcClient{
		timeout: timeout,
		getPubConfigByKey: kitot.TraceClient(tracer, "get_pub_config_by_key")(kitgrpc.NewClient(
			conn,
			svcName,
			"GetPubConfigByKey",
			encodeGetPubConfigByKeyRequest,
			decodeGetPubConfigByKeyResponse,
			protomfx.PubConfigByKeyRes{},
		).Endpoint()),
		getConfigByThing: kitot.TraceClient(tracer, "get_config_by_thing")(kitgrpc.NewClient(
			conn,
			svcName,
			"GetConfigByThing",
			encodeGetConfigByThingRequest,
			decodeGetConfigByThingResponse,
			protomfx.ConfigByThingRes{},
		).Endpoint()),
		canUserAccessThing: kitot.TraceClient(tracer, "can_user_access_thing")(kitgrpc.NewClient(
			conn,
			svcName,
			"CanUserAccessThing",
			encodeUserAccessThingRequest,
			decodeEmptyResponse,
			emptypb.Empty{},
		).Endpoint()),
		canUserAccessThings: kitot.TraceClient(tracer, "can_user_access_things")(kitgrpc.NewClient(
			conn,
			svcName,
			"CanUserAccessThings",
			encodeUserAccessThingsRequest,
			decodeEmptyResponse,
			emptypb.Empty{},
		).Endpoint()),
		canUserAccessProfile: kitot.TraceClient(tracer, "can_user_access_profile")(kitgrpc.NewClient(
			conn,
			svcName,
			"CanUserAccessProfile",
			encodeUserAccessProfileRequest,
			decodeEmptyResponse,
			emptypb.Empty{},
		).Endpoint()),
		canUserAccessGroup: kitot.TraceClient(tracer, "can_user_access_group")(kitgrpc.NewClient(
			conn,
			svcName,
			"CanUserAccessGroup",
			encodeUserAccessGroupRequest,
			decodeEmptyResponse,
			emptypb.Empty{},
		).Endpoint()),
		canThingAccessGroup: kitot.TraceClient(tracer, "can_thing_access_group")(kitgrpc.NewClient(
			conn,
			svcName,
			"CanThingAccessGroup",
			encodeThingAccessGroupRequest,
			decodeEmptyResponse,
			emptypb.Empty{},
		).Endpoint()),
		canThingCommand: kitot.TraceClient(tracer, "can_thing_command")(kitgrpc.NewClient(
			conn,
			svcName,
			"CanThingCommand",
			encodeThingCommandRequest,
			decodeEmptyResponse,
			emptypb.Empty{},
		).Endpoint()),
		canThingGroupCommand: kitot.TraceClient(tracer, "can_thing_group_command")(kitgrpc.NewClient(
			conn,
			svcName,
			"CanThingGroupCommand",
			encodeThingGroupCommandRequest,
			decodeEmptyResponse,
			emptypb.Empty{},
		).Endpoint()),
		identify: kitot.TraceClient(tracer, "identify")(kitgrpc.NewClient(
			conn,
			svcName,
			"Identify",
			encodeIdentifyRequest,
			decodeIdentityResponse,
			protomfx.ThingID{},
		).Endpoint()),
		getGroupIDByThing: kitot.TraceClient(tracer, "get_group_id_by_thing")(kitgrpc.NewClient(
			conn,
			svcName,
			"GetGroupIDByThing",
			encodeGetGroupIDByThingRequest,
			decodeGetGroupIDResponse,
			protomfx.GroupID{},
		).Endpoint()),
		getGroupIDByProfile: kitot.TraceClient(tracer, "get_group_id_by_profile")(kitgrpc.NewClient(
			conn,
			svcName,
			"GetGroupIDByProfile",
			encodeGetGroupIDByProfileRequest,
			decodeGetGroupIDResponse,
			protomfx.GroupID{},
		).Endpoint()),
		getGroupIDsByOrg: kitot.TraceClient(tracer, "get_group_ids_by_org")(kitgrpc.NewClient(
			conn,
			svcName,
			"GetGroupIDsByOrg",
			encodeGetGroupIDsByOrgRequest,
			decodeGetGroupIDsResponse,
			protomfx.GroupIDs{},
		).Endpoint()),
		getThingIDsByProfile: kitot.TraceClient(tracer, "get_thing_ids_by_profile")(kitgrpc.NewClient(
			conn,
			svcName,
			"GetThingIDsByProfile",
			encodeGetThingIDsByProfileRequest,
			decodeGetThingIDsResponse,
			protomfx.ThingIDs{},
		).Endpoint()),
		getThingIDsByGroup: kitot.TraceClient(tracer, "get_thing_ids_by_group")(kitgrpc.NewClient(
			conn,
			svcName,
			"GetThingIDsByGroup",
			encodeGetThingIDsByGroupRequest,
			decodeGetThingIDsResponse,
			protomfx.ThingIDs{},
		).Endpoint()),
		getThingIDsByOrg: kitot.TraceClient(tracer, "get_thing_ids_by_org")(kitgrpc.NewClient(
			conn,
			svcName,
			"GetThingIDsByOrg",
			encodeGetThingIDsByOrgRequest,
			decodeGetThingIDsResponse,
			protomfx.ThingIDs{},
		).Endpoint()),
		createGroupMemberships: kitot.TraceClient(tracer, "create_group_memebrships")(kitgrpc.NewClient(
			conn,
			svcName,
			"CreateGroupMemberships",
			encodeCreateGroupMembershipsRequest,
			decodeEmptyResponse,
			emptypb.Empty{},
		).Endpoint()),
		removeGroupMembershipsByOrg: kitot.TraceClient(tracer, "remove_group_memberships_by_org")(
			kitgrpc.NewClient(
				conn,
				svcName,
				"RemoveGroupMembershipsByOrg",
				encodeRemoveGroupMembershipsByOrgRequest,
				decodeEmptyResponse,
				emptypb.Empty{},
			).Endpoint()),
		getGroup: kitot.TraceClient(tracer, "get_group")(kitgrpc.NewClient(
			conn,
			svcName,
			"GetGroup",
			encodeGetGroupRequest,
			decodeGetGroupResponse,
			protomfx.Group{},
		).Endpoint()),
		getKeyByThingID: kitot.TraceClient(tracer, "get_key_by_thing_id")(kitgrpc.NewClient(
			conn,
			svcName,
			"GetKeyByThingID",
			encodeGetKeyByThingIDRequest,
			decodeGetKeyByThingIDResponse,
			protomfx.ThingKey{},
		).Endpoint()),
		getGroupIDsByThings: kitot.TraceClient(tracer, "get_group_ids_by_things")(kitgrpc.NewClient(
			conn,
			svcName,
			"GetGroupIDsByThings",
			encodeGetGroupIDsByThingsRequest,
			decodeGetGroupIDsByThingsResponse,
			protomfx.GroupIDsByThings{},
		).Endpoint()),
	}
}

func (client grpcClient) GetPubConfigByKey(ctx context.Context, key domain.ThingKey) (domain.PubConfigInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, client.timeout)
	defer cancel()

	tk := thingKey{value: key.Value, keyType: key.Type}

	res, err := client.getPubConfigByKey(ctx, tk)
	if err != nil {
		return domain.PubConfigInfo{}, err
	}

	pc := res.(pubConfigByKeyRes)

	return domain.PubConfigInfo{
		ThingID:       pc.ThingID,
		ProfileConfig: pc.ProfileConfig,
	}, nil
}

func (client grpcClient) GetConfigByThing(ctx context.Context, thingID string) (*domain.ProfileConfig, error) {
	ctx, cancel := context.WithTimeout(ctx, client.timeout)
	defer cancel()

	res, err := client.getConfigByThing(ctx, thingIDReq{thingID: thingID})
	if err != nil {
		return nil, err
	}

	c := res.(configByThingRes)
	return c.config, nil
}

func (client grpcClient) CanUserAccessThing(ctx context.Context, ar domain.UserAccessReq) error {
	r := userAccessThingReq{accessReq: accessReq{token: ar.Token, action: ar.Action}, id: ar.ID}
	_, err := client.canUserAccessThing(ctx, r)

	return err
}

func (client grpcClient) CanUserAccessThings(ctx context.Context, ar domain.UserAccessThingsReq) error {
	r := userAccessThingsReq{accessReq: accessReq{token: ar.Token, action: ar.Action}, ids: ar.IDs, groupID: ar.GroupID}
	_, err := client.canUserAccessThings(ctx, r)

	return err
}

func (client grpcClient) CanUserAccessProfile(ctx context.Context, ar domain.UserAccessReq) error {
	r := userAccessProfileReq{accessReq: accessReq{token: ar.Token, action: ar.Action}, id: ar.ID}
	_, err := client.canUserAccessProfile(ctx, r)

	return err
}

func (client grpcClient) CanUserAccessGroup(ctx context.Context, ar domain.UserAccessReq) error {
	r := userAccessGroupReq{accessReq: accessReq{token: ar.Token, action: ar.Action}, id: ar.ID}
	_, err := client.canUserAccessGroup(ctx, r)

	return err
}

func (client grpcClient) CanThingAccessGroup(ctx context.Context, ar domain.ThingAccessReq) error {
	r := thingAccessGroupReq{thingKey: thingKey{value: ar.Value, keyType: ar.Type}, id: ar.ID}
	_, err := client.canThingAccessGroup(ctx, r)

	return err
}

func (client grpcClient) CanThingCommand(ctx context.Context, req domain.ThingCommandReq) error {
	r := thingCommandReq{thingID: req.ThingID, recipientID: req.RecipientID}
	_, err := client.canThingCommand(ctx, r)
	return err
}

func (client grpcClient) CanThingGroupCommand(ctx context.Context, req domain.ThingGroupCommandReq) error {
	r := thingGroupCommandReq{thingID: req.ThingID, groupID: req.GroupID}
	_, err := client.canThingGroupCommand(ctx, r)
	return err
}

func (client grpcClient) Identify(ctx context.Context, key domain.ThingKey) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, client.timeout)
	defer cancel()

	res, err := client.identify(ctx, thingKey{value: key.Value, keyType: key.Type})
	if err != nil {
		return "", err
	}

	ir := res.(identityRes)

	return ir.id, nil
}

func (client grpcClient) GetGroupIDByThing(ctx context.Context, thingID string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, client.timeout)
	defer cancel()

	res, err := client.getGroupIDByThing(ctx, thingIDReq{thingID: thingID})
	if err != nil {
		return "", err
	}

	tg := res.(groupIDRes)

	return tg.groupID, nil
}

func (client grpcClient) GetGroupIDByProfile(ctx context.Context, profileID string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, client.timeout)
	defer cancel()
	res, err := client.getGroupIDByProfile(ctx, profileIDReq{profileID: profileID})
	if err != nil {
		return "", err
	}
	pg := res.(groupIDRes)
	return pg.groupID, nil
}

func (client grpcClient) GetGroupIDsByOrg(ctx context.Context, ar domain.OrgAccessReq) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, client.timeout)
	defer cancel()

	res, err := client.getGroupIDsByOrg(ctx, orgAccessReq{orgID: ar.OrgID, token: ar.Token})
	if err != nil {
		return nil, err
	}

	ids := res.(groupIDsRes)

	return ids.groupIDs, nil
}

func (client grpcClient) GetThingIDsByProfile(ctx context.Context, profileID string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, client.timeout)
	defer cancel()

	res, err := client.getThingIDsByProfile(ctx, profileIDReq{profileID: profileID})
	if err != nil {
		return nil, err
	}

	ids := res.(thingIDsRes)

	return ids.thingIDs, nil
}

func (client grpcClient) GetGroupIDsByThings(ctx context.Context, thingIDs []string) (map[string]string, error) {
	ctx, cancel := context.WithTimeout(ctx, client.timeout)
	defer cancel()

	res, err := client.getGroupIDsByThings(ctx, thingIDsReq{thingIDs: thingIDs})
	if err != nil {
		return nil, err
	}

	ids := res.(groupIDsByThingsRes)

	return ids.groupIDs, nil
}

func (client grpcClient) GetThingIDsByGroup(ctx context.Context, ar domain.UserAccessReq) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, client.timeout)
	defer cancel()

	r := userAccessGroupReq{accessReq: accessReq{token: ar.Token, action: ar.Action}, id: ar.ID}
	res, err := client.getThingIDsByGroup(ctx, r)
	if err != nil {
		return nil, err
	}

	ids := res.(thingIDsRes)

	return ids.thingIDs, nil
}

func (client grpcClient) GetThingIDsByOrg(ctx context.Context, ar domain.OrgAccessReq) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, client.timeout)
	defer cancel()

	res, err := client.getThingIDsByOrg(ctx, orgAccessReq{orgID: ar.OrgID, token: ar.Token})
	if err != nil {
		return nil, err
	}

	ids := res.(thingIDsRes)

	return ids.thingIDs, nil
}

func (client grpcClient) CreateGroupMemberships(ctx context.Context, memberships ...domain.GroupMembership) error {
	ctx, cancel := context.WithTimeout(ctx, client.timeout)
	defer cancel()

	clientReq := createGroupMembershipsReq{memberships: make([]groupMembership, 0, len(memberships))}
	for _, m := range memberships {
		clientReq.memberships = append(clientReq.memberships, groupMembership{
			userID:  m.MemberID,
			groupID: m.GroupID,
			role:    m.Role,
		})
	}

	_, err := client.createGroupMemberships(ctx, clientReq)

	return err
}

func (client grpcClient) RemoveGroupMembershipsByOrg(ctx context.Context, orgID string, memberIDs ...string) error {
	ctx, cancel := context.WithTimeout(ctx, client.timeout)
	defer cancel()

	req := removeGroupMembershipsByOrgReq{
		orgID:     orgID,
		memberIDs: memberIDs,
	}
	_, err := client.removeGroupMembershipsByOrg(ctx, req)

	return err
}

func (client grpcClient) GetKeyByThingID(ctx context.Context, thingID string) (domain.ThingKey, error) {
	ctx, cancel := context.WithTimeout(ctx, client.timeout)
	defer cancel()

	res, err := client.getKeyByThingID(ctx, thingIDReq{thingID: thingID})
	if err != nil {
		return domain.ThingKey{}, err
	}

	tk := res.(thingKeyRes)

	return domain.ThingKey{Value: tk.value, Type: tk.keyType}, nil
}

func (client grpcClient) GetGroup(ctx context.Context, groupID string) (domain.Group, error) {
	ctx, cancel := context.WithTimeout(ctx, client.timeout)
	defer cancel()

	res, err := client.getGroup(ctx, getGroupReq{groupID: groupID})
	if err != nil {
		return domain.Group{}, err
	}

	gr := res.(groupRes)

	return domain.Group{ID: gr.id, OrgID: gr.orgID, Name: gr.name}, nil
}

func encodeGetPubConfigByKeyRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(thingKey)
	return &protomfx.ThingKey{Value: req.value, Type: req.keyType}, nil
}

func encodeGetConfigByThingRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(thingIDReq)
	return &protomfx.ThingID{Value: req.thingID}, nil
}

func encodeUserAccessThingRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(userAccessThingReq)
	return &protomfx.UserAccessReq{Token: req.token, Id: req.id, Action: req.action}, nil
}

func encodeUserAccessThingsRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(userAccessThingsReq)
	return &protomfx.UserAccessThingsReq{Token: req.token, Ids: req.ids, GroupId: req.groupID, Action: req.action}, nil
}

func encodeUserAccessProfileRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(userAccessProfileReq)
	return &protomfx.UserAccessReq{Token: req.token, Id: req.id, Action: req.action}, nil
}

func encodeUserAccessGroupRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(userAccessGroupReq)
	return &protomfx.UserAccessReq{Token: req.token, Id: req.id, Action: req.action}, nil
}

func encodeThingAccessGroupRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(thingAccessGroupReq)
	return &protomfx.ThingAccessReq{Key: req.thingKey.value, Id: req.id}, nil
}

func encodeThingCommandRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(thingCommandReq)
	return &protomfx.ThingCommandReq{ThingId: req.thingID, RecipientId: req.recipientID}, nil
}

func encodeThingGroupCommandRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(thingGroupCommandReq)
	return &protomfx.ThingGroupCommandReq{ThingId: req.thingID, GroupId: req.groupID}, nil
}

func encodeIdentifyRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(thingKey)
	return &protomfx.ThingKey{Value: req.value, Type: req.keyType}, nil
}

func encodeGetGroupIDByThingRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(thingIDReq)
	return &protomfx.ThingID{Value: req.thingID}, nil
}

func encodeGetGroupIDByProfileRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(profileIDReq)
	return &protomfx.ProfileID{Value: req.profileID}, nil
}

func encodeGetGroupIDsByOrgRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(orgAccessReq)
	return &protomfx.OrgAccessReq{
		OrgId: req.orgID,
		Token: req.token,
	}, nil
}

func encodeGetThingIDsByProfileRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(profileIDReq)
	return &protomfx.ProfileID{
		Value: req.profileID,
	}, nil
}

func encodeGetThingIDsByGroupRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(userAccessGroupReq)
	return &protomfx.UserAccessReq{
		Token:  req.token,
		Id:     req.id,
		Action: req.action,
	}, nil
}

func encodeGetThingIDsByOrgRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(orgAccessReq)
	return &protomfx.OrgAccessReq{
		OrgId: req.orgID,
		Token: req.token,
	}, nil
}

func encodeCreateGroupMembershipsRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(createGroupMembershipsReq)

	protoReq := &protomfx.CreateGroupMembershipsReq{
		Memberships: make([]*protomfx.GroupMembership, 0, len(req.memberships)),
	}

	for _, memb := range req.memberships {
		protoReq.Memberships = append(protoReq.Memberships, &protomfx.GroupMembership{
			UserId:  memb.userID,
			GroupId: memb.groupID,
			Role:    memb.role,
		})
	}

	return protoReq, nil
}

func encodeRemoveGroupMembershipsByOrgRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(removeGroupMembershipsByOrgReq)
	return &protomfx.RemoveGroupMembershipsByOrgReq{
		OrgId:     req.orgID,
		MemberIds: req.memberIDs,
	}, nil
}

func encodeGetGroupRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(getGroupReq)
	return &protomfx.GetGroupReq{GroupId: req.groupID}, nil
}

func decodeIdentityResponse(_ context.Context, grpcRes any) (any, error) {
	res := grpcRes.(*protomfx.ThingID)
	return identityRes{id: res.GetValue()}, nil
}

func decodeGetPubConfigByKeyResponse(_ context.Context, grpcRes any) (any, error) {
	res := grpcRes.(*protomfx.PubConfigByKeyRes)

	return pubConfigByKeyRes{
		PubConfigInfo: domain.PubConfigInfo{
			ThingID:       res.GetThingId(),
			ProfileConfig: protoutil.ProtoConfigToDomain(res.GetProfileConfig()),
		},
	}, nil
}

func decodeGetConfigByThingResponse(_ context.Context, grpcRes any) (any, error) {
	res := grpcRes.(*protomfx.ConfigByThingRes)

	return configByThingRes{
		config: protoutil.ProtoConfigToDomain(res.GetConfig()),
	}, nil
}

func decodeEmptyResponse(_ context.Context, _ any) (any, error) {
	return emptyRes{}, nil
}

func decodeGetGroupIDResponse(_ context.Context, grpcRes any) (any, error) {
	res := grpcRes.(*protomfx.GroupID)
	return groupIDRes{groupID: res.GetValue()}, nil
}

func decodeGetGroupIDsResponse(_ context.Context, grpcRes any) (any, error) {
	res := grpcRes.(*protomfx.GroupIDs)
	return groupIDsRes{groupIDs: res.GetIds()}, nil
}

func decodeGetThingIDsResponse(_ context.Context, grpcRes any) (any, error) {
	res := grpcRes.(*protomfx.ThingIDs)
	return thingIDsRes{thingIDs: res.GetIds()}, nil
}

func decodeGetGroupResponse(_ context.Context, grpcRes any) (any, error) {
	res := grpcRes.(*protomfx.Group)
	return groupRes{
		id:    res.GetId(),
		orgID: res.GetOrgId(),
		name:  res.GetName(),
	}, nil
}

func encodeGetKeyByThingIDRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(thingIDReq)
	return &protomfx.ThingID{Value: req.thingID}, nil
}

func decodeGetKeyByThingIDResponse(_ context.Context, grpcRes any) (any, error) {
	res := grpcRes.(*protomfx.ThingKey)
	return thingKeyRes{value: res.GetValue(), keyType: res.GetType()}, nil
}

func encodeGetGroupIDsByThingsRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(thingIDsReq)
	return &protomfx.ThingIDs{Ids: req.thingIDs}, nil
}

func decodeGetGroupIDsByThingsResponse(_ context.Context, grpcRes any) (any, error) {
	res := grpcRes.(*protomfx.GroupIDsByThings)
	return groupIDsByThingsRes{groupIDs: res.GetGroupIds()}, nil
}
