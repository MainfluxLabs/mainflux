package mqtt_test

import (
	"bytes"
	"fmt"
	"log"
	"testing"

	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/mqtt"
	"github.com/MainfluxLabs/mainflux/mqtt/mocks"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/pkg/messaging/nats"
	pkgmocks "github.com/MainfluxLabs/mainflux/pkg/mocks"
	"github.com/MainfluxLabs/mainflux/pkg/mproxy/session"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
	"github.com/MainfluxLabs/mainflux/things"
	"github.com/stretchr/testify/assert"
)

const (
	thingID          = "513d02d2-16c1-4f23-98be-9e12f8fee898"
	groupID          = "9e12f8fe-e89b-a456-12d3-513d02d21212"
	recipientID      = "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	otherThingID     = "11111111-2222-3333-4444-555555555555"
	otherGroupID     = "66666666-7777-8888-9999-000000000000"
	clientID         = "ffffffff-eeee-dddd-cccc-bbbbbbbbbbbb"
	password         = "cccccccc-dddd-eeee-ffff-aaaaaaaaaaaa"
	subtopic         = "test-subtopic"
	logFailedPublish = "failed to publish to topic"
)

var (
	topic   = "/messages"
	payload = []byte("[{'n':'test-name', 'v': 1.2}]")
	topics  = []string{topic}
	//Test log messages for cases the handler does not provide a return value.
	logBuffer     = bytes.Buffer{}
	sessionClient = session.Client{
		ID:       clientID,
		Username: things.KeyTypeInternal,
		Password: []byte(password),
	}
)

func TestAuthConnect(t *testing.T) {
	handler := newHandler()

	cases := []struct {
		desc    string
		err     error
		session *session.Client
	}{
		{
			desc:    "connect without active session",
			err:     mqtt.ErrClientNotInitialized,
			session: nil,
		},
		{
			desc: "connect without clientID",
			err:  mqtt.ErrMissingClientID,
			session: &session.Client{
				ID:       "",
				Username: things.KeyTypeInternal,
				Password: []byte(password),
			},
		},
		{
			desc: "connect with invalid password",
			err:  errors.ErrAuthentication,
			session: &session.Client{
				ID:       clientID,
				Username: things.KeyTypeInternal,
				Password: []byte(""),
			},
		},
		{
			desc:    "connect with valid username and password",
			err:     nil,
			session: &sessionClient,
		},
	}

	for _, tc := range cases {
		err := handler.AuthConnect(tc.session)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err))
	}
}

