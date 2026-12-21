// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package mocks

import (
	"context"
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
	delay       time.Duration
}

func NewThings(thingGroups, groupOrgs map[string]string, failures int) *Things {
	return &Things{thingGroups: thingGroups, groupOrgs: groupOrgs, failures: failures}
}

func (th *Things) Delay(d time.Duration) {
	th.delay = d
}

func (th *Things) GetGroupIDByThing(_ context.Context, thingID string) (string, error) {
	time.Sleep(th.delay)

	th.mu.Lock()
	defer th.mu.Unlock()

	if th.failures > 0 {
		th.failures--
		return "", ErrThingsUnavailable
	}

	groupID, ok := th.thingGroups[thingID]
	if !ok {
		return "", status.Error(codes.NotFound, "thing not found")
	}

	return groupID, nil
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
