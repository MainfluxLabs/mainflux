// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package mocks

import (
	"context"
	"net/url"

	"github.com/MainfluxLabs/mainflux/auth"
)

var _ auth.MetricsReader = (*metricsReaderMock)(nil)

type metricsReaderMock struct {
	result auth.MetricsResult
}

func NewMetricsReader(result auth.MetricsResult) auth.MetricsReader {
	return &metricsReaderMock{result: result}
}

func (mr *metricsReaderMock) Read(_ context.Context, _ string, _ url.Values) (auth.MetricsResult, error) {
	return mr.result, nil
}
