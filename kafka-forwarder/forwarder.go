// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package forwarder

import (
	"context"
	"encoding/json"

	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/pkg/messaging"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	"github.com/segmentio/kafka-go"
)

const (
	FormatJSON     = "json"
	FormatProtobuf = "protobuf"
)

var (
	ErrInvalidFormat = errors.New("invalid record format")
	ErrEncode        = errors.New("failed to encode message")
	ErrForward       = errors.New("failed to forward messages")
)

type Service interface {
	Forward(ctx context.Context, msgs []protomfx.Message) error
}

type Writer interface {
	WriteMessages(ctx context.Context, msgs ...kafka.Message) error
}

type encoder func(msg protomfx.Message) ([][]byte, error)

var encoders = map[string]encoder{
	FormatJSON:     encodeJSON,
	FormatProtobuf: encodeProtobuf,
}

var _ Service = (*forwarder)(nil)

type forwarder struct {
	writer Writer
	encode encoder
}

func New(writer Writer, format string) (Service, error) {
	encode, ok := encoders[format]
	if !ok {
		return nil, ErrInvalidFormat
	}

	return &forwarder{writer: writer, encode: encode}, nil
}

func (f *forwarder) Forward(ctx context.Context, msgs []protomfx.Message) error {
	var records []kafka.Message
	for _, msg := range msgs {
		values, err := f.encode(msg)
		if err != nil {
			return errors.Wrap(ErrEncode, err)
		}

		for _, value := range values {
			records = append(records, kafka.Message{Key: []byte(msg.ThingId), Value: value})
		}
	}

	if err := f.writer.WriteMessages(ctx, records...); err != nil {
		return errors.Wrap(ErrForward, err)
	}

	return nil
}

func encodeProtobuf(msg protomfx.Message) ([][]byte, error) {
	value, err := msg.Marshal()
	if err != nil {
		return nil, err
	}

	return [][]byte{value}, nil
}

func encodeJSON(msg protomfx.Message) ([][]byte, error) {
	switch msg.ContentType {
	case messaging.JSONContentType:
		return marshal(messaging.ToJSONMessages(msg))
	default:
		msgs, err := messaging.ToSenMLMessages(msg)
		if err != nil {
			return nil, err
		}

		return marshal(msgs)
	}
}

func marshal[T any](msgs []T) ([][]byte, error) {
	values := make([][]byte, len(msgs))
	for i, msg := range msgs {
		value, err := json.Marshal(msg)
		if err != nil {
			return nil, err
		}
		values[i] = value
	}

	return values, nil
}
