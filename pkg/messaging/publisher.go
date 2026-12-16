// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package messaging

import (
	"errors"

	"github.com/MainfluxLabs/mainflux/pkg/domain"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
)

var (
	// ErrPublishMessage indicates that message publishing failed.
	ErrPublishMessage = errors.New("failed to publish message")

	// ErrPublishCommand indicates that command publishing failed.
	ErrPublishCommand = errors.New("failed to publish command")

	// ErrPublishAlarm indicates that alarm publishing failed.
	ErrPublishAlarm = errors.New("failed to publish alarm")

	// ErrPublishNotification indicates that notification publishing failed.
	ErrPublishNotification = errors.New("failed to publish notification")

	// ErrPublishWebhook indicates that webhook publishing failed.
	ErrPublishWebhook = errors.New("failed to publish webhook")
)

// Publisher specifies message publishing API.
type Publisher interface {
	// Publish publishes message to the message broker.
	Publish(subject string, msg protomfx.Message) error

	// Close gracefully closes message publisher's connection.
	Close() error
}

// PubSub represents aggregation interface for publisher and subscriber.
type PubSub interface {
	Publisher
	Subscriber
}

// MessageDispatcher routes a message to every subject enabled by a profile's dispatcher flags.
type MessageDispatcher interface {
	// Dispatch publishes msg to every subject enabled by the dispatcher flags in pc.
	Dispatch(msg protomfx.Message, pc *domain.ProfileConfig) error
}

// AlarmPublisher specifies the alarm publishing API.
type AlarmPublisher interface {
	// PublishAlarm publishes an alarm to the message broker.
	PublishAlarm(subject string, alarm protomfx.Alarm) error
}

// CommandPublisher specifies the command publishing API.
type CommandPublisher interface {
	// PublishCommand publishes a command to the message broker.
	PublishCommand(subject string, cmd protomfx.Command) error
}

// NotificationPublisher specifies the notification publishing API.
type NotificationPublisher interface {
	// PublishNotification publishes a notification to the message broker.
	PublishNotification(subject string, notification protomfx.Notification) error
}

// WebhookPublisher specifies the webhook publishing API.
type WebhookPublisher interface {
	// PublishWebhook publishes a webhook message to the message broker.
	PublishWebhook(subject string, webhook protomfx.Webhook) error
}
