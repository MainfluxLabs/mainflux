// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package postgres_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"github.com/MainfluxLabs/mainflux/users"
	"github.com/MainfluxLabs/mainflux/users/argon2"
	"github.com/MainfluxLabs/mainflux/users/postgres"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	usersNum   = 101
	usersTable = "users"
	email      = "user@test.com"
	password   = "password"
)

var idProvider = uuid.New()

func TestUserSave(t *testing.T) {
	email := "user-save@example.com"

	uid, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	cases := []struct {
		desc string
		user users.User
		err  error
	}{
		{
			desc: "new user",
			user: users.User{
				ID:       uid,
				Email:    email,
				Password: "password",
				Status:   users.EnabledStatusKey,
			},
			err: nil,
		},
		{
			desc: "duplicate user",
			user: users.User{
				ID:       uid,
				Email:    email,
				Password: "password",
				Status:   users.EnabledStatusKey,
			},
			err: dbutil.ErrConflict,
		},
		{
			desc: "invalid user status",
			user: users.User{
				ID:       uid,
				Email:    email,
				Password: "password",
				Status:   "invalid",
			},
			err: dbutil.ErrMalformedEntity,
		},
	}

	dbMiddleware := dbutil.NewDatabase(db)
	repo := postgres.NewUserRepo(dbMiddleware)

	for _, tc := range cases {
		_, err := repo.Save(context.Background(), tc.user)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err))
	}
}

func TestSingleUserRetrieval(t *testing.T) {
	dbMiddleware := dbutil.NewDatabase(db)
	repo := postgres.NewUserRepo(dbMiddleware)

	email := "user-retrieval@example.com"

	uid, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	user := users.User{
		ID:       uid,
		Email:    email,
		Password: "password",
		Status:   users.EnabledStatusKey,
	}

	_, err = repo.Save(context.Background(), user)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	cases := map[string]struct {
		email string
		err   error
	}{
		"existing user":     {email, nil},
		"non-existing user": {"unknown@example.com", dbutil.ErrNotFound},
	}

	for desc, tc := range cases {
		_, err := repo.RetrieveByEmail(context.Background(), tc.email)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", desc, tc.err, err))
	}
}

