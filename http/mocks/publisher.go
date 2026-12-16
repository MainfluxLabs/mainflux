// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package mocks

import (
	adapter "github.com/MainfluxLabs/mainflux/http"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
)

var _ adapter.Publisher = (*mockPublisher)(nil)

// MockPublisher is a publisher that records the published commands.
type MockPublisher interface {
	adapter.Publisher
	// Commands returns the commands published so far.
	Commands() []protomfx.Command
}

type mockPublisher struct {
	commands []protomfx.Command
}

// NewPublisher returns a mock publisher that records the published commands.
func NewPublisher() MockPublisher {
	return &mockPublisher{}
}

func (pub *mockPublisher) PublishCommand(_ string, cmd protomfx.Command) error {
	pub.commands = append(pub.commands, cmd)
	return nil
}

func (pub *mockPublisher) Commands() []protomfx.Command {
	return pub.commands
}

func (pub *mockPublisher) Dispatch(protomfx.Message, *domain.ProfileConfig) error {
	return nil
}
