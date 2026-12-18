// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package commands

import "context"

const (
	// RecipientThing marks a command sent to a single thing.
	RecipientThing = "thing"
	// RecipientGroup marks a command sent to all things of a group.
	RecipientGroup = "group"
)

const (
	// SenderUser marks a command sent by a user with their token.
	SenderUser = "user"
	// SenderThing marks a command sent by a thing with its thing key.
	SenderThing = "thing"
	// SenderSystem marks a command sent by a platform service, such as certs or shadows.
	SenderSystem = "system"
)

// StatusSent means the command was published to its recipient.
const StatusSent = "sent"

// Command is a record of a command published to a thing or a group.
type Command struct {
	ID            string
	RecipientType string
	RecipientID   string
	SenderType    string
	SenderID      string
	Subtopic      string
	Protocol      string
	Payload       []byte
	Created       int64 // Unix timestamp in nanoseconds
	Status        string
}

// PageMetadata contains page metadata and filters that help navigation.
type PageMetadata struct {
	Offset     uint64 `json:"offset,omitempty"`
	Limit      uint64 `json:"limit,omitempty"`
	Dir        string `json:"dir,omitempty"`
	Protocol   string `json:"protocol,omitempty"`
	Subtopic   string `json:"subtopic,omitempty"`
	SenderType string `json:"sender_type,omitempty"`
	SenderID   string `json:"sender_id,omitempty"`
	From       int64  `json:"from,omitempty"`
	To         int64  `json:"to,omitempty"`
}

// CommandsPage contains a page of commands.
type CommandsPage struct {
	Total    uint64
	Commands []Command
}

// CommandRepository specifies the persistence API for commands.
type CommandRepository interface {
	// Save persists the command.
	Save(ctx context.Context, cmd Command) error

	// RetrieveByRecipient retrieves a page of commands sent to the given thing or group, newest first
	// unless the page metadata asks for ascending order.
	RetrieveByRecipient(ctx context.Context, recipientType, recipientID string, pm PageMetadata) (CommandsPage, error)

	// Remove removes the commands sent to the given thing or group that match the page metadata filters.
	Remove(ctx context.Context, recipientType, recipientID string, pm PageMetadata) error

	// RemoveByGroup removes the commands sent to the given group and the commands sent to the given things.
	RemoveByGroup(ctx context.Context, groupID string, thingIDs []string) error
}