func TestAuthPublish(t *testing.T) {
	handler := newHandler()

	cases := []struct {
		desc    string
		client  *session.Client
		err     error
		topic   *string
		payload []byte
	}{
		{
			desc:    "publish with inactive client",
			client:  nil,
			err:     mqtt.ErrClientNotInitialized,
			topic:   &topic,
			payload: payload,
		},
		{
			desc:    "publish without topic",
			client:  &sessionClient,
			err:     mqtt.ErrMissingTopic,
			topic:   nil,
			payload: payload,
		},
		{
			desc:    "publish successfully",
			client:  &sessionClient,
			err:     nil,
			topic:   &topic,
			payload: payload,
		},
		{
			desc:    "publish to own thing messages topic",
			client:  &sessionClient,
			err:     nil,
			topic:   new("things/" + thingID + "/messages"),
			payload: payload,
		},
		{
			desc:    "publish to recipient thing messages topic in same group",
			client:  &sessionClient,
			err:     nil,
			topic:   new("things/" + recipientID + "/messages"),
			payload: payload,
		},
		{
			desc:    "publish to recipient thing commands topic in same group",
			client:  &sessionClient,
			err:     nil,
			topic:   new("things/" + recipientID + "/commands"),
			payload: payload,
		},
		{
			desc:    "publish to thing in different group",
			client:  &sessionClient,
			err:     mqtt.ErrUnauthorizedPublishTopic,
			topic:   new("things/" + otherThingID + "/commands"),
			payload: payload,
		},
		{
			desc:    "publish to own group commands topic",
			client:  &sessionClient,
			err:     nil,
			topic:   new("groups/" + groupID + "/commands"),
			payload: payload,
		},
		{
			desc:    "publish to different group commands topic",
			client:  &sessionClient,
			err:     mqtt.ErrUnauthorizedPublishTopic,
			topic:   new("groups/" + otherGroupID + "/commands"),
			payload: payload,
		},
		{
			desc:    "publish own OTA status",
			client:  &sessionClient,
			err:     nil,
			topic:   new("things/" + thingID + "/ota/status"),
			payload: payload,
		},
		{
			desc:    "publish OTA status of another thing",
			client:  &sessionClient,
			err:     mqtt.ErrUnauthorizedPublishTopic,
			topic:   new("things/" + recipientID + "/ota/status"),
			payload: payload,
		},
		{
			desc:    "publish OTA update",
			client:  &sessionClient,
			err:     mqtt.ErrUnauthorizedPublishTopic,
			topic:   new("things/" + thingID + "/ota/update"),
			payload: payload,
		},
		{
			desc:    "publish to OTA topic without subtopic",
			client:  &sessionClient,
			err:     mqtt.ErrUnauthorizedPublishTopic,
			topic:   new("things/" + thingID + "/ota"),
			payload: payload,
		},
		{
			// Sensors are in the group but have no command capability.
			desc: "sensor publishes to own group commands topic",
			client: &session.Client{
				ID:       recipientID,
				Username: things.KeyTypeInternal,
				Password: []byte(recipientID),
			},
			err:     mqtt.ErrUnauthorizedPublishTopic,
			topic:   new("groups/" + groupID + "/commands"),
			payload: payload,
		},
		{
			desc:    "publish to thing commands topic with empty ID",
			client:  &sessionClient,
			err:     mqtt.ErrUnauthorizedPublishTopic,
			topic:   new("things//commands/x"),
			payload: payload,
		},
		{
			desc:    "publish to group commands topic with empty ID",
			client:  &sessionClient,
			err:     mqtt.ErrUnauthorizedPublishTopic,
			topic:   new("groups//commands"),
			payload: payload,
		},
		{
			desc:    "publish to thing messages topic with empty ID",
			client:  &sessionClient,
			err:     mqtt.ErrUnauthorizedPublishTopic,
			topic:   new("things//messages"),
			payload: payload,
		},
		{
			desc:    "publish OTA status with empty ID",
			client:  &sessionClient,
			err:     mqtt.ErrUnauthorizedPublishTopic,
			topic:   new("things//ota/status"),
			payload: payload,
		},
		{
			desc:    "publish to plain topic with empty ID",
			client:  &sessionClient,
			err:     nil,
			topic:   new("things//room/temp"),
			payload: payload,
		},
	}

	for _, tc := range cases {
		err := handler.AuthPublish(tc.client, tc.topic, &tc.payload)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err))
	}
}

