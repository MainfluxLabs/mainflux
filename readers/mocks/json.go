// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package mocks

import (
	"context"
	"slices"
	"sync"

	mfreaders "github.com/MainfluxLabs/mainflux/pkg/readers"
	mfjson "github.com/MainfluxLabs/mainflux/pkg/transformers/json"
	"github.com/MainfluxLabs/mainflux/readers"
)

var _ readers.JSONMessageRepository = (*jsonRepositoryMock)(nil)

type jsonRepositoryMock struct {
	mu       sync.Mutex
	messages map[string][]readers.Message
}

func NewJSONRepository(profileID string, messages []readers.Message) readers.JSONMessageRepository {
	repo := map[string][]readers.Message{
		profileID: messages,
	}

	return &jsonRepositoryMock{
		mu:       sync.Mutex{},
		messages: repo,
	}
}

func (repo *jsonRepositoryMock) Retrieve(ctx context.Context, rpm readers.JSONPageMetadata) (readers.JSONMessagesPage, error) {
	return repo.readAll(rpm)
}

func (repo *jsonRepositoryMock) Backup(ctx context.Context, rpm readers.JSONPageMetadata) (readers.JSONMessagesPage, error) {
	return repo.readAll(rpm)
}

func (repo *jsonRepositoryMock) Remove(ctx context.Context, rpm readers.JSONPageMetadata) error {
	repo.mu.Lock()
	defer repo.mu.Unlock()

	for profileID, messages := range repo.messages {
		var remainingMessages []readers.Message
		for _, m := range messages {
			if !repo.messageMatchesFilter(m, rpm) {
				remainingMessages = append(remainingMessages, m)
			}
		}
		repo.messages[profileID] = remainingMessages
	}
	return nil
}

func (repo *jsonRepositoryMock) RemoveByThing(ctx context.Context, thingID string) error {
	repo.mu.Lock()
	defer repo.mu.Unlock()

	for profileID, messages := range repo.messages {
		var remaining []readers.Message
		for _, m := range messages {
			if messageThingID(m) == thingID {
				continue
			}
			remaining = append(remaining, m)
		}
		repo.messages[profileID] = remaining
	}

	return nil
}

// Calendar intervals put every message into the bucket that starts at the beginning of the range.
func (repo *jsonRepositoryMock) RetrieveCounts(_ context.Context, thingIDs []string, q readers.MessageStatsQuery) ([]readers.MessageCount, error) {
	repo.mu.Lock()
	defer repo.mu.Unlock()

	widthNs, isFixed := mfreaders.FixedIntervalNs(q.AggValue, q.AggInterval)
	var offsetNs int64
	if q.AggInterval == mfreaders.WeekInterval {
		offsetNs = mfreaders.WeekOffsetNs
	}

	countsByKey := make(map[readers.MessageCount]uint64)
	for _, messages := range repo.messages {
		for _, m := range messages {
			msg, ok := m.(mfjson.Message)
			if !ok {
				continue
			}

			isOtherThing := !slices.Contains(thingIDs, msg.ThingID)
			isOutsideRange := msg.Created < q.From || msg.Created >= q.To
			if isOtherThing || isOutsideRange {
				continue
			}

			bucket := q.From
			if isFixed {
				bucket = msg.Created - (msg.Created-offsetNs)%int64(widthNs)
			}

			key := readers.MessageCount{
				Time:     bucket,
				Protocol: msg.Protocol,
				ThingID:  msg.ThingID,
			}
			countsByKey[key]++
		}
	}

	counts := make([]readers.MessageCount, 0, len(countsByKey))
	for key, total := range countsByKey {
		key.Count = total
		counts = append(counts, key)
	}

	return counts, nil
}

func messageThingID(m readers.Message) string {
	switch msg := m.(type) {
	case mfjson.Message:
		return msg.ThingID
	case map[string]any:
		if thingID, ok := msg["thing_id"].(string); ok {
			return thingID
		}
	}
	return ""
}

func (repo *jsonRepositoryMock) Restore(ctx context.Context, messages ...readers.Message) error {
	repo.mu.Lock()
	defer repo.mu.Unlock()
	repo.messages[""] = append(repo.messages[""], messages...)
	return nil
}

