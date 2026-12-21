// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package api_test

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/messaging/nats"
	pkgmocks "github.com/MainfluxLabs/mainflux/pkg/mocks"
	"github.com/MainfluxLabs/mainflux/things"
	"github.com/MainfluxLabs/mainflux/users"
	"github.com/MainfluxLabs/mainflux/ws"
	"github.com/MainfluxLabs/mainflux/ws/api"
	"github.com/MainfluxLabs/mainflux/ws/mocks"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
)

const (
	protocol     = "ws"
	thingKey     = "c02ff576-ccd5-40f6-ba5f-c85377aad529"
	thingID      = "513d02d2-16c1-4f23-98be-9e12f8fee898"
	otherThingID = "f1a2b3c4-6789-abcd-ef01-234567890123"
	groupID      = "56d9df5e-6d36-11ef-b979-0242ac120002"
	userToken    = "user-auth-token"
	userID       = "f9e0f1a2-4567-89ab-def0-123456789013"
)

var (
	msg        = []byte(`[{"n":"current","t":-1,"v":1.6}]`)
	thingAuth  = apiutil.ThingKeyPrefixInternal + thingKey
	bearerAuth = apiutil.BearerPrefix + userToken
)

func newService(tc domain.ThingsClient) (ws.Service, mocks.MockPubSub) {
	ac := pkgmocks.NewAuthService("", []users.User{{ID: userID, Email: userToken}}, nil)
	pubsub := mocks.NewPubSub()
	return ws.New(tc, ac, pubsub), pubsub
}

func newHTTPServer(svc ws.Service) *httptest.Server {
	logger := logger.NewMock()
	mux := api.MakeHandler(svc, logger)
	return httptest.NewServer(mux)
}

func messagesHandshake(tsURL, subtopic, auth string) (*websocket.Conn, *http.Response, error) {
	u, err := url.Parse(tsURL)
	if err != nil {
		return nil, nil, err
	}
	u.Scheme = protocol
	u.Path = "/messages"
	if subtopic != "" {
		u.Path += "/" + subtopic
	}

	header := http.Header{}
	if auth != "" {
		header.Set("Authorization", auth)
	}

	return websocket.DefaultDialer.Dial(u.String(), header)
}

func commandsHandshake(tsURL, commandType, id, subtopic, auth string) (*websocket.Conn, *http.Response, error) {
	u, err := url.Parse(tsURL)
	if err != nil {
		return nil, nil, err
	}
	u.Scheme = protocol
	u.Path = fmt.Sprintf("/%s/%s/commands", commandType, id)
	if subtopic != "" {
		u.Path += "/" + subtopic
	}

	header := http.Header{}
	if auth != "" {
		header.Set("Authorization", auth)
	}

	return websocket.DefaultDialer.Dial(u.String(), header)
}

func TestHandshake(t *testing.T) {
	thingsClient := pkgmocks.NewThingsService(nil, map[string]things.Thing{thingKey: {ID: thingID}}, nil)
	svc, pubsub := newService(thingsClient)
	ts := newHTTPServer(svc)
	defer ts.Close()

	cases := []struct {
		desc     string
		subtopic string
		auth     string
		status   int
		subject  string
		msg      []byte
	}{
		{
			desc:     "connect and send message",
			subtopic: "",
			auth:     thingAuth,
			status:   http.StatusSwitchingProtocols,
			subject:  nats.GetMessagesSubject(thingID, ""),
			msg:      msg,
		},
		{
			desc:     "connect and send message with thing key as query parameter",
			subtopic: "",
			auth:     thingAuth,
			status:   http.StatusSwitchingProtocols,
			subject:  nats.GetMessagesSubject(thingID, ""),
			msg:      msg,
		},
		{
			desc:     "connect and send message that cannot be published",
			subtopic: "",
			auth:     thingAuth,
			status:   http.StatusSwitchingProtocols,
			subject:  nats.GetMessagesSubject(thingID, ""),
			msg:      []byte{},
		},
		{
			desc:     "connect and send message to subtopic",
			subtopic: "subtopic",
			auth:     thingAuth,
			status:   http.StatusSwitchingProtocols,
			subject:  nats.GetMessagesSubject(thingID, "subtopic"),
			msg:      msg,
		},
		{
			desc:     "connect and send message to nested subtopic",
			subtopic: "subtopic/nested",
			auth:     thingAuth,
			status:   http.StatusSwitchingProtocols,
			subject:  nats.GetMessagesSubject(thingID, "subtopic.nested"),
			msg:      msg,
		},
		{
			desc:     "connect with wildcard subtopic",
			subtopic: ">",
			auth:     thingAuth,
			status:   http.StatusSwitchingProtocols,
			subject:  nats.GetMessagesSubject(thingID, ">"),
			msg:      msg,
		},
		{
			desc:     "connect with single token wildcard subtopic",
			subtopic: "*",
			auth:     thingAuth,
			status:   http.StatusSwitchingProtocols,
			subject:  nats.GetMessagesSubject(thingID, "*"),
			msg:      msg,
		},
		{
			desc:     "connect with another thing's messages topic as subtopic",
			subtopic: "things/" + otherThingID + "/messages",
			auth:     thingAuth,
			status:   http.StatusSwitchingProtocols,
			subject:  nats.GetMessagesSubject(thingID, "things."+otherThingID+".messages"),
			msg:      msg,
		},
		{
			desc:     "connect with empty thing key",
			subtopic: "",
			auth:     "",
			status:   http.StatusUnauthorized,
			subject:  "",
			msg:      []byte{},
		},
		{
			desc:     "connect with invalid subtopic",
			subtopic: "sub/a*b/topic",
			auth:     thingAuth,
			status:   http.StatusBadRequest,
			subject:  "",
			msg:      msg,
		},
	}

	for _, tc := range cases {
		pubsub.ResetSubjects()
		conn, res, _ := messagesHandshake(ts.URL, tc.subtopic, tc.auth)
		if res != nil {
			assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status %d got %d\n", tc.desc, tc.status, res.StatusCode))
		}
		switch tc.subject {
		case "":
			assert.Empty(t, pubsub.SubscribedSubject(), fmt.Sprintf("%s: expected no subscription got %s\n", tc.desc, pubsub.SubscribedSubject()))
		default:
			// The server subscribes after writing the upgrade response.
			subscribed := func() bool { return pubsub.SubscribedSubject() == tc.subject }
			assert.Eventually(t, subscribed, time.Second, 10*time.Millisecond,
				fmt.Sprintf("%s: expected subject %s got %s\n", tc.desc, tc.subject, pubsub.SubscribedSubject()))
		}
		if conn != nil {
			err := conn.WriteMessage(websocket.TextMessage, tc.msg)
			assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s\n", tc.desc, err))
			conn.Close()
		}
	}
}