func TestAuthSubscribe(t *testing.T) {
	handler := newHandler()

	unauthorizedThingTopic := []string{"things/other-id/commands/led/room"}
	unauthorizedGroupTopic := []string{"groups/other-group/commands/fw/update"}
	thingWildcardTopic := []string{"things/+/messages"}
	multiLevelWildcardTopic := []string{"things/#"}
	otaUpdateTopic := []string{"things/" + thingID + "/ota/update"}
	unauthorizedOTAUpdateTopic := []string{"things/" + otherThingID + "/ota/update"}
	ownSuffixWildcardTopic := []string{"things/" + thingID + "/#"}
	thingSuffixMultiLevelWildcardTopic := []string{"things/" + otherThingID + "/#"}
	thingSuffixSingleLevelWildcardTopic := []string{"things/" + otherThingID + "/+"}
	thingSuffixWildcardSubtopic := []string{"things/" + otherThingID + "/+/led"}
	groupSuffixWildcardTopic := []string{"groups/other-group/#"}
	rootMultiLevelWildcardTopic := []string{"#"}
	rootSingleLevelWildcardTopic := []string{"+/" + otherThingID + "/commands"}
	rootWildcardsTopic := []string{"+/+/#"}
	sharedOwnTopic := []string{"$share/group/things/" + thingID + "/commands"}
	sharedRootWildcardTopic := []string{"$share/group/#"}
	sharedUnauthorizedThingTopic := []string{"$share/group/things/" + otherThingID + "/commands"}
	sharedGroupWildcardTopic := []string{"$share/group/groups/other-group/#"}
	emptyIDThingTopic := []string{"things//commands"}
	emptyIDGroupTopic := []string{"groups//commands"}
	emptyIDPlainTopic := []string{"things//room/temp"}
	sysWildcardTopic := []string{"$SYS/#"}
	sysTopic := []string{"$SYS/broker/version"}
	sharedSysWildcardTopic := []string{"$share/group/$SYS/#"}

	cases := []struct {
		desc   string
		client *session.Client
		err    error
		topic  *[]string
	}{
		{
			desc:   "subscribe without active session",
			client: nil,
			err:    mqtt.ErrClientNotInitialized,
			topic:  &topics,
		},
		{
			desc:   "subscribe without topics",
			client: &sessionClient,
			err:    mqtt.ErrMissingTopic,
			topic:  nil,
		},
		{
			desc:   "subscribe with active session and valid topics",
			client: &sessionClient,
			err:    nil,
			topic:  &topics,
		},
		{
			desc:   "subscribe to another thing's commands topic",
			client: &sessionClient,
			err:    mqtt.ErrUnauthorizedSubscriptionTopic,
			topic:  &unauthorizedThingTopic,
		},
		{
			desc:   "subscribe to another group's commands topic",
			client: &sessionClient,
			err:    mqtt.ErrUnauthorizedSubscriptionTopic,
			topic:  &unauthorizedGroupTopic,
		},
		{
			desc:   "subscribe to thing messages with single-level wildcard",
			client: &sessionClient,
			err:    mqtt.ErrUnauthorizedSubscriptionTopic,
			topic:  &thingWildcardTopic,
		},
		{
			desc:   "subscribe to things with multi-level wildcard",
			client: &sessionClient,
			err:    mqtt.ErrUnauthorizedSubscriptionTopic,
			topic:  &multiLevelWildcardTopic,
		},
		{
			desc:   "subscribe to own OTA updates",
			client: &sessionClient,
			err:    nil,
			topic:  &otaUpdateTopic,
		},
		{
			desc:   "subscribe to another thing's OTA updates",
			client: &sessionClient,
			err:    mqtt.ErrUnauthorizedSubscriptionTopic,
			topic:  &unauthorizedOTAUpdateTopic,
		},
		{
			desc:   "subscribe to own topics with suffix wildcard",
			client: &sessionClient,
			err:    nil,
			topic:  &ownSuffixWildcardTopic,
		},
		{
			desc:   "subscribe to another thing's topics with multi-level suffix wildcard",
			client: &sessionClient,
			err:    mqtt.ErrUnauthorizedSubscriptionTopic,
			topic:  &thingSuffixMultiLevelWildcardTopic,
		},
		{
			desc:   "subscribe to another thing's topics with single-level suffix wildcard",
			client: &sessionClient,
			err:    mqtt.ErrUnauthorizedSubscriptionTopic,
			topic:  &thingSuffixSingleLevelWildcardTopic,
		},
		{
			desc:   "subscribe to another thing's subtopic with suffix wildcard",
			client: &sessionClient,
			err:    mqtt.ErrUnauthorizedSubscriptionTopic,
			topic:  &thingSuffixWildcardSubtopic,
		},
		{
			desc:   "subscribe to another group's topics with suffix wildcard",
			client: &sessionClient,
			err:    mqtt.ErrUnauthorizedSubscriptionTopic,
			topic:  &groupSuffixWildcardTopic,
		},
		{
			desc:   "subscribe to all topics with multi-level wildcard",
			client: &sessionClient,
			err:    mqtt.ErrUnauthorizedSubscriptionTopic,
			topic:  &rootMultiLevelWildcardTopic,
		},
		{
			desc:   "subscribe to another thing's commands with first-level wildcard",
			client: &sessionClient,
			err:    mqtt.ErrUnauthorizedSubscriptionTopic,
			topic:  &rootSingleLevelWildcardTopic,
		},
		{
			desc:   "subscribe to all topics with first-level wildcards",
			client: &sessionClient,
			err:    mqtt.ErrUnauthorizedSubscriptionTopic,
			topic:  &rootWildcardsTopic,
		},
		{
			desc:   "subscribe to own commands with shared subscription",
			client: &sessionClient,
			err:    nil,
			topic:  &sharedOwnTopic,
		},
		{
			desc:   "subscribe to all topics with shared subscription",
			client: &sessionClient,
			err:    mqtt.ErrUnauthorizedSubscriptionTopic,
			topic:  &sharedRootWildcardTopic,
		},
		{
			desc:   "subscribe to another thing's commands with shared subscription",
			client: &sessionClient,
			err:    mqtt.ErrUnauthorizedSubscriptionTopic,
			topic:  &sharedUnauthorizedThingTopic,
		},
		{
			desc:   "subscribe to another group's topics with shared subscription",
			client: &sessionClient,
			err:    mqtt.ErrUnauthorizedSubscriptionTopic,
			topic:  &sharedGroupWildcardTopic,
		},
		{
			desc:   "subscribe to thing commands topic with empty ID",
			client: &sessionClient,
			err:    mqtt.ErrUnauthorizedSubscriptionTopic,
			topic:  &emptyIDThingTopic,
		},
		{
			desc:   "subscribe to group commands topic with empty ID",
			client: &sessionClient,
			err:    mqtt.ErrUnauthorizedSubscriptionTopic,
			topic:  &emptyIDGroupTopic,
		},
		{
			desc:   "subscribe to plain topic with empty ID",
			client: &sessionClient,
			err:    nil,
			topic:  &emptyIDPlainTopic,
		},
		{
			desc:   "subscribe to all broker system topics",
			client: &sessionClient,
			err:    mqtt.ErrUnauthorizedSubscriptionTopic,
			topic:  &sysWildcardTopic,
		},
		{
			desc:   "subscribe to broker system topic",
			client: &sessionClient,
			err:    mqtt.ErrUnauthorizedSubscriptionTopic,
			topic:  &sysTopic,
		},
		{
			desc:   "subscribe to broker system topics with shared subscription",
			client: &sessionClient,
			err:    mqtt.ErrUnauthorizedSubscriptionTopic,
			topic:  &sharedSysWildcardTopic,
		},
	}

	for _, tc := range cases {
		err := handler.AuthSubscribe(tc.client, tc.topic)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err))
	}
}

