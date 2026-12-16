// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"fmt"
	"net/http"
	"time"

	log "github.com/MainfluxLabs/mainflux/logger"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	"github.com/MainfluxLabs/mainflux/ws"
	"github.com/gorilla/websocket"
)

func messagesHandshake(svc ws.Service, logger log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		req, err := decodeMessageRequest(r)
		if err != nil {
			encodeError(w, err)
			return
		}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			logger.Warn(fmt.Sprintf("Failed to upgrade connection to websocket: %s", err.Error()))
			return
		}
		req.conn = conn
		client, err := ws.NewClient(conn)
		if err != nil {
			logger.Warn(fmt.Sprintf("Failed to create websocket client: %s", err.Error()))
			req.conn.Close()
			return
		}

		if err := svc.Subscribe(context.Background(), req.ThingKey, req.subtopic, client); err != nil {
			req.conn.Close()
			return
		}

		logger.Debug("Successfully upgraded communication to WS")
		msgs := make(chan []byte)

		// Listen for messages and publish them to broker
		go processMessages(svc, req, client, msgs)
		go listen(conn, msgs, logger)
	}
}

func thingCommandsHandshake(svc ws.Service, logger log.Logger) http.HandlerFunc {
	return commandsHandshake(svc, logger, processThingCommands)
}

func groupCommandsHandshake(svc ws.Service, logger log.Logger) http.HandlerFunc {
	return commandsHandshake(svc, logger, processGroupCommands)
}

func commandsHandshake(svc ws.Service, logger log.Logger, processFn func(ws.Service, cmdConnReq, <-chan []byte)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		req, err := decodeCommandRequest(r)
		if err != nil {
			encodeError(w, err)
			return
		}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			logger.Warn(fmt.Sprintf("Failed to upgrade connection to websocket: %s", err.Error()))
			return
		}
		req.conn = conn
		msgs := make(chan []byte)
		go processFn(svc, req, msgs)
		go listen(conn, msgs, logger)
	}
}

func listen(conn *websocket.Conn, msgs chan<- []byte, logger log.Logger) {
	for {
		_, payload, err := conn.ReadMessage()

		if websocket.IsUnexpectedCloseError(err) {
			logger.Debug(fmt.Sprintf("Closing WS connection: %s", err.Error()))
			close(msgs)
			return
		}

		if err != nil {
			logger.Warn(fmt.Sprintf("Failed to read message: %s", err.Error()))
			close(msgs)
			return
		}

		msgs <- payload
	}
}

func processMessages(svc ws.Service, req getConnByKey, client *ws.Client, msgs <-chan []byte) {
	for payload := range msgs {
		svc.Publish(context.Background(), req.ThingKey, buildMessage(req.subtopic, payload))
	}
	if err := svc.Unsubscribe(context.Background(), req.ThingKey, req.subtopic, client); err != nil {
		req.conn.Close()
	}
}

func processThingCommands(svc ws.Service, req cmdConnReq, msgs <-chan []byte) {
	for payload := range msgs {
		c := buildCommand(req.subtopic, payload)
		switch {
		case req.token != "":
			svc.SendCommandToThing(context.Background(), req.token, req.id, c)
		default:
			svc.SendCommandToThingByKey(context.Background(), req.thingKey, req.id, c)
		}
	}
	req.conn.Close()
}

func processGroupCommands(svc ws.Service, req cmdConnReq, msgs <-chan []byte) {
	for payload := range msgs {
		c := buildCommand(req.subtopic, payload)
		switch {
		case req.token != "":
			svc.SendCommandToGroup(context.Background(), req.token, req.id, c)
		default:
			svc.SendCommandToGroupByKey(context.Background(), req.thingKey, req.id, c)
		}
	}
	req.conn.Close()
}

func buildMessage(subtopic string, payload []byte) protomfx.Message {
	return protomfx.Message{
		Subtopic: subtopic,
		Protocol: protocol,
		Created:  time.Now().UnixNano(),
		Records:  []*protomfx.Record{{Payload: payload}},
	}
}

func buildCommand(subtopic string, payload []byte) protomfx.Command {
	return protomfx.Command{
		Subtopic: subtopic,
		Protocol: protocol,
		Payload:  payload,
		Created:  time.Now().UnixNano(),
	}
}