func TestCommandsHandshake(t *testing.T) {
	thingsClient := pkgmocks.NewThingsService(nil, map[string]things.Thing{
		thingID: {ID: thingID, GroupID: groupID, Type: things.ThingTypeController},
	}, map[string]things.Group{
		groupID: {ID: groupID},
	})
	svc, _ := newService(thingsClient)
	ts := newHTTPServer(svc)
	defer ts.Close()

	cases := []struct {
		desc        string
		commandType string
		id          string
		subtopic    string
		auth        string
		status      int
	}{
		{
			desc:        "connect to thing with thing key",
			commandType: "things",
			id:          thingID,
			auth:        thingAuth,
			status:      http.StatusSwitchingProtocols,
		},
		{
			desc:        "connect to thing with bearer token",
			commandType: "things",
			id:          thingID,
			auth:        bearerAuth,
			status:      http.StatusSwitchingProtocols,
		},
		{
			desc:        "connect to thing with thing key and subtopic",
			commandType: "things",
			id:          thingID,
			subtopic:    "sub/topic",
			auth:        thingAuth,
			status:      http.StatusSwitchingProtocols,
		},
		{
			desc:        "connect to thing without auth",
			commandType: "things",
			id:          thingID,
			auth:        "",
			status:      http.StatusUnauthorized,
		},
		{
			desc:        "connect to thing with invalid subtopic",
			commandType: "things",
			id:          thingID,
			subtopic:    "sub/a*b/topic",
			auth:        thingAuth,
			status:      http.StatusBadRequest,
		},
		{
			desc:        "connect to group with thing key",
			commandType: "groups",
			id:          groupID,
			auth:        thingAuth,
			status:      http.StatusSwitchingProtocols,
		},
		{
			desc:        "connect to group with bearer token",
			commandType: "groups",
			id:          groupID,
			auth:        bearerAuth,
			status:      http.StatusSwitchingProtocols,
		},
		{
			desc:        "connect to group with thing key and subtopic",
			commandType: "groups",
			id:          groupID,
			subtopic:    "sub/topic",
			auth:        thingAuth,
			status:      http.StatusSwitchingProtocols,
		},
		{
			desc:        "connect to group without auth",
			commandType: "groups",
			id:          groupID,
			auth:        "",
			status:      http.StatusUnauthorized,
		},
		{
			desc:        "connect to group with invalid subtopic",
			commandType: "groups",
			id:          groupID,
			subtopic:    "sub/a*b/topic",
			auth:        thingAuth,
			status:      http.StatusBadRequest,
		},
	}

	for _, tc := range cases {
		conn, res, _ := commandsHandshake(ts.URL, tc.commandType, tc.id, tc.subtopic, tc.auth)
		if res != nil {
			assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status %d got %d\n", tc.desc, tc.status, res.StatusCode))
		}
		if conn != nil {
			err := conn.WriteMessage(websocket.TextMessage, msg)
			assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s\n", tc.desc, err))
			conn.Close()
		}
	}
}

func TestConcurrentHandshakes(t *testing.T) {
	thingsClient := pkgmocks.NewThingsService(nil, map[string]things.Thing{thingKey: {ID: thingID}}, nil)
	svc, pubsub := newService(thingsClient)
	ts := newHTTPServer(svc)
	defer ts.Close()

	subject := nats.GetMessagesSubject(thingID, "subtopic")

	first, _, err := messagesHandshake(ts.URL, "subtopic", thingAuth)
	assert.Nil(t, err, fmt.Sprintf("first connection: unexpected error %s\n", err))
	defer first.Close()

	second, _, err := messagesHandshake(ts.URL, "subtopic", thingAuth)
	assert.Nil(t, err, fmt.Sprintf("second connection: unexpected error %s\n", err))
	defer second.Close()

	subscribed := func() bool { return pubsub.Subscriptions(subject) == 2 }
	assert.Eventually(t, subscribed, time.Second, 10*time.Millisecond, "expected both connections to be subscribed")

	first.Close()
	unsubscribed := func() bool { return pubsub.Subscriptions(subject) == 1 }
	assert.Eventually(t, unsubscribed, time.Second, 10*time.Millisecond, "expected only the closed connection to be unsubscribed")

	// A read timeout means the server kept the second connection open.
	second.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
	_, _, err = second.ReadMessage()
	var netErr net.Error
	assert.True(t, errors.As(err, &netErr) && netErr.Timeout(), fmt.Sprintf("expected second connection to stay open, got %s\n", err))
}
