// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package mocks

import (
	"context"
	"strings"
	"sync"

	"github.com/MainfluxLabs/mainflux/filestore"
	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
)

var (
	_ filestore.ThingsRepository = (*ThingsRepository)(nil)
)

// ThingsRepository is an in-memory filestore.ThingsRepository for tests.
type ThingsRepository struct {
	mu    sync.Mutex
	byKey map[string]filestore.FileInfo
	group map[string]string // thingID -> groupID
}

func NewThingsRepository() *ThingsRepository {
	return &ThingsRepository{
		byKey: map[string]filestore.FileInfo{},
		group: map[string]string{},
	}
}

func thingKey(thingID string, fi filestore.FileInfo) string {
	return thingID + "/" + fi.Class + "/" + fi.Format + "/" + fi.Name
}

func (r *ThingsRepository) Save(_ context.Context, thingID, groupID string, fi filestore.FileInfo) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := thingKey(thingID, fi)
	// Mirrors the primary key on (thing_id, file_name, file_class, file_format).
	if _, ok := r.byKey[k]; ok {
		return dbutil.ErrConflict
	}
	r.byKey[k] = fi
	r.group[thingID] = groupID
	return nil
}

func (r *ThingsRepository) UpdateObject(_ context.Context, thingID string, fi filestore.FileInfo) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := thingKey(thingID, fi)
	got, ok := r.byKey[k]
	if !ok {
		return dbutil.ErrNotFound
	}
	got.Checksum = fi.Checksum
	got.Size = fi.Size
	r.byKey[k] = got
	return nil
}

func (r *ThingsRepository) Update(_ context.Context, thingID string, fi filestore.FileInfo) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := thingKey(thingID, fi)
	if _, ok := r.byKey[k]; !ok {
		return dbutil.ErrNotFound
	}
	r.byKey[k] = fi
	return nil
}

func (r *ThingsRepository) Retrieve(_ context.Context, thingID string, fi filestore.FileInfo) (filestore.FileInfo, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	got, ok := r.byKey[thingKey(thingID, fi)]
	if !ok {
		return filestore.FileInfo{}, dbutil.ErrNotFound
	}
	return got, nil
}

func (r *ThingsRepository) RetrieveByThing(_ context.Context, thingID string, fi filestore.FileInfo, pm filestore.PageMetadata) (filestore.FileThingsPage, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	var files []filestore.FileInfo
	for k, got := range r.byKey {
		if strings.HasPrefix(k, thingID+"/") && (fi.Name == "" || got.Name == fi.Name) {
			files = append(files, got)
		}
	}

	return filestore.FileThingsPage{
		PageMetadata: filestore.PageMetadata{Total: uint64(len(files)), Offset: pm.Offset, Limit: pm.Limit},
		Files:        files,
	}, nil
}

func (r *ThingsRepository) Remove(_ context.Context, thingID string, fi filestore.FileInfo) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := thingKey(thingID, fi)
	if _, ok := r.byKey[k]; !ok {
		return dbutil.ErrNotFound
	}
	delete(r.byKey, k)
	return nil
}

func (r *ThingsRepository) RemoveByThing(_ context.Context, thingID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for k := range r.byKey {
		if len(k) > len(thingID) && k[:len(thingID)+1] == thingID+"/" {
			delete(r.byKey, k)
		}
	}
	delete(r.group, thingID)
	return nil
}

func (r *ThingsRepository) RemoveByGroup(_ context.Context, groupID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for thID, gID := range r.group {
		if gID == groupID {
			delete(r.group, thID)
		}
	}
	return nil
}

func (r *ThingsRepository) RetrieveThingIDsByGroup(_ context.Context, groupID string) ([]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var ids []string
	for thID, gID := range r.group {
		if gID == groupID {
			ids = append(ids, thID)
		}
	}
	return ids, nil
}
