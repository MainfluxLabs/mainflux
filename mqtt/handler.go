// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package mqtt

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/mqtt/redis/cache"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/pkg/messaging"
	"github.com/MainfluxLabs/mainflux/pkg/messaging/nats"
	"github.com/MainfluxLabs/mainflux/pkg/mproxy/session"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
)

var _ session.Handler = (*handler)(nil)

const (
	protocol = "mqtt"

	sharedSubscriptionPrefix = "$share/"
)

var (
	ErrClientNotInitialized          = errors.New("client is not initialized")
	ErrMissingClientID               = errors.New("missing client id")
	ErrMissingTopic                  = errors.New("missing topic")
	ErrUnauthorizedSubscriptionTopic = errors.New("unauthorized subscription topic")
	ErrUnauthorizedPublishTopic      = errors.New("unauthorized publish topic")

	ErrFailedConnect     = errors.New("failed to connect")
	ErrFailedDisconnect  = errors.New("failed to disconnect")
	ErrFailedPublish     = errors.New("failed to publish")
	ErrFailedSubscribe   = errors.New("failed to subscribe")
	ErrFailedUnsubscribe = errors.New("failed to unsubscribe")

	errFailedParseSubtopic      = errors.New("failed to parse subtopic")
	errFailedCacheConnection    = errors.New("failed to cache connection")
	errFailedCacheDisconnection = errors.New("failed to remove connection from cache")
)

// Publisher specifies the minimal publishing capability the MQTT handler needs.
type Publisher interface {
	messaging.Publisher
	messaging.CommandPublisher
	messaging.MessageDispatcher
}

// handler implements session.Handler interface
type handler struct {
	publisher Publisher
	things    domain.ThingsClient
	service   Service
	cache     cache.ConnectionCache
	logger    logger.Logger
}

// NewHandler creates new Handler entity
func NewHandler(publisher Publisher, things domain.ThingsClient,
	svc Service, cache cache.ConnectionCache, logger logger.Logger) session.Handler {
	return &handler{
		publisher: publisher,
		things:    things,
		service:   svc,
		cache:     cache,
		logger:    logger,
	}
}

// AuthConnect is called on device connection,
// prior to forwarding to the MQTT broker
func (h *handler) AuthConnect(c *session.Client) error {
	if c == nil {
		return ErrClientNotInitialized
	}

	if c.ID == "" {
		return ErrMissingClientID
	}

	if _, err := h.identify(c); err != nil {
		return err
	}

	return nil
}

// AuthPublish is called on device publish,
// prior to forwarding to the MQTT broker
func (h *handler) AuthPublish(c *session.Client, topic *string, _ *[]byte) error {
	if c == nil {
		return ErrClientNotInitialized
	}

	if topic == nil {
		return ErrMissingTopic
	}

	thingID, err := h.identify(c)
	if err != nil {
		return err
	}

	return h.authorizePublish(thingID, *topic)
}

func (h *handler) authorizePublish(thingID, topic string) error {
	// Reject leading-slash variants of the custom topic patterns.
	if strings.HasPrefix(topic, "/"+messaging.TopicPrefixThings+"/") ||
		strings.HasPrefix(topic, "/"+messaging.TopicPrefixGroups+"/") {
		return errors.Wrap(ErrUnauthorizedPublishTopic, fmt.Errorf("%s (leading slash not allowed)", topic))
	}

	parts := strings.Split(topic, "/")
	if len(parts) < 3 {
		return nil
	}

	prefix, id, suffix := parts[0], parts[1], parts[2]

	topicType := messaging.TopicTypeOf(prefix, suffix)
	if topicType != messaging.DefaultTopic && id == "" {
		return errors.Wrap(ErrUnauthorizedPublishTopic, fmt.Errorf("%s (empty ID)", topic))
	}

	// Messages are unrestricted — any authenticated thing may publish to any messages topic.
	// Commands carry authority and require explicit authorization.
	var err error
	switch topicType {
	case messaging.ThingCommandsTopic:
		err = h.authorizeThingCommand(thingID, id)
	case messaging.GroupCommandsTopic:
		err = h.authorizeGroupCommand(thingID, id)
	case messaging.ThingOTATopic:
		err = authorizeOTAStatus(thingID, id, parts)
	}

	if err != nil {
		return errors.Wrap(ErrUnauthorizedPublishTopic, fmt.Errorf("%s for thing %s", topic, thingID))
	}
	return nil
}