func (repo *jsonRepositoryMock) readAll(rpm readers.JSONPageMetadata) (readers.JSONMessagesPage, error) {
	repo.mu.Lock()
	defer repo.mu.Unlock()

	var filteredMessages []readers.Message

	for _, profileMessages := range repo.messages {
		for _, m := range profileMessages {
			if repo.messageMatchesFilter(m, rpm) {
				switch msg := m.(type) {
				case mfjson.Message:
					msgMap := map[string]any{
						"created":  msg.Created,
						"subtopic": msg.Subtopic,
						"thing_id": msg.ThingID,
						"protocol": msg.Protocol,
						"payload":  msg.Payload,
					}
					if msg.Lat != nil && msg.Lon != nil {
						msgMap["lat"] = *msg.Lat
						msgMap["lon"] = *msg.Lon
					}
					filteredMessages = append(filteredMessages, msgMap)
				case map[string]any:
					filteredMessages = append(filteredMessages, msg)
				default:
					continue
				}
			}
		}
	}

	total := uint64(len(filteredMessages))

	if rpm.Offset >= total {
		return readers.JSONMessagesPage{
			JSONPageMetadata: rpm,
			MessagesPage: readers.MessagesPage{
				Total:    total,
				Messages: []readers.Message{},
			},
		}, nil
	}

	end := rpm.Offset + rpm.Limit
	if end > total || rpm.Limit == noLimit {
		end = total
	}

	return readers.JSONMessagesPage{
		JSONPageMetadata: rpm,
		MessagesPage: readers.MessagesPage{
			Total:    total,
			Messages: filteredMessages[rpm.Offset:end],
		},
	}, nil
}

func (repo *jsonRepositoryMock) messageMatchesFilter(msg readers.Message, rpm readers.JSONPageMetadata) bool {
	switch m := msg.(type) {
	case mfjson.Message:
		return repo.checkJSONMessageFilter(m, rpm)
	case map[string]any:
		return repo.checkJSONMapFilter(m, rpm)
	default:
		return false
	}
}

func (repo *jsonRepositoryMock) checkJSONMessageFilter(jsonMsg mfjson.Message, rpm readers.JSONPageMetadata) bool {
	if rpm.Subtopic != "" && rpm.Subtopic != jsonMsg.Subtopic {
		return false
	}
	if rpm.ThingID != "" && rpm.ThingID != jsonMsg.ThingID {
		return false
	}
	if rpm.Protocol != "" && rpm.Protocol != jsonMsg.Protocol {
		return false
	}
	if rpm.From != 0 && jsonMsg.Created < rpm.From {
		return false
	}
	if rpm.To != 0 && jsonMsg.Created >= rpm.To {
		return false
	}
	if !isInArea(jsonMsg.Lat, jsonMsg.Lon, rpm.MessagesPageMetadata) {
		return false
	}
	return true
}

func (repo *jsonRepositoryMock) checkJSONMapFilter(jsonMap map[string]any, rpm readers.JSONPageMetadata) bool {
	if rpm.Subtopic != "" {
		if subtopic, ok := jsonMap["subtopic"].(string); !ok || subtopic != rpm.Subtopic {
			return false
		}
	}
	if rpm.ThingID != "" {
		if thingID, ok := jsonMap["thing_id"].(string); !ok || thingID != rpm.ThingID {
			return false
		}
	}
	if rpm.Protocol != "" {
		if protocol, ok := jsonMap["protocol"].(string); !ok || protocol != rpm.Protocol {
			return false
		}
	}
	if rpm.From != 0 {
		if created, ok := jsonMap["created"].(int64); !ok || created < rpm.From {
			return false
		}
	}
	if rpm.To != 0 {
		if created, ok := jsonMap["created"].(int64); !ok || created >= rpm.To {
			return false
		}
	}

	var lat, lon *float64
	if value, ok := jsonMap["lat"].(float64); ok {
		lat = &value
	}
	if value, ok := jsonMap["lon"].(float64); ok {
		lon = &value
	}
	if !isInArea(lat, lon, rpm.MessagesPageMetadata) {
		return false
	}

	return true
}

// isInArea reports whether a position matches the area, when it is set.
func isInArea(lat, lon *float64, pm readers.MessagesPageMetadata) bool {
	if len(pm.Area) == 0 {
		return true
	}

	if lat == nil || lon == nil {
		return false
	}

	return pm.Area.Contains(*lat, *lon)
}
