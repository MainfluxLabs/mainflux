// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package shadows

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/MainfluxLabs/mainflux/consumers"
	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/pkg/messaging"
	"github.com/MainfluxLabs/mainflux/pkg/messaging/nats"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
)

// shadowSubtopic routes shadow commands on the thing's command subject
// (things.<id>.commands.shadow).
const shadowSubtopic = "shadow"

// Service specifies the API offered by the shadows service. All methods that
// accept a token use it to identify and authorize the user.
type Service interface {
	// UpdateDesiredState replaces the thing's desired state, pushes the
	// resulting delta to the device, and returns the updated shadow.
	UpdateDesiredState(ctx context.Context, token, thingID string, desired State) (Shadow, error)

	// ViewShadow returns the thing's shadow with its delta populated.
	ViewShadow(ctx context.Context, token, thingID string) (Shadow, error)

	// RemoveShadow removes the thing's shadow.
	RemoveShadow(ctx context.Context, token, thingID string) error

	// RemoveByThing removes the shadow for the given thing without an auth check.
	RemoveByThing(ctx context.Context, thingID string) error

	consumers.MessageConsumer
}

type shadowsService struct {
	things    domain.ThingsClient
	auth      domain.AuthClient
	shadows   ShadowRepository
	publisher messaging.CommandPublisher
	logger    logger.Logger
}

var _ Service = (*shadowsService)(nil)

// New instantiates the shadows service.
func New(things domain.ThingsClient, auth domain.AuthClient, shadows ShadowRepository, pub messaging.CommandPublisher, logger logger.Logger) Service {
	return &shadowsService{
		things:    things,
		auth:      auth,
		shadows:   shadows,
		publisher: pub,
		logger:    logger,
	}
}

func (ss *shadowsService) UpdateDesiredState(ctx context.Context, token, thingID string, desired State) (Shadow, error) {
	identity, err := ss.auth.Identify(ctx, token)
	if err != nil {
		return Shadow{}, errors.Wrap(errors.ErrAuthorization, err)
	}

	if err := ss.things.CanUserAccessThing(ctx, domain.UserAccessReq{Token: token, ID: thingID, Action: domain.GroupEditor}); err != nil {
		return Shadow{}, errors.Wrap(errors.ErrAuthorization, err)
	}

	stored, err := ss.shadows.UpsertDesiredState(ctx, thingID, desired, time.Now().Unix())
	if err != nil {
		return Shadow{}, err
	}

	stored.Delta = computeDelta(stored.Desired, stored.Reported)
	if err := ss.publish(thingID, identity.ID, stored.Delta); err != nil {
		ss.logger.Warn(fmt.Sprintf("failed to push delta to thing %s: %s", thingID, err))
	}

	return stored, nil
}

func (ss *shadowsService) ViewShadow(ctx context.Context, token, thingID string) (Shadow, error) {
	if err := ss.things.CanUserAccessThing(ctx, domain.UserAccessReq{Token: token, ID: thingID, Action: domain.GroupViewer}); err != nil {
		return Shadow{}, errors.Wrap(errors.ErrAuthorization, err)
	}

	shadow, err := ss.shadows.RetrieveByThing(ctx, thingID)
	if err != nil {
		return Shadow{}, err
	}
	shadow.Delta = computeDelta(shadow.Desired, shadow.Reported)

	return shadow, nil
}

func (ss *shadowsService) RemoveShadow(ctx context.Context, token, thingID string) error {
	if err := ss.things.CanUserAccessThing(ctx, domain.UserAccessReq{Token: token, ID: thingID, Action: domain.GroupEditor}); err != nil {
		return errors.Wrap(errors.ErrAuthorization, err)
	}

	return ss.shadows.Remove(ctx, thingID)
}

func (ss *shadowsService) RemoveByThing(ctx context.Context, thingID string) error {
	// Most things have no shadow, so there is nothing to remove for them.
	if err := ss.shadows.Remove(ctx, thingID); err != nil && !errors.Contains(err, dbutil.ErrNotFound) {
		return err
	}

	return nil
}

// ConsumeMessage merges a thing's telemetry into reported (skipping no-op
// writes) and re-publishes any pending delta, so a reconnecting device
// receives missed commands.
func (ss *shadowsService) ConsumeMessage(_ string, msg protomfx.Message) error {
	patch, ok := decodeState(msg)
	if !ok || len(patch) == 0 {
		return nil
	}

	ctx := context.Background()
	current, err := ss.shadows.RetrieveByThing(ctx, msg.ThingId)
	if err != nil {
		return err
	}

	merged, changed := mergeState(current.Reported, patch)
	if changed {
		if err := ss.shadows.UpsertReportedState(ctx, msg.ThingId, merged, time.Now().Unix()); err != nil {
			return err
		}
	}

	if delta := computeDelta(current.Desired, merged); len(delta) > 0 {
		if err := ss.publish(msg.ThingId, "", delta); err != nil {
			ss.logger.Warn(fmt.Sprintf("failed to push delta to thing %s: %s", msg.ThingId, err))
		}
	}

	return nil
}

// publish publishes the delta to the thing's command subject.
// An empty delta is not published. userID is empty when the platform re-publishes a pending delta.
func (ss *shadowsService) publish(thingID, userID string, delta State) error {
	if len(delta) == 0 {
		return nil
	}

	payload, err := json.Marshal(delta)
	if err != nil {
		return err
	}

	cmd := protomfx.Command{
		RecipientId: thingID,
		UserId:      userID,
		Subtopic:    shadowSubtopic,
		Protocol:    "shadows",
		Payload:     payload,
		Created:     time.Now().UnixNano(),
	}

	subject := nats.GetThingCommandsSubject(thingID, shadowSubtopic)
	return ss.publisher.PublishCommand(subject, cmd)
}

// decodeState interprets a message payload as a flat state patch. SenML
// payloads are flattened to one key per record (keyed by record name); JSON
// object records are merged into one patch. Records that match neither shape are skipped.
func decodeState(msg protomfx.Message) (State, bool) {
	if msg.ContentType == messaging.SenMLContentType {
		return decodeSenML(msg)
	}

	return decodeJSON(msg.Records)
}

func decodeJSON(records []*protomfx.Record) (State, bool) {
	// Oldest first, so the latest value of a repeated key wins.
	records = slices.Clone(records)
	slices.SortStableFunc(records, func(a, b *protomfx.Record) int {
		return cmp.Compare(a.Time, b.Time)
	})

	s := State{}
	for _, record := range records {
		var recordState State
		if err := json.Unmarshal(record.Payload, &recordState); err != nil {
			continue
		}
		maps.Copy(s, recordState)
	}

	return s, len(s) > 0
}

func decodeSenML(msg protomfx.Message) (State, bool) {
	msgs, err := messaging.ToSenMLMessages(msg)
	if err != nil {
		return nil, false
	}

	s := State{}
	for _, sm := range msgs {
		switch {
		case sm.Value != nil:
			s[sm.Name] = *sm.Value
		case sm.StringValue != nil:
			s[sm.Name] = *sm.StringValue
		case sm.BoolValue != nil:
			s[sm.Name] = *sm.BoolValue
		case sm.DataValue != nil:
			s[sm.Name] = *sm.DataValue
		}
	}

	return s, len(s) > 0
}
