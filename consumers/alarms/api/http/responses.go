// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package http

import (
	"net/http"

	"github.com/MainfluxLabs/mainflux/pkg/domain"
)

type alarmResponse struct {
	ID       string           `json:"id"`
	ThingID  string           `json:"thing_id"`
	GroupID  string           `json:"group_id"`
	RuleID   string           `json:"rule_id,omitempty"`
	ScriptID string           `json:"script_id,omitempty"`
	Subtopic string           `json:"subtopic"`
	Protocol string           `json:"protocol"`
	Rule     *domain.RuleInfo `json:"rule,omitempty"`
	Level    int32            `json:"level"`
	Status   string           `json:"status"`
	Created  int64            `json:"created"`
}

type AlarmsPageRes struct {
	Total  uint64          `json:"total"`
	Offset uint64          `json:"offset"`
	Limit  uint64          `json:"limit"`
	Order  string          `json:"order,omitempty"`
	Dir    string          `json:"dir,omitempty"`
	Alarms []alarmResponse `json:"alarms"`
}

type alarmStatRes struct {
	Level  int32  `json:"level"`
	Status string `json:"status"`
	Count  uint64 `json:"count"`
}

type alarmStatsRes struct {
	Counts []alarmStatRes `json:"counts"`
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
