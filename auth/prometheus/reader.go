// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package prometheus

import (
	"context"
	"io"
	"net/http"
	"net/url"

	"github.com/MainfluxLabs/mainflux/auth"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
)

const apiPath = "/api/v1/"

var _ auth.MetricsReader = (*reader)(nil)

type reader struct {
	url    string
	client *http.Client
}

func NewReader(url string, client *http.Client) auth.MetricsReader {
	return &reader{url: url, client: client}
}

func (r *reader) Read(ctx context.Context, endpoint string, params url.Values) (auth.MetricsResult, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.url+apiPath+endpoint+"?"+params.Encode(), nil)
	if err != nil {
		return auth.MetricsResult{}, errors.Wrap(auth.ErrMetricsUnavailable, err)
	}

	res, err := r.client.Do(req)
	if err != nil {
		return auth.MetricsResult{}, errors.Wrap(auth.ErrMetricsUnavailable, err)
	}
	defer res.Body.Close()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		return auth.MetricsResult{}, errors.Wrap(auth.ErrMetricsUnavailable, err)
	}

	return auth.MetricsResult{StatusCode: res.StatusCode, Body: body}, nil
}
