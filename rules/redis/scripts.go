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

const (
	scriptPrefix  = "lua_script"
	versionPrefix = "lua_script_gen"
)

var _ rules.ScriptCache = (*scriptCache)(nil)

type scriptCache struct {
	client *redis.Client
}

// NewScriptCache returns redis Lua script cache implementation.
func NewScriptCache(client *redis.Client) rules.ScriptCache {
	return &scriptCache{client: client}
}

func (sc *scriptCache) Save(ctx context.Context, script rules.LuaScript, version uint64) error {
	data, err := json.Marshal(script)
	if err != nil {
		return errors.Wrap(dbutil.ErrCreateEntity, err)
	}

	saveIfUnchanged := func(tx *redis.Tx) error {
		current, err := readVersion(ctx, tx, script.ID)
		if err != nil {
			return err
		}

		if current != version {
			return nil
		}

		_, err = tx.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
			pipe.Set(ctx, scriptKey(script.ID), data, 0)
			return nil
		})

		return err
	}

	err = sc.client.Watch(ctx, saveIfUnchanged, versionKey(script.ID))
	if err != nil && err != redis.TxFailedErr {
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

func (sc *scriptCache) Version(ctx context.Context, id string) (uint64, error) {
	version, err := readVersion(ctx, sc.client, id)
	if err != nil {
		return 0, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}

	return version, nil
}

func (sc *scriptCache) Remove(ctx context.Context, ids ...string) error {
	if len(ids) == 0 {
		return nil
	}

	_, err := sc.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		for _, id := range ids {
			pipe.Incr(ctx, versionKey(id))
			pipe.Del(ctx, scriptKey(id))
		}
		return nil
	})
	if err != nil {
		return errors.Wrap(dbutil.ErrRemoveEntity, err)
	}

	return nil
}

func scriptKey(id string) string {
	return fmt.Sprintf("%s:%s", scriptPrefix, id)
}

func versionKey(id string) string {
	return fmt.Sprintf("%s:%s", versionPrefix, id)
}

func readVersion(ctx context.Context, client redis.Cmdable, id string) (uint64, error) {
	version, err := client.Get(ctx, versionKey(id)).Uint64()
	if err == redis.Nil {
		return 0, nil
	}

	return version, err
}
