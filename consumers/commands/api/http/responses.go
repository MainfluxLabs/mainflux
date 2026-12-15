// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package http

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"unicode/utf8"

	"github.com/MainfluxLabs/mainflux/consumers/commands"
	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
)

const (
	payloadEncodingJSON   = "json"
	payloadEncodingText   = "text"
	payloadEncodingBase64 = "base64"
)

var _ apiutil.Response = (*commandsPageRes)(nil)

type pageRes struct {
	Total  uint64 `json:"total"`
	Offset uint64 `json:"offset"`
	Limit  uint64 `json:"limit"`
	Dir    string `json:"dir,omitempty"`
}

type commandRes struct {
	ID              string `json:"id"`
	SenderType      string `json:"sender_type"`
	SenderID        string `json:"sender_id,omitempty"`
	Subtopic        string `json:"subtopic,omitempty"`
	Protocol        string `json:"protocol"`
	Payload         any    `json:"payload,omitempty"`
	PayloadEncoding string `json:"payload_encoding,omitempty"`
	Created         int64  `json:"created"`
	Status          string `json:"status"`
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
		payload, payloadEncoding := payloadRes(cmd.Payload)
		res.Commands = append(res.Commands, commandRes{
			ID:              cmd.ID,
			SenderType:      cmd.SenderType,
			SenderID:        cmd.SenderID,
			Subtopic:        cmd.Subtopic,
			Protocol:        cmd.Protocol,
			Payload:         payload,
			PayloadEncoding: payloadEncoding,
			Created:         cmd.Created,
			Status:          cmd.Status,
		})
	}

	return res
}

// payloadRes returns the payload in a form JSON carries without loss, and its encoding.
func payloadRes(payload []byte) (any, string) {
	switch {
	case len(payload) == 0:
		return nil, ""
	case !utf8.Valid(payload):
		return base64.StdEncoding.EncodeToString(payload), payloadEncodingBase64
	case json.Valid(payload):
		return json.RawMessage(payload), payloadEncodingJSON
	default:
		return string(payload), payloadEncodingText
	}
}
