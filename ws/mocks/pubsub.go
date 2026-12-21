// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package mocks

import (
	"sync"

	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/messaging"
	pkgmocks "github.com/MainfluxLabs/mainflux/pkg/mocks"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	"github.com/MainfluxLabs/mainflux/ws"
)

var _ ws.PubSub = (*mockPubSub)(nil)

type MockPubSub interface {
	ws.PubSub
	SetFail(bool)
	Published() []pkgmocks.PublishedMessage
	Dispatched() []protomfx.Message
	ResetSubjects()
	SubscribedSubject() string
	UnsubscribedSubject() string
	Commands() []protomfx.Command
	Subscriptions(subject string) int
}

type mockPubSub struct {
	mu                  sync.Mutex
	fail                bool
	published           []pkgmocks.PublishedMessage
	dispatched          []protomfx.Message
	subscribedSubject   string
	unsubscribedSubject string
	commands            []protomfx.Command
	subscriptions       map[string]map[string]messaging.MessageHandler
}

// NewPubSub returns mock message publisher-subscriber
func NewPubSub() MockPubSub {
	return &mockPubSub{
		subscriptions: make(map[string]map[string]messaging.MessageHandler),
	}
}

func (pubsub *mockPubSub) Subscribe(id, subject string, handler messaging.MessageHandler) error {
	pubsub.mu.Lock()
	defer pubsub.mu.Unlock()

	pubsub.subscribedSubject = subject
	if pubsub.fail {
		return messaging.ErrFailedSubscribe
	}

	// Like NATS, a subscription with the same ID replaces and cancels the previous one.
	if _, ok := pubsub.subscriptions[subject][id]; ok {
		if err := pubsub.unsubscribe(id, subject); err != nil {
			return err
		}
	}

	if _, ok := pubsub.subscriptions[subject]; !ok {
		pubsub.subscriptions[subject] = make(map[string]messaging.MessageHandler)
	}
	pubsub.subscriptions[subject][id] = handler
	return nil
}

func (pubsub *mockPubSub) Unsubscribe(id, subject string) error {
	if subject == "" {
		return messaging.ErrEmptyTopic
	}

	pubsub.mu.Lock()
	defer pubsub.mu.Unlock()

	pubsub.unsubscribedSubject = subject
	if pubsub.fail {
		return messaging.ErrFailedUnsubscribe
	}
	return pubsub.unsubscribe(id, subject)
}

func (pubsub *mockPubSub) unsubscribe(id, subject string) error {
	handler, ok := pubsub.subscriptions[subject][id]
	if !ok {
		return messaging.ErrNotSubscribed
	}

	if c, ok := handler.(messaging.Canceler); ok {
		if err := c.Cancel(); err != nil {
			return err
		}
	}

	delete(pubsub.subscriptions[subject], id)
	if len(pubsub.subscriptions[subject]) == 0 {
		delete(pubsub.subscriptions, subject)
	}
	return nil
}

func (pubsub *mockPubSub) Publish(subject string, msg protomfx.Message) error {
	pubsub.mu.Lock()
	defer pubsub.mu.Unlock()

	if pubsub.fail {
		return messaging.ErrPublishMessage
	}
	pubsub.published = append(pubsub.published, pkgmocks.PublishedMessage{Subject: subject, Message: msg})
	return nil
}

func (pubsub *mockPubSub) PublishCommand(_ string, cmd protomfx.Command) error {
	pubsub.mu.Lock()
	defer pubsub.mu.Unlock()

	if pubsub.fail {
		return messaging.ErrPublishCommand
	}
	pubsub.commands = append(pubsub.commands, cmd)
	return nil
}

// Commands returns the commands published so far.
func (pubsub *mockPubSub) Commands() []protomfx.Command {
	pubsub.mu.Lock()
	defer pubsub.mu.Unlock()

	return pubsub.commands
}

func (pubsub *mockPubSub) Dispatch(msg protomfx.Message, _ *domain.ProfileConfig) error {
	pubsub.mu.Lock()
	defer pubsub.mu.Unlock()

	if pubsub.fail {
		return messaging.ErrPublishMessage
	}
	pubsub.dispatched = append(pubsub.dispatched, msg)
	return nil
}

func (pubsub *mockPubSub) Published() []pkgmocks.PublishedMessage {
	pubsub.mu.Lock()
	defer pubsub.mu.Unlock()

	return append([]pkgmocks.PublishedMessage(nil), pubsub.published...)
}

func (pubsub *mockPubSub) Dispatched() []protomfx.Message {
	pubsub.mu.Lock()
	defer pubsub.mu.Unlock()

	return append([]protomfx.Message(nil), pubsub.dispatched...)
}

func (pubsub *mockPubSub) SetFail(fail bool) {
	pubsub.mu.Lock()
	defer pubsub.mu.Unlock()

	pubsub.fail = fail
}

// ResetSubjects clears the recorded subscribe and unsubscribe subjects.
func (pubsub *mockPubSub) ResetSubjects() {
	pubsub.mu.Lock()
	defer pubsub.mu.Unlock()

	pubsub.subscribedSubject = ""
	pubsub.unsubscribedSubject = ""
}

// SubscribedSubject returns the subject of the last subscribe.
func (pubsub *mockPubSub) SubscribedSubject() string {
	pubsub.mu.Lock()
	defer pubsub.mu.Unlock()

	return pubsub.subscribedSubject
}

// UnsubscribedSubject returns the subject of the last unsubscribe.
func (pubsub *mockPubSub) UnsubscribedSubject() string {
	pubsub.mu.Lock()
	defer pubsub.mu.Unlock()

	return pubsub.unsubscribedSubject
}

// Subscriptions returns the number of subscriptions to the subject.
func (pubsub *mockPubSub) Subscriptions(subject string) int {
	pubsub.mu.Lock()
	defer pubsub.mu.Unlock()

	return len(pubsub.subscriptions[subject])
}

func (pubsub *mockPubSub) Close() error {
	return nil
}
