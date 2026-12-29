// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package grpc

import (
	"context"

	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	"github.com/MainfluxLabs/mainflux/pkg/protoutil"
	"github.com/MainfluxLabs/mainflux/things"
	kitot "github.com/go-kit/kit/tracing/opentracing"
	kitgrpc "github.com/go-kit/kit/transport/grpc"
	"github.com/opentracing/opentracing-go"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

var _ protomfx.ThingsServiceServer = (*grpcServer)(nil)

type grpcServer struct {
	getPubConfigByKey           kitgrpc.Handler
	getConfigByThing            kitgrpc.Handler
	canUserAccessThing          kitgrpc.Handler
	canUserAccessThings         kitgrpc.Handler
	canUserAccessProfile        kitgrpc.Handler
	canUserAccessGroup          kitgrpc.Handler
	canThingAccessGroup         kitgrpc.Handler
	canThingCommand             kitgrpc.Handler
	canThingGroupCommand        kitgrpc.Handler
	identify                    kitgrpc.Handler
	getGroupIDByThing           kitgrpc.Handler
	getGroupIDByProfile         kitgrpc.Handler
	getGroupIDsByOrg            kitgrpc.Handler
	getThingIDsByProfile        kitgrpc.Handler
	getThingIDsByGroup          kitgrpc.Handler
	getThingIDsByOrg            kitgrpc.Handler
	createGroupMemberships      kitgrpc.Handler
	removeGroupMembershipsByOrg kitgrpc.Handler
	getGroup                    kitgrpc.Handler
	getKeyByThingID             kitgrpc.Handler
	getGroupIDsByThings         kitgrpc.Handler
}

// NewServer returns new ThingsServiceServer instance.
func NewServer(tracer opentracing.Tracer, svc things.Service) protomfx.ThingsServiceServer {
	return &grpcServer{
		getPubConfigByKey: kitgrpc.NewServer(
			kitot.TraceServer(tracer, "get_pub_config_by_key")(getPubConfigByKeyEndpoint(svc)),
			decodeGetPubConfigByKeyRequest,
			encodeGetPubConfigByKeyResponse,
		),
		getConfigByThing: kitgrpc.NewServer(
			kitot.TraceServer(tracer, "get_config_by_thing")(getConfigByThingEndpoint(svc)),
			decodeGetConfigByThingRequest,
			encodeGetConfigByThingResponse,
		),
		canUserAccessThing: kitgrpc.NewServer(
			kitot.TraceServer(tracer, "can_user_access_thing")(canUserAccessThingEndpoint(svc)),
			decodeUserAccessThingRequest,
			encodeEmptyResponse,
		),
		canUserAccessThings: kitgrpc.NewServer(
			kitot.TraceServer(tracer, "can_user_access_things")(canUserAccessThingsEndpoint(svc)),
			decodeUserAccessThingsRequest,
			encodeEmptyResponse,
		),
		canUserAccessProfile: kitgrpc.NewServer(
			kitot.TraceServer(tracer, "can_user_access_profile")(canUserAccessProfileEndpoint(svc)),
			decodeUserAccessProfileRequest,
			encodeEmptyResponse,
		),
		canUserAccessGroup: kitgrpc.NewServer(
			kitot.TraceServer(tracer, "can_user_access_group")(canUserAccessGroupEndpoint(svc)),
			decodeUserAccessGroupRequest,
			encodeEmptyResponse,
		),
		canThingAccessGroup: kitgrpc.NewServer(
			kitot.TraceServer(tracer, "can_thing_access_group")(canThingAccessGroupEndpoint(svc)),
			decodeThingAccessGroupRequest,
			encodeEmptyResponse,
		),
		canThingCommand: kitgrpc.NewServer(
			kitot.TraceServer(tracer, "can_thing_command")(canThingCommandEndpoint(svc)),
			decodeThingCommandRequest,
			encodeEmptyResponse,
		),
		canThingGroupCommand: kitgrpc.NewServer(
			kitot.TraceServer(tracer, "can_thing_group_command")(canThingGroupCommandEndpoint(svc)),
			decodeThingGroupCommandRequest,
			encodeEmptyResponse,
		),
		identify: kitgrpc.NewServer(
			kitot.TraceServer(tracer, "identify")(identifyEndpoint(svc)),
			decodeIdentifyRequest,
			encodeIdentityResponse,
		),
		getGroupIDByThing: kitgrpc.NewServer(
			kitot.TraceServer(tracer, "get_group_id_by_thing")(getGroupIDByThingEndpoint(svc)),
			decodeGetGroupIDByThingRequest,
			encodeGetGroupIDByThingResponse,
		),
		getGroupIDByProfile: kitgrpc.NewServer(
			kitot.TraceServer(tracer, "get_group_id_by_profile")(getGroupIDByProfileEndpoint(svc)),
			decodeGetGroupIDByProfileRequest,
			encodeGetGroupIDByProfileResponse,
		),
		getGroupIDsByOrg: kitgrpc.NewServer(
			kitot.TraceServer(tracer, "get_group_ids_by_org")(getGroupIDsByOrgEndpoint(svc)),
			decodeGetGroupIDsByOrgRequest,
			encodeGetGroupIDsByOrgResponse,
		),
		getThingIDsByProfile: kitgrpc.NewServer(
			kitot.TraceServer(tracer, "get_thing_ids_by_profile")(getThingIDsByProfileEndpoint(svc)),
			decodeGetThingIDsByProfileRequest,
			encodeGetThingIDsByProfileResponse,
		),
		getThingIDsByGroup: kitgrpc.NewServer(
			kitot.TraceServer(tracer, "get_thing_ids_by_group")(getThingIDsByGroupEndpoint(svc)),
			decodeGetThingIDsByGroupRequest,
			encodeGetThingIDsByGroupResponse,
		),
		getThingIDsByOrg: kitgrpc.NewServer(
			kitot.TraceServer(tracer, "get_thing_ids_by_org")(getThingIDsByOrgEndpoint(svc)),
			decodeGetThingIDsByOrgRequest,
			encodeGetThingIDsByOrgResponse,
		),
		createGroupMemberships: kitgrpc.NewServer(
			kitot.TraceServer(tracer, "create_group_memberships")(createGroupMembershipsEndpoint(svc)),
			decodeCreateGroupMembershipsRequest,
			encodeEmptyResponse,
		),
		removeGroupMembershipsByOrg: kitgrpc.NewServer(
			kitot.TraceServer(tracer, "remove_group_memberships_by_org")(
				removeGroupMembershipsByOrgEndpoint(svc),
			),
			decodeRemoveGroupMembershipsByOrgRequest,
			encodeEmptyResponse,
		),
		getGroup: kitgrpc.NewServer(
			kitot.TraceServer(tracer, "get_group")(getGroupEndpoint(svc)),
			decodeGetGroupRequest,
			encodeGetGroupResponse,
		),
		getKeyByThingID: kitgrpc.NewServer(
			kitot.TraceServer(tracer, "get_key_by_thing_id")(getKeyByThingIDEndpoint(svc)),
			decodeGetKeyByThingIDRequest,
			encodeGetKeyByThingIDResponse,
		),
		getGroupIDsByThings: kitgrpc.NewServer(
			kitot.TraceServer(tracer, "get_group_ids_by_things")(getGroupIDsByThingsEndpoint(svc)),
			decodeGetGroupIDsByThingsRequest,
			encodeGetGroupIDsByThingsResponse,
		),
	}
}

func (gs *grpcServer) GetPubConfigByKey(ctx context.Context, req *protomfx.ThingKey) (*protomfx.PubConfigByKeyRes, error) {
	_, res, err := gs.getPubConfigByKey.ServeGRPC(ctx, req)
	if err != nil {
		return nil, encodeError(err)
	}

	return res.(*protomfx.PubConfigByKeyRes), nil
}

func (gs *grpcServer) GetConfigByThing(ctx context.Context, req *protomfx.ThingID) (*protomfx.ConfigByThingRes, error) {
	_, res, err := gs.getConfigByThing.ServeGRPC(ctx, req)
	if err != nil {
		return nil, encodeError(err)
	}
	return res.(*protomfx.ConfigByThingRes), nil
}

func (gs *grpcServer) CanUserAccessThing(ctx context.Context, req *protomfx.UserAccessReq) (*emptypb.Empty, error) {
	_, res, err := gs.canUserAccessThing.ServeGRPC(ctx, req)
	if err != nil {
		return nil, encodeError(err)
	}

	return res.(*emptypb.Empty), nil
}

func (gs *grpcServer) CanUserAccessThings(ctx context.Context, req *protomfx.UserAccessThingsReq) (*emptypb.Empty, error) {
	_, res, err := gs.canUserAccessThings.ServeGRPC(ctx, req)
	if err != nil {
		return nil, encodeError(err)
	}

	return res.(*emptypb.Empty), nil
}

func (gs *grpcServer) CanUserAccessProfile(ctx context.Context, req *protomfx.UserAccessReq) (*emptypb.Empty, error) {
	_, res, err := gs.canUserAccessProfile.ServeGRPC(ctx, req)
	if err != nil {
		return nil, encodeError(err)
	}

	return res.(*emptypb.Empty), nil
}

func (gs *grpcServer) CanUserAccessGroup(ctx context.Context, req *protomfx.UserAccessReq) (*emptypb.Empty, error) {
	_, res, err := gs.canUserAccessGroup.ServeGRPC(ctx, req)
	if err != nil {
		return nil, encodeError(err)
	}

	return res.(*emptypb.Empty), nil
}

func (gs *grpcServer) CanThingAccessGroup(ctx context.Context, req *protomfx.ThingAccessReq) (*emptypb.Empty, error) {
	_, res, err := gs.canThingAccessGroup.ServeGRPC(ctx, req)
	if err != nil {
		return nil, encodeError(err)
	}

	return res.(*emptypb.Empty), nil
}

func (gs *grpcServer) CanThingCommand(ctx context.Context, req *protomfx.ThingCommandReq) (*emptypb.Empty, error) {
	_, res, err := gs.canThingCommand.ServeGRPC(ctx, req)
	if err != nil {
		return nil, encodeError(err)
	}

	return res.(*emptypb.Empty), nil
}

func (gs *grpcServer) CanThingGroupCommand(ctx context.Context, req *protomfx.ThingGroupCommandReq) (*emptypb.Empty, error) {
	_, res, err := gs.canThingGroupCommand.ServeGRPC(ctx, req)
	if err != nil {
		return nil, encodeError(err)
	}

	return res.(*emptypb.Empty), nil
}

func (gs *grpcServer) Identify(ctx context.Context, req *protomfx.ThingKey) (*protomfx.ThingID, error) {
	_, res, err := gs.identify.ServeGRPC(ctx, req)
	if err != nil {
		return nil, encodeError(err)
	}

	return res.(*protomfx.ThingID), nil
}

func (gs *grpcServer) GetGroupIDByThing(ctx context.Context, req *protomfx.ThingID) (*protomfx.GroupID, error) {
	_, res, err := gs.getGroupIDByThing.ServeGRPC(ctx, req)
	if err != nil {
		return nil, encodeError(err)
	}

	return res.(*protomfx.GroupID), nil
}

func (gs *grpcServer) GetGroupIDByProfile(ctx context.Context, req *protomfx.ProfileID) (*protomfx.GroupID, error) {
	_, res, err := gs.getGroupIDByProfile.ServeGRPC(ctx, req)
	if err != nil {
		return nil, encodeError(err)
	}

	return res.(*protomfx.GroupID), nil
}

func (gs *grpcServer) GetGroupIDsByOrg(ctx context.Context, req *protomfx.OrgAccessReq) (*protomfx.GroupIDs, error) {
	_, res, err := gs.getGroupIDsByOrg.ServeGRPC(ctx, req)
	if err != nil {
		return nil, encodeError(err)
	}
	return res.(*protomfx.GroupIDs), nil
}

func (gs *grpcServer) GetThingIDsByProfile(ctx context.Context, req *protomfx.ProfileID) (*protomfx.ThingIDs, error) {
	_, res, err := gs.getThingIDsByProfile.ServeGRPC(ctx, req)
	if err != nil {
		return nil, encodeError(err)
	}
	return res.(*protomfx.ThingIDs), nil
}

func (gs *grpcServer) GetThingIDsByGroup(ctx context.Context, req *protomfx.UserAccessReq) (*protomfx.ThingIDs, error) {
	_, res, err := gs.getThingIDsByGroup.ServeGRPC(ctx, req)
	if err != nil {
		return nil, encodeError(err)
	}
	return res.(*protomfx.ThingIDs), nil
}

func (gs *grpcServer) GetThingIDsByOrg(ctx context.Context, req *protomfx.OrgAccessReq) (*protomfx.ThingIDs, error) {
	_, res, err := gs.getThingIDsByOrg.ServeGRPC(ctx, req)
	if err != nil {
		return nil, encodeError(err)
	}
	return res.(*protomfx.ThingIDs), nil
}

func (gs *grpcServer) CreateGroupMemberships(ctx context.Context, req *protomfx.CreateGroupMembershipsReq) (*emptypb.Empty, error) {
	_, res, err := gs.createGroupMemberships.ServeGRPC(ctx, req)
	if err != nil {
		return nil, encodeError(err)
	}

	return res.(*emptypb.Empty), nil
}

func (gs *grpcServer) RemoveGroupMembershipsByOrg(ctx context.Context, req *protomfx.RemoveGroupMembershipsByOrgReq) (*emptypb.Empty, error) {
	_, res, err := gs.removeGroupMembershipsByOrg.ServeGRPC(ctx, req)
	if err != nil {
		return nil, encodeError(err)
	}

	return res.(*emptypb.Empty), nil
}

func (gs *grpcServer) GetGroup(ctx context.Context, req *protomfx.GetGroupReq) (*protomfx.Group, error) {
	_, res, err := gs.getGroup.ServeGRPC(ctx, req)
	if err != nil {
		return nil, encodeError(err)
	}

	return res.(*protomfx.Group), nil
}

func (gs *grpcServer) GetKeyByThingID(ctx context.Context, req *protomfx.ThingID) (*protomfx.ThingKey, error) {
	_, res, err := gs.getKeyByThingID.ServeGRPC(ctx, req)
	if err != nil {
		return nil, encodeError(err)
	}

	return res.(*protomfx.ThingKey), nil
}

func (gs *grpcServer) GetGroupIDsByThings(ctx context.Context, req *protomfx.ThingIDs) (*protomfx.GroupIDsByThings, error) {
	_, res, err := gs.getGroupIDsByThings.ServeGRPC(ctx, req)
	if err != nil {
		return nil, encodeError(err)
	}

	return res.(*protomfx.GroupIDsByThings), nil
}

func decodeGetPubConfigByKeyRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(*protomfx.ThingKey)
	return thingKey{value: req.GetValue(), keyType: req.GetType()}, nil
}

func decodeGetConfigByThingRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(*protomfx.ThingID)
	return thingIDReq{thingID: req.GetValue()}, nil
}

func decodeUserAccessThingRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(*protomfx.UserAccessReq)
	return userAccessThingReq{accessReq: accessReq{token: req.GetToken(), action: req.GetAction()}, id: req.GetId()}, nil
}

func decodeUserAccessThingsRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(*protomfx.UserAccessThingsReq)
	return userAccessThingsReq{accessReq: accessReq{token: req.GetToken(), action: req.GetAction()}, ids: req.GetIds(), groupID: req.GetGroupId()}, nil
}

func decodeUserAccessProfileRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(*protomfx.UserAccessReq)
	return userAccessProfileReq{accessReq: accessReq{token: req.GetToken(), action: req.GetAction()}, id: req.GetId()}, nil
}

func decodeUserAccessGroupRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(*protomfx.UserAccessReq)
	return userAccessGroupReq{accessReq: accessReq{token: req.GetToken(), action: req.GetAction()}, id: req.GetId()}, nil
}

func decodeThingAccessGroupRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(*protomfx.ThingAccessReq)
	return thingAccessGroupReq{thingKey: thingKey{value: req.GetKey()}, id: req.GetId()}, nil
}

func decodeThingCommandRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(*protomfx.ThingCommandReq)
	return thingCommandReq{
		thingID:     req.GetThingId(),
		recipientID: req.GetRecipientId(),
	}, nil
}

func decodeThingGroupCommandRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(*protomfx.ThingGroupCommandReq)
	return thingGroupCommandReq{
		thingID: req.GetThingId(),
		groupID: req.GetGroupId(),
	}, nil
}

func decodeIdentifyRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(*protomfx.ThingKey)
	return thingKey{value: req.GetValue(), keyType: req.GetType()}, nil
}

func decodeGetGroupIDByThingRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(*protomfx.ThingID)
	return thingIDReq{thingID: req.GetValue()}, nil
}

func decodeGetGroupIDByProfileRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(*protomfx.ProfileID)
	return profileIDReq{profileID: req.GetValue()}, nil
}

func decodeGetGroupIDsByOrgRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(*protomfx.OrgAccessReq)
	return orgAccessReq{orgID: req.GetOrgId(), token: req.GetToken()}, nil
}

func decodeGetThingIDsByProfileRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(*protomfx.ProfileID)
	return profileIDReq{profileID: req.GetValue()}, nil
}

func decodeGetThingIDsByGroupRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(*protomfx.UserAccessReq)
	return userAccessGroupReq{
		accessReq: accessReq{
			token:  req.GetToken(),
			action: req.GetAction(),
		},
		id: req.GetId(),
	}, nil
}

func decodeGetThingIDsByOrgRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(*protomfx.OrgAccessReq)
	return orgAccessReq{orgID: req.GetOrgId(), token: req.GetToken()}, nil
}

func decodeCreateGroupMembershipsRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(*protomfx.CreateGroupMembershipsReq)
	memberships := req.GetMemberships()

	ret := createGroupMembershipsReq{
		memberships: make([]groupMembership, 0, len(memberships)),
	}

	for _, membership := range memberships {
		ret.memberships = append(ret.memberships, groupMembership{
			userID:  membership.GetUserId(),
			groupID: membership.GetGroupId(),
			role:    membership.GetRole(),
		})
	}

	return ret, nil
}

func decodeRemoveGroupMembershipsByOrgRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(*protomfx.RemoveGroupMembershipsByOrgReq)
	return removeGroupMembershipsByOrgReq{
		orgID:     req.GetOrgId(),
		memberIDs: req.GetMemberIds(),
	}, nil
}

func decodeGetGroupRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(*protomfx.GetGroupReq)
	return getGroupReq{groupID: req.GetGroupId()}, nil
}

func encodeIdentityResponse(_ context.Context, grpcRes any) (any, error) {
	res := grpcRes.(identityRes)
	return &protomfx.ThingID{Value: res.id}, nil
}

func encodeGetPubConfigByKeyResponse(_ context.Context, grpcRes any) (any, error) {
	res := grpcRes.(pubConfigByKeyRes)

	return &protomfx.PubConfigByKeyRes{
		ThingId:       res.PubConfigInfo.ThingID,
		ProfileConfig: protoutil.DomainConfigToProto(res.ProfileConfig),
	}, nil
}

