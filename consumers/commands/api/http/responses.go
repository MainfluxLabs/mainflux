// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package http

import (
	"encoding/json"
	"net/http"

	"github.com/MainfluxLabs/mainflux/consumers/commands"
	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
)

var _ apiutil.Response = (*commandsPageRes)(nil)

type pageRes struct {
	Total  uint64 `json:"total"`
	Offset uint64 `json:"offset"`
	Limit  uint64 `json:"limit"`
	Dir    string `json:"dir,omitempty"`
}

type commandRes struct {
	ID            string `json:"id"`
	RecipientType string `json:"recipient_type"`
	RecipientID   string `json:"recipient_id"`
	SenderType    string `json:"sender_type"`
	SenderID      string `json:"sender_id,omitempty"`
	Subtopic      string `json:"subtopic,omitempty"`
	Protocol      string `json:"protocol"`
	Payload       any    `json:"payload,omitempty"`
	Created       int64  `json:"created"`
	Status        string `json:"status"`
}

type commandsPageRes struct {
	pageRes
	Commands []commandRes `json:"commands"`
}

func (res commandsPageRes) Code() int {
	return http.StatusOK
}

func (res commandsPageRes) Headers() map[string]string {
	return map[string]string{}
}

func (res commandsPageRes) Empty() bool {
	return false
}

func buildCommandsPageRes(page commands.CommandsPage, pm commands.PageMetadata) commandsPageRes {
	res := commandsPageRes{
		pageRes: pageRes{
			Total:  page.Total,
			Offset: pm.Offset,
			Limit:  pm.Limit,
			Dir:    pm.Dir,
		},
		Commands: []commandRes{},
	}

	for _, cmd := range page.Commands {
		res.Commands = append(res.Commands, commandRes{
			ID:            cmd.ID,
			RecipientType: cmd.RecipientType,
			RecipientID:   cmd.RecipientID,
			SenderType:    cmd.SenderType,
			SenderID:      cmd.SenderID,
			Subtopic:      cmd.Subtopic,
			Protocol:      cmd.Protocol,
			Payload:       payloadRes(cmd.Payload),
			Created:       cmd.Created,
			Status:        cmd.Status,
		})
	}

	return res
}

// payloadRes keeps a JSON payload as JSON and returns any other payload as a string.
func payloadRes(payload []byte) any {
	if len(payload) == 0 {
		return nil
	}

	if json.Valid(payload) {
		return json.RawMessage(payload)
	}

	return string(payload)
}
