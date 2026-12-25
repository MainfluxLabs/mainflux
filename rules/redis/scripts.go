// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package redis

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/rules"
	"github.com/go-redis/redis/v8"
)

const scriptPrefix = "lua_script"

var _ rules.ScriptCache = (*scriptCache)(nil)

type scriptCache struct {
	client *redis.Client
}

// NewScriptCache returns redis Lua script cache implementation.
func NewScriptCache(client *redis.Client) rules.ScriptCache {
	return &scriptCache{client: client}
}

func (sc *scriptCache) Save(ctx context.Context, script rules.LuaScript) error {
	data, err := json.Marshal(script)
	if err != nil {
		return errors.Wrap(dbutil.ErrCreateEntity, err)
	}

	if err := sc.client.Set(ctx, scriptKey(script.ID), data, 0).Err(); err != nil {
		return errors.Wrap(dbutil.ErrCreateEntity, err)
	}

	return nil
}

func (sc *scriptCache) Retrieve(ctx context.Context, id string) (rules.LuaScript, error) {
	data, err := sc.client.Get(ctx, scriptKey(id)).Bytes()
	if err != nil {
		if err == redis.Nil {
			return rules.LuaScript{}, dbutil.ErrNotFound
		}
		return rules.LuaScript{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}

	var script rules.LuaScript
	if err := json.Unmarshal(data, &script); err != nil {
		return rules.LuaScript{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}

	return script, nil
}

func (sc *scriptCache) Remove(ctx context.Context, ids ...string) error {
	if len(ids) == 0 {
		return nil
	}

	keys := make([]string, len(ids))
	for i, id := range ids {
		keys[i] = scriptKey(id)
	}

	if err := sc.client.Del(ctx, keys...).Err(); err != nil {
		return errors.Wrap(dbutil.ErrRemoveEntity, err)
	}

	return nil
}

func scriptKey(id string) string {
	return fmt.Sprintf("%s:%s", scriptPrefix, id)
}