// authorizeOTAStatus allows a thing only its own OTA status; only the OTA service sends updates.
func authorizeOTAStatus(thingID, id string, parts []string) error {
	if id != thingID || len(parts) != 4 || parts[3] != nats.OTAStatusSubtopic {
		return errors.ErrAuthorization
	}
	return nil
}

func (h *handler) authorizeThingCommand(thingID, recipientID string) error {
	if err := h.things.CanThingCommand(context.Background(), domain.ThingCommandReq{
		ThingID:     thingID,
		RecipientID: recipientID,
	}); err != nil {
		return errors.ErrAuthorization
	}
	return nil
}

func (h *handler) authorizeGroupCommand(thingID, groupID string) error {
	if err := h.things.CanThingGroupCommand(context.Background(), domain.ThingGroupCommandReq{
		ThingID: thingID,
		GroupID: groupID,
	}); err != nil {
		return errors.ErrAuthorization
	}
	return nil
}

// AuthSubscribe is called on device subscribe,
// prior to creating the subscription on the MQTT broker.
// It rejects subscribes to custom topics (commands/messages)
// when the topic ID does not match the client's thing or group.
func (h *handler) AuthSubscribe(c *session.Client, topics *[]string) error {
	if c == nil {
		return ErrClientNotInitialized
	}

	if topics == nil || *topics == nil {
		return ErrMissingTopic
	}

	thingID, err := h.identify(c)
	if err != nil {
		return err
	}

	groupID, err := h.things.GetGroupIDByThing(context.Background(), thingID)
	if err != nil {
		return err
	}

	for _, t := range *topics {
		if err := validateCustomTopic(t, thingID, groupID); err != nil {
			return err
		}
	}

	return nil
}

// Connect - after client successfully connected
func (h *handler) Connect(c *session.Client) {
	if c == nil {
		h.logger.Error(errors.Wrap(ErrFailedConnect, ErrClientNotInitialized).Error())
		return
	}

	h.logger.Info(fmt.Sprintf("client_id %s connected", c.ID))
}

// Publish - after client successfully published
func (h *handler) Publish(c *session.Client, topic *string, payload *[]byte) {
	if c == nil {
		h.logger.Error(errors.Wrap(ErrFailedPublish, ErrClientNotInitialized).Error())
		return
	}

	if err := h.publishToBus(c, *topic, *payload); err != nil {
		h.logger.Error(fmt.Sprintf("client_id %s failed to publish to topic %s: %s", c.ID, *topic, err))
		return
	}

	h.logger.Info(fmt.Sprintf("client_id %s published to topic %s", c.ID, *topic))
}

func (h *handler) publishToBus(c *session.Client, topic string, payload []byte) error {
	tk := domain.ThingKey{
		Value: string(c.Password),
		Type:  c.Username,
	}

	pc, err := h.things.GetPubConfigByKey(context.Background(), tk)
	if err != nil {
		return err
	}

	subject, subtopic, err := parseTopic(topic, pc.ThingID)
	if err != nil {
		return errors.Wrap(errFailedParseSubtopic, err)
	}

	msg := protomfx.Message{
		ThingId:  pc.ThingID,
		Protocol: protocol,
		Subtopic: subtopic,
		Records:  []*protomfx.Record{{Payload: payload}},
		Created:  time.Now().UnixNano(),
	}

	switch {
	case nats.IsOTASubject(subject, nats.OTAStatusSubtopic):
		return h.publisher.Publish(subject, msg)
	case nats.IsCommandsSubject(subject):
		return h.publishCommand(subject, msg)
	default:
		// Profile transformations apply only to messages.
		if err := messaging.FormatMessage(pc, &msg); err != nil {
			return err
		}
		return h.publisher.Dispatch(msg, pc.ProfileConfig)
	}
}

func (h *handler) publishCommand(subject string, msg protomfx.Message) error {
	payload, err := messaging.ToPayload(msg)
	if err != nil {
		return err
	}

	cmd := protomfx.Command{
		ThingId:     msg.ThingId,
		Subtopic:    msg.Subtopic,
		Payload:     payload,
		RecipientId: extractRecipient(subject),
		Protocol:    msg.Protocol,
		Created:     msg.Created,
	}
	return h.publisher.PublishCommand(subject, cmd)
}

// extractRecipient extracts the recipient thing ID from a
// "things.<id>.commands[.subtopic]" subject. Group-targeted commands
// ("groups.<id>.commands[.subtopic]") have no single recipient thing.
func extractRecipient(subject string) string {
	parts := strings.SplitN(subject, ".", 3)
	if len(parts) < 2 || parts[0] != messaging.TopicPrefixThings {
		return ""
	}
	return parts[1]
}

