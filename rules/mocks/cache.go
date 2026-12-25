// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package mocks

import (
	"context"
	"sync"

	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/rules"
)

var _ rules.ScriptCache = (*scriptCacheMock)(nil)

type scriptCacheMock struct {
	mu      sync.Mutex
	scripts map[string]rules.LuaScript
}

// NewScriptCache returns mock Lua script cache instance.
func NewScriptCache() rules.ScriptCache {
	return &scriptCacheMock{
		scripts: make(map[string]rules.LuaScript),
	}
}

func (scm *scriptCacheMock) Save(_ context.Context, script rules.LuaScript) error {
	scm.mu.Lock()
	defer scm.mu.Unlock()

	scm.scripts[script.ID] = script

	return nil
}

func (scm *scriptCacheMock) Retrieve(_ context.Context, id string) (rules.LuaScript, error) {
	scm.mu.Lock()
	defer scm.mu.Unlock()

	script, ok := scm.scripts[id]
	if !ok {
		return rules.LuaScript{}, dbutil.ErrNotFound
	}

	return script, nil
}

func (scm *scriptCacheMock) Remove(_ context.Context, ids ...string) error {
	scm.mu.Lock()
	defer scm.mu.Unlock()

	for _, id := range ids {
		delete(scm.scripts, id)
	}

	return nil
}
