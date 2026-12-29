// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package readers

import (
	"context"
	"errors"

	"github.com/MainfluxLabs/mainflux/pkg/domain"
)

const (

	// AggregationMin represents the minimum aggregation key.
	AggregationMin = "min"
	// AggregationMax represents the maximum aggregation key.
	AggregationMax = "max"
	// AggregationAvg represents the average aggregation key.
	AggregationAvg = "avg"
	// AggregationCount represents the count aggregation key.
	AggregationCount = "count"
	// AggregationSum represents the sum aggregation key.
	AggregationSum = "sum"
	// AggregationFirst represents the first-in-bucket aggregation key.
	AggregationFirst = "first"
	// AggregationLast represents the last-in-bucket aggregation key.
	AggregationLast = "last"
)

// Domain type aliases
type (
	Message              = domain.Message
	MessagesPage         = domain.MessagesPage
	JSONMessagesPage     = domain.JSONMessagesPage
	SenMLMessagesPage    = domain.SenMLMessagesPage
	MessagesPageMetadata = domain.MessagesPageMetadata
	JSONPageMetadata     = domain.JSONPageMetadata
	KeyValue             = domain.KeyValue
	SenMLPageMetadata    = domain.SenMLPageMetadata
)

// ErrReadMessages indicates failure occurred while reading messages from database.
var ErrReadMessages = errors.New("failed to read messages from database")

// MessageStatsQuery represents the time range and the bucket size of message stats.
type MessageStatsQuery struct {
	From        int64
	To          int64
	AggInterval string
	AggValue    uint64
}

// MessageCount is the number of messages of one format in one bucket, protocol and thing.
type MessageCount struct {
	Time     int64
	Protocol string
	ThingID  string
	Count    uint64
}

// MessageStat holds the SenML and JSON message counts of one bucket, protocol and thing.
type MessageStat struct {
	Time     int64
	Protocol string
	ThingID  string
	SenML    uint64
	JSON     uint64
}

type JSONMessageRepository interface {
	// Retrieve retrieves the json messages with given filters.
	Retrieve(ctx context.Context, rpm JSONPageMetadata) (JSONMessagesPage, error)

	// Backup backups the json messages with given filters.
	Backup(ctx context.Context, rpm JSONPageMetadata) (JSONMessagesPage, error)

	// Restore restores the json messages.
	Restore(ctx context.Context, messages ...Message) error

	// Remove deletes the json messages within a time range.
	Remove(ctx context.Context, rpm JSONPageMetadata) error

	// RemoveByThing deletes the json messages related to a certain thing, identified by a given thing ID.
	RemoveByThing(ctx context.Context, thingID string) error

	// RetrieveCounts counts the json messages of the given things per bucket, protocol and thing.
	RetrieveCounts(ctx context.Context, thingIDs []string, q MessageStatsQuery) ([]MessageCount, error)
}

type SenMLMessageRepository interface {
	// Retrieve retrieves the senml messages with given filters.
	Retrieve(ctx context.Context, rpm SenMLPageMetadata) (SenMLMessagesPage, error)

	// Backup backups the senml messages with given filters.
	Backup(ctx context.Context, rpm SenMLPageMetadata) (SenMLMessagesPage, error)

	// Restore restores the senml messages.
	Restore(ctx context.Context, messages ...Message) error

	// Remove deletes the senml messages within a time range.
	Remove(ctx context.Context, rpm SenMLPageMetadata) error

	// RemoveByThing deletes the senml messages related to a certain thing, identified by a given thing ID.
	RemoveByThing(ctx context.Context, thingID string) error

	// RetrieveCounts counts the senml messages of the given things per bucket, protocol and thing.
	RetrieveCounts(ctx context.Context, thingIDs []string, q MessageStatsQuery) ([]MessageCount, error)
}
