// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package nats_test

import (
	"fmt"
	"testing"

	"github.com/MainfluxLabs/mainflux/pkg/messaging/nats"
	"github.com/stretchr/testify/assert"
)

func TestParseCommandsSubject(t *testing.T) {
	const groupID = "574106f7-030e-4881-8ab0-151195c29f94"

	cases := []struct {
		desc    string
		subject string
		thingID string
		groupID string
		ok      bool
	}{
		{
			desc:    "parse thing commands subject",
			subject: nats.GetThingCommandsSubject(clientID, ""),
			thingID: clientID,
			ok:      true,
		},
		{
			desc:    "parse thing commands subject with subtopic",
			subject: nats.GetThingCommandsSubject(clientID, "a.b"),
			thingID: clientID,
			ok:      true,
		},
		{
			desc:    "parse group commands subject",
			subject: nats.GetGroupCommandsSubject(groupID, ""),
			groupID: groupID,
			ok:      true,
		},
		{
			desc:    "parse group commands subject with subtopic",
			subject: nats.GetGroupCommandsSubject(groupID, subtopic),
			groupID: groupID,
			ok:      true,
		},
		{
			desc:    "parse messages subject",
			subject: nats.GetMessagesSubject(clientID, ""),
		},
		{
			desc:    "parse OTA subject",
			subject: nats.GetOTASubject(clientID, nats.OTAUpdateSubtopic),
		},
		{
			desc:    "parse subject with unknown prefix",
			subject: "alarms." + clientID + ".commands",
		},
		{
			desc:    "parse subject without ID",
			subject: "things..commands",
		},
		{
			desc:    "parse too short subject",
			subject: "things." + clientID,
		},
	}

	for _, tc := range cases {
		thingID, groupID, ok := nats.ParseCommandsSubject(tc.subject)
		assert.Equal(t, tc.ok, ok, fmt.Sprintf("%s: expected ok %t got %t", tc.desc, tc.ok, ok))
		assert.Equal(t, tc.thingID, thingID, fmt.Sprintf("%s: expected thing id %s got %s", tc.desc, tc.thingID, thingID))
		assert.Equal(t, tc.groupID, groupID, fmt.Sprintf("%s: expected group id %s got %s", tc.desc, tc.groupID, groupID))
	}
}
