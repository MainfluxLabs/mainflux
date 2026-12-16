// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package mocks

import (
	"sync"

	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/messaging"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	"github.com/MainfluxLabs/mainflux/ws"
)

var _ ws.PubSub = (*mockPubSub)(nil)

type MockPubSub interface {
	ws.PubSub
	SetFail(bool)
	ResetSubjects()
	SubscribedSubject() string
	UnsubscribedSubject() string
	Commands() []protomfx.Command
}

type mockPubSub struct {
	mu                  sync.Mutex
	fail                bool
	subscribedSubject   string
	unsubscribedSubject string
	commands            []protomfx.Command
}

// NewPubSub returns mock message publisher-subscriber
func NewPubSub() MockPubSub {
	return &mockPubSub{}
}

func (pubsub *mockPubSub) Subscribe(_, subject string, _ messaging.MessageHandler) error {
	pubsub.mu.Lock()
	defer pubsub.mu.Unlock()

	pubsub.subscribedSubject = subject
	if pubsub.fail {
		return messaging.ErrFailedSubscribe
	}
	return nil
}

func (pubsub *mockPubSub) Unsubscribe(_, subject string) error {
	pubsub.mu.Lock()
	defer pubsub.mu.Unlock()

	pubsub.unsubscribedSubject = subject
	if pubsub.fail {
		return messaging.ErrFailedUnsubscribe
	}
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

func (pubsub *mockPubSub) Dispatch(protomfx.Message, *domain.ProfileConfig) error {
	pubsub.mu.Lock()
	defer pubsub.mu.Unlock()

	if pubsub.fail {
		return messaging.ErrPublishMessage
	}
	return nil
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

func (pubsub *mockPubSub) Close() error {
	return nil
}
