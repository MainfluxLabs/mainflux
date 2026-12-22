// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package messages

import (
	"net/http"

	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
	"github.com/MainfluxLabs/mainflux/readers"
)

var (
	_ apiutil.Response = (*listJSONMessagesRes)(nil)
	_ apiutil.Response = (*listSenMLMessagesRes)(nil)
	_ apiutil.Response = (*messageStatsRes)(nil)
)

type listJSONMessagesRes struct {
	readers.JSONPageMetadata
	Total    *uint64           `json:"total,omitempty"`
	Messages []readers.Message `json:"messages"`
}

func (res listJSONMessagesRes) Headers() map[string]string {
	return map[string]string{}
}

func (res listJSONMessagesRes) Code() int {
	return http.StatusOK
}

func (res listJSONMessagesRes) Empty() bool {
	return false
}

type listSenMLMessagesRes struct {
	readers.SenMLPageMetadata
	Total    *uint64           `json:"total,omitempty"`
	Messages []readers.Message `json:"messages"`
}

func (res listSenMLMessagesRes) Headers() map[string]string {
	return map[string]string{}
}

func (res listSenMLMessagesRes) Code() int {
	return http.StatusOK
}

func (res listSenMLMessagesRes) Empty() bool {
	return false
}

type exportFileRes struct {
	file []byte
}

func (res exportFileRes) Code() int {
	return http.StatusOK
}

func (res exportFileRes) Headers() map[string]string {
	return map[string]string{}
}

func (res exportFileRes) Empty() bool {
	return len(res.file) == 0
}

type searchJSONMessagesRes []searchJSONResultItem

type searchJSONResultItem struct {
	Total    *uint64           `json:"total,omitempty"`
	Messages []readers.Message `json:"messages"`
	Error    string            `json:"error,omitempty"`
}

func (res searchJSONMessagesRes) Headers() map[string]string {
	return map[string]string{}
}

func (res searchJSONMessagesRes) Code() int {
	for _, r := range res {
		if r.Error != "" {
			return http.StatusMultiStatus
		}
	}

	return http.StatusOK
}

func (res searchJSONMessagesRes) Empty() bool {
	return false
}

type searchSenMLMessagesRes []searchSenMLResultItem

type searchSenMLResultItem struct {
	Total    *uint64           `json:"total,omitempty"`
	Messages []readers.Message `json:"messages"`
	Error    string            `json:"error,omitempty"`
}

func (res searchSenMLMessagesRes) Headers() map[string]string {
	return map[string]string{}
}

func (res searchSenMLMessagesRes) Code() int {
	for _, r := range res {
		if r.Error != "" {
			return http.StatusMultiStatus
		}
	}

	return http.StatusOK
}

func (res searchSenMLMessagesRes) Empty() bool {
	return false
}

type messageStatsRes struct {
	From        int64            `json:"from"`
	To          int64            `json:"to"`
	AggInterval string           `json:"agg_interval"`
	AggValue    uint64           `json:"agg_value"`
	Counts      []messageStatRes `json:"counts"`
}

type messageStatRes struct {
	Time     int64  `json:"time"`
	Protocol string `json:"protocol"`
	ThingID  string `json:"thing_id"`
	SenML    uint64 `json:"senml"`
	JSON     uint64 `json:"json"`
}

func (res messageStatsRes) Headers() map[string]string {
	return map[string]string{}
}

func (res messageStatsRes) Code() int {
	return http.StatusOK
}

func (res messageStatsRes) Empty() bool {
	return false
}
