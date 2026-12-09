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
	mu       sync.Mutex
	failures int
	calls    int
	records  []kafka.Message
}

func NewWriter(failures int) *Writer {
	return &Writer{failures: failures}
}

func (w *Writer) WriteMessages(_ context.Context, msgs ...kafka.Message) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.calls++
	if w.failures > 0 {
		w.failures--
		return ErrWrite
	}

	w.records = append(w.records, msgs...)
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