func encodeGetConfigByThingResponse(_ context.Context, grpcRes any) (any, error) {
	res := grpcRes.(configByThingRes)

	return &protomfx.ConfigByThingRes{
		Config: protoutil.DomainConfigToProto(res.config),
	}, nil
}

func encodeEmptyResponse(_ context.Context, grpcRes any) (any, error) {
	res := grpcRes.(emptyRes)
	return &emptypb.Empty{}, encodeError(res.err)
}

func encodeGetGroupIDByThingResponse(_ context.Context, grpcRes any) (any, error) {
	res := grpcRes.(groupIDRes)
	return &protomfx.GroupID{Value: res.groupID}, nil
}

func encodeGetGroupIDByProfileResponse(_ context.Context, grpcRes any) (any, error) {
	res := grpcRes.(groupIDRes)
	return &protomfx.GroupID{Value: res.groupID}, nil
}

func encodeGetGroupIDsByOrgResponse(_ context.Context, grpcRes any) (any, error) {
	res := grpcRes.(groupIDsRes)
	return &protomfx.GroupIDs{Ids: res.groupIDs}, nil
}

func encodeGetThingIDsByProfileResponse(_ context.Context, grpcRes any) (any, error) {
	res := grpcRes.(thingIDsRes)
	return &protomfx.ThingIDs{Ids: res.thingIDs}, nil
}

