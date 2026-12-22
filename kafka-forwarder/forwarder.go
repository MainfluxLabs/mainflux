// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package forwarder

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"fmt"
	"slices"
	"sync"

	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/pkg/messaging"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	"github.com/segmentio/kafka-go"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	FormatJSON     = "json"
	FormatProtobuf = "protobuf"
)

var (
	ErrInvalidFormat   = errors.New("invalid record format")
	ErrEncode          = errors.New("failed to encode message")
	ErrUnknownThing    = errors.New("failed to find org of thing")
	ErrResolveOrg      = errors.New("failed to resolve org of thing")
	ErrForward         = errors.New("failed to forward messages")
	ErrMessageTooLarge = errors.New("message too large for kafka")
)

type Service interface {
	Forward(ctx context.Context, msgs []protomfx.Message) []error
	RemoveThing(ctx context.Context, thingID string)
	RemoveGroup(ctx context.Context, groupID string, thingIDs []string)
}

type Writer interface {
	WriteMessages(ctx context.Context, msgs ...kafka.Message) error
}

type TopicCreator interface {
	CreateTopics(ctx context.Context, topics ...string) error
}

type Things interface {
	GetGroupIDByThing(ctx context.Context, thingID string) (string, error)
	GetGroup(ctx context.Context, groupID string) (domain.Group, error)
}

type Routing struct {
	Format      string
	TopicPrefix string
	Orgs        []string
}

type encoder func(msg protomfx.Message) ([][]byte, error)

var encoders = map[string]encoder{
	FormatJSON:     encodeJSON,
	FormatProtobuf: encodeProtobuf,
}

var _ Service = (*forwarder)(nil)

type forwarder struct {
	writer      Writer
	creator     TopicCreator
	things      Things
	encode      encoder
	topicPrefix string
	orgs        map[string]bool
	logger      logger.Logger

	mu          sync.Mutex
	thingGroups map[string]string
	groups      map[string]string
	topics      map[string]bool
	removals    uint64
}

func New(writer Writer, creator TopicCreator, things Things, routing Routing, logger logger.Logger) (Service, error) {
	encode, ok := encoders[routing.Format]
	if !ok {
		return nil, ErrInvalidFormat
	}

	orgs := make(map[string]bool, len(routing.Orgs))
	for _, org := range routing.Orgs {
		orgs[org] = true
	}

	return &forwarder{
		writer:      writer,
		creator:     creator,
		things:      things,
		encode:      encode,
		topicPrefix: routing.TopicPrefix,
		orgs:        orgs,
		logger:      logger,
		thingGroups: make(map[string]string),
		groups:      make(map[string]string),
		topics:      make(map[string]bool),
	}, nil
}

type pending struct {
	index   int
	records []kafka.Message
}

type lookup struct {
	orgID string
	err   error
}

func (f *forwarder) Forward(ctx context.Context, msgs []protomfx.Message) []error {
	errs := make([]error, len(msgs))
	lookups := f.orgIDs(ctx, msgs)
	topics := make(map[string][]pending)

	for i, msg := range msgs {
		l := lookups[msg.ThingId]
		if l.err != nil {
			errs[i] = l.err
			continue
		}
		orgID := l.orgID

		if len(f.orgs) > 0 && !f.orgs[orgID] {
			continue
		}

		values, err := f.encode(msg)
		if err != nil {
			errs[i] = errors.Wrap(ErrEncode, err)
			continue
		}

		topic := f.topicPrefix + "." + orgID
		p := pending{index: i}
		for _, value := range values {
			p.records = append(p.records, kafka.Message{Topic: topic, Key: []byte(msg.ThingId), Value: value})
		}
		topics[topic] = append(topics[topic], p)
	}

	if len(topics) == 0 {
		return errs
	}

	f.createTopics(ctx, topics)

	var wg sync.WaitGroup
	for topic, msgs := range topics {
		wg.Go(func() {
			f.write(ctx, topic, msgs, errs)
		})
	}
	wg.Wait()

	return errs
}