func TestRetrieveByIDs(t *testing.T) {
	dbMiddleware := dbutil.NewDatabase(db)
	userRepo := postgres.NewUserRepo(dbMiddleware)
	metaNum := uint64(2)
	var nUsers = uint64(usersNum)

	meta := users.Metadata{
		"admin": "true",
	}

	wrongMeta := users.Metadata{
		"wrong": "true",
	}

	var ids []string
	for i := uint64(0); i < nUsers; i++ {
		uid, err := idProvider.ID()
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
		email := fmt.Sprintf("TestBackupAll%d@example.com", i)
		user := users.User{
			ID:       uid,
			Email:    email,
			Password: "password",
			Status:   users.EnabledStatusKey,
		}
		if i < metaNum {
			user.Metadata = meta
		}
		ids = append(ids, uid)
		_, err = userRepo.Save(context.Background(), user)
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	}

	cases := map[string]struct {
		pm   users.PageMetadata
		size uint64
		ids  []string
	}{
		"retrieve all users filtered by email": {
			pm: users.PageMetadata{
				Offset: 0,
				Limit:  nUsers,
				Total:  nUsers,
				Email:  "All",
				Status: users.EnabledStatusKey,
			},
			size: nUsers,
			ids:  ids,
		},
		"retrieve all users by email with limit and offset": {
			pm: users.PageMetadata{
				Offset: 2,
				Limit:  5,
				Total:  nUsers,
				Email:  "All",
				Status: users.EnabledStatusKey,
			},
			size: 5,
			ids:  ids,
		},
		"retrieve all users by email without limit": {
			pm: users.PageMetadata{
				Limit:  0,
				Total:  nUsers,
				Email:  "All",
				Status: users.EnabledStatusKey,
			},
			size: nUsers,
			ids:  ids,
		},
		"retrieve all users by metadata": {
			pm: users.PageMetadata{
				Offset:   0,
				Limit:    nUsers,
				Total:    nUsers,
				Email:    "All",
				Status:   users.EnabledStatusKey,
				Metadata: meta,
			},
			size: metaNum,
			ids:  ids,
		},
		"retrieve users by metadata and ids": {
			pm: users.PageMetadata{
				Offset:   0,
				Limit:    nUsers,
				Total:    nUsers,
				Email:    "All",
				Status:   users.EnabledStatusKey,
				Metadata: meta,
			},
			size: 1,
			ids:  []string{ids[0]},
		},
		"retrieve users by wrong metadata": {
			pm: users.PageMetadata{
				Offset:   0,
				Limit:    nUsers,
				Total:    nUsers,
				Email:    "All",
				Status:   users.EnabledStatusKey,
				Metadata: wrongMeta,
			},
			size: 0,
			ids:  ids,
		},
		"retrieve users by wrong metadata and ids": {
			pm: users.PageMetadata{
				Offset:   0,
				Limit:    nUsers,
				Total:    nUsers,
				Email:    "All",
				Status:   users.EnabledStatusKey,
				Metadata: wrongMeta,
			},
			size: 0,
			ids:  []string{ids[0]},
		},
		"retrieve all users by list of ids with limit and offset": {
			pm: users.PageMetadata{
				Offset: 2,
				Limit:  5,
				Total:  nUsers,
				Email:  "All",
				Status: users.EnabledStatusKey,
			},
			size: 5,
			ids:  ids,
		},
		"retrieve all users by list of ids with limit and offset and metadata": {
			pm: users.PageMetadata{
				Offset:   1,
				Limit:    5,
				Total:    nUsers,
				Email:    "All",
				Status:   users.EnabledStatusKey,
				Metadata: meta,
			},
			size: 1,
			ids:  ids[0:5],
		},
		"retrieve all users from empty ids": {
			pm: users.PageMetadata{
				Offset: 0,
				Limit:  nUsers,
				Total:  nUsers,
				Email:  "All",
				Status: users.EnabledStatusKey,
			},
			size: nUsers,
			ids:  []string{},
		},
		"retrieve all users from empty ids with offset": {
			pm: users.PageMetadata{
				Offset: 1,
				Limit:  5,
				Total:  nUsers,
				Email:  "All",
				Status: users.EnabledStatusKey,
			},
			size: 5,
			ids:  []string{},
		},
	}
	for desc, tc := range cases {
		page, err := userRepo.RetrieveByIDs(context.Background(), tc.ids, tc.pm)
		size := uint64(len(page.Users))
		assert.Equal(t, tc.size, size, fmt.Sprintf("%s: expected size %d got %d\n", desc, tc.size, size))
		assert.Nil(t, err, fmt.Sprintf("%s: expected no error got %d\n", desc, err))
	}
}

func TestBackupAll(t *testing.T) {
	_, err := db.Exec(fmt.Sprintf("DELETE FROM %s", usersTable))
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	dbMiddleware := dbutil.NewDatabase(db)
	userRepo := postgres.NewUserRepo(dbMiddleware)
	metaNum := uint64(2)
	var nUsers = uint64(usersNum)

	meta := users.Metadata{
		"field": "value",
	}

	for i := uint64(0); i < nUsers; i++ {
		uid, err := idProvider.ID()
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
		email := fmt.Sprintf("TestBackupAll%d@example.com", i)
		user := users.User{
			ID:       uid,
			Email:    email,
			Password: "password",
			Status:   users.EnabledStatusKey,
		}
		if i < metaNum {
			user.Metadata = meta
		}
		_, err = userRepo.Save(context.Background(), user)
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	}

	cases := map[string]struct {
		size uint64
	}{
		"retrieve all users": {
			size: nUsers,
		},
	}
	for desc, tc := range cases {
		users, err := userRepo.BackupAll(context.Background())
		size := uint64(len(users))
		assert.Equal(t, tc.size, size, fmt.Sprintf("%s: expected size %d got %d\n", desc, tc.size, size))
		assert.Nil(t, err, fmt.Sprintf("%s: expected no error got %d\n", desc, err))
	}
}