func TestConnect(t *testing.T) {
	handler := newHandler()
	logBuffer.Reset()

	cases := []struct {
		desc   string
		client *session.Client
		logMsg string
	}{
		{
			desc:   "connect without active session",
			client: nil,
			logMsg: errors.Wrap(mqtt.ErrFailedConnect, mqtt.ErrClientNotInitialized).Error(),
		},
		{
			desc:   "connect with active session",
			client: &sessionClient,
			logMsg: fmt.Sprintf("client_id %s connected", clientID),
		},
	}

	for _, tc := range cases {
		handler.Connect(tc.client)
		assert.Contains(t, logBuffer.String(), tc.logMsg)
	}
}

func TestPublish(t *testing.T) {
	logBuffer.Reset()

	malformedSubtopics := topic + "/" + subtopic + "%"
	wrongCharSubtopics := topic + "/" + subtopic + ">"
	validSubtopic := topic + "/" + subtopic

	cases := []struct {
		desc            string
		client          *session.Client
		topic           string
		payload         []byte
		logMsg          string
		publishSubject  string
		commandSubject  string
		dispatchedCount int
	}{
		{
			desc:    "publish without active session",
			client:  nil,
			topic:   topic,
			payload: payload,
			logMsg:  mqtt.ErrClientNotInitialized.Error(),
		},
		{
			desc:    "publish with malformed subtopic",
			client:  &sessionClient,
			topic:   malformedSubtopics,
			payload: payload,
			logMsg:  logFailedPublish,
		},
		{
			desc:    "publish with subtopic containing wrong character",
			client:  &sessionClient,
			topic:   wrongCharSubtopics,
			payload: payload,
			logMsg:  logFailedPublish,
		},
		{
			desc:            "publish with subtopic",
			client:          &sessionClient,
			topic:           validSubtopic,
			payload:         payload,
			logMsg:          subtopic,
			dispatchedCount: 1,
		},
		{
			desc:            "publish without subtopic",
			client:          &sessionClient,
			topic:           topic,
			payload:         payload,
			logMsg:          "",
			dispatchedCount: 1,
		},
		{
			desc:            "publish to thing messages topic",
			client:          &sessionClient,
			topic:           "things/" + thingID + "/messages",
			payload:         payload,
			dispatchedCount: 1,
		},
		{
			desc:           "publish to thing commands topic",
			client:         &sessionClient,
			topic:          "things/" + recipientID + "/commands",
			payload:        payload,
			commandSubject: nats.GetThingCommandsSubject(recipientID, ""),
		},
		{
			desc:           "publish OTA status",
			client:         &sessionClient,
			topic:          "things/" + thingID + "/ota/status",
			payload:        payload,
			publishSubject: nats.GetOTASubject(thingID, nats.OTAStatusSubtopic),
		},
		{
			desc:    "publish to thing messages topic with empty ID",
			client:  &sessionClient,
			topic:   "things//messages",
			payload: payload,
			logMsg:  logFailedPublish,
		},
	}

	for _, tc := range cases {
		publisher := &recordingPublisher{}
		handler := newHandlerWithPublisher(publisher)

		handler.Publish(tc.client, &tc.topic, &tc.payload)

		assert.Contains(t, logBuffer.String(), tc.logMsg, fmt.Sprintf("%s: log message mismatch", tc.desc))
		assert.Equal(t, tc.publishSubject, publisher.publishSubject, fmt.Sprintf("%s: publish subject mismatch", tc.desc))
		assert.Equal(t, tc.commandSubject, publisher.commandSubject, fmt.Sprintf("%s: command subject mismatch", tc.desc))
		assert.Equal(t, tc.dispatchedCount, publisher.dispatchedCount, fmt.Sprintf("%s: dispatched count mismatch", tc.desc))
	}
}

