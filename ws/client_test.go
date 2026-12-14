// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package ws_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	pkgmock "github.com/MainfluxLabs/mainflux/pkg/mocks"
	"github.com/MainfluxLabs/mainflux/things"
	"github.com/MainfluxLabs/mainflux/ws"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
)

const (
	expectedCount = uint64(1)
	subject       = "things.fa9b4ead-4b5a-4d34-a6a0-b33dd2e5f5f3.messages"
)

var (
	msgChan = make(chan []byte)
	c       *ws.Client
	count   uint64

	upgrader = websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
		CheckOrigin:     func(r *http.Request) bool { return true },
	}
)

func handler(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	for {
		_, message, err := conn.ReadMessage()
		if err != nil {
			break
		}
		atomic.AddUint64(&count, 1)
		msgChan <- message
	}
}
func TestHandle(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(handler))
	defer s.Close()

	// Convert http://127.0.0.1 to ws://127.0.0.1
	u := strings.Replace(s.URL, "http", "ws", 1)

	// Connect to the server
	wsConn, _, err := websocket.DefaultDialer.Dial(u, nil)
	if err != nil {
		t.Fatalf("%v", err)
	}
	defer wsConn.Close()

	c = ws.NewClient(wsConn)

	tc := pkgmock.NewThingsService(nil, map[string]things.Thing{thingKey: {ID: thingID}}, nil)
	svc, _ := newService(tc)
	key := things.ThingKey{Type: things.KeyTypeInternal, Value: thingKey}
	err = svc.Subscribe(context.Background(), key, subtopic, c)
	assert.Nil(t, err, fmt.Sprintf("expected nil error from subscribe, got: %s", err))

	cases := []struct {
		desc            string
		thingID         string
		expectedPayload []byte
		expectMsg       bool
	}{
		{
			desc:            "handling message from another thing",
			thingID:         otherThingID,
			expectedPayload: msg.Records[0].Payload,
			expectMsg:       true,
		},
		{
			desc:            "handling message from the subscribed thing drops message",
			thingID:         thingID,
			expectedPayload: []byte{},
			expectMsg:       false,
		},
	}

	for _, tc := range cases {
		msg.ThingId = tc.thingID
		err = c.Handle(subject, msg)
		assert.Nil(t, err, fmt.Sprintf("expected nil error from handle, got: %s", err))
		receivedMsg := []byte{}
		switch tc.expectMsg {
		case true:
			rec := <-msgChan // Wait for the message to be received.
			receivedMsg = rec
		case false:
			time.Sleep(100 * time.Millisecond) // Give time to server to process c.Handle call.
		}
		assert.Equal(t, tc.expectedPayload, receivedMsg, fmt.Sprintf("%s: expected %+v, got %+v", tc.desc, msg, receivedMsg))
	}
	c := atomic.LoadUint64(&count)
	assert.Equal(t, expectedCount, c, fmt.Sprintf("expected message count %d, got %d", expectedCount, c))
}
