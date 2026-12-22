// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package mocks

import (
	"context"
	"maps"
	"sync"
	"time"

	forwarder "github.com/MainfluxLabs/mainflux/kafka-forwarder"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var ErrThingsUnavailable = errors.New("things service unavailable")

var _ forwarder.Things = (*Things)(nil)

type Things struct {
	mu          sync.Mutex
	thingGroups map[string]string
	groupOrgs   map[string]string
	failures    int
	groupCalls  int
	thingCalls  int
	delay       time.Duration
}

func NewThings(thingGroups, groupOrgs map[string]string, failures int) *Things {
	return &Things{thingGroups: maps.Clone(thingGroups), groupOrgs: maps.Clone(groupOrgs), failures: failures}
}

func (th *Things) Delay(d time.Duration) {
	th.delay = d
}

func (th *Things) MoveThing(thingID, groupID string) {
	th.mu.Lock()
	defer th.mu.Unlock()

	th.thingGroups[thingID] = groupID
}

func (th *Things) GetGroupIDByThing(_ context.Context, thingID string) (string, error) {
	th.mu.Lock()
	th.thingCalls++
	failed := th.failures > 0
	if failed {
		th.failures--
	}
	groupID, ok := th.thingGroups[thingID]
	th.mu.Unlock()

	time.Sleep(th.delay)

	switch {
	case failed:
		return "", ErrThingsUnavailable
	case !ok:
		return "", status.Error(codes.NotFound, "thing not found")
	default:
		return groupID, nil
	}
}

func (th *Things) GetGroup(_ context.Context, groupID string) (domain.Group, error) {
	th.mu.Lock()
	defer th.mu.Unlock()

	th.groupCalls++
	orgID, ok := th.groupOrgs[groupID]
	if !ok {
		return domain.Group{}, status.Error(codes.NotFound, "group not found")
	}

	return domain.Group{ID: groupID, OrgID: orgID}, nil
}

func (th *Things) GroupCalls() int {
	th.mu.Lock()
	defer th.mu.Unlock()

	return th.groupCalls
}

func (th *Things) ThingCalls() int {
	th.mu.Lock()
	defer th.mu.Unlock()

	return th.thingCalls
}