func parseTopic(topic, thingID string) (subject, subtopic string, err error) {
	t, err := messaging.ParseTopic(topic)
	if err != nil {
		return "", "", err
	}

	switch t.Type {
	case messaging.ThingCommandsTopic:
		return nats.GetThingCommandsSubject(t.ID, t.Subtopic), t.Subtopic, nil
	case messaging.GroupCommandsTopic:
		return nats.GetGroupCommandsSubject(t.ID, t.Subtopic), t.Subtopic, nil
	case messaging.ThingMessagesTopic:
		return nats.GetMessagesSubject(t.ID, t.Subtopic), t.Subtopic, nil
	case messaging.ThingOTATopic:
		if t.Subtopic == nats.OTAStatusSubtopic {
			return nats.GetOTASubject(t.ID, t.Subtopic), t.Subtopic, nil
		}
		// Only status is an OTA report; other OTA topics are plain messages.
		return defaultTopicRoute(topic, thingID)
	default:
		return nats.GetMessagesSubject(thingID, t.Subtopic), t.Subtopic, nil
	}
}

// defaultTopicRoute normalizes the full topic as the subtopic and routes it
// to the thing's own messages subject.
func defaultTopicRoute(topic, thingID string) (string, string, error) {
	subtopic, err := messaging.NormalizeSubtopic(topic)
	if err != nil {
		return "", "", err
	}
	return nats.GetMessagesSubject(thingID, subtopic), subtopic, nil
}

// Subscribe - after client successfully subscribed
func (h *handler) Subscribe(c *session.Client, topics *[]string) {
	if c == nil {
		h.logger.Error(errors.Wrap(ErrFailedSubscribe, ErrClientNotInitialized).Error())
		return
	}

	subs, err := h.getSubscriptions(c, topics)
	if err != nil {
		h.logger.Error(errors.Wrap(ErrFailedSubscribe, err).Error())
		return
	}

	for _, s := range subs {
		if err = h.service.CreateSubscription(context.Background(), s); err != nil {
			h.logger.Error(errors.Wrap(ErrFailedSubscribe, err).Error())
			return
		}
	}

	h.logger.Info(fmt.Sprintf("client_id %s subscribed to topics %s", c.ID, strings.Join(*topics, ", ")))
}

// Unsubscribe - after client unsubscribed
func (h *handler) Unsubscribe(c *session.Client, topics *[]string) {
	if c == nil {
		h.logger.Error(errors.Wrap(ErrFailedUnsubscribe, ErrClientNotInitialized).Error())
		return
	}

	subs, err := h.getSubscriptions(c, topics)
	if err != nil {
		h.logger.Error(errors.Wrap(ErrFailedUnsubscribe, err).Error())
		return
	}

	for _, s := range subs {
		if err = h.service.RemoveSubscription(context.Background(), s); err != nil {
			h.logger.Error(errors.Wrap(ErrFailedUnsubscribe, err).Error())
			return
		}
	}

	h.logger.Info(fmt.Sprintf("client_id %s unsubscribed from topics %s", c.ID, strings.Join(*topics, ", ")))
}

// Disconnect - connection with broker or client lost
func (h *handler) Disconnect(c *session.Client) {
	if c == nil {
		h.logger.Error(errors.Wrap(ErrFailedDisconnect, ErrClientNotInitialized).Error())
		return
	}

	if err := h.cache.Disconnect(context.Background(), c.ID); err != nil {
		h.logger.Error(errors.Wrap(errFailedCacheDisconnection, err).Error())
	}

	h.logger.Info(fmt.Sprintf("client_id %s disconnected", c.ID))

	if !c.WillFlag || c.CleanDisconnect {
		return
	}

	if err := h.publishToBus(c, c.WillTopic, c.WillMessage); err != nil {
		h.logger.Error(fmt.Sprintf("client_id %s failed to publish will to topic %s: %s", c.ID, c.WillTopic, err))
		return
	}

	h.logger.Info(fmt.Sprintf("client_id %s published will message to topic %s", c.ID, c.WillTopic))
}

