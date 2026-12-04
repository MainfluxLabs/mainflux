// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package profiles

import (
	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/messaging"
	"github.com/MainfluxLabs/mainflux/things"
	"github.com/MainfluxLabs/mainflux/things/api"
)

const (
	maxLimitSize = 200
	maxNameSize  = 1024
)

type createProfileReq struct {
	Name     string                `json:"name,omitempty"`
	ID       string                `json:"id,omitempty"`
	Config   *domain.ProfileConfig `json:"config,omitempty"`
	Metadata map[string]any        `json:"metadata,omitempty"`
}

type createProfilesReq struct {
	token    string
	groupID  string
	Profiles []createProfileReq
}

func (req createProfilesReq) validate() error {
	if req.token == "" {
		return apiutil.ErrBearerToken
	}

	if req.groupID == "" {
		return apiutil.ErrMissingGroupID
	}

	if len(req.Profiles) <= 0 {
		return apiutil.ErrEmptyList
	}

	for _, profile := range req.Profiles {
		if profile.ID != "" {
			if err := apiutil.ValidateUUID(profile.ID); err != nil {
				return err
			}
		}

		if profile.Name == "" || len(profile.Name) > maxNameSize {
			return apiutil.ErrNameSize
		}

		if profile.Config != nil {
			if err := validateContentType(profile.Config.ContentType); err != nil {
				return err
			}

			if err := validateCoordinateFields(profile.Config.Transformer); err != nil {
				return err
			}
		}
	}

	return nil
}

type updateProfileReq struct {
	token    string
	id       string
	Name     string                `json:"name,omitempty"`
	Config   *domain.ProfileConfig `json:"config,omitempty"`
	Metadata map[string]any        `json:"metadata,omitempty"`
}

func (req updateProfileReq) validate() error {
	if req.token == "" {
		return apiutil.ErrBearerToken
	}

	if req.id == "" {
		return apiutil.ErrMissingProfileID
	}

	if req.Name == "" || len(req.Name) > maxNameSize {
		return apiutil.ErrNameSize
	}

	if req.Config != nil {
		if err := validateContentType(req.Config.ContentType); err != nil {
			return err
		}

		if err := validateCoordinateFields(req.Config.Transformer); err != nil {
			return err
		}
	}

	return nil
}

func validateContentType(contentType string) error {
	switch contentType {
	case messaging.SenMLContentType, messaging.JSONContentType:
		return nil
	default:
		return apiutil.ErrInvalidContentType
	}
}

func validateCoordinateFields(tr domain.Transformer) error {
	hasLatField := tr.LatField != ""
	hasLonField := tr.LonField != ""

	if hasLatField != hasLonField {
		return apiutil.ErrInvalidCoordinateFields
	}

	if tr.LatLonField != "" && hasLatField {
		return apiutil.ErrInvalidCoordinateFields
	}

	return nil
}

type viewByThingReq struct {
	token string
	id    string
}

func (req viewByThingReq) validate() error {
	if req.token == "" {
		return apiutil.ErrBearerToken
	}

	if req.id == "" {
		return apiutil.ErrMissingThingID
	}

	return nil
}

type resourceReq struct {
	token string
	id    string
}

func (req resourceReq) validate() error {
	if req.token == "" {
		return apiutil.ErrBearerToken
	}

	if req.id == "" {
		return apiutil.ErrMissingProfileID
	}

	return nil
}

type listReq struct {
	token        string
	pageMetadata things.PageMetadata
}

func (req *listReq) validate() error {
	if req.token == "" {
		return apiutil.ErrBearerToken
	}

	return api.ValidatePageMetadata(req.pageMetadata, maxLimitSize, maxNameSize, things.ProfileOrderFields)
}

type listByGroupReq struct {
	id           string
	token        string
	pageMetadata things.PageMetadata
}

func (req listByGroupReq) validate() error {
	if req.id == "" {
		return apiutil.ErrMissingGroupID
	}

	if req.token == "" {
		return apiutil.ErrBearerToken
	}

	return api.ValidatePageMetadata(req.pageMetadata, maxLimitSize, maxNameSize, things.ProfileOrderFields)
}

type listByOrgReq struct {
	id           string
	token        string
	pageMetadata things.PageMetadata
}

func (req listByOrgReq) validate() error {
	if req.id == "" {
		return apiutil.ErrMissingOrgID
	}

	if req.token == "" {
		return apiutil.ErrBearerToken
	}

	return api.ValidatePageMetadata(req.pageMetadata, maxLimitSize, maxNameSize, things.ProfileOrderFields)
}

type removeProfilesReq struct {
	token      string
	ProfileIDs []string `json:"profile_ids,omitempty"`
}

func (req removeProfilesReq) validate() error {
	if req.token == "" {
		return apiutil.ErrBearerToken
	}

	if len(req.ProfileIDs) < 1 {
		return apiutil.ErrEmptyList
	}

	for _, profileID := range req.ProfileIDs {
		if profileID == "" {
			return apiutil.ErrMissingProfileID
		}
	}

	return nil
}