func TestUpdateUser(t *testing.T) {
	dbMiddleware := dbutil.NewDatabase(db)
	userRepo := postgres.NewUserRepo(dbMiddleware)

	uid, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	updateID, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	user := users.User{
		ID:       uid,
		Email:    email,
		Password: password,
		Metadata: map[string]any{"metadata": "test"},
		Status:   users.EnabledStatusKey,
	}

	_, err = userRepo.Save(context.Background(), user)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	updtUser := user
	updtUser.ID = updateID
	updtUser.Metadata = map[string]any{"updated": "metadata"}

	wrongEmailUser := user
	wrongEmailUser.Email = "wrong@email.com"

	disabledUser := user
	disabledUser.Status = users.DisabledStatusKey

	cases := map[string]struct {
		user  users.User
		email string
		err   error
	}{
		"update user with invalid email": {
			user:  wrongEmailUser,
			email: wrongEmailUser.Email,
			err:   dbutil.ErrNotFound,
		},
		"update disabled user": {
			user:  disabledUser,
			email: disabledUser.Email,
			err:   dbutil.ErrNotFound,
		},
		"update existing user": {
			user:  updtUser,
			email: updtUser.Email,
			err:   nil,
		},
	}
	for desc, tc := range cases {
		err := userRepo.UpdateUserMetadata(context.Background(), tc.user)
		assert.Nil(t, err, fmt.Sprintf("%s: expected no error got %d\n", desc, err))
	}
}

func TestArgon2idHashStorage(t *testing.T) {
	dbMiddleware := dbutil.NewDatabase(db)
	repo := postgres.NewUserRepo(dbMiddleware)

	hash, err := argon2.New().Hash(password)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	updatedHash, err := argon2.New().Hash("another long passphrase")
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	uid, err := idProvider.ID()
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	user := users.User{ID: uid, Email: "argon2-user@example.com", Password: hash, Status: users.EnabledStatusKey}

	_, err = repo.Save(context.Background(), user)
	require.Nil(t, err, fmt.Sprintf("save user with Argon2id hash: unexpected error: %s", err))

	saved, err := repo.RetrieveByEmail(context.Background(), user.Email)
	require.Nil(t, err, fmt.Sprintf("retrieve user: unexpected error: %s", err))
	assert.Equal(t, hash, saved.Password, "retrieved hash expected to equal the saved hash")

	err = repo.UpdatePassword(context.Background(), user.Email, updatedHash)
	require.Nil(t, err, fmt.Sprintf("update password with Argon2id hash: unexpected error: %s", err))

	updated, err := repo.RetrieveByEmail(context.Background(), user.Email)
	require.Nil(t, err, fmt.Sprintf("retrieve user: unexpected error: %s", err))
	assert.Equal(t, updatedHash, updated.Password, "retrieved hash expected to equal the updated hash")
}

