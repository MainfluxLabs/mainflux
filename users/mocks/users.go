// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package mocks

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/mocks"
	"github.com/MainfluxLabs/mainflux/users"
)

var _ users.UserRepository = (*userRepositoryMock)(nil)

type failedLoginState struct {
	count           int
	windowStartedAt time.Time
}

type userRepositoryMock struct {
	mu           sync.Mutex
	usersByID    map[string]users.User
	usersByEmail map[string]users.User
	failedLogins map[string]failedLoginState
}

// NewUserRepository creates in-memory user repository
func NewUserRepository(us []users.User) users.UserRepository {
	usersByEmail := make(map[string]users.User)
	usersByID := make(map[string]users.User)

	for _, u := range us {
		usersByEmail[u.Email] = u
		usersByID[u.ID] = u
	}

	return &userRepositoryMock{
		usersByEmail: usersByEmail,
		usersByID:    usersByID,
		failedLogins: make(map[string]failedLoginState),
	}
}

func (urm *userRepositoryMock) Save(ctx context.Context, u users.User) (string, error) {
	urm.mu.Lock()
	defer urm.mu.Unlock()

	if _, ok := urm.usersByEmail[u.Email]; ok {
		return "", dbutil.ErrConflict
	}

	urm.usersByEmail[u.Email] = u
	urm.usersByID[u.ID] = u
	return u.ID, nil
}

func (urm *userRepositoryMock) Update(ctx context.Context, u users.User) error {
	urm.mu.Lock()
	defer urm.mu.Unlock()

	if _, ok := urm.usersByEmail[u.Email]; !ok {
		return dbutil.ErrNotFound
	}

	urm.usersByEmail[u.Email] = u
	urm.usersByID[u.ID] = u
	return nil
}

func (urm *userRepositoryMock) UpdateUserMetadata(ctx context.Context, u users.User) error {
	urm.mu.Lock()
	defer urm.mu.Unlock()

	// The repository updates no rows when no enabled user has the given email.
	dbu, ok := urm.usersByEmail[u.Email]
	if !ok || dbu.Status == users.DisabledStatusKey {
		return nil
	}

	if u.ID != "" {
		delete(urm.usersByID, dbu.ID)
		dbu.ID = u.ID
	}
	dbu.Metadata = u.Metadata

	urm.usersByEmail[u.Email] = dbu
	urm.usersByID[dbu.ID] = dbu
	return nil
}

func (urm *userRepositoryMock) RetrieveByEmail(ctx context.Context, email string) (users.User, error) {
	urm.mu.Lock()
	defer urm.mu.Unlock()

	val, ok := urm.usersByEmail[email]
	if !ok {
		return users.User{}, dbutil.ErrNotFound
	}

	return val, nil
}

func (urm *userRepositoryMock) RetrieveByID(ctx context.Context, id string) (users.User, error) {
	urm.mu.Lock()
	defer urm.mu.Unlock()

	val, ok := urm.usersByID[id]
	if !ok {
		return users.User{}, dbutil.ErrNotFound
	}

	return val, nil
}

func (urm *userRepositoryMock) RetrieveByIDs(ctx context.Context, ids []string, pm users.PageMetadata) (users.UsersPage, error) {
	urm.mu.Lock()
	defer urm.mu.Unlock()

	up := users.UsersPage{}
	i := uint64(0)

	if pm.Email != "" {
		val, ok := urm.usersByEmail[pm.Email]
		if !ok {
			return users.UsersPage{}, dbutil.ErrNotFound
		}
		up.Total = uint64(i)
		up.Users = []users.User{val}
		return up, nil
	}

	allUsers := make([]users.User, 0, len(urm.usersByEmail))
	for _, u := range urm.usersByEmail {
		if len(ids) > 0 && !slices.Contains(ids, u.ID) {
			continue
		}
		allUsers = append(allUsers, u)
	}

	allUsers = mocks.SortItems(pm.Order, pm.Dir, allUsers, func(i int) (string, string) {
		return allUsers[i].Email, allUsers[i].ID
	})

	for _, u := range allUsers {
		if i >= pm.Offset && i < pm.Offset+pm.Limit || pm.Limit == 0 {
			switch pm.Status {
			case users.DisabledStatusKey,
				users.EnabledStatusKey:
				if pm.Status == u.Status {
					up.Users = append(up.Users, u)
				}
			default:
				up.Users = append(up.Users, u)
			}
		}
		i++
	}

	up.Total = uint64(i)

	return up, nil
}

func (urm *userRepositoryMock) BackupAll(ctx context.Context) ([]users.User, error) {
	urm.mu.Lock()
	defer urm.mu.Unlock()

	var users []users.User
	for _, u := range urm.usersByEmail {
		users = append(users, u)
	}

	return users, nil
}

func (urm *userRepositoryMock) UpdatePassword(_ context.Context, email, password string) error {
	urm.mu.Lock()
	defer urm.mu.Unlock()

	user, ok := urm.usersByEmail[email]
	if !ok {
		return dbutil.ErrNotFound
	}

	user.Password = password
	urm.usersByEmail[email] = user
	urm.usersByID[user.ID] = user
	delete(urm.failedLogins, email)

	return nil
}

func (urm *userRepositoryMock) RegisterLoginAttempt(_ context.Context, email string, maxAttempts int, window time.Duration, now time.Time) (users.User, error) {
	urm.mu.Lock()
	defer urm.mu.Unlock()

	u, ok := urm.usersByEmail[email]
	if !ok || u.Status == users.DisabledStatusKey {
		return users.User{}, dbutil.ErrNotFound
	}

	if maxAttempts < 1 {
		maxAttempts = users.DefLoginRateLimitEmailMax
	}
	if window <= 0 {
		window = users.DefLoginRateLimitWindow
	}
	if now.IsZero() {
		now = time.Now().UTC()
	} else {
		now = now.UTC()
	}
	now = now.Truncate(time.Microsecond)

	state := urm.failedLogins[email]
	if state.windowStartedAt.IsZero() || !now.Before(state.windowStartedAt.Add(window)) {
		state = failedLoginState{
			count:           1,
			windowStartedAt: now,
		}
	} else if state.count <= maxAttempts {
		state.count++
	}
	urm.failedLogins[email] = state

	if state.count > maxAttempts {
		retryAfter := state.windowStartedAt.Add(window).Sub(now)
		if retryAfter <= 0 {
			retryAfter = time.Millisecond
		}
		return users.User{}, &users.RateLimitError{RetryAfter: retryAfter}
	}

	return u, nil
}

func (urm *userRepositoryMock) ClearFailedLogins(_ context.Context, email string) error {
	urm.mu.Lock()
	defer urm.mu.Unlock()

	if u, ok := urm.usersByEmail[email]; !ok || u.Status == users.DisabledStatusKey {
		return nil
	}
	delete(urm.failedLogins, email)
	return nil
}

func (urm *userRepositoryMock) ChangeStatus(ctx context.Context, id, status string) error {
	urm.mu.Lock()
	defer urm.mu.Unlock()

	u, ok := urm.usersByID[id]
	if !ok {
		return dbutil.ErrNotFound
	}
	u.Status = status
	urm.usersByID[id] = u
	urm.usersByEmail[u.Email] = u
	return nil
}
