// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package mocks

import (
	"context"
	"slices"
	"sort"
	"sync"

	"github.com/MainfluxLabs/mainflux/consumers/commands"
	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
)

var _ commands.CommandRepository = (*commandRepositoryMock)(nil)

type commandRepositoryMock struct {
	mu       sync.Mutex
	commands []commands.Command
}

// NewCommandRepository returns an in-memory command repository.
func NewCommandRepository() commands.CommandRepository {
	return &commandRepositoryMock{}
}

func (crm *commandRepositoryMock) Save(_ context.Context, cmd commands.Command) error {
	crm.mu.Lock()
	defer crm.mu.Unlock()

	crm.commands = append(crm.commands, cmd)

	return nil
}

func (crm *commandRepositoryMock) RetrieveByRecipient(_ context.Context, recipientType, recipientID string, pm commands.PageMetadata) (commands.CommandsPage, error) {
	crm.mu.Lock()
	defer crm.mu.Unlock()

	var items []commands.Command
	for _, cmd := range crm.commands {
		if matches(cmd, recipientType, recipientID, pm) {
			items = append(items, cmd)
		}
	}

	sort.SliceStable(items, func(i, j int) bool {
		if pm.Dir == apiutil.AscDir {
			return items[i].Created < items[j].Created
		}
		return items[i].Created > items[j].Created
	})

	total := uint64(len(items))
	start := min(pm.Offset, total)
	end := total
	if pm.Limit != 0 {
		end = min(start+pm.Limit, total)
	}

	return commands.CommandsPage{
		Total:    total,
		Commands: items[start:end],
	}, nil
}

func (crm *commandRepositoryMock) Remove(_ context.Context, recipientType, recipientID string, pm commands.PageMetadata) error {
	crm.mu.Lock()
	defer crm.mu.Unlock()

	crm.commands = slices.DeleteFunc(crm.commands, func(cmd commands.Command) bool {
		return matches(cmd, recipientType, recipientID, pm)
	})

	return nil
}

func (crm *commandRepositoryMock) RemoveByGroup(_ context.Context, groupID string, thingIDs []string) error {
	crm.mu.Lock()
	defer crm.mu.Unlock()

	crm.commands = slices.DeleteFunc(crm.commands, func(cmd commands.Command) bool {
		switch cmd.RecipientType {
		case commands.RecipientGroup:
			return cmd.RecipientID == groupID
		case commands.RecipientThing:
			return slices.Contains(thingIDs, cmd.RecipientID)
		default:
			return false
		}
	})

	return nil
}

func matches(cmd commands.Command, recipientType, recipientID string, pm commands.PageMetadata) bool {
	switch {
	case cmd.RecipientType != recipientType || cmd.RecipientID != recipientID:
		return false
	case pm.Protocol != "" && cmd.Protocol != pm.Protocol:
		return false
	case pm.Subtopic != "" && cmd.Subtopic != pm.Subtopic:
		return false
	case pm.SenderType != "" && cmd.SenderType != pm.SenderType:
		return false
	case pm.SenderID != "" && cmd.SenderID != pm.SenderID:
		return false
	case pm.From != 0 && cmd.Created < pm.From:
		return false
	case pm.To != 0 && cmd.Created >= pm.To:
		return false
	}

	return true
}
