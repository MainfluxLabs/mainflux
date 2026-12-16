// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package mocks

import (
	"context"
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
		if cmd.RecipientType != recipientType || cmd.RecipientID != recipientID {
			continue
		}
		if pm.Protocol != "" && cmd.Protocol != pm.Protocol {
			continue
		}
		if pm.Subtopic != "" && cmd.Subtopic != pm.Subtopic {
			continue
		}
		if pm.SenderType != "" && cmd.SenderType != pm.SenderType {
			continue
		}
		if pm.SenderID != "" && cmd.SenderID != pm.SenderID {
			continue
		}
		if pm.From != 0 && cmd.Created < pm.From {
			continue
		}
		if pm.To != 0 && cmd.Created >= pm.To {
			continue
		}
		items = append(items, cmd)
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