func TestPublishWebRTC(t *testing.T) {
	sdpPayload := []byte(`{"session_id":"","sdp":"v=0"}`)

	cases := []struct {
		desc     string
		topic    string
		subject  string
		command  string
		dispatch bool
	}{
		{desc: "publish webrtc offer to default topic", topic: "webrtc/offer", subject: "webrtc." + thingID + ".offer"},
		{desc: "publish webrtc offer to own messages topic", topic: "things/" + thingID + "/messages/webrtc/offer", subject: "webrtc." + thingID + ".offer"},
		{desc: "publish webrtc config to default topic", topic: "webrtc/config", subject: "webrtc." + thingID + ".config"},
		{desc: "publish command with webrtc subtopic is still a command", topic: "things/" + recipientID + "/commands/webrtc/answer", command: "things." + recipientID + ".commands.webrtc.answer"},
		{desc: "publish subtopic merely starting with webrtc", topic: "webrtcam/offer", dispatch: true},
	}

	for _, tc := range cases {
		pub := pkgmocks.NewRecordingPublisher()
		handler := newHandlerWithPublisher(pub)
		logBuffer.Reset()

		handler.Publish(&sessionClient, &tc.topic, &sdpPayload)

		switch {
		case tc.subject != "":
			published := pub.Published()
			if assert.Len(t, published, 1, tc.desc) {
				assert.Equal(t, tc.subject, published[0].Subject, tc.desc)
				assert.Equal(t, thingID, published[0].Message.ThingId, tc.desc)
				assert.NotZero(t, published[0].Message.Created, tc.desc)
				assert.Equal(t, sdpPayload, published[0].Message.Records[0].Payload, tc.desc)
			}
			assert.Empty(t, pub.Dispatched(), tc.desc)
			assert.Empty(t, pub.Commands(), tc.desc)
		case tc.command != "":
			commands := pub.Commands()
			if assert.Len(t, commands, 1, tc.desc) {
				assert.Equal(t, tc.command, commands[0].Subject, tc.desc)
			}
			assert.Empty(t, pub.Published(), tc.desc)
			assert.Empty(t, pub.Dispatched(), tc.desc)
		case tc.dispatch:
			assert.Len(t, pub.Dispatched(), 1, tc.desc)
			assert.Empty(t, pub.Published(), tc.desc)
		}
	}
}

func TestSubscribe(t *testing.T) {
	handler := newHandler()
	logBuffer.Reset()

	cases := []struct {
		desc   string
		client *session.Client
		topic  []string
		logMsg string
	}{
		{
			desc:   "subscribe without active session",
			client: nil,
			topic:  topics,
			logMsg: errors.Wrap(mqtt.ErrFailedSubscribe, mqtt.ErrClientNotInitialized).Error(),
		},
		{
			desc:   "subscribe with valid session and topics",
			client: &sessionClient,
			topic:  topics,
			logMsg: fmt.Sprintf("client_id %s subscribed to topics %s", clientID, topics[0]),
		},
	}

	for _, tc := range cases {
		handler.Subscribe(tc.client, &tc.topic)
		assert.Contains(t, logBuffer.String(), tc.logMsg)
	}
}

