// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package http

import (
	"github.com/MainfluxLabs/mainflux/consumers/commands"
	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
)

const maxLimitSize = 200

type listThingCommandsReq struct {
	token        string
	thingID      string
	pageMetadata commands.PageMetadata
}

func (req listThingCommandsReq) validate() error {
	if req.token == "" {
		return apiutil.ErrBearerToken
	}

	if req.thingID == "" {
		return apiutil.ErrMissingThingID
	}

	return validatePageMetadata(req.pageMetadata)
}

type listGroupCommandsReq struct {
	token        string
	groupID      string
	pageMetadata commands.PageMetadata
}

func (req listGroupCommandsReq) validate() error {
	if req.token == "" {
		return apiutil.ErrBearerToken
	}

	if req.groupID == "" {
		return apiutil.ErrMissingGroupID
	}

	return validatePageMetadata(req.pageMetadata)
}

type removeThingCommandsReq struct {
	token        string
	thingID      string
	pageMetadata commands.PageMetadata
}

func (req removeThingCommandsReq) validate() error {
	if req.token == "" {
		return apiutil.ErrBearerToken
	}

	if req.thingID == "" {
		return apiutil.ErrMissingThingID
	}

	return validateFilters(req.pageMetadata)
}

type removeGroupCommandsReq struct {
	token        string
	groupID      string
	pageMetadata commands.PageMetadata
}

func (req removeGroupCommandsReq) validate() error {
	if req.token == "" {
		return apiutil.ErrBearerToken
	}

	if req.groupID == "" {
		return apiutil.ErrMissingGroupID
	}

	return validateFilters(req.pageMetadata)
}

func validatePageMetadata(pm commands.PageMetadata) error {
	if err := validateFilters(pm); err != nil {
		return err
	}

	common := apiutil.PageMetadata{Offset: pm.Offset, Limit: pm.Limit, Dir: pm.Dir}

	return common.Validate(maxLimitSize, nil)
}

func validateFilters(pm commands.PageMetadata) error {
	switch pm.SenderType {
	case "", commands.SenderUser, commands.SenderThing, commands.SenderSystem:
	default:
		return apiutil.ErrInvalidSenderType
	}

	if pm.SenderID != "" {
		if err := apiutil.ValidateUUID(pm.SenderID); err != nil {
			return err
		}
	}

	return nil
}
