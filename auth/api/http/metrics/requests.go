// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package metrics

import (
	"net/url"

	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
)

type queryMetricsReq struct {
	token    string
	endpoint string
	params   url.Values
}

func (req queryMetricsReq) validate() error {
	if req.token == "" {
		return apiutil.ErrBearerToken
	}

	return nil
}
