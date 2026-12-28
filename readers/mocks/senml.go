// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package mocks

import (
	"context"
	"encoding/json"
	"slices"
	"sync"

	mfreaders "github.com/MainfluxLabs/mainflux/pkg/readers"
	"github.com/MainfluxLabs/mainflux/pkg/transformers/senml"
	"github.com/MainfluxLabs/mainflux/readers"
)

const noLimit = 0

var _ readers.SenMLMessageRepository = (*senmlRepositoryMock)(nil)

type senmlRepositoryMock struct {
	mu       sync.Mutex
	messages map[string][]readers.Message
}

func NewSenMLRepository(profileID string, messages []readers.Message) readers.SenMLMessageRepository {
	repo := map[string][]readers.Message{
		profileID: messages,
	}

	return &senmlRepositoryMock{
		mu:       sync.Mutex{},
		messages: repo,
	}
}

func (repo *senmlRepositoryMock) Retrieve(ctx context.Context, rpm readers.SenMLPageMetadata) (readers.SenMLMessagesPage, error) {
	return repo.readAll(rpm)
}

func (repo *senmlRepositoryMock) Backup(ctx context.Context, rpm readers.SenMLPageMetadata) (readers.SenMLMessagesPage, error) {
	return repo.readAll(rpm)
}

func (repo *senmlRepositoryMock) Restore(ctx context.Context, messages ...readers.Message) error {
	repo.mu.Lock()
	defer repo.mu.Unlock()

	repo.messages[""] = append(repo.messages[""], messages...)
	return nil
}

func (repo *senmlRepositoryMock) RemoveByThing(ctx context.Context, thingID string) error {
	repo.mu.Lock()
	defer repo.mu.Unlock()

	for profileID, messages := range repo.messages {
		var remaining []readers.Message
		for _, m := range messages {
			if senmlMsg, ok := m.(senml.Message); ok && senmlMsg.ThingID == thingID {
				continue
			}
			remaining = append(remaining, m)
		}
		repo.messages[profileID] = remaining
	}

	return nil
}

// Calendar intervals put every message into the bucket that starts at the beginning of the range.
func (repo *senmlRepositoryMock) RetrieveCounts(_ context.Context, thingIDs []string, q readers.MessageStatsQuery) ([]readers.MessageCount, error) {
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
			msg, ok := m.(senml.Message)
			if !ok {
				continue
			}

			isOtherThing := !slices.Contains(thingIDs, msg.ThingID)
			isOutsideRange := msg.Time < q.From || msg.Time >= q.To
			if isOtherThing || isOutsideRange {
				continue
			}

			bucket := q.From
			if isFixed {
				bucket = msg.Time - (msg.Time-offsetNs)%int64(widthNs)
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

func (repo *senmlRepositoryMock) Remove(ctx context.Context, rpm readers.SenMLPageMetadata) error {
	repo.mu.Lock()
	defer repo.mu.Unlock()

	var query map[string]any
	meta, _ := json.Marshal(rpm)
	json.Unmarshal(meta, &query)

	for profileID, messages := range repo.messages {
		var remainingMessages []readers.Message
		for _, m := range messages {
			if !repo.senmlMessageMatchesFilter(m, query, rpm) {
				remainingMessages = append(remainingMessages, m)
			}
		}
		repo.messages[profileID] = remainingMessages
	}
	return nil
}

func (repo *senmlRepositoryMock) readAll(rpm readers.SenMLPageMetadata) (readers.SenMLMessagesPage, error) {
	repo.mu.Lock()
	defer repo.mu.Unlock()

	var query map[string]any
	meta, _ := json.Marshal(rpm)
	json.Unmarshal(meta, &query)

	var msgs []readers.Message
	for _, profileMessages := range repo.messages {
		for _, m := range profileMessages {
			if repo.senmlMessageMatchesFilter(m, query, rpm) {
				msgs = append(msgs, m)
			}
		}
	}

	total := uint64(len(msgs))

	if rpm.Offset >= total {
		return readers.SenMLMessagesPage{
			SenMLPageMetadata: rpm,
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

	return readers.SenMLMessagesPage{
		SenMLPageMetadata: rpm,
		MessagesPage: readers.MessagesPage{
			Total:    total,
			Messages: msgs[rpm.Offset:end],
		},
	}, nil
}

func (repo *senmlRepositoryMock) senmlMessageMatchesFilter(msg readers.Message, query map[string]any, rpm readers.SenMLPageMetadata) bool {
	switch m := msg.(type) {
	case senml.Message:
		return repo.checkSenMLMessageFilter(m, query, rpm)
	default:
		return false
	}
}

func (repo *senmlRepositoryMock) checkSenMLMessageFilter(senmlMsg senml.Message, query map[string]any, rpm readers.SenMLPageMetadata) bool {
	if rpm.Subtopic != "" && rpm.Subtopic != senmlMsg.Subtopic {
		return false
	}
	if rpm.ThingID != "" && rpm.ThingID != senmlMsg.ThingID {
		return false
	}
	if rpm.Protocol != "" && rpm.Protocol != senmlMsg.Protocol {
		return false
	}
	if rpm.Name != "" && rpm.Name != senmlMsg.Name {
		return false
	}
	if rpm.From != 0 && senmlMsg.Time < rpm.From {
		return false
	}
	if rpm.To != 0 && senmlMsg.Time >= rpm.To {
		return false
	}
	if !isInArea(senmlMsg.Lat, senmlMsg.Lon, rpm.MessagesPageMetadata) {
		return false
	}

	if !repo.checkSenMLValueFilters(senmlMsg, query, rpm) {
		return false
	}

	return true
}

func (repo *senmlRepositoryMock) checkSenMLValueFilters(senmlMsg senml.Message, query map[string]any, rpm readers.SenMLPageMetadata) bool {
	if _, hasValue := query["v"]; hasValue && senmlMsg.Value != nil {
		comparator, hasComparator := query["comparator"]
		if !hasComparator {
			return *senmlMsg.Value == rpm.Value
		}

		switch comparator.(string) {
		case mfreaders.LowerThanKey:
			return *senmlMsg.Value < rpm.Value
		case mfreaders.LowerThanEqualKey:
			return *senmlMsg.Value <= rpm.Value
		case mfreaders.GreaterThanKey:
			return *senmlMsg.Value > rpm.Value
		case mfreaders.GreaterThanEqualKey:
			return *senmlMsg.Value >= rpm.Value
		case mfreaders.EqualKey:
			return *senmlMsg.Value == rpm.Value
		default:
			return *senmlMsg.Value == rpm.Value
		}
	}

	if _, hasBool := query["vb"]; hasBool && senmlMsg.BoolValue != nil {
		return *senmlMsg.BoolValue == rpm.BoolValue
	}

	if _, hasString := query["vs"]; hasString && senmlMsg.StringValue != nil {
		return *senmlMsg.StringValue == rpm.StringValue
	}

	if _, hasData := query["vd"]; hasData && senmlMsg.DataValue != nil {
		return *senmlMsg.DataValue == rpm.DataValue
	}

	if _, hasValue := query["v"]; !hasValue {
		if _, hasBool := query["vb"]; !hasBool {
			if _, hasString := query["vs"]; !hasString {
				if _, hasData := query["vd"]; !hasData {
					return true
				}
			}
		}
	}

	return false
}
