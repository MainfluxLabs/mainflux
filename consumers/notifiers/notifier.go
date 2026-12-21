// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package notifiers

import (
	"context"
	"errors"

	"github.com/MainfluxLabs/mainflux/pkg/domain"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
)

var (
	// ErrNotify wraps sending notification errors,
	ErrNotify = errors.New("failed to send notification")

	// ErrMissingSource indicates a notification that carries neither a message nor an alarm.
	ErrMissingSource = errors.New("notification has no source")
)

type Notifier struct {
	ID       string
	GroupID  string
	Name     string
	Contacts []string
	Metadata map[string]any
}

// NotifierOrderFields maps API-facing order keys to SQL column expressions for the notifiers table.
var NotifierOrderFields = map[string]string{
	"id":   "id",
	"name": "LOWER(name)",
}

type NotifiersPage struct {
	Total     uint64
	Notifiers []Notifier
}

// Sender represents an API for sending notification.
type Sender interface {
	// Send method is used to send a notification to the provided list of receivers.
	Send(to []string, notification protomfx.Notification, group domain.Group) error

	// ValidateContacts method is used to validate contacts
	// to which notifications will be sent.
	ValidateContacts(contacts []string) error
}

// NotifierRepository specifies a notifier persistence API.
type NotifierRepository interface {
	// Save persists multiple notifiers. Notifiers are saved using a transaction.
	// If one notifier fails then none will be saved.
	// Successful operation is indicated by non-nil error response.
	Save(ctx context.Context, nfs ...Notifier) ([]Notifier, error)

	// RetrieveByGroup retrieves notifiers related to a certain group,
	// identified by a given ID.
	RetrieveByGroup(ctx context.Context, groupID string, pm PageMetadata) (NotifiersPage, error)

	// RetrieveByID retrieves the notifier having the provided ID.
	RetrieveByID(ctx context.Context, id string) (Notifier, error)

	// Update performs an update to the existing notifier.
	// A non-nil error is returned to indicate operation failure.
	Update(ctx context.Context, n Notifier) error

	// Remove removes notifiers having the provided IDs and returns the removed ones.
	Remove(ctx context.Context, ids ...string) ([]Notifier, error)

	// RemoveByGroup removes notifiers related to a certain group,
	// identified by a given group ID.
	RemoveByGroup(ctx context.Context, groupID string) error
}