func TestUnsubscribe(t *testing.T) {
	handler := newHandler()
	handler.Subscribe(&sessionClient, &topics)
	logBuffer.Reset()

	cases := []struct {
		desc   string
		client *session.Client
		topic  []string
		logMsg string
	}{
		{
			desc:   "unsubscribe without active session",
			client: nil,
			topic:  topics,
			logMsg: errors.Wrap(mqtt.ErrFailedUnsubscribe, mqtt.ErrClientNotInitialized).Error(),
		},
		{
			desc:   "unsubscribe with valid session and topics",
			client: &sessionClient,
			topic:  topics,
			logMsg: fmt.Sprintf("client_id %s unsubscribed from topics %s", clientID, topics[0]),
		},
	}

	for _, tc := range cases {
		handler.Unsubscribe(tc.client, &tc.topic)
		assert.Contains(t, logBuffer.String(), tc.logMsg)
	}
}

func TestDisconnect(t *testing.T) {
	handler := newHandler()
	logBuffer.Reset()

	cases := []struct {
		desc   string
		client *session.Client
		topic  []string
		logMsg string
	}{
		{
			desc:   "disconnect without active session",
			client: nil,
			topic:  topics,
			logMsg: errors.Wrap(mqtt.ErrFailedDisconnect, mqtt.ErrClientNotInitialized).Error(),
		},
		{
			desc:   "disconnect with valid session",
			client: &sessionClient,
			topic:  topics,
			logMsg: fmt.Sprintf("client_id %s disconnected", clientID),
		},
	}

	for _, tc := range cases {
		handler.Disconnect(tc.client)
		assert.Contains(t, logBuffer.String(), tc.logMsg)
	}
}

func TestDisconnectPublishesWill(t *testing.T) {
	handler := newHandler()

	willTopic := "things/" + thingID + "/messages"
	willClient := func(cleanDisconnect bool) *session.Client {
		return &session.Client{
			ID:              clientID,
			Username:        things.KeyTypeInternal,
			Password:        []byte(password),
			WillFlag:        true,
			WillTopic:       willTopic,
			WillMessage:     payload,
			CleanDisconnect: cleanDisconnect,
		}
	}

	cases := []struct {
		desc          string
		client        *session.Client
		publishesWill bool
	}{
		{
			desc:          "unexpected disconnect publishes the will",
			client:        willClient(false),
			publishesWill: true,
		},
		{
			desc:          "clean disconnect does not publish the will",
			client:        willClient(true),
			publishesWill: false,
		},
		{
			desc:          "disconnect without a will publishes nothing",
			client:        &sessionClient,
			publishesWill: false,
		},
	}

	for _, tc := range cases {
		logBuffer.Reset()
		handler.Disconnect(tc.client)

		logMsg := fmt.Sprintf("client_id %s published will message to topic %s", clientID, willTopic)
		if tc.publishesWill {
			assert.Contains(t, logBuffer.String(), logMsg, tc.desc)
			continue
		}
		assert.NotContains(t, logBuffer.String(), "published will message", tc.desc)
	}
}

func newHandler() session.Handler {
	return newHandlerWithPublisher(pkgmocks.NewPublisher())
}

func newHandlerWithPublisher(publisher mqtt.Publisher) session.Handler {
	logger, err := logger.New(&logBuffer, "debug")
	if err != nil {
		log.Fatalf("failed to create logger: %s", err)
	}

	thingsClient := pkgmocks.NewThingsService(
		nil,
		map[string]things.Thing{
			password:     {ID: thingID, GroupID: groupID, Type: things.ThingTypeController},
			thingID:      {ID: thingID, GroupID: groupID, Type: things.ThingTypeController},
			recipientID:  {ID: recipientID, GroupID: groupID, Type: things.ThingTypeSensor},
			otherThingID: {ID: otherThingID, GroupID: otherGroupID, Type: things.ThingTypeSensor},
		},
		map[string]things.Group{
			password: {ID: groupID},
		},
	)

	return mqtt.NewHandler(publisher, thingsClient, newService(), mocks.NewCache(), logger)
}

type recordingPublisher struct {
	publishSubject  string
	commandSubject  string
	dispatchedCount int
}

func (rp *recordingPublisher) Publish(subject string, _ protomfx.Message) error {
	rp.publishSubject = subject
	return nil
}

func (rp *recordingPublisher) Close() error {
	return nil
}

func (rp *recordingPublisher) PublishCommand(subject string, _ protomfx.Command) error {
	rp.commandSubject = subject
	return nil
}

func (rp *recordingPublisher) Dispatch(_ protomfx.Message, _ *domain.ProfileConfig) error {
	rp.dispatchedCount++
	return nil
}