func encodeGetThingIDsByGroupResponse(_ context.Context, grpcRes any) (any, error) {
	res := grpcRes.(thingIDsRes)
	return &protomfx.ThingIDs{Ids: res.thingIDs}, nil
}

func encodeGetThingIDsByOrgResponse(_ context.Context, grpcRes any) (any, error) {
	res := grpcRes.(thingIDsRes)
	return &protomfx.ThingIDs{Ids: res.thingIDs}, nil
}

func encodeGetGroupResponse(_ context.Context, grpcRes any) (any, error) {
	res := grpcRes.(groupRes)

	return &protomfx.Group{
		Id:    res.id,
		OrgId: res.orgID,
		Name:  res.name,
	}, nil
}

func decodeGetKeyByThingIDRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(*protomfx.ThingID)
	return thingIDReq{thingID: req.GetValue()}, nil
}

func encodeGetKeyByThingIDResponse(_ context.Context, grpcRes any) (any, error) {
	res := grpcRes.(thingKeyRes)
	return &protomfx.ThingKey{Value: res.value, Type: res.keyType}, nil
}

func decodeGetGroupIDsByThingsRequest(_ context.Context, grpcReq any) (any, error) {
	req := grpcReq.(*protomfx.ThingIDs)
	return thingIDsReq{thingIDs: req.GetIds()}, nil
}

func encodeGetGroupIDsByThingsResponse(_ context.Context, grpcRes any) (any, error) {
	res := grpcRes.(groupIDsByThingsRes)
	return &protomfx.GroupIDsByThings{GroupIds: res.groupIDs}, nil
}

func encodeError(err error) error {
	if _, ok := status.FromError(err); ok {
		return err
	}

	switch {
	case err == nil:
		return nil
	case errors.Contains(err, errors.ErrMalformedEntity),
		err == apiutil.ErrMissingThingID,
		err == apiutil.ErrMissingProfileID,
		err == apiutil.ErrMissingGroupID,
		err == apiutil.ErrMissingOrgID,
		err == apiutil.ErrMissingMemberID,
		err == apiutil.ErrInvalidAction,
		err == apiutil.ErrBearerToken,
		err == apiutil.ErrBearerKey,
		err == apiutil.ErrEmptyList:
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
