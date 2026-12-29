// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package nats

import (
	"fmt"
	"strings"

	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/pkg/messaging"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	"github.com/gogo/protobuf/proto"
	broker "github.com/nats-io/nats.go"
)

const (
	// A maximum number of reconnect attempts before NATS connection closes permanently.
	// Value -1 represents an unlimited number of reconnect retries, i.e. the client
	// will never give up on retrying to re-establish connection to NATS server.
	maxReconnects = -1

	thingsPrefix   = "things"
	groupsPrefix   = "groups"
	webrtcPrefix   = "webrtc"
	messagesSuffix = "messages"
	commandsSuffix = "commands"
	otaSuffix      = "ota"

	// OTAUpdateSubtopic is the subtopic of the OTA subjects that things receive OTA updates on.
	OTAUpdateSubtopic = "update"
	// OTAStatusSubtopic is the subtopic of the OTA subjects that things report OTA progress on.
	OTAStatusSubtopic = "status"
)

type publisher struct {
	conn *broker.Conn
	js   broker.JetStreamContext
}

// NewPublisher returns NATS message Publisher.
func NewPublisher(url string, cfg StreamConfig) (*publisher, error) {
	conn, js, err := connect(url, cfg)
	if err != nil {
		return nil, err
	}

	ret := &publisher{
		conn: conn,
		js:   js,
	}

	return ret, nil
}

func (pub *publisher) Publish(subject string, msg protomfx.Message) error {
	if err := pub.publish(subject, &msg); err != nil {
		return errors.Wrap(messaging.ErrPublishMessage, err)
	}
	return nil
}

func (pub *publisher) PublishAlarm(subject string, alarm protomfx.Alarm) error {
	if err := pub.publish(subject, &alarm); err != nil {
		return errors.Wrap(messaging.ErrPublishAlarm, err)
	}
	return nil
}

func (pub *publisher) PublishCommand(subject string, cmd protomfx.Command) error {
	if err := pub.publish(subject, &cmd); err != nil {
		return errors.Wrap(messaging.ErrPublishCommand, err)
	}
	return nil
}

func (pub *publisher) PublishNotification(subject string, notification protomfx.Notification) error {
	if err := pub.publish(subject, &notification); err != nil {
		return errors.Wrap(messaging.ErrPublishNotification, err)
	}
	return nil
}

func (pub *publisher) PublishWebhook(subject string, webhook protomfx.Webhook) error {
	if err := pub.publish(subject, &webhook); err != nil {
		return errors.Wrap(messaging.ErrPublishWebhook, err)
	}
	return nil
}

func (pub *publisher) publish(subject string, msg proto.Message) error {
	data, err := proto.Marshal(msg)
	if err != nil {
		return err
	}

	_, err = pub.js.Publish(subject, data)
	return err
}

func (pub *publisher) Close() error {
	pub.conn.Close()
	return nil
}

func GetMessagesSubject(thingID, subtopic string) string {
	return createSubject(thingsPrefix, thingID, messagesSuffix, subtopic)
}

func GetThingCommandsSubject(thingID, subtopic string) string {
	return createSubject(thingsPrefix, thingID, commandsSuffix, subtopic)
}

func GetGroupCommandsSubject(groupID, subtopic string) string {
	return createSubject(groupsPrefix, groupID, commandsSuffix, subtopic)
}

// GetWebRTCSubject returns the subject carrying WebRTC signaling of a thing.
// The subtopic is the part after the reserved "webrtc" prefix, e.g. "offer".
func GetWebRTCSubject(thingID, subtopic string) string {
	subject := fmt.Sprintf("%s.%s", webrtcPrefix, thingID)
	if subtopic = strings.TrimPrefix(strings.TrimPrefix(subtopic, webrtcPrefix), "."); subtopic != "" {
		subject = fmt.Sprintf("%s.%s", subject, subtopic)
	}
	return subject
}

// IsWebRTCSubtopic reports whether subtopic is the reserved "webrtc" subtopic or lies below it.
func IsWebRTCSubtopic(subtopic string) bool {
	return subtopic == webrtcPrefix || strings.HasPrefix(subtopic, webrtcPrefix+".")
}

// GetOTASubject returns the subject of the thing's OTA updates or status reports.
func GetOTASubject(thingID, subtopic string) string {
	return createSubject(thingsPrefix, thingID, otaSuffix, subtopic)
}

// IsCommandsSubject reports whether subject is a thing or group commands subject.
func IsCommandsSubject(subject string) bool {
	elems := strings.SplitN(subject, ".", 4)
	if len(elems) < 3 {
		return false
	}

	return (elems[0] == thingsPrefix || elems[0] == groupsPrefix) && elems[2] == commandsSuffix
}

// ParseCommandsSubject returns the thing ID of a thing commands subject or the group ID of a
// group commands subject; ok is false for any other subject.
func ParseCommandsSubject(subject string) (thingID, groupID string, ok bool) {
	elems := strings.SplitN(subject, ".", 4)
	if len(elems) < 3 || elems[1] == "" || elems[2] != commandsSuffix {
		return "", "", false
	}

	switch elems[0] {
	case thingsPrefix:
		return elems[1], "", true
	case groupsPrefix:
		return "", elems[1], true
	default:
		return "", "", false
	}
}

// IsOTASubject reports whether subject is a thing's OTA subject with the given subtopic.
func IsOTASubject(subject, subtopic string) bool {
	elems := strings.Split(subject, ".")
	return len(elems) == 4 && elems[0] == thingsPrefix && elems[2] == otaSuffix && elems[3] == subtopic
}

func createSubject(entity, id, suffix, subtopic string) string {
	subject := fmt.Sprintf("%s.%s.%s", entity, id, suffix)
	if subtopic != "" {
		subject = fmt.Sprintf("%s.%s", subject, subtopic)
	}
	return subject
}

// Dispatch publishes msg to every subject enabled by pc's dispatcher flags.
func (pub *publisher) Dispatch(msg protomfx.Message, pc *domain.ProfileConfig) error {
	if pc == nil {
		return nil
	}

	if pc.WriteEnabled {
		if err := pub.Publish(GetMessagesSubject(msg.ThingId, msg.Subtopic), msg); err != nil {
			return err
		}
	}
	if pc.RuleEnabled {
		if err := pub.Publish(SubjectRules, msg); err != nil {
			return err
		}
	}
	if pc.WebhookEnabled {
		payload, err := messaging.ToPayload(msg)
		if err != nil {
			return err
		}

		webhook := protomfx.Webhook{
			ThingId: msg.ThingId,
			Payload: payload,
			Created: msg.Created,
		}
		if err := pub.PublishWebhook(SubjectWebhooks, webhook); err != nil {
			return err
		}
	}

	return nil
}
