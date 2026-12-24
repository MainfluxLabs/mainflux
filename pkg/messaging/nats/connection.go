// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package nats

import (
	"errors"
	"slices"
	"strings"
	"time"

	broker "github.com/nats-io/nats.go"
)

// streamName is the name of the JetStream stream backing all Mainflux subjects.
const streamName = "mainflux"

var streamSubjects = []string{
	SubjectThings,
	SubjectGroups,
	SubjectAlarms,
	SubjectSmtp,
	SubjectSmpp,
	SubjectWebhooks,
	SubjectRules,
	SubjectWebRTC,
}

// StreamConfig holds the retention limits of the JetStream stream.
// A zero MaxAge or a non-positive MaxBytes disables that limit.
type StreamConfig struct {
	MaxAge   time.Duration
	MaxBytes int64
}

func connect(url string, cfg StreamConfig) (*broker.Conn, broker.JetStreamContext, error) {
	conn, err := broker.Connect(url, broker.MaxReconnects(maxReconnects))
	if err != nil {
		return nil, nil, err
	}

	js, err := conn.JetStream()
	if err != nil {
		conn.Close()
		return nil, nil, err
	}

	if err := ensureStream(js, cfg); err != nil {
		conn.Close()
		return nil, nil, err
	}

	return conn, js, nil
}

func ensureStream(js broker.JetStreamContext, cfg StreamConfig) error {
	maxBytes := cfg.MaxBytes
	if maxBytes <= 0 {
		maxBytes = -1
	}

	info, err := js.StreamInfo(streamName)
	switch {
	case err == nil:
		return updateStream(js, info.Config, cfg.MaxAge, maxBytes)
	case !errors.Is(err, broker.ErrStreamNotFound):
		return err
	}

	_, err = js.AddStream(&broker.StreamConfig{
		Name:     streamName,
		Subjects: streamSubjects,
		Storage:  broker.FileStorage,
		MaxAge:   cfg.MaxAge,
		MaxBytes: maxBytes,
		Discard:  broker.DiscardOld,
	})

	if err != nil && errors.Is(err, broker.ErrStreamNameAlreadyInUse) {
		return nil
	}

	return err
}

func updateStream(js broker.JetStreamContext, current broker.StreamConfig, maxAge time.Duration, maxBytes int64) error {
	subjects := slices.Sorted(slices.Values(streamSubjects))
	if slices.Equal(slices.Sorted(slices.Values(current.Subjects)), subjects) &&
		current.MaxAge == maxAge &&
		current.MaxBytes == maxBytes &&
		current.Discard == broker.DiscardOld {
		return nil
	}

	current.Subjects = streamSubjects
	current.MaxAge = maxAge
	current.MaxBytes = maxBytes
	current.Discard = broker.DiscardOld
	if maxAge > 0 && current.Duplicates > maxAge {
		current.Duplicates = maxAge
	}

	_, err := js.UpdateStream(&current)
	return err
}

func durableName(queue, id, topic string) string {
	base := id
	if queue != "" {
		base = queue
	}

	return durableReplacer.Replace(base + "_" + topic)
}

var durableReplacer = strings.NewReplacer(
	".", "_",
	"*", "all",
	">", "gt",
	" ", "_",
	"/", "_",
	"\\", "_",
)