func TestRegisterLoginAttempt(t *testing.T) {
	dbMiddleware := dbutil.NewDatabase(db)
	repo := postgres.NewUserRepo(dbMiddleware)

	hash, err := argon2.New().Hash(password)
	require.Nil(t, err)
	updatedHash, err := argon2.New().Hash("another long passphrase")
	require.Nil(t, err)

	saveTestUser := func(emailAddr, status string) users.User {
		uid, err := idProvider.ID()
		require.Nil(t, err)
		u := users.User{ID: uid, Email: emailAddr, Password: hash, Status: status}
		_, err = repo.Save(context.Background(), u)
		require.Nil(t, err)
		return u
	}

	window := 10 * time.Minute
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	cases := []struct {
		desc string
		run  func(t *testing.T, desc string)
	}{
		{
			desc: "increment failed attempts within window and reset on update password and expiry",
			run: func(t *testing.T, desc string) {
				u := saveTestUser("ratelimit-enabled@example.com", users.EnabledStatusKey)

				for i := 0; i < 4; i++ {
					got, count, windowStart, err := repo.RegisterLoginAttempt(context.Background(), u.Email, window, now.Add(time.Duration(i)*time.Minute))
					require.Nil(t, err, desc)
					assert.Equal(t, u.ID, got.ID, desc)
					assert.Equal(t, u.Email, got.Email, desc)
					assert.Equal(t, i+1, count, desc)
					assert.True(t, windowStart.Equal(now), desc)
				}

				// UpdatePassword clears failed login counters.
				require.Nil(t, repo.UpdatePassword(context.Background(), u.Email, updatedHash), desc)
				updatedAt := now.Add(6 * time.Minute)
				for i := 0; i < 3; i++ {
					_, count, windowStart, err := repo.RegisterLoginAttempt(context.Background(), u.Email, window, updatedAt.Add(time.Duration(i)*time.Minute))
					require.Nil(t, err, desc)
					assert.Equal(t, i+1, count, desc)
					assert.True(t, windowStart.Equal(updatedAt), desc)
				}

				// Expiry resets counter and starts a new window.
				expiredAt := updatedAt.Add(window)
				_, count, windowStart, err := repo.RegisterLoginAttempt(context.Background(), u.Email, window, expiredAt)
				require.Nil(t, err, desc)
				assert.Equal(t, 1, count, desc)
				assert.True(t, windowStart.Equal(expiredAt), desc)
			},
		},
		{
			desc: "unknown and disabled users return ErrNotFound without tracking",
			run: func(t *testing.T, desc string) {
				disabled := saveTestUser("ratelimit-disabled@example.com", users.DisabledStatusKey)

				for i := 0; i < 5; i++ {
					_, _, _, err := repo.RegisterLoginAttempt(context.Background(), "nonexistent@example.com", window, now)
					assert.True(t, errors.Contains(err, dbutil.ErrNotFound), fmt.Sprintf("%s: expected %s got %s", desc, dbutil.ErrNotFound, err))

					_, _, _, err = repo.RegisterLoginAttempt(context.Background(), disabled.Email, window, now)
					assert.True(t, errors.Contains(err, dbutil.ErrNotFound), fmt.Sprintf("%s: expected %s got %s", desc, dbutil.ErrNotFound, err))
				}
			},
		},
		{
			desc: "concurrent attempts increment monotonically without losing updates",
			run: func(t *testing.T, desc string) {
				u := saveTestUser("ratelimit-concurrent@example.com", users.EnabledStatusKey)
				const totalCalls = 12

				var (
					mu     sync.Mutex
					counts []int
					wg     sync.WaitGroup
				)
				start := make(chan struct{})

				for i := 0; i < totalCalls; i++ {
					wg.Add(1)
					go func() {
						defer wg.Done()
						<-start
						_, count, _, err := repo.RegisterLoginAttempt(context.Background(), u.Email, window, now)
						if err != nil {
							t.Errorf("%s: unexpected error: %v", desc, err)
							return
						}
						mu.Lock()
						counts = append(counts, count)
						mu.Unlock()
					}()
				}

				close(start)
				wg.Wait()

				expected := make([]int, totalCalls)
				for i := range expected {
					expected[i] = i + 1
				}
				assert.ElementsMatch(t, expected, counts, desc)
			},
		},
	}

	for _, tc := range cases {
		tc.run(t, tc.desc)
	}
}

func TestClearFailedLogins(t *testing.T) {
	dbMiddleware := dbutil.NewDatabase(db)
	repo := postgres.NewUserRepo(dbMiddleware)

	hash, err := argon2.New().Hash(password)
	require.Nil(t, err)

	uid, err := idProvider.ID()
	require.Nil(t, err)
	enabledUser := users.User{ID: uid, Email: "clear-logins-enabled@example.com", Password: hash, Status: users.EnabledStatusKey}
	_, err = repo.Save(context.Background(), enabledUser)
	require.Nil(t, err)

	disabledUID, err := idProvider.ID()
	require.Nil(t, err)
	disabledUser := users.User{ID: disabledUID, Email: "clear-logins-disabled@example.com", Password: hash, Status: users.DisabledStatusKey}
	_, err = repo.Save(context.Background(), disabledUser)
	require.Nil(t, err)

	window := 10 * time.Minute
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	for i := 0; i < 3; i++ {
		_, _, _, err = repo.RegisterLoginAttempt(context.Background(), enabledUser.Email, window, now)
		require.Nil(t, err)
	}

	cases := []struct {
		desc        string
		email       string
		verifyReset bool
	}{
		{
			desc:        "clear failed logins for enabled user",
			email:       enabledUser.Email,
			verifyReset: true,
		},
		{
			desc:  "clear failed logins for unknown user",
			email: "nonexistent-clear@example.com",
		},
		{
			desc:  "clear failed logins for disabled user",
			email: disabledUser.Email,
		},
	}

	resetAt := now.Add(5 * time.Minute)
	for _, tc := range cases {
		err := repo.ClearFailedLogins(context.Background(), tc.email)
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		if tc.verifyReset {
			_, count, windowStart, err := repo.RegisterLoginAttempt(context.Background(), tc.email, window, resetAt)
			require.Nil(t, err, tc.desc)
			assert.Equal(t, 1, count, tc.desc)
			assert.True(t, windowStart.Equal(resetAt), tc.desc)
		}
	}
}
