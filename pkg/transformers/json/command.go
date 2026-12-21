// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package json

import (
	"encoding/json"
)

// Command represents a JSON command.
type Command struct {
	Created     int64           `json:"created,omitempty" db:"created" bson:"created"`
	Subtopic    string          `json:"subtopic,omitempty" db:"subtopic" bson:"subtopic,omitempty"`
	ThingID     string          `json:"thing_id,omitempty" db:"thing_id" bson:"thing_id"`
	RecipientID string          `json:"recipient_id,omitempty" db:"recipient_id" bson:"recipient_id,omitempty"`
	Protocol    string          `json:"protocol,omitempty" db:"protocol" bson:"protocol"`
	Payload     json.RawMessage `json:"payload,omitempty" db:"payload" bson:"payload,omitempty"`
}