func (h *handler) identify(c *session.Client) (string, error) {
	// Use cache to avoid repeated Identify calls for the same MQTT client.
	if thingID := h.cache.RetrieveThingByClient(context.Background(), c.ID); thingID != "" {
		return thingID, nil
	}

	thingKeyReq := domain.ThingKey{
		Value: string(c.Password),
		Type:  c.Username,
	}

	thingID, err := h.things.Identify(context.Background(), thingKeyReq)
	if err != nil {
		return "", err
	}

	if err := h.cache.Connect(context.Background(), c.ID, thingID); err != nil {
		h.logger.Error(errors.Wrap(errFailedCacheConnection, err).Error())
	}

	return thingID, nil
}

func (h *handler) getSubscriptions(c *session.Client, topics *[]string) ([]Subscription, error) {
	thingID, err := h.identify(c)
	if err != nil {
		return nil, err
	}
	groupID, err := h.things.GetGroupIDByThing(context.Background(), thingID)
	if err != nil {
		return nil, err
	}

	var subs []Subscription
	for _, t := range *topics {
		sub := Subscription{
			Topic:     t,
			GroupID:   groupID,
			ThingID:   thingID,
			CreatedAt: float64(time.Now().UnixNano()) / 1e9,
		}
		subs = append(subs, sub)
	}

	return subs, nil
}

// validateCustomTopic rejects subscriptions to broker-reserved topics and those whose
// topic can match another thing's or group's custom topics (things/thingID/commands,
// groups/groupID/commands, things/thingID/messages, things/thingID/ota).
func validateCustomTopic(topic, thingID, groupID string) error {
	filter := topic
	// A shared subscription "$share/<name>/<filter>" receives what the filter matches.
	if rest, ok := strings.CutPrefix(topic, sharedSubscriptionPrefix); ok {
		_, filter, _ = strings.Cut(rest, "/")
	}

	// Topics starting with "$" are reserved for the broker, e.g. "$SYS".
	if strings.HasPrefix(filter, "$") {
		return errors.Wrap(ErrUnauthorizedSubscriptionTopic, fmt.Errorf("%s (reserved topic)", topic))
	}

	// Reject leading-slash variants of the custom topic patterns.
	if strings.HasPrefix(filter, "/"+messaging.TopicPrefixThings+"/") ||
		strings.HasPrefix(filter, "/"+messaging.TopicPrefixGroups+"/") {
		return errors.Wrap(ErrUnauthorizedSubscriptionTopic, fmt.Errorf("%s (leading slash not allowed)", topic))
	}

	// A first-level wildcard matches the custom topics of every thing and group.
	if filter == "#" || strings.HasPrefix(filter, "+/") {
		return errors.Wrap(ErrUnauthorizedSubscriptionTopic, fmt.Errorf("%s (wildcard not allowed)", topic))
	}

	if !strings.HasPrefix(filter, messaging.TopicPrefixThings+"/") &&
		!strings.HasPrefix(filter, messaging.TopicPrefixGroups+"/") {
		return nil
	}

	parts := strings.Split(filter, "/")
	if len(parts) < 3 {
		// Forbid multi-level wildcard at ID position, e.g. "things/#", "groups/#".
		if len(parts) == 2 && parts[1] == "#" {
			return errors.Wrap(ErrUnauthorizedSubscriptionTopic, fmt.Errorf("%s (wildcard not allowed)", topic))
		}
		return nil
	}

	prefix, id, suffix := parts[0], parts[1], parts[2]
	if id == "+" || id == "#" {
		return errors.Wrap(ErrUnauthorizedSubscriptionTopic, fmt.Errorf("%s (wildcard not allowed)", topic))
	}

	// A wildcard suffix matches every custom topic of the ID, so it requires ownership.
	if suffix == "+" || suffix == "#" {
		if prefix == messaging.TopicPrefixThings && id != thingID {
			return errors.Wrap(ErrUnauthorizedSubscriptionTopic, fmt.Errorf("%s for thing %s", topic, thingID))
		}
		if prefix == messaging.TopicPrefixGroups && id != groupID {
			return errors.Wrap(ErrUnauthorizedSubscriptionTopic, fmt.Errorf("%s for group %s", topic, groupID))
		}
	}

	switch messaging.TopicTypeOf(prefix, suffix) {
	case messaging.ThingCommandsTopic, messaging.ThingMessagesTopic, messaging.ThingOTATopic:
		if id != thingID {
			return errors.Wrap(ErrUnauthorizedSubscriptionTopic, fmt.Errorf("%s for thing %s", topic, thingID))
		}
	case messaging.GroupCommandsTopic:
		if id != groupID {
			return errors.Wrap(ErrUnauthorizedSubscriptionTopic, fmt.Errorf("%s for group %s", topic, groupID))
		}
	}

	return nil
}
