// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package ws

import (
	"github.com/MainfluxLabs/mainflux/pkg/messaging"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"github.com/gorilla/websocket"
)

// Client handles messaging and websocket connection
type Client struct {
	id      string
	subject string
	conn    *websocket.Conn
}

// NewClient returns a new Client object with a unique ID.
func NewClient(c *websocket.Conn) (*Client, error) {
	id, err := uuid.New().ID()
	if err != nil {
		return nil, err
	}

	return &Client{
		id:   id,
		conn: c,
	}, nil
}

// ID returns the client's ID, unique per websocket connection.
func (c *Client) ID() string {
	return c.id
}

// Subject returns the subject the client is subscribed to.
func (c *Client) Subject() string {
	return c.subject
}

// Cancel closes the websocket connection.
func (c *Client) Cancel() error {
	if c.conn == nil {
		return nil
	}
	return c.conn.Close()
}

// Handle writes the message received from the broker to the websocket connection.
func (c *Client) Handle(_ string, msg protomfx.Message) error {
	payload, err := messaging.ToPayload(msg)
	if err != nil {
		return err
	}

	return c.conn.WriteMessage(websocket.TextMessage, payload)
}
