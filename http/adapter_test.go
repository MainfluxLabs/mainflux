// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package http_test

import (
	"context"
	"fmt"
	"testing"

	adapter "github.com/MainfluxLabs/mainflux/http"
	"github.com/MainfluxLabs/mainflux/http/mocks"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	pkgmocks "github.com/MainfluxLabs/mainflux/pkg/mocks"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	"github.com/MainfluxLabs/mainflux/things"
	"github.com/MainfluxLabs/mainflux/users"
	"github.com/stretchr/testify/assert"
)

const (
	thingID      = "513d02d2-16c1-4f23-98be-9e12f8fee898"
	otherThingID = "f1a2b3c4-6789-abcd-ef01-234567890123"
	groupID      = "d9e0f1a2-4567-89ab-def0-123456789012"
	otherGroupID = "e0f1a2b3-5678-9abc-ef01-234567890123"
	userToken    = "user-auth-token"
	userID       = "f9e0f1a2-4567-89ab-def0-123456789013"
	invalidValue = "invalid"
)

var cmd = protomfx.Command{
	Protocol: "http",
	Payload:  []byte(`{"led":"turn_on"}`),
}

func newService(tc domain.ThingsClient) (adapter.Service, mocks.MockPublisher) {
	ac := pkgmocks.NewAuthService("", []users.User{{ID: userID, Email: userToken}}, nil)
	pub := mocks.NewPublisher()
	return adapter.New(pub, tc, ac), pub
}

func TestSendCommandToThing(t *testing.T) {
	tc := pkgmocks.NewThingsService(nil, map[string]things.Thing{
		userToken: {ID: thingID},
	}, nil)
	svc, pub := newService(tc)

	cases := []struct {
		desc    string
		token   string
		thingID string
		err     error
	}{
		{
			desc:    "send command with valid token and matching thing ID",
			token:   userToken,
			thingID: thingID,
			err:     nil,
		},
		{
			desc:    "send command with invalid token",
			token:   invalidValue,
			thingID: thingID,
			err:     errors.ErrAuthentication,
		},
		{
			desc:    "send command with valid token to a different thing ID",
			token:   userToken,
			thingID: otherThingID,
			err:     errors.ErrAuthorization,
		},
	}

	for _, tc := range cases {
		sent := len(pub.Commands())
		err := svc.SendCommandToThing(context.Background(), tc.token, tc.thingID, cmd)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err))
		cmds := pub.Commands()
		if err != nil {
			assert.Len(t, cmds, sent, fmt.Sprintf("%s: expected no command to be published", tc.desc))
			continue
		}
		assert.Len(t, cmds, sent+1, fmt.Sprintf("%s: expected the command to be published", tc.desc))
		assert.Equal(t, userID, cmds[len(cmds)-1].UserId, fmt.Sprintf("%s: expected user id %s", tc.desc, userID))
	}
}

func TestSendCommandToGroup(t *testing.T) {
	tc := pkgmocks.NewThingsService(nil, nil, map[string]things.Group{
		userToken: {ID: groupID},
	})
	svc, pub := newService(tc)

	cases := []struct {
		desc    string
		token   string
		groupID string
		err     error
	}{
		{
			desc:    "send command with valid token and matching group ID",
			token:   userToken,
			groupID: groupID,
			err:     nil,
		},
		{
			desc:    "send command with invalid token",
			token:   invalidValue,
			groupID: groupID,
			err:     errors.ErrAuthentication,
		},
		{
			desc:    "send command with valid token to a different group ID",
			token:   userToken,
			groupID: otherGroupID,
			err:     errors.ErrAuthorization,
		},
	}

	for _, tc := range cases {
		sent := len(pub.Commands())
		err := svc.SendCommandToGroup(context.Background(), tc.token, tc.groupID, cmd)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err))
		cmds := pub.Commands()
		if err != nil {
			assert.Len(t, cmds, sent, fmt.Sprintf("%s: expected no command to be published", tc.desc))
			continue
		}
		assert.Len(t, cmds, sent+1, fmt.Sprintf("%s: expected the command to be published", tc.desc))
		assert.Equal(t, userID, cmds[len(cmds)-1].UserId, fmt.Sprintf("%s: expected user id %s", tc.desc, userID))
	}
}
