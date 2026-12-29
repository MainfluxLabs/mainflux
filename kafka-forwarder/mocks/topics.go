// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package mocks

import (
	"context"
	"sync"

	forwarder "github.com/MainfluxLabs/mainflux/kafka-forwarder"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
)

var ErrCreateTopics = errors.New("failed to create topics")

var _ forwarder.TopicCreator = (*TopicCreator)(nil)

type TopicCreator struct {
	mu     sync.Mutex
	fail   bool
	topics []string
}

func NewTopicCreator(fail bool) *TopicCreator {
	return &TopicCreator{fail: fail}
}

func (tc *TopicCreator) CreateTopics(_ context.Context, topics ...string) error {
	tc.mu.Lock()
	defer tc.mu.Unlock()

	if tc.fail {
		return ErrCreateTopics
	}

	tc.topics = append(tc.topics, topics...)
	return nil
}

func (tc *TopicCreator) Topics() []string {
	tc.mu.Lock()
	defer tc.mu.Unlock()

	return append([]string(nil), tc.topics...)
}
