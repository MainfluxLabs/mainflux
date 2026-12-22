// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package mocks

import (
	"context"
	"sync"

	forwarder "github.com/MainfluxLabs/mainflux/kafka-forwarder"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/segmentio/kafka-go"
)

var ErrWrite = errors.New("failed to write records")

var _ forwarder.Writer = (*Writer)(nil)

type Writer struct {
	mu            sync.Mutex
	failures      int
	maxBytes      int
	brokerBytes   int
	topicFailures map[string]int
	topicErrs     map[string]error
	failKeys      map[string]bool
	calls         int
	records       []kafka.Message
}

func NewWriter(failures, maxBytes int) *Writer {
	return &Writer{failures: failures, maxBytes: maxBytes, topicFailures: make(map[string]int), topicErrs: make(map[string]error), failKeys: make(map[string]bool)}
}

func (w *Writer) LimitBrokerBytes(n int) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.brokerBytes = n
}

func (w *Writer) FailTopic(topic string, times int, err error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.topicFailures[topic] = times
	w.topicErrs[topic] = err
}

func (w *Writer) FailKey(key string) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.failKeys[key] = true
}

func (w *Writer) WriteMessages(_ context.Context, msgs ...kafka.Message) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.calls++
	for _, msg := range msgs {
		if w.maxBytes > 0 && len(msg.Value) > w.maxBytes {
			return kafka.MessageTooLargeError{Message: msg}
		}
	}

	for _, msg := range msgs {
		if w.topicFailures[msg.Topic] > 0 {
			w.topicFailures[msg.Topic]--
			return w.topicErrs[msg.Topic]
		}
	}

	if w.failures > 0 {
		w.failures--
		return ErrWrite
	}

	errs := make(kafka.WriteErrors, len(msgs))
	for i, msg := range msgs {
		switch {
		case w.brokerBytes > 0 && len(msg.Value) > w.brokerBytes:
			errs[i] = kafka.MessageSizeTooLarge
		case w.failKeys[string(msg.Key)]:
			errs[i] = ErrWrite
		default:
			w.records = append(w.records, msg)
		}
	}

	if errs.Count() > 0 {
		return errs
	}

	return nil
}

func (w *Writer) Records() []kafka.Message {
	w.mu.Lock()
	defer w.mu.Unlock()

	return append([]kafka.Message(nil), w.records...)
}

func (w *Writer) Calls() int {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.calls
}
