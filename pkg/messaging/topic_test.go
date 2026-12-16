// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package messaging_test

import (
	"fmt"
	"testing"

	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/pkg/messaging"
	"github.com/stretchr/testify/assert"
)

func TestParseTopic(t *testing.T) {
	const id = "a1b2"

	cases := []struct {
		desc  string
		topic string
		res   messaging.Topic
		err   error
	}{
		{
			desc:  "parse thing messages topic",
			topic: "things/" + id + "/messages",
			res:   messaging.Topic{Type: messaging.ThingMessagesTopic, ID: id},
		},
		{
			desc:  "parse thing messages topic with subtopic",
			topic: "things/" + id + "/messages/room/temp",
			res:   messaging.Topic{Type: messaging.ThingMessagesTopic, ID: id, Subtopic: "room.temp"},
		},
		{
			desc:  "parse thing commands topic with subtopic",
			topic: "things/" + id + "/commands/reboot",
			res:   messaging.Topic{Type: messaging.ThingCommandsTopic, ID: id, Subtopic: "reboot"},
		},
		{
			desc:  "parse group commands topic",
			topic: "groups/" + id + "/commands",
			res:   messaging.Topic{Type: messaging.GroupCommandsTopic, ID: id},
		},
		{
			desc:  "parse thing OTA topic",
			topic: "things/" + id + "/ota/status",
			res:   messaging.Topic{Type: messaging.ThingOTATopic, ID: id, Subtopic: "status"},
		},
		{
			desc:  "parse plain topic",
			topic: "home/room/temperature",
			res:   messaging.Topic{Type: messaging.DefaultTopic, Subtopic: "home.room.temperature"},
		},
		{
			desc:  "parse topic with unknown suffix",
			topic: "things/" + id + "/unknown/x",
			res:   messaging.Topic{Type: messaging.DefaultTopic, Subtopic: "things." + id + ".unknown.x"},
		},
		{
			desc:  "parse groups messages topic",
			topic: "groups/" + id + "/messages",
			res:   messaging.Topic{Type: messaging.DefaultTopic, Subtopic: "groups." + id + ".messages"},
		},
		{
			desc:  "parse thing commands topic with empty id",
			topic: "things//commands/x",
			err:   messaging.ErrMalformedTopic,
		},
		{
			desc:  "parse group commands topic with empty id",
			topic: "groups//commands",
			err:   messaging.ErrMalformedTopic,
		},
		{
			desc:  "parse thing messages topic with empty id",
			topic: "things//messages",
			err:   messaging.ErrMalformedTopic,
		},
		{
			desc:  "parse thing OTA topic with empty id",
			topic: "things//ota/status",
			err:   messaging.ErrMalformedTopic,
		},
		{
			desc:  "parse plain topic with empty id",
			topic: "things//room/temp",
			res:   messaging.Topic{Type: messaging.DefaultTopic, Subtopic: "things.room.temp"},
		},
		{
			desc:  "parse topic with too few elements",
			topic: "things/" + id,
			res:   messaging.Topic{Type: messaging.DefaultTopic, Subtopic: "things." + id},
		},
		{
			desc:  "parse empty topic",
			topic: "",
			res:   messaging.Topic{Type: messaging.DefaultTopic},
		},
		{
			desc:  "parse URL-encoded subtopic",
			topic: "things/" + id + "/messages/room%2Ftemp",
			res:   messaging.Topic{Type: messaging.ThingMessagesTopic, ID: id, Subtopic: "room.temp"},
		},
		{
			desc:  "parse subtopic with wildcard",
			topic: "things/" + id + "/commands/a*b",
			err:   messaging.ErrMalformedSubtopic,
		},
		{
			desc:  "parse plain topic with wildcard",
			topic: "home/a>b",
			err:   messaging.ErrMalformedSubtopic,
		},
		{
			desc:  "parse malformed URL encoding",
			topic: "things/" + id + "/messages/%zz",
			err:   messaging.ErrMalformedSubtopic,
		},
	}

	for _, tc := range cases {
		res, err := messaging.ParseTopic(tc.topic)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, res, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, res))
	}
}