func (f *forwarder) write(ctx context.Context, topic string, msgs []pending, errs []error) {
	var records []kafka.Message
	for _, p := range msgs {
		records = append(records, p.records...)
	}

	err := f.writer.WriteMessages(ctx, records...)
	var werrs kafka.WriteErrors
	partial := stderrors.As(err, &werrs)

	var retry []pending
	offset := 0
	for _, p := range msgs {
		perr := err
		if partial {
			perr = nil
			if i := slices.IndexFunc(werrs[offset:offset+len(p.records)], func(err error) bool { return err != nil }); i >= 0 {
				perr = werrs[offset+i]
			}
		}
		offset += len(p.records)

		switch {
		case perr == nil:
			continue
		case stderrors.Is(perr, kafka.MessageSizeTooLarge) && len(msgs) > 1:
			retry = append(retry, p)
			continue
		case stderrors.Is(perr, kafka.MessageSizeTooLarge):
			perr = errors.Wrap(ErrMessageTooLarge, perr)
		case stderrors.Is(perr, kafka.UnknownTopicOrPartition):
			f.mu.Lock()
			delete(f.topics, topic)
			f.mu.Unlock()
			perr = errors.Wrap(ErrForward, perr)
		default:
			perr = errors.Wrap(ErrForward, perr)
		}
		errs[p.index] = perr
	}

	for _, p := range retry {
		f.write(ctx, topic, []pending{p}, errs)
	}
}

func (f *forwarder) orgIDs(ctx context.Context, msgs []protomfx.Message) map[string]*lookup {
	lookups := make(map[string]*lookup)
	var wg sync.WaitGroup
	for _, msg := range msgs {
		if _, ok := lookups[msg.ThingId]; ok {
			continue
		}

		l := &lookup{}
		lookups[msg.ThingId] = l

		wg.Go(func() {
			l.orgID, l.err = f.orgID(ctx, msg.ThingId)
		})
	}
	wg.Wait()

	return lookups
}

func (f *forwarder) orgID(ctx context.Context, thingID string) (string, error) {
	f.mu.Lock()
	groupID, ok := f.thingGroups[thingID]
	removals := f.removals
	f.mu.Unlock()
	if !ok {
		var err error
		if groupID, err = f.things.GetGroupIDByThing(ctx, thingID); err != nil {
			return "", lookupError(err)
		}

		f.mu.Lock()
		if f.removals == removals {
			f.thingGroups[thingID] = groupID
		}
		f.mu.Unlock()
	}

	f.mu.Lock()
	orgID, ok := f.groups[groupID]
	f.mu.Unlock()
	if ok {
		return orgID, nil
	}

	group, err := f.things.GetGroup(ctx, groupID)
	if err != nil {
		return "", lookupError(err)
	}

	f.mu.Lock()
	f.groups[groupID] = group.OrgID
	f.mu.Unlock()

	return group.OrgID, nil
}

func (f *forwarder) RemoveThing(_ context.Context, thingID string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.removals++
	delete(f.thingGroups, thingID)
}

func (f *forwarder) RemoveGroup(_ context.Context, groupID string, thingIDs []string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.removals++
	delete(f.groups, groupID)
	for _, thingID := range thingIDs {
		delete(f.thingGroups, thingID)
	}
}

func (f *forwarder) createTopics(ctx context.Context, topics map[string][]pending) {
	f.mu.Lock()
	var missing []string
	for topic := range topics {
		if !f.topics[topic] {
			missing = append(missing, topic)
		}
	}
	f.mu.Unlock()

	if len(missing) == 0 {
		return
	}

	if err := f.creator.CreateTopics(ctx, missing...); err != nil {
		f.logger.Warn(fmt.Sprintf("Failed to create Kafka topics %v: %s", missing, err))
		return
	}

	f.mu.Lock()
	for _, topic := range missing {
		f.topics[topic] = true
	}
	f.mu.Unlock()
}

func lookupError(err error) error {
	if status.Code(err) == codes.NotFound {
		return errors.Wrap(ErrUnknownThing, err)
	}

	return errors.Wrap(ErrResolveOrg, err)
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
