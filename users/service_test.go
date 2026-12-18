// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package users_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MainfluxLabs/mainflux/auth"
	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/pkg/mocks"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"github.com/MainfluxLabs/mainflux/users"
	usmocks "github.com/MainfluxLabs/mainflux/users/mocks"
	jose "github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
	"golang.org/x/text/unicode/norm"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	wrong       = "wrong-value"
	newPassword = "fresh-river-stone"
	userNum     = 101

	inviteDuration     = 7 * 24 * time.Hour
	inviteRedirectPath = "/register/invite"
)

var (
	platformOwner                 = users.User{Email: "admin@example.com", ID: "574106f7-030e-4881-8ab0-151195c29f94", Role: domain.PlatformOwner, Password: password}
	noPasswordPlatformOwner       = users.User{Email: "admin@example.com", ID: "574106f7-030e-4881-8ab0-151195c29f94", Role: domain.PlatformOwner}
	unauthUser                    = users.User{Email: "unauth-user@example.com", ID: "6a32810a-4451-4ae8-bf7f-4b1752856eef", Password: password}
	selfRegister                  = users.User{Email: "self-register@example.com", Password: password}
	registerUser                  = users.User{Email: "register-user@example.com", ID: "574106f7-030e-4881-8ab0-151195c29f95", Password: password}
	user                          = users.User{Email: "user@example.com", ID: "574106f7-030e-4881-8ab0-151195c29f96", Password: password}
	noPasswordUser                = users.User{Email: "user@example.com", ID: "574106f7-030e-4881-8ab0-151195c29f96"}
	backupPlatformOwnerOtherID    = users.User{Email: "admin@example.com", ID: "574106f7-030e-4881-8ab0-151195c29f9a", Role: domain.PlatformOwner}
	backupPlatformOwnerOtherEmail = users.User{Email: "former-admin@example.com", ID: "574106f7-030e-4881-8ab0-151195c29f98", Password: password}
	nonExistingUser               = users.User{Email: "non-ex-user@example.com", Password: password}
	platformAdmin                 = users.User{Email: "platform-admin@example.com", ID: "574106f7-030e-4881-8ab0-151195c29f97", Role: domain.PlatformAdmin, Password: password}
	usersList                     = []users.User{platformOwner, registerUser, user, unauthUser, platformAdmin}
	host                          = "example.com"

	verification = users.EmailVerification{
		User:      users.User{Email: "example@verify.com", Password: password},
		Token:     "8a813b28-6f91-4fa5-8a18-783ffd2d27fb",
		CreatedAt: time.Now().Add(-7 * 24 * time.Hour),
		ExpiresAt: time.Now().Add(1 * time.Hour),
	}

	duplicateVerification = users.EmailVerification{
		User:      user,
		Token:     "8a813b28-6f91-4fa5-8a18-783ffd2d27fc",
		CreatedAt: time.Now().Add(-7 * 24 * time.Hour),
		ExpiresAt: time.Now().Add(1 * time.Hour),
	}

	expiredVerification = users.EmailVerification{
		User:      user,
		Token:     "8a813b28-6f91-4fa5-8a18-783ffd2d27fd",
		CreatedAt: time.Now().Add(-7 * 24 * time.Hour),
		ExpiresAt: time.Now().Add(-1 * time.Hour),
	}

	verificationsList = []users.EmailVerification{verification, duplicateVerification, expiredVerification}

	idProvider = uuid.New()

	defaultLoginRateLimit = users.LoginRateLimitConfig{
		MaxAttempts: 5,
		Window:      15 * time.Minute,
		Now:         time.Now,
	}
)

func newService(srv ...*httptest.Server) users.Service {
	hasher := usmocks.NewHasher()
	allUsers := usersList
	var oauthGoogleCfg, oauthGithubCfg oauth2.Config
	var cfgURLs users.ConfigURLs

	if len(srv) > 0 && srv[0] != nil {
		oauthUsers := []users.User{
			{Email: "new-google-user@example.com", ID: "oauth-google-id-001", Status: users.EnabledStatusKey},
			{Email: "new-github-user@example.com", ID: "oauth-github-id-001", Status: users.EnabledStatusKey},
		}
		allUsers = append(usersList, oauthUsers...)
		oauthGoogleCfg = oauth2.Config{Endpoint: oauth2.Endpoint{TokenURL: srv[0].URL + "/token"}}
		oauthGithubCfg = oauth2.Config{Endpoint: oauth2.Endpoint{TokenURL: srv[0].URL + "/token"}}
		cfgURLs = users.ConfigURLs{
			GoogleUserInfoURL:   srv[0].URL + "/google/userinfo",
			GitHubUserInfoURL:   srv[0].URL + "/github/user",
			GitHubUserEmailsURL: srv[0].URL + "/github/emails",
			RedirectLoginURL:    "https://example.com/login",
		}
	}

	userRepo := usmocks.NewUserRepository(allUsers)
	verificationRepo := usmocks.NewEmailVerificationRepository(verificationsList)
	invitesRepo := usmocks.NewPlatformInvitesRepository()
	identityRepo := usmocks.NewIdentityRepository()
	authSvc := mocks.NewAuthService(platformOwner.ID, allUsers, nil)
	e := usmocks.NewEmailer()
	c := users.Config{
		InviteDuration:      inviteDuration,
		EmailVerifyEnabled:  true,
		SelfRegisterEnabled: true,
		GoogleOAuth:         oauthGoogleCfg,
		GitHubOAuth:         oauthGithubCfg,
		URLs:                cfgURLs,
		PassMinLength:       users.MinPasswordLength,
		LoginRateLimit:      defaultLoginRateLimit,
	}
	return users.New(userRepo, verificationRepo, invitesRepo, identityRepo, hasher, usmocks.NewLegacyHasher(), authSvc, e, idProvider, logger.NewMock(), c)
}

func TestSelfRegister(t *testing.T) {
	svc := newService()

	cases := []struct {
		desc  string
		user  users.User
		token string
		err   error
	}{
		{
			desc: "self register new user",
			user: selfRegister,
			err:  nil,
		},
		{
			desc: "self register user with pending e-mail confirmation",
			user: selfRegister,
			err:  nil,
		},

		{
			desc:  "self register existing user",
			user:  registerUser,
			token: platformOwner.Email,
			err:   dbutil.ErrConflict,
		},
	}

	for _, tc := range cases {
		_, err := svc.SelfRegister(context.Background(), tc.user, "")
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err))
	}
}

func TestRegisterPlatformOwner(t *testing.T) {
	userRepo := usmocks.NewUserRepository(usersList)
	verificationRepo := usmocks.NewEmailVerificationRepository(verificationsList)
	invitesRepo := usmocks.NewPlatformInvitesRepository()
	identityRepo := usmocks.NewIdentityRepository()
	authSvc := mocks.NewAuthService(platformOwner.ID, usersList, nil)
	config := users.Config{
		PassMinLength:  users.MinPasswordLength,
		LoginRateLimit: defaultLoginRateLimit,
	}
	svc := users.New(userRepo, verificationRepo, invitesRepo, identityRepo, usmocks.NewHasher(), usmocks.NewLegacyHasher(), authSvc, usmocks.NewEmailer(), idProvider, logger.NewMock(), config)

	cases := map[string]struct {
		user users.User
		err  error
	}{
		"create platform owner with valid credentials": {
			user: users.User{
				Email:    "new-admin@example.com",
				Password: password,
			},
			err: nil,
		},
		"create platform owner with empty password": {
			user: users.User{
				Email: "empty-password-admin@example.com",
			},
			err: errors.ErrPasswordFormat,
		},
		"create platform owner with password that is too short": {
			user: users.User{
				Email:    "short-password-admin@example.com",
				Password: "short",
			},
			err: errors.ErrPasswordFormat,
		},
		"create platform owner with common password": {
			user: users.User{
				Email:    "common-password-admin@example.com",
				Password: "Password1!",
			},
			err: errors.ErrPasswordFormat,
		},
		"create platform owner with invalid e-mail": {
			user: users.User{
				Email:    wrong,
				Password: password,
			},
			err: errors.ErrMalformedEntity,
		},
		"create platform owner with empty e-mail": {
			user: users.User{
				Password: password,
			},
			err: errors.ErrMalformedEntity,
		},
		"existing platform owner with empty password": {
			user: users.User{
				Email: platformOwner.Email,
			},
			err: nil,
		},
		"promote existing user with empty password": {
			user: users.User{
				Email: user.Email,
			},
			err: nil,
		},
		"promote existing platform admin with empty password": {
			user: users.User{
				Email: platformAdmin.Email,
			},
			err: nil,
		},
	}

	for desc, tc := range cases {
		err := svc.RegisterPlatformOwner(context.Background(), tc.user)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", desc, tc.err, err))

		savedUser, retrieveErr := userRepo.RetrieveByEmail(context.Background(), tc.user.Email)

		if tc.err != nil {
			assert.True(t, errors.Contains(err, users.ErrInvalidPlatformOwnerCredentials), fmt.Sprintf("%s: expected %s got %s\n", desc, users.ErrInvalidPlatformOwnerCredentials, err))
			assert.True(t, errors.Contains(retrieveErr, dbutil.ErrNotFound), fmt.Sprintf("%s: expected %s got %s\n", desc, dbutil.ErrNotFound, retrieveErr))
			continue
		}

		require.Nil(t, retrieveErr, fmt.Sprintf("%s: expected user to be saved, got %s\n", desc, retrieveErr))

		role, err := authSvc.RetrieveRole(context.Background(), savedUser.ID)
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error retrieving role: %s\n", desc, err))
		assert.Equal(t, domain.PlatformOwner, role, fmt.Sprintf("%s: expected role %s got %s\n", desc, domain.PlatformOwner, role))
	}
}

func TestVerifyEmail(t *testing.T) {
	svc := newService()

	cases := []struct {
		desc         string
		verification users.EmailVerification
		err          error
	}{
		{
			desc:         "confirm valid verification",
			verification: verification,
			err:          nil,
		},
		{
			desc:         "confirm verification with already registered e-mail",
			verification: duplicateVerification,
			err:          dbutil.ErrConflict,
		},
		{
			desc:         "confirm expired verification",
			verification: expiredVerification,
			err:          users.ErrEmailVerificationExpired,
		},
		{
			desc:         "confirm verification with invalid token",
			verification: users.EmailVerification{Token: "7571b76e-9ce4-4128-a0d7-568f438b0e39", User: user},
			err:          errors.ErrAuthentication,
		},
	}

	for _, tc := range cases {
		_, err := svc.VerifyEmail(context.Background(), tc.verification.Token)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err))
	}
}

func TestLogin(t *testing.T) {
	svc := newService()

	cases := map[string]struct {
		user users.User
		err  error
	}{
		"login with good credentials": {
			user: registerUser,
			err:  nil,
		},
		"login with wrong e-mail": {
			user: users.User{
				Email:    wrong,
				Password: registerUser.Password,
			},
			err: errors.ErrAuthentication,
		},
		"login with wrong password": {
			user: users.User{
				Email:    registerUser.Email,
				Password: wrong,
			},
			err: errors.ErrAuthentication,
		},
		"login failed auth": {
			user: nonExistingUser,
			err:  errors.ErrAuthentication,
		},
	}

	for desc, tc := range cases {
		_, err := svc.Login(context.Background(), tc.user)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", desc, tc.err, err))
	}
}

func TestLoginPasswordForms(t *testing.T) {
	composed := "pässwörd-ünïcödé"
	legacyPassword := "12345678"
	decomposed := norm.NFD.String(composed)
	legacyUser := users.User{Email: "legacy@example.com", ID: "574106f7-030e-4881-8ab0-151195c29f97", Password: usmocks.LegacyHashPrefix + legacyPassword}
	legacyDecomposedUser := users.User{Email: "legacy-nfd@example.com", ID: "574106f7-030e-4881-8ab0-151195c29f98", Password: usmocks.LegacyHashPrefix + decomposed}
	oauthUser := users.User{Email: "oauth-only@example.com", ID: "574106f7-030e-4881-8ab0-151195c29f99"}
	unicodeUser := users.User{Email: "unicode@example.com", Password: composed}

	userRepo := usmocks.NewUserRepository([]users.User{legacyUser, legacyDecomposedUser, oauthUser})
	authSvc := mocks.NewAuthService(platformOwner.ID, []users.User{legacyUser, legacyDecomposedUser, oauthUser, unicodeUser}, nil)
	svc := users.New(userRepo, usmocks.NewEmailVerificationRepository(nil), usmocks.NewPlatformInvitesRepository(), usmocks.NewIdentityRepository(), usmocks.NewHasher(), usmocks.NewLegacyHasher(), authSvc, usmocks.NewEmailer(), idProvider, logger.NewMock(), users.Config{SelfRegisterEnabled: true, LoginRateLimit: defaultLoginRateLimit})

	_, err := svc.SelfRegister(context.Background(), unicodeUser, "")
	require.Nil(t, err, fmt.Sprintf("self register expected to succeed: %s", err))

	cases := []struct {
		desc string
		user users.User
		hash string
		err  error
	}{
		{
			desc: "login with composed form of password",
			user: unicodeUser,
			hash: composed,
			err:  nil,
		},
		{
			desc: "login with decomposed form of password",
			user: users.User{Email: unicodeUser.Email, Password: decomposed},
			hash: composed,
			err:  nil,
		},
		{
			desc: "login with legacy hash of password that does not meet the policy",
			user: users.User{Email: legacyUser.Email, Password: legacyPassword},
			hash: legacyPassword,
			err:  nil,
		},
		{
			desc: "login after legacy hash was replaced",
			user: users.User{Email: legacyUser.Email, Password: legacyPassword},
			hash: legacyPassword,
			err:  nil,
		},
		{
			desc: "login with wrong password and legacy hash",
			user: users.User{Email: legacyDecomposedUser.Email, Password: composed},
			hash: legacyDecomposedUser.Password,
			err:  errors.ErrAuthentication,
		},
		{
			desc: "login with legacy hash of password as received",
			user: users.User{Email: legacyDecomposedUser.Email, Password: decomposed},
			hash: composed,
			err:  nil,
		},
		{
			desc: "login with empty password",
			user: users.User{Email: legacyUser.Email},
			hash: legacyPassword,
			err:  errors.ErrAuthentication,
		},
		{
			desc: "login with user without password",
			user: users.User{Email: oauthUser.Email, Password: "any-password-at-all"},
			hash: "",
			err:  errors.ErrAuthentication,
		},
	}

	for _, tc := range cases {
		_, err := svc.Login(context.Background(), tc.user)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err))

		stored, err := userRepo.RetrieveByEmail(context.Background(), tc.user.Email)
		require.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		assert.Equal(t, tc.hash, stored.Password, fmt.Sprintf("%s: expected stored hash %s got %s", tc.desc, tc.hash, stored.Password))
	}
}

func TestRefresh(t *testing.T) {
	svc := newService()

	token, err := svc.Login(context.Background(), user)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	cases := map[string]struct {
		token string
		err   error
	}{
		"refresh with a valid token": {
			token: token,
			err:   nil,
		},
		"refresh with an invalid token": {
			token: wrong,
			err:   errors.ErrAuthentication,
		},
		"refresh with an empty token": {
			token: "",
			err:   errors.ErrAuthentication,
		},
	}

	for desc, tc := range cases {
		_, err := svc.RefreshToken(context.Background(), tc.token)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", desc, tc.err, err))
	}
}

func TestViewUser(t *testing.T) {
	svc := newService()

	token, err := svc.Login(context.Background(), user)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	platformOwnerToken, err := svc.Login(context.Background(), platformOwner)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	cases := map[string]struct {
		user   users.User
		token  string
		userID string
		err    error
	}{
		"view platform admin as platform owner": {
			user: users.User{
				ID:    platformAdmin.ID,
				Email: platformAdmin.Email,
				Role:  domain.PlatformAdmin,
			},
			token:  platformOwnerToken,
			userID: platformAdmin.ID,
			err:    nil,
		},
		"view user with authorized token": {
			user:   noPasswordUser,
			token:  token,
			userID: user.ID,
			err:    nil,
		},
		"view user with empty token": {
			user:   users.User{},
			token:  "",
			userID: registerUser.ID,
			err:    errors.ErrAuthentication,
		},
		"view user as unauthorized user": {
			user:   users.User{},
			token:  token,
			userID: registerUser.ID,
			err:    errors.ErrAuthorization,
		},
	}

	for desc, tc := range cases {
		user, err := svc.ViewUser(context.Background(), tc.token, tc.userID)
		assert.Equal(t, tc.user, user, fmt.Sprintf("%s: expected %v got %v\n", desc, tc.user, user))
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", desc, tc.err, err))
	}
}

func TestViewProfile(t *testing.T) {
	svc := newService()

	token, err := svc.Login(context.Background(), user)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	platformOwnerToken, err := svc.Login(context.Background(), platformOwner)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	platformAdminToken, err := svc.Login(context.Background(), platformAdmin)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	cases := map[string]struct {
		user  users.User
		token string
		err   error
	}{
		"valid token's user info": {
			user:  noPasswordUser,
			token: token,
			err:   nil,
		},
		"valid token's platform owner info": {
			user:  noPasswordPlatformOwner,
			token: platformOwnerToken,
			err:   nil,
		},
		"valid token's platform admin info": {
			user: users.User{
				Email: platformAdmin.Email,
				ID:    platformAdmin.ID,
				Role:  domain.PlatformAdmin,
			},
			token: platformAdminToken,
			err:   nil,
		},
		"invalid token's user info": {
			user:  users.User{},
			token: "",
			err:   errors.ErrAuthentication,
		},
	}

	for desc, tc := range cases {
		u, err := svc.ViewProfile(context.Background(), tc.token)
		assert.Equal(t, tc.user, u, fmt.Sprintf("%s: expected %s got %s\n", desc, tc.user, u))
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", desc, tc.err, err))
	}
}

// unauthenticatedAuth returns the gRPC status the auth client returns for an invalid token.
type unauthenticatedAuth struct {
	domain.AuthClient
}

func (unauthenticatedAuth) Authorize(context.Context, domain.AuthzReq) error {
	return status.Error(codes.Unauthenticated, "invalid token")
}

func TestListUsersWithUnauthenticatedToken(t *testing.T) {
	authSvc := unauthenticatedAuth{mocks.NewAuthService(platformOwner.ID, usersList, nil)}
	c := users.Config{PassMinLength: users.MinPasswordLength, LoginRateLimit: defaultLoginRateLimit}
	svc := users.New(
		usmocks.NewUserRepository(usersList),
		usmocks.NewEmailVerificationRepository(verificationsList),
		usmocks.NewPlatformInvitesRepository(),
		usmocks.NewIdentityRepository(),
		usmocks.NewHasher(),
		usmocks.NewLegacyHasher(),
		authSvc,
		usmocks.NewEmailer(),
		idProvider,
		logger.NewMock(),
		c,
	)

	_, err := svc.ListUsers(context.Background(), wrong, users.PageMetadata{Limit: 10})
	st, _ := status.FromError(err)
	msg := fmt.Sprintf("expected %s got %s\n", codes.Unauthenticated, st.Code())
	assert.Equal(t, codes.Unauthenticated, st.Code(), msg)
	msg = fmt.Sprintf("expected no %s in %s\n", errors.ErrAuthorization, err)
	assert.False(t, errors.Contains(err, errors.ErrAuthorization), msg)
}

func TestListUsers(t *testing.T) {
	svc := newService()

	token, err := svc.Login(context.Background(), platformOwner)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	unauthUserToken, err := svc.Login(context.Background(), unauthUser)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	page, err := svc.ListUsers(context.Background(), token, users.PageMetadata{})
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	totUser := page.Total

	var nUsers = uint64(userNum)

	for i := uint64(1); i <= nUsers; i++ {
		email := fmt.Sprintf("TestListUsers%d@example.com", i)
		user := users.User{
			Email:    email,
			Password: password,
		}
		_, err := svc.Register(context.Background(), token, user)
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	}
	totUser = totUser + nUsers

	cases := map[string]struct {
		token  string
		offset uint64
		limit  uint64
		email  string
		size   uint64
		err    error
	}{
		"list users with authorized token": {
			token: token,
			size:  totUser,
			err:   nil,
		},
		"list users with invalid token": {
			token: wrong,
			size:  0,
			err:   errors.ErrAuthentication,
		},
		"list users with empty token": {
			token: "",
			size:  0,
			err:   errors.ErrAuthentication,
		},
		"list users without permission": {
			token: unauthUserToken,
			size:  0,
			err:   errors.ErrAuthorization,
		},
		"list users with offset and limit": {
			token:  token,
			offset: 1,
			limit:  totUser,
			size:   totUser - 1,
			err:    nil,
		},
		"list last user": {
			token:  token,
			offset: totUser - 1,
			limit:  totUser,
			size:   1,
			err:    nil,
		},
		"list empty set": {
			token:  token,
			offset: totUser + 1,
			limit:  totUser,
			size:   0,
			err:    nil,
		},

		"list users with no limit": {
			token: token,
			limit: 0,
			size:  totUser,
			err:   nil,
		},
	}

	for desc, tc := range cases {
		pm := users.PageMetadata{
			Offset: tc.offset,
			Limit:  tc.limit,
			Email:  tc.email,
			Status: "all",
		}
		page, err := svc.ListUsers(context.Background(), tc.token, pm)
		size := uint64(len(page.Users))
		assert.Equal(t, tc.size, size, fmt.Sprintf("%s: expected size %d got %d\n", desc, tc.size, size))
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", desc, tc.err, err))
	}

	page, err = svc.ListUsers(context.Background(), token, users.PageMetadata{Status: "all"})
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	expected := map[string]string{
		platformOwner.ID: domain.PlatformOwner,
		platformAdmin.ID: domain.PlatformAdmin,
		user.ID:          "",
	}

	found := 0
	for _, u := range page.Users {
		role, ok := expected[u.ID]
		if !ok {
			continue
		}
		found++
		msg := fmt.Sprintf("list users: expected role %s for %s got %s\n", role, u.Email, u.Role)
		assert.Equal(t, role, u.Role, msg)
	}
	msg := fmt.Sprintf("list users: expected %d checked users got %d\n", len(expected), found)
	assert.Equal(t, len(expected), found, msg)
}

func TestUpdateUser(t *testing.T) {
	svc := newService()

	token, err := svc.Login(context.Background(), registerUser)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	registerUser.Metadata = map[string]any{"meta": "test"}

	cases := map[string]struct {
		user  users.User
		token string
		err   error
	}{
		"update user with valid token": {
			user:  registerUser,
			token: token,
			err:   nil,
		},
		"update user with invalid token": {
			user:  registerUser,
			token: "non-existent",
			err:   errors.ErrAuthentication,
		},
	}

	for desc, tc := range cases {
		err := svc.UpdateUser(context.Background(), tc.token, tc.user)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", desc, tc.err, err))
	}
}

func TestGenerateResetToken(t *testing.T) {
	svc := newService()

	cases := map[string]struct {
		email string
		err   error
	}{
		"valid user reset token":  {registerUser.Email, nil},
		"invalid user rest token": {nonExistingUser.Email, dbutil.ErrNotFound},
	}

	for desc, tc := range cases {
		err := svc.GenerateResetToken(context.Background(), tc.email, host)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", desc, tc.err, err))
	}
}

func TestChangePassword(t *testing.T) {
	svc := newService()
	userToken, _ := svc.Login(context.Background(), registerUser)
	platformOwnerToken, _ := svc.Login(context.Background(), platformOwner)
	platformAdminToken, _ := svc.Login(context.Background(), platformAdmin)

	err := svc.AssignAdminRole(context.Background(), platformOwnerToken, registerUser.ID)
	require.Nil(t, err, fmt.Sprintf("Assigning admin role expected to succeed: %s", err))

	cases := []struct {
		desc        string
		token       string
		email       string
		password    string
		oldPassword string
		err         error
	}{
		{
			desc:        "platform admin change platform owner password",
			token:       platformAdminToken,
			email:       platformOwner.Email,
			password:    newPassword,
			oldPassword: "",
			err:         errors.ErrAuthorization,
		},
		{
			desc:        "platform admin change platform admin password",
			token:       platformAdminToken,
			email:       registerUser.Email,
			password:    newPassword,
			oldPassword: "",
			err:         errors.ErrAuthorization,
		},
		{
			desc:        "platform admin change user password",
			token:       platformAdminToken,
			email:       user.Email,
			password:    newPassword,
			oldPassword: "",
			err:         nil,
		},
		{
			desc:        "valid user change password",
			token:       userToken,
			email:       "",
			password:    newPassword,
			oldPassword: registerUser.Password,
			err:         nil,
		},
		{
			desc:        "valid user change password with wrong password",
			token:       userToken,
			email:       "",
			password:    newPassword,
			oldPassword: "wrongpassword",
			err:         errors.ErrInvalidPassword,
		},
		{
			desc:        "valid user change password invalid token",
			token:       "",
			email:       "",
			password:    newPassword,
			oldPassword: registerUser.Password,
			err:         errors.ErrAuthentication,
		},
		{
			desc:        "valid platform owner change user password",
			token:       platformOwnerToken,
			email:       registerUser.Email,
			password:    newPassword,
			oldPassword: "",
			err:         nil,
		},
		{
			desc:        "valid platform owner change password with wrong email",
			token:       platformOwnerToken,
			email:       "wrongemail@example.com",
			password:    newPassword,
			oldPassword: "",
			err:         dbutil.ErrNotFound,
		},
		{
			desc:        "valid platform owner change password invalid token",
			token:       "",
			email:       registerUser.Email,
			password:    newPassword,
			oldPassword: "",
			err:         errors.ErrAuthentication,
		},
		{
			desc:        "valid platform owner change user password to common password",
			token:       platformOwnerToken,
			email:       registerUser.Email,
			password:    "1q2w3e4r5t6y7u8i",
			oldPassword: "",
			err:         errors.ErrPasswordFormat,
		},
	}

	for _, tc := range cases {
		err := svc.ChangePassword(context.Background(), tc.token, tc.email, tc.password, tc.oldPassword)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err))
	}
}

func TestResetPassword(t *testing.T) {
	svc := newService()
	authSvc := mocks.NewAuthService("", []users.User{registerUser}, nil)

	resetToken, err := authSvc.Issue(context.Background(), registerUser.ID, registerUser.Email, domain.RecoveryKey)
	assert.Nil(t, err, fmt.Sprintf("Generating reset token expected to succeed: %s", err))

	loginToken, err := authSvc.Issue(context.Background(), registerUser.ID, registerUser.Email, domain.LoginKey)
	assert.Nil(t, err, fmt.Sprintf("Generating login token expected to succeed: %s", err))

	apiToken, err := authSvc.Issue(context.Background(), registerUser.ID, registerUser.Email, domain.APIKey)
	assert.Nil(t, err, fmt.Sprintf("Generating API token expected to succeed: %s", err))

	cases := map[string]struct {
		token    string
		password string
		err      error
	}{
		"valid user reset password ": {
			token:    resetToken,
			password: newPassword,
			err:      nil,
		},
		"reset password with weak password": {
			token:    resetToken,
			password: "register-user-pass",
			err:      errors.ErrPasswordFormat,
		},
		"invalid user reset password ": {
			token:    "",
			password: newPassword,
			err:      errors.ErrAuthentication,
		},
		"reset password with login token": {
			token:    loginToken,
			password: newPassword,
			err:      errors.ErrAuthentication,
		},
		"reset password with API token": {
			token:    apiToken,
			password: newPassword,
			err:      errors.ErrAuthentication,
		},
	}

	for desc, tc := range cases {
		err := svc.ResetPassword(context.Background(), tc.token, tc.password)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", desc, tc.err, err))
	}
}

func TestSendPasswordReset(t *testing.T) {
	svc := newService()
	token, _ := svc.Login(context.Background(), registerUser)

	cases := map[string]struct {
		token string
		email string
		err   error
	}{
		"valid user reset password ": {token, registerUser.Email, nil},
	}

	for desc, tc := range cases {
		err := svc.SendPasswordReset(context.Background(), host, tc.email, tc.token)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", desc, tc.err, err))

	}
}

func TestEnableUser(t *testing.T) {
	svc := newService()

	tokenPlatformOwner, err := svc.Login(context.Background(), platformOwner)
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	tokenUser, err := svc.Login(context.Background(), user)
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	tokenPlatformAdmin, err := svc.Login(context.Background(), platformAdmin)
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	err = svc.AssignAdminRole(context.Background(), tokenPlatformOwner, unauthUser.ID)
	require.Nil(t, err, fmt.Sprintf("Assigning admin role expected to succeed: %s", err))

	err = svc.DisableUser(context.Background(), tokenPlatformOwner, registerUser.ID)
	require.Nil(t, err, fmt.Sprintf("Disabling user expected to succeed: %s", err))

	// Rejected cases run first, so enabling as admin proves they left the user disabled.
	cases := []struct {
		desc  string
		token string
		id    string
		err   error
	}{
		{"enable user as non-admin user", tokenUser, registerUser.ID, errors.ErrAuthorization},
		{"enable platform owner as platform admin", tokenPlatformAdmin, platformOwner.ID, errors.ErrAuthorization},
		{"enable platform admin as platform admin", tokenPlatformAdmin, unauthUser.ID, errors.ErrAuthorization},
		{"enable user with invalid token", wrong, registerUser.ID, errors.ErrAuthentication},
		{"enable non-existing user as platform owner", tokenPlatformOwner, wrong, dbutil.ErrNotFound},
		{"enable user as platform owner", tokenPlatformOwner, registerUser.ID, nil},
		{"enable already enabled user as platform owner", tokenPlatformOwner, registerUser.ID, users.ErrAlreadyEnabledUser},
	}

	for _, tc := range cases {
		err := svc.EnableUser(context.Background(), tc.token, tc.id)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err))
	}
}

func TestDisableUser(t *testing.T) {
	authSvc := mocks.NewAuthService(platformOwner.ID, usersList, nil)
	c := users.Config{PassMinLength: users.MinPasswordLength, LoginRateLimit: defaultLoginRateLimit}
	svc := users.New(
		usmocks.NewUserRepository(usersList),
		usmocks.NewEmailVerificationRepository(verificationsList),
		usmocks.NewPlatformInvitesRepository(),
		usmocks.NewIdentityRepository(),
		usmocks.NewHasher(),
		usmocks.NewLegacyHasher(),
		authSvc,
		usmocks.NewEmailer(),
		idProvider,
		logger.NewMock(),
		c,
	)

	tokenPlatformOwner, err := svc.Login(context.Background(), platformOwner)
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	tokenUser, err := svc.Login(context.Background(), user)
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	tokenPlatformAdmin, err := svc.Login(context.Background(), platformAdmin)
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	err = svc.AssignAdminRole(context.Background(), tokenPlatformOwner, registerUser.ID)
	require.Nil(t, err, fmt.Sprintf("Assigning admin role expected to succeed: %s", err))

	disabledUserKey, err := authSvc.Issue(
		context.Background(),
		unauthUser.ID,
		unauthUser.Email,
		domain.APIKey,
	)
	require.Nil(t, err, fmt.Sprintf("Issuing API key expected to succeed: %s", err))

	// Rejected cases run first, so disabling as admin proves they left the user enabled.
	cases := []struct {
		desc  string
		token string
		id    string
		err   error
	}{
		{"disable admin as non-admin user", tokenUser, platformOwner.ID, errors.ErrAuthorization},
		{"disable platform owner as platform admin", tokenPlatformAdmin, platformOwner.ID, errors.ErrAuthorization},
		{"disable platform admin as platform admin", tokenPlatformAdmin, registerUser.ID, errors.ErrAuthorization},
		{"disable user as non-admin user", tokenUser, registerUser.ID, errors.ErrAuthorization},
		{"disable user with invalid token", wrong, registerUser.ID, errors.ErrAuthentication},
		{"disable non-existing user as platform owner", tokenPlatformOwner, wrong, dbutil.ErrNotFound},
		{"disable platform admin as platform owner", tokenPlatformOwner, registerUser.ID, users.ErrPlatformRoleAssigned},
		{"disable self as platform owner", tokenPlatformOwner, platformOwner.ID, users.ErrPlatformRoleAssigned},
		{"disable user as platform owner", tokenPlatformOwner, unauthUser.ID, nil},
		{"disable already disabled user as platform owner", tokenPlatformOwner, unauthUser.ID, users.ErrAlreadyDisabledUser},
		{"disable user as platform admin", tokenPlatformAdmin, user.ID, nil},
	}

	for _, tc := range cases {
		err := svc.DisableUser(context.Background(), tc.token, tc.id)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err))
	}

	// A disabled user who still has an API key loses it when disabled again.
	remainingKey, err := authSvc.Issue(context.Background(), user.ID, user.Email, domain.APIKey)
	require.Nil(t, err, fmt.Sprintf("Issuing API key expected to succeed: %s", err))

	err = svc.DisableUser(context.Background(), tokenPlatformOwner, user.ID)
	msg := fmt.Sprintf(
		"disable already disabled user with API key: expected %s got %s\n",
		users.ErrAlreadyDisabledUser,
		err,
	)
	assert.True(t, errors.Contains(err, users.ErrAlreadyDisabledUser), msg)

	for _, key := range []string{disabledUserKey, remainingKey} {
		_, err = authSvc.Identify(context.Background(), key)
		msg = fmt.Sprintf(
			"identify with API key of disabled user: expected %s got %s\n",
			errors.ErrAuthentication,
			err,
		)
		assert.True(t, errors.Contains(err, errors.ErrAuthentication), msg)
	}
}

func TestImpersonate(t *testing.T) {
	svc := newService()

	tokenPlatformOwner, err := svc.Login(context.Background(), platformOwner)
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	tokenPlatformAdmin, err := svc.Login(context.Background(), platformAdmin)
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	tokenUser, err := svc.Login(context.Background(), user)
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	err = svc.DisableUser(context.Background(), tokenPlatformOwner, registerUser.ID)
	require.Nil(t, err, fmt.Sprintf("Disabling user expected to succeed: %s", err))

	err = svc.AssignAdminRole(context.Background(), tokenPlatformOwner, unauthUser.ID)
	require.Nil(t, err, fmt.Sprintf("Assigning admin role expected to succeed: %s", err))

	impersonatedToken, err := svc.Impersonate(context.Background(), tokenPlatformOwner, user.ID)
	require.Nil(t, err, fmt.Sprintf("Impersonating user expected to succeed: %s", err))

	cases := []struct {
		desc  string
		token string
		id    string
		err   error
	}{
		{"impersonate user as platform owner", tokenPlatformOwner, user.ID, nil},
		{"impersonate user as regular user", tokenUser, unauthUser.ID, errors.ErrAuthorization},
		{"impersonate user with invalid token", wrong, user.ID, errors.ErrAuthentication},
		{"impersonate self as platform owner", tokenPlatformOwner, platformOwner.ID, errors.ErrAuthorization},
		{"impersonate non-existing user as platform owner", tokenPlatformOwner, wrong, dbutil.ErrNotFound},
		{"impersonate disabled user as platform owner", tokenPlatformOwner, registerUser.ID, users.ErrDisabledUser},
		{"impersonate user from an impersonated session", impersonatedToken, unauthUser.ID, errors.ErrAuthorization},
		{"impersonate user as platform admin", tokenPlatformAdmin, user.ID, nil},
		{"impersonate platform owner as platform admin", tokenPlatformAdmin, platformOwner.ID, errors.ErrAuthorization},
		{"impersonate platform admin as platform admin", tokenPlatformAdmin, unauthUser.ID, errors.ErrAuthorization},
		{"impersonate platform admin as platform owner", tokenPlatformOwner, unauthUser.ID, nil},
	}

	for _, tc := range cases {
		token, err := svc.Impersonate(context.Background(), tc.token, tc.id)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err))
		if tc.err != nil {
			continue
		}

		profile, err := svc.ViewProfile(context.Background(), token)
		require.Nil(t, err, fmt.Sprintf("%s: viewing profile expected to succeed: %s", tc.desc, err))
		assert.Equal(t, tc.id, profile.ID, fmt.Sprintf("%s: expected user id %s got %s\n", tc.desc, tc.id, profile.ID))
	}
}

func TestAssignAdminRole(t *testing.T) {
	svc := newService()

	tokenPlatformOwner, err := svc.Login(context.Background(), platformOwner)
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	tokenPlatformAdmin, err := svc.Login(context.Background(), platformAdmin)
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	tokenUser, err := svc.Login(context.Background(), user)
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	err = svc.DisableUser(context.Background(), tokenPlatformOwner, unauthUser.ID)
	require.Nil(t, err, fmt.Sprintf("Disabling user expected to succeed: %s", err))

	cases := []struct {
		desc  string
		token string
		id    string
		err   error
	}{
		{
			desc:  "assign admin role as non-admin user",
			token: tokenUser,
			id:    registerUser.ID,
			err:   errors.ErrAuthorization,
		},
		{
			desc:  "assign admin role as platform admin",
			token: tokenPlatformAdmin,
			id:    registerUser.ID,
			err:   errors.ErrAuthorization,
		},
		{
			desc:  "assign admin role with invalid token",
			token: wrong,
			id:    registerUser.ID,
			err:   errors.ErrAuthentication,
		},
		{
			desc:  "assign admin role to non-existing user",
			token: tokenPlatformOwner,
			id:    wrong,
			err:   dbutil.ErrNotFound,
		},
		{
			desc:  "assign admin role to disabled user",
			token: tokenPlatformOwner,
			id:    unauthUser.ID,
			err:   users.ErrDisabledUser,
		},
		{
			desc:  "assign admin role to platform owner",
			token: tokenPlatformOwner,
			id:    platformOwner.ID,
			err:   users.ErrPlatformRoleAssigned,
		},
		{
			desc:  "assign admin role as platform owner",
			token: tokenPlatformOwner,
			id:    registerUser.ID,
			err:   nil,
		},
		{
			desc:  "assign admin role to platform admin",
			token: tokenPlatformOwner,
			id:    registerUser.ID,
			err:   users.ErrPlatformRoleAssigned,
		},
	}

	for _, tc := range cases {
		err := svc.AssignAdminRole(context.Background(), tc.token, tc.id)
		msg := fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err)
		assert.True(t, errors.Contains(err, tc.err), msg)
	}

	tokenRegisterUser, err := svc.Login(context.Background(), registerUser)
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	u, err := svc.ViewProfile(context.Background(), tokenRegisterUser)
	require.Nil(t, err, fmt.Sprintf("Viewing profile expected to succeed: %s", err))
	msg := fmt.Sprintf("expected role %s got %s\n", domain.PlatformAdmin, u.Role)
	assert.Equal(t, domain.PlatformAdmin, u.Role, msg)

	err = svc.DisableUser(context.Background(), tokenRegisterUser, user.ID)
	msg = fmt.Sprintf("disable user as assigned platform admin: unexpected error %s\n", err)
	assert.Nil(t, err, msg)
}

func TestUnassignAdminRole(t *testing.T) {
	svc := newService()

	tokenPlatformOwner, err := svc.Login(context.Background(), platformOwner)
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	tokenPlatformAdmin, err := svc.Login(context.Background(), platformAdmin)
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	tokenUser, err := svc.Login(context.Background(), user)
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	impersonatedToken, err := svc.Impersonate(context.Background(), tokenPlatformAdmin, user.ID)
	require.Nil(t, err, fmt.Sprintf("Impersonating user expected to succeed: %s", err))

	cases := []struct {
		desc  string
		token string
		id    string
		err   error
	}{
		{
			desc:  "unassign admin role as non-admin user",
			token: tokenUser,
			id:    platformAdmin.ID,
			err:   errors.ErrAuthorization,
		},
		{
			desc:  "unassign admin role as platform admin",
			token: tokenPlatformAdmin,
			id:    platformAdmin.ID,
			err:   errors.ErrAuthorization,
		},
		{
			desc:  "unassign admin role with invalid token",
			token: wrong,
			id:    platformAdmin.ID,
			err:   errors.ErrAuthentication,
		},
		{
			desc:  "unassign admin role from platform owner",
			token: tokenPlatformOwner,
			id:    platformOwner.ID,
			err:   errors.ErrAuthorization,
		},
		{
			desc:  "unassign admin role from regular user",
			token: tokenPlatformOwner,
			id:    user.ID,
			err:   users.ErrNotPlatformAdmin,
		},
		{
			desc:  "unassign admin role as platform owner",
			token: tokenPlatformOwner,
			id:    platformAdmin.ID,
			err:   nil,
		},
		{
			desc:  "unassign already unassigned admin role",
			token: tokenPlatformOwner,
			id:    platformAdmin.ID,
			err:   users.ErrNotPlatformAdmin,
		},
	}

	for _, tc := range cases {
		err := svc.UnassignAdminRole(context.Background(), tc.token, tc.id)
		msg := fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err)
		assert.True(t, errors.Contains(err, tc.err), msg)
	}

	err = svc.DisableUser(context.Background(), tokenPlatformAdmin, user.ID)
	msg := fmt.Sprintf(
		"disable user as unassigned platform admin: expected %s got %s\n",
		errors.ErrAuthorization,
		err,
	)
	assert.True(t, errors.Contains(err, errors.ErrAuthorization), msg)

	_, err = svc.ViewProfile(context.Background(), impersonatedToken)
	msg = fmt.Sprintf(
		"view profile in session impersonated by unassigned platform admin: expected %s got %s\n",
		errors.ErrAuthentication,
		err,
	)
	assert.True(t, errors.Contains(err, errors.ErrAuthentication), msg)
}

func TestBackup(t *testing.T) {
	svc := newService()

	tokenPlatformOwner, err := svc.Login(context.Background(), platformOwner)
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	tokenPlatformAdmin, err := svc.Login(context.Background(), platformAdmin)
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	cases := []struct {
		desc  string
		token string
		err   error
	}{
		{
			desc:  "backup as platform admin",
			token: tokenPlatformAdmin,
			err:   errors.ErrAuthorization,
		},
		{
			desc:  "backup with invalid token",
			token: wrong,
			err:   errors.ErrAuthentication,
		},
		{
			desc:  "backup as platform owner",
			token: tokenPlatformOwner,
			err:   nil,
		},
	}

	for _, tc := range cases {
		_, _, _, err := svc.Backup(context.Background(), tc.token)
		msg := fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err)
		assert.True(t, errors.Contains(err, tc.err), msg)
	}
}

func TestRestore(t *testing.T) {
	userRepo := usmocks.NewUserRepository(usersList)
	verificationRepo := usmocks.NewEmailVerificationRepository(verificationsList)
	invitesRepo := usmocks.NewPlatformInvitesRepository()
	identityRepo := usmocks.NewIdentityRepository()
	authSvc := mocks.NewAuthService(platformOwner.ID, usersList, nil)
	config := users.Config{
		PassMinLength:  users.MinPasswordLength,
		LoginRateLimit: defaultLoginRateLimit,
	}
	svc := users.New(
		userRepo,
		verificationRepo,
		invitesRepo,
		identityRepo,
		usmocks.NewHasher(),
		usmocks.NewLegacyHasher(),
		authSvc,
		usmocks.NewEmailer(),
		idProvider,
		logger.NewMock(),
		config,
	)

	tokenPlatformOwner, err := svc.Login(context.Background(), platformOwner)
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	tokenPlatformAdmin, err := svc.Login(context.Background(), platformAdmin)
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	tokenUser, err := svc.Login(context.Background(), user)
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	cases := []struct {
		desc          string
		token         string
		platformOwner users.User
		err           error
	}{
		{
			desc:          "restore as non-admin user",
			token:         tokenUser,
			platformOwner: noPasswordPlatformOwner,
			err:           errors.ErrAuthorization,
		},
		{
			desc:  "restore as platform admin",
			token: tokenPlatformAdmin,
			err:   errors.ErrAuthorization,
		},
		{
			desc:          "restore with invalid token",
			token:         wrong,
			platformOwner: noPasswordPlatformOwner,
			err:           errors.ErrAuthentication,
		},
		{
			desc:          "restore backup of existing platform owner",
			token:         tokenPlatformOwner,
			platformOwner: noPasswordPlatformOwner,
			err:           nil,
		},
		{
			desc:          "restore backup of platform owner with another email",
			token:         tokenPlatformOwner,
			platformOwner: backupPlatformOwnerOtherEmail,
			err:           nil,
		},
		{
			desc:          "restore backup of already restored platform owner with another email",
			token:         tokenPlatformOwner,
			platformOwner: backupPlatformOwnerOtherEmail,
			err:           dbutil.ErrConflict,
		},
	}

	for _, tc := range cases {
		err := svc.Restore(context.Background(), tc.token, tc.platformOwner, nil, nil)
		msg := fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err)
		assert.True(t, errors.Contains(err, tc.err), msg)
	}

	platformOwnerProfile, err := svc.ViewProfile(context.Background(), tokenPlatformOwner)
	require.Nil(t, err, fmt.Sprintf("Viewing profile expected to succeed: %s", err))
	msg := fmt.Sprintf("expected role %s got %s\n", domain.PlatformOwner, platformOwnerProfile.Role)
	assert.Equal(t, domain.PlatformOwner, platformOwnerProfile.Role, msg)

	_, err = userRepo.RetrieveByID(context.Background(), backupPlatformOwnerOtherEmail.ID)
	assert.Nil(t, err, fmt.Sprintf("retrieve restored platform owner with another email: unexpected error %s\n", err))

	role, err := authSvc.RetrieveRole(context.Background(), backupPlatformOwnerOtherEmail.ID)
	require.Nil(t, err, fmt.Sprintf("Retrieving role expected to succeed: %s", err))
	assert.Equal(t, "", role, fmt.Sprintf("expected empty role got %s\n", role))

	err = svc.Restore(context.Background(), tokenPlatformOwner, backupPlatformOwnerOtherID, nil, nil)
	require.Nil(t, err, fmt.Sprintf("Restoring backup of platform owner with another ID expected to succeed: %s", err))

	roles := map[string]string{
		platformOwner.ID:              "",
		backupPlatformOwnerOtherID.ID: domain.PlatformOwner,
	}

	for id, expected := range roles {
		role, err := authSvc.RetrieveRole(context.Background(), id)
		require.Nil(t, err, fmt.Sprintf("Retrieving role expected to succeed: %s", err))
		assert.Equal(t, expected, role, fmt.Sprintf("%s: expected role %s got %s\n", id, expected, role))
	}
}

func TestCreatePlatformInvite(t *testing.T) {
	svc := newService()
	tokenPlatformOwner, err := svc.Login(context.Background(), platformOwner)
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	tokenUser, err := svc.Login(context.Background(), user)
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	existingInvite, err := svc.CreatePlatformInvite(context.Background(), tokenPlatformOwner, inviteRedirectPath, "existingUser@example.com", auth.OrgInvite{})
	assert.Nil(t, err, fmt.Sprintf("Creating platform invite expected to succeed: %s", err))

	cases := map[string]struct {
		token string
		email string
		err   error
	}{
		"create valid platform invite":                               {tokenPlatformOwner, "newUser@example.com", nil},
		"create platform invite towards reigstered user to platform": {tokenPlatformOwner, existingInvite.InviteeEmail, dbutil.ErrConflict},
		"create platform invite as regular user":                     {tokenUser, "brandNewUser@example.com", errors.ErrAuthorization},
	}

	for desc, tc := range cases {
		_, err := svc.CreatePlatformInvite(context.Background(), tc.token, inviteRedirectPath, tc.email, auth.OrgInvite{})
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", desc, tc.err, err))
	}
}

// failingRevokeAuth fails to revoke dormant org invites.
type failingRevokeAuth struct {
	domain.AuthClient
}

func (failingRevokeAuth) RevokeDormantOrgInvite(context.Context, string, string) error {
	return dbutil.ErrUpdateEntity
}

func TestRevokePlatformInvite(t *testing.T) {
	svc := newService()
	tokenPlatformOwner, err := svc.Login(context.Background(), platformOwner)
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	tokenUser, err := svc.Login(context.Background(), user)
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	pendingInvite, err := svc.CreatePlatformInvite(context.Background(), tokenPlatformOwner, inviteRedirectPath, "test1@example.com", auth.OrgInvite{})
	assert.Nil(t, err, fmt.Sprintf("Creating platform invite expected to succeed: %s", err))

	acceptedInvite, err := svc.CreatePlatformInvite(context.Background(), tokenPlatformOwner, inviteRedirectPath, "test2@example.com", auth.OrgInvite{})
	assert.Nil(t, err, fmt.Sprintf("Creating platform invite expected to succeed: %s", err))
	_, err = svc.RegisterByInvite(context.Background(), users.User{Email: acceptedInvite.InviteeEmail, Password: password}, acceptedInvite.ID, inviteRedirectPath)
	assert.Nil(t, err, fmt.Sprintf("Registering by platform invite expected to succeed: %s", err))

	cases := map[string]struct {
		token    string
		inviteID string
		err      error
	}{
		"revoke pending platform invite":          {tokenPlatformOwner, pendingInvite.ID, nil},
		"revoke already accepted platform invite": {tokenPlatformOwner, acceptedInvite.ID, apiutil.ErrInvalidInviteState},
		"revoke platform invite as regular user":  {tokenUser, pendingInvite.ID, errors.ErrAuthorization},
	}

	for desc, tc := range cases {
		err := svc.RevokePlatformInvite(context.Background(), tc.token, tc.inviteID)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", desc, tc.err, err))
	}

	failingSvc := users.New(
		usmocks.NewUserRepository(usersList),
		usmocks.NewEmailVerificationRepository(verificationsList),
		usmocks.NewPlatformInvitesRepository(),
		usmocks.NewIdentityRepository(),
		usmocks.NewHasher(),
		usmocks.NewLegacyHasher(),
		failingRevokeAuth{mocks.NewAuthService(platformOwner.ID, usersList, nil)},
		usmocks.NewEmailer(),
		idProvider,
		logger.NewMock(),
		users.Config{InviteDuration: inviteDuration},
	)

	invite, err := failingSvc.CreatePlatformInvite(context.Background(), platformOwner.Email, inviteRedirectPath, "test3@example.com", auth.OrgInvite{})
	require.Nil(t, err, fmt.Sprintf("Creating platform invite expected to succeed: %s", err))

	desc := "revoke platform invite with failed org invite revoke"
	err = failingSvc.RevokePlatformInvite(context.Background(), platformOwner.Email, invite.ID)
	msg := fmt.Sprintf("%s: expected %s got %s\n", desc, dbutil.ErrUpdateEntity, err)
	assert.True(t, errors.Contains(err, dbutil.ErrUpdateEntity), msg)

	invite, err = failingSvc.ViewPlatformInvite(context.Background(), invite.ID)
	require.Nil(t, err, fmt.Sprintf("Viewing platform invite expected to succeed: %s", err))
	msg = fmt.Sprintf("%s: expected state %s got %s\n", desc, users.InviteStatePending, invite.State)
	assert.Equal(t, users.InviteStatePending, invite.State, msg)
}

func TestViewPlatformInvite(t *testing.T) {
	svc := newService()
	tokenPlatformOwner, err := svc.Login(context.Background(), platformOwner)
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	pendingInvite, err := svc.CreatePlatformInvite(context.Background(), tokenPlatformOwner, inviteRedirectPath, "test1@example.com", auth.OrgInvite{})
	assert.Nil(t, err, fmt.Sprintf("Creating platform invite expected to succeed: %s", err))

	cases := map[string]struct {
		inviteID string
		err      error
	}{
		"view platform invite":                 {pendingInvite.ID, nil},
		"view platform invite with invalid id": {"invalid-id", dbutil.ErrNotFound},
	}

	for desc, tc := range cases {
		_, err := svc.ViewPlatformInvite(context.Background(), tc.inviteID)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", desc, tc.err, err))
	}
}

func TestListPlatformInvites(t *testing.T) {
	svc := newService()
	tokenPlatformOwner, err := svc.Login(context.Background(), platformOwner)
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	tokenUser, err := svc.Login(context.Background(), user)
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	n := uint64(10)

	for i := uint64(0); i < n; i++ {
		_, err := svc.CreatePlatformInvite(context.Background(), tokenPlatformOwner, inviteRedirectPath, fmt.Sprintf("test%d@example.com", i), auth.OrgInvite{})
		assert.Nil(t, err, fmt.Sprintf("Creating platform invite expected to succeed: %s", err))
	}

	cases := map[string]struct {
		token string
		pm    users.PageMetadata
		size  uint64
		err   error
	}{
		"list platform invites":                 {tokenPlatformOwner, users.PageMetadata{Limit: n}, n, nil},
		"list half platform invites":            {tokenPlatformOwner, users.PageMetadata{Limit: n / 2}, n / 2, nil},
		"list last platform invite":             {tokenPlatformOwner, users.PageMetadata{Limit: 1, Offset: n - 1}, 1, nil},
		"list platform invites as regular user": {tokenUser, users.PageMetadata{}, 0, errors.ErrAuthorization},
	}

	for desc, tc := range cases {
		invitesPage, err := svc.ListPlatformInvites(context.Background(), tc.token, tc.pm)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", desc, tc.err, err))
		assert.Equal(t, tc.size, uint64(len(invitesPage.Invites)), fmt.Sprintf("%s: expected size %d got %d\n", desc, tc.size, invitesPage.Total))
	}
}

func TestValidatePlatformInvite(t *testing.T) {
	svc := newService()
	tokenPlatformOwner, err := svc.Login(context.Background(), platformOwner)
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	pendingInvite, err := svc.CreatePlatformInvite(context.Background(), tokenPlatformOwner, inviteRedirectPath, "test1@example.com", auth.OrgInvite{})
	assert.Nil(t, err, fmt.Sprintf("Creating platform invite expected to succeed: %s", err))

	pendingInvite2, err := svc.CreatePlatformInvite(context.Background(), tokenPlatformOwner, inviteRedirectPath, "test11@example.com", auth.OrgInvite{})
	assert.Nil(t, err, fmt.Sprintf("Creating platform invite expected to succeed: %s", err))

	revokedInvite, err := svc.CreatePlatformInvite(context.Background(), tokenPlatformOwner, inviteRedirectPath, "test2@example.com", auth.OrgInvite{})
	assert.Nil(t, err, fmt.Sprintf("Creating platform invite expected to succeed: %s", err))
	err = svc.RevokePlatformInvite(context.Background(), tokenPlatformOwner, revokedInvite.ID)
	assert.Nil(t, err, fmt.Sprintf("Revoking platform invite expected to succeed: %s", err))

	acceptedInvite, err := svc.CreatePlatformInvite(context.Background(), tokenPlatformOwner, inviteRedirectPath, "test3@example.com", auth.OrgInvite{})
	assert.Nil(t, err, fmt.Sprintf("Creating platform invite expected to succeed: %s", err))
	_, err = svc.RegisterByInvite(context.Background(), users.User{Email: acceptedInvite.InviteeEmail, Password: password}, acceptedInvite.ID, inviteRedirectPath)
	assert.Nil(t, err, fmt.Sprintf("Registering by platform invite expected to succeed: %s", err))

	cases := map[string]struct {
		inviteID string
		email    string
		err      error
	}{
		"validate pending platform invite with matching email":           {pendingInvite.ID, pendingInvite.InviteeEmail, nil},
		"validate pending platform invite with non-matching email":       {pendingInvite2.ID, "random@email.com", errors.ErrAuthorization},
		"validate revoked platform invite with matching email":           {revokedInvite.ID, revokedInvite.InviteeEmail, errors.ErrAuthorization},
		"validate already accepted platform invite with arbitrary email": {acceptedInvite.ID, "random@email.com", errors.ErrAuthorization},
	}

	for desc, tc := range cases {
		err := svc.ValidatePlatformInvite(context.Background(), tc.inviteID, tc.email)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", desc, tc.err, err))
	}
}

func TestRegisterByInvite(t *testing.T) {
	svc := newService()
	tokenPlatformOwner, err := svc.Login(context.Background(), platformOwner)
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	invite, err := svc.CreatePlatformInvite(context.Background(), tokenPlatformOwner, inviteRedirectPath, "invitee@example.com", auth.OrgInvite{})
	assert.Nil(t, err, fmt.Sprintf("Creating platform invite expected to succeed: %s", err))

	cases := []struct {
		desc     string
		password string
		state    string
		err      error
	}{
		{
			desc:     "register by invite with too short password",
			password: "short",
			state:    users.InviteStatePending,
			err:      errors.ErrPasswordFormat,
		},
		{
			desc:     "register by invite after failed registration",
			password: password,
			state:    users.InviteStateAccepted,
			err:      nil,
		},
		{
			desc:     "register by already accepted invite",
			password: password,
			state:    users.InviteStateAccepted,
			err:      dbutil.ErrConflict,
		},
	}

	for _, tc := range cases {
		_, err := svc.RegisterByInvite(context.Background(), users.User{Email: invite.InviteeEmail, Password: tc.password}, invite.ID, inviteRedirectPath)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err))

		inv, err := svc.ViewPlatformInvite(context.Background(), invite.ID)
		assert.Nil(t, err, fmt.Sprintf("%s: viewing platform invite expected to succeed: %s", tc.desc, err))
		assert.Equal(t, tc.state, inv.State, fmt.Sprintf("%s: expected invite state %s got %s\n", tc.desc, tc.state, inv.State))
	}
}

func TestOAuthLogin(t *testing.T) {
	svc := newService()

	cases := []struct {
		desc          string
		provider      string
		stateNotEmpty bool
		err           error
	}{
		{
			desc:          "oauth login with google provider",
			provider:      users.GoogleProvider,
			stateNotEmpty: true,
			err:           nil,
		},
		{
			desc:          "oauth login with github provider",
			provider:      users.GitHubProvider,
			stateNotEmpty: true,
			err:           nil,
		},
		{
			desc:          "oauth login with unconfigured oidc provider",
			provider:      users.OIDCProvider,
			stateNotEmpty: false,
			err:           apiutil.ErrInvalidProvider,
		},
		{
			desc:          "oauth login with unknown provider",
			provider:      "unknown",
			stateNotEmpty: false,
			err:           apiutil.ErrInvalidProvider,
		},
	}

	for _, tc := range cases {
		data, err := svc.OAuthLogin(tc.provider)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected err %s got %s\n", tc.desc, tc.err, err))
		assert.Equal(t, tc.stateNotEmpty, data.State != "", fmt.Sprintf("%s: expected state non-empty=%v\n", tc.desc, tc.stateNotEmpty))
	}

	data1, err := svc.OAuthLogin(users.GoogleProvider)
	require.Nil(t, err)
	data2, err := svc.OAuthLogin(users.GoogleProvider)
	require.Nil(t, err)
	assert.NotEqual(t, data1.State, data2.State, "each OAuthLogin call must generate a unique state")
}

func TestOAuthCallback(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"access_token": "valid-access-token", "token_type": "Bearer", "expires_in": 3600})
	})
	mux.HandleFunc("/google/userinfo", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"id": "new-google-provider-id", "email": "new-google-user@example.com", "verified_email": true})
	})
	mux.HandleFunc("/github/user", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"id": 99999})
	})
	mux.HandleFunc("/github/emails", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]map[string]any{{"email": "new-github-user@example.com", "primary": true, "verified": true}})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	svc := newService(srv)

	verifier := oauth2.GenerateVerifier()

	cases := []struct {
		desc                string
		provider            string
		code                string
		verifier            string
		err                 error
		redirectURLContains string
	}{
		{
			desc:                "callback creates new google user and returns login redirect",
			provider:            users.GoogleProvider,
			code:                "valid-code",
			verifier:            verifier,
			redirectURLContains: "token=",
		},
		{
			desc:                "callback creates new github user and returns login redirect",
			provider:            users.GitHubProvider,
			code:                "valid-code",
			verifier:            verifier,
			redirectURLContains: "token=",
		},
		{
			desc:                "callback authenticates already-linked google user",
			provider:            users.GoogleProvider,
			code:                "valid-code",
			verifier:            verifier,
			redirectURLContains: "token=",
		},
		{
			desc:     "callback with unknown provider returns error",
			provider: "unknown",
			code:     "valid-code",
			verifier: verifier,
			err:      apiutil.ErrInvalidProvider,
		},
	}

	for _, tc := range cases {
		res, err := svc.OAuthCallback(context.Background(), users.OAuthCallbackData{
			Provider: tc.provider,
			Code:     tc.code,
			Verifier: tc.verifier,
		})
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected err %s got %s\n", tc.desc, tc.err, err))
		if tc.redirectURLContains != "" {
			assert.Contains(t, res.RedirectURL, tc.redirectURLContains, fmt.Sprintf("%s: redirect URL should contain %q\n", tc.desc, tc.redirectURLContains))
		}
	}
}

func TestOIDCCallback(t *testing.T) {
	const (
		oidcClientID = "mfx-client"
		oidcKeyID    = "test-key"
	)

	signingKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.Nil(t, err)
	otherKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.Nil(t, err)

	var srv *httptest.Server
	var idToken string
	var userInfoClaims map[string]any

	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"issuer":                                srv.URL,
			"authorization_endpoint":                srv.URL + "/oidc/auth",
			"token_endpoint":                        srv.URL + "/oidc/token",
			"jwks_uri":                              srv.URL + "/oidc/jwks",
			"userinfo_endpoint":                     srv.URL + "/oidc/userinfo",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("/oidc/jwks", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(jose.JSONWebKeySet{
			Keys: []jose.JSONWebKey{
				{
					Key:       &signingKey.PublicKey,
					KeyID:     oidcKeyID,
					Algorithm: string(jose.RS256),
					Use:       "sig",
				},
			},
		})
	})
	mux.HandleFunc("/oidc/token", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"access_token": "valid-access-token",
			"token_type":   "Bearer",
			"expires_in":   3600,
			"id_token":     idToken,
		})
	})
	mux.HandleFunc("/oidc/userinfo", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(userInfoClaims)
	})
	srv = httptest.NewServer(mux)
	defer srv.Close()

	signIDToken := func(key *rsa.PrivateKey, claims map[string]any) string {
		signerOpts := (&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", oidcKeyID)
		signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, signerOpts)
		require.Nil(t, err)

		payload, err := json.Marshal(claims)
		require.Nil(t, err)

		signed, err := signer.Sign(payload)
		require.Nil(t, err)

		serialized, err := signed.CompactSerialize()
		require.Nil(t, err)
		return serialized
	}

	tokenClaims := func(sub, audience string, extra map[string]any) map[string]any {
		claims := map[string]any{
			"iss": srv.URL,
			"aud": audience,
			"sub": sub,
			"iat": time.Now().Unix(),
			"exp": time.Now().Add(time.Hour).Unix(),
		}
		for key, value := range extra {
			claims[key] = value
		}
		return claims
	}

	newOIDCUser := users.User{Email: "new-oidc-user@example.com", ID: "oidc-user-id-001", Status: users.EnabledStatusKey}
	newUnverifiedOIDCUser := users.User{Email: "new-unverified-oidc-user@example.com", ID: "oidc-user-id-002", Status: users.EnabledStatusKey}
	invitedOIDCUser := users.User{Email: "invited-oidc-user@example.com", ID: "oidc-user-id-003", Status: users.EnabledStatusKey}
	userRepo := usmocks.NewUserRepository(usersList)
	authSvc := mocks.NewAuthService(platformOwner.ID, append(usersList, newOIDCUser, newUnverifiedOIDCUser, invitedOIDCUser), nil)
	identityRepo := usmocks.NewIdentityRepository()
	c := users.Config{
		InviteDuration:      inviteDuration,
		SelfRegisterEnabled: true,
		LoginRateLimit:      defaultLoginRateLimit,
		OIDC: users.OIDCConfig{
			IssuerURL: srv.URL,
			OAuth: oauth2.Config{
				ClientID: oidcClientID,
			},
		},
		URLs: users.ConfigURLs{
			RedirectLoginURL: "https://example.com/login",
		},
	}
	svc := users.New(userRepo, usmocks.NewEmailVerificationRepository(nil), usmocks.NewPlatformInvitesRepository(), identityRepo, usmocks.NewHasher(), usmocks.NewLegacyHasher(), authSvc, usmocks.NewEmailer(), idProvider, logger.NewMock(), c)

	loginData, err := svc.OAuthLogin(users.OIDCProvider)
	require.Nil(t, err)
	assert.Contains(t, loginData.RedirectURL, srv.URL+"/oidc/auth", "oidc login should redirect to the discovered authorization endpoint")

	verifier := oauth2.GenerateVerifier()

	cases := []struct {
		desc           string
		idToken        string
		userInfoClaims map[string]any
		err            error
	}{
		{
			desc:    "callback creates new oidc user",
			idToken: signIDToken(signingKey, tokenClaims("oidc-sub-001", oidcClientID, map[string]any{"email": newOIDCUser.Email, "email_verified": true})),
			err:     nil,
		},
		{
			desc:    "callback authenticates already-linked oidc user",
			idToken: signIDToken(signingKey, tokenClaims("oidc-sub-001", oidcClientID, map[string]any{"email": newOIDCUser.Email})),
			err:     nil,
		},
		{
			desc:    "callback does not apply unverified e-mail change to linked user",
			idToken: signIDToken(signingKey, tokenClaims("oidc-sub-001", oidcClientID, map[string]any{"email": "changed-oidc-user@example.com"})),
			err:     nil,
		},
		{
			desc:    "callback links existing user using e-mail from userinfo endpoint",
			idToken: signIDToken(signingKey, tokenClaims("oidc-sub-002", oidcClientID, nil)),
			userInfoClaims: map[string]any{
				"sub":            "oidc-sub-002",
				"email":          user.Email,
				"email_verified": true,
			},
			err: nil,
		},
		{
			desc:    "callback creates new user without email_verified claim",
			idToken: signIDToken(signingKey, tokenClaims("oidc-sub-011", oidcClientID, map[string]any{"email": newUnverifiedOIDCUser.Email})),
			err:     nil,
		},
		{
			desc:    "callback without email_verified claim does not link existing user",
			idToken: signIDToken(signingKey, tokenClaims("oidc-sub-012", oidcClientID, map[string]any{"email": user.Email})),
			err:     users.ErrEmailNotVerified,
		},
		{
			desc:    "callback does not apply id token email_verified to userinfo e-mail",
			idToken: signIDToken(signingKey, tokenClaims("oidc-sub-013", oidcClientID, map[string]any{"email_verified": true})),
			userInfoClaims: map[string]any{
				"sub":   "oidc-sub-013",
				"email": user.Email,
			},
			err: users.ErrEmailNotVerified,
		},
		{
			desc:    "callback with userinfo for another subject returns error",
			idToken: signIDToken(signingKey, tokenClaims("oidc-sub-007", oidcClientID, nil)),
			userInfoClaims: map[string]any{
				"sub":   "another-sub",
				"email": user.Email,
			},
			err: errors.ErrAuthentication,
		},
		{
			desc:    "callback accepts email_verified sent as a string",
			idToken: signIDToken(signingKey, tokenClaims("oidc-sub-008", oidcClientID, map[string]any{"email": user.Email, "email_verified": "true"})),
			err:     nil,
		},
		{
			desc:    "callback with invalid email_verified value returns error",
			idToken: signIDToken(signingKey, tokenClaims("oidc-sub-010", oidcClientID, map[string]any{"email": user.Email, "email_verified": "yes"})),
			err:     errors.ErrAuthentication,
		},
		{
			desc:    "callback authenticates linked oidc user with unverified e-mail",
			idToken: signIDToken(signingKey, tokenClaims("oidc-sub-001", oidcClientID, map[string]any{"email": newOIDCUser.Email, "email_verified": false})),
			err:     nil,
		},
		{
			desc:    "callback with id token for another audience returns error",
			idToken: signIDToken(signingKey, tokenClaims("oidc-sub-004", wrong, map[string]any{"email": user.Email})),
			err:     errors.ErrAuthentication,
		},
		{
			desc:    "callback with id token signed by unknown key returns error",
			idToken: signIDToken(otherKey, tokenClaims("oidc-sub-005", oidcClientID, map[string]any{"email": user.Email})),
			err:     errors.ErrAuthentication,
		},
		{
			desc:    "callback without e-mail claim returns error",
			idToken: signIDToken(signingKey, tokenClaims("oidc-sub-006", oidcClientID, nil)),
			userInfoClaims: map[string]any{
				"sub": "oidc-sub-006",
			},
			err: errors.ErrAuthentication,
		},
	}

	for _, tc := range cases {
		idToken = tc.idToken
		userInfoClaims = tc.userInfoClaims

		res, err := svc.OAuthCallback(context.Background(), users.OAuthCallbackData{
			Provider: users.OIDCProvider,
			Code:     "valid-code",
			Verifier: verifier,
		})
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected err %s got %s\n", tc.desc, tc.err, err))
		if tc.err == nil {
			assert.Contains(t, res.RedirectURL, "token=", fmt.Sprintf("%s: redirect URL should contain token\n", tc.desc))
		}
	}

	identity, err := identityRepo.Retrieve(context.Background(), users.OIDCProvider, srv.URL+"#oidc-sub-001")
	require.Nil(t, err, "oidc identity should be stored with its issuer")
	assert.NotEmpty(t, identity.UserID, "oidc identity should be linked to a user")

	linkedUser, err := userRepo.RetrieveByID(context.Background(), identity.UserID)
	require.Nil(t, err, "linked oidc user should exist")
	assert.Equal(t, newOIDCUser.Email, linkedUser.Email, "unverified e-mail change should not be applied to linked user")

	invitesRepo := usmocks.NewPlatformInvitesRepository()
	invite := users.PlatformInvite{
		ID:           "oidc-invite-001",
		InviteeEmail: invitedOIDCUser.Email,
		CreatedAt:    time.Now(),
		ExpiresAt:    time.Now().Add(inviteDuration),
		State:        users.InviteStatePending,
	}
	err = invitesRepo.SavePlatformInvite(context.Background(), invite)
	require.Nil(t, err)

	c.EmailVerifyEnabled = true
	verifyingSvc := users.New(userRepo, usmocks.NewEmailVerificationRepository(nil), invitesRepo, identityRepo, usmocks.NewHasher(), usmocks.NewLegacyHasher(), authSvc, usmocks.NewEmailer(), idProvider, logger.NewMock(), c)

	verifyingCases := []struct {
		desc     string
		idToken  string
		inviteID string
		err      error
	}{
		{
			desc:    "callback with unverified e-mail does not create user when verification is enabled",
			idToken: signIDToken(signingKey, tokenClaims("oidc-sub-014", oidcClientID, map[string]any{"email": "another-new-oidc-user@example.com"})),
			err:     users.ErrEmailNotVerified,
		},
		{
			desc:     "callback with unverified e-mail creates invited user when verification is enabled",
			idToken:  signIDToken(signingKey, tokenClaims("oidc-sub-015", oidcClientID, map[string]any{"email": invitedOIDCUser.Email})),
			inviteID: invite.ID,
			err:      nil,
		},
	}

	for _, tc := range verifyingCases {
		idToken = tc.idToken
		userInfoClaims = nil

		_, err := verifyingSvc.OAuthCallback(context.Background(), users.OAuthCallbackData{
			Provider: users.OIDCProvider,
			Code:     "valid-code",
			Verifier: verifier,
			InviteID: tc.inviteID,
		})
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected err %s got %s\n", tc.desc, tc.err, err))
	}
}

type failingUserRepo struct {
	users.UserRepository
	err error
}

func (r failingUserRepo) RegisterLoginAttempt(_ context.Context, _ string, _ time.Duration, _ time.Time) (users.User, int, time.Time, error) {
	return users.User{}, 0, time.Time{}, r.err
}

type stubLoginAttemptRepo struct {
	users.UserRepository
	user            users.User
	count           int
	windowStartedAt time.Time
}

func (r stubLoginAttemptRepo) RegisterLoginAttempt(_ context.Context, _ string, _ time.Duration, _ time.Time) (users.User, int, time.Time, error) {
	return r.user, r.count, r.windowStartedAt, nil
}

type failingIssueAuthClient struct {
	domain.AuthClient
	err error
}

func (a failingIssueAuthClient) Issue(_ context.Context, _, _ string, _ uint32) (string, error) {
	return "", a.err
}

type blockingHasher struct {
	users.Hasher
	entered chan struct{}
	release chan struct{}
}

func (h blockingHasher) Compare(plain, hashed string) error {
	h.entered <- struct{}{}
	<-h.release
	return h.Hasher.Compare(plain, hashed)
}

func TestLoginRateLimit(t *testing.T) {
	var clkMu sync.Mutex
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time {
		clkMu.Lock()
		defer clkMu.Unlock()
		return now
	}
	setNow := func(ts time.Time) {
		clkMu.Lock()
		defer clkMu.Unlock()
		now = ts
	}
	advance := func(d time.Duration) {
		clkMu.Lock()
		defer clkMu.Unlock()
		now = now.Add(d)
	}

	newLimitedSvc := func(repo users.UserRepository, hasher users.Hasher, authSvc domain.AuthClient, maxAttempts int, window time.Duration) users.Service {
		if hasher == nil {
			hasher = usmocks.NewHasher()
		}
		if authSvc == nil {
			authSvc = mocks.NewAuthService(platformOwner.ID, usersList, nil)
		}
		cfg := users.Config{
			PassMinLength: users.MinPasswordLength,
			LoginRateLimit: users.LoginRateLimitConfig{
				MaxAttempts: maxAttempts,
				Window:      window,
				Now:         clock,
			},
		}
		return users.New(
			repo,
			usmocks.NewEmailVerificationRepository(nil),
			usmocks.NewPlatformInvitesRepository(),
			usmocks.NewIdentityRepository(),
			hasher,
			usmocks.NewLegacyHasher(),
			authSvc,
			usmocks.NewEmailer(),
			idProvider,
			logger.NewMock(),
			cfg,
		)
	}

	cases := []struct {
		desc string
		run  func(t *testing.T, desc string)
	}{
		{
			desc: "user limit blocks over threshold and expires after window",
			run: func(t *testing.T, desc string) {
				setNow(time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))
				svc := newLimitedSvc(usmocks.NewUserRepository(usersList), nil, nil, 3, 10*time.Minute)

				for i := 0; i < 3; i++ {
					_, err := svc.Login(context.Background(), users.User{Email: user.Email, Password: wrong})
					assert.True(t, errors.Contains(err, errors.ErrAuthentication), fmt.Sprintf("%s: expected %s got %s", desc, errors.ErrAuthentication, err))
				}

				// Exceeding the limit rejects even valid credentials.
				_, err := svc.Login(context.Background(), user)
				assert.True(t, errors.Contains(err, users.ErrRateLimited), fmt.Sprintf("%s: expected %s got %s", desc, users.ErrRateLimited, err))
				assert.False(t, errors.Contains(err, errors.ErrAuthentication), fmt.Sprintf("%s: unexpected %s", desc, err))
				rle, ok := err.(*users.RateLimitError)
				require.True(t, ok, desc)
				assert.Equal(t, 10*time.Minute, rle.RetryAfter, desc)

				// Repeated attempts within the same window decrease Retry-After without extending the window.
				advance(2 * time.Minute)
				_, err = svc.Login(context.Background(), user)
				assert.True(t, errors.Contains(err, users.ErrRateLimited), fmt.Sprintf("%s: expected %s got %s", desc, users.ErrRateLimited, err))
				rle, ok = err.(*users.RateLimitError)
				require.True(t, ok, desc)
				assert.Equal(t, 8*time.Minute, rle.RetryAfter, desc)

				// Another account is unaffected.
				_, err = svc.Login(context.Background(), platformOwner)
				assert.NoError(t, err, desc)

				// After the window expires, login succeeds again.
				advance(8 * time.Minute)
				_, err = svc.Login(context.Background(), user)
				assert.NoError(t, err, desc)
			},
		},
		{
			desc: "service enforces limit and computes Retry-After from repository count",
			run: func(t *testing.T, desc string) {
				baseNow := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
				setNow(baseNow)

				stub := &stubLoginAttemptRepo{
					UserRepository:  usmocks.NewUserRepository(usersList),
					user:            user,
					count:           4,
					windowStartedAt: baseNow.Add(-4 * time.Minute),
				}
				svc := newLimitedSvc(stub, nil, nil, 3, 10*time.Minute)

				_, err := svc.Login(context.Background(), user)
				assert.True(t, errors.Contains(err, users.ErrRateLimited), fmt.Sprintf("%s: expected %s got %s", desc, users.ErrRateLimited, err))
				rle, ok := err.(*users.RateLimitError)
				require.True(t, ok, desc)
				assert.Equal(t, 6*time.Minute, rle.RetryAfter, desc)
			},
		},
		{
			desc: "valid login clears counter before limit",
			run: func(t *testing.T, desc string) {
				setNow(time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))
				svc := newLimitedSvc(usmocks.NewUserRepository(usersList), nil, nil, 3, 10*time.Minute)

				for i := 0; i < 2; i++ {
					_, err := svc.Login(context.Background(), users.User{Email: user.Email, Password: wrong})
					assert.True(t, errors.Contains(err, errors.ErrAuthentication), fmt.Sprintf("%s: expected %s got %s", desc, errors.ErrAuthentication, err))
				}

				_, err := svc.Login(context.Background(), user)
				require.NoError(t, err, desc)

				// Counter was cleared, so 3 more failures are allowed before blocking.
				for i := 0; i < 3; i++ {
					_, err := svc.Login(context.Background(), users.User{Email: user.Email, Password: wrong})
					assert.True(t, errors.Contains(err, errors.ErrAuthentication), fmt.Sprintf("%s: expected %s got %s", desc, errors.ErrAuthentication, err))
				}

				_, err = svc.Login(context.Background(), user)
				assert.True(t, errors.Contains(err, users.ErrRateLimited), fmt.Sprintf("%s: expected %s got %s", desc, users.ErrRateLimited, err))
			},
		},
		{
			desc: "concurrent wrong passwords cannot bypass limit",
			run: func(t *testing.T, desc string) {
				setNow(time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))
				const (
					maxAttempts = 3
					totalCalls  = 12
				)
				bh := blockingHasher{
					Hasher:  usmocks.NewHasher(),
					entered: make(chan struct{}, totalCalls),
					release: make(chan struct{}),
				}
				svc := newLimitedSvc(usmocks.NewUserRepository(usersList), bh, nil, maxAttempts, 10*time.Minute)

				var authErrs atomic.Int64
				var rateErrs atomic.Int64
				var wg sync.WaitGroup
				start := make(chan struct{})

				for i := 0; i < totalCalls; i++ {
					wg.Add(1)
					go func() {
						defer wg.Done()
						<-start
						_, err := svc.Login(context.Background(), users.User{Email: user.Email, Password: wrong})
						switch {
						case errors.Contains(err, users.ErrRateLimited):
							rateErrs.Add(1)
						case errors.Contains(err, errors.ErrAuthentication):
							authErrs.Add(1)
						default:
							t.Errorf("%s: unexpected error: %v", desc, err)
						}
					}()
				}

				close(start)
				// Wait until exactly maxAttempts goroutines enter Compare while all others hit 429.
				for i := 0; i < maxAttempts; i++ {
					<-bh.entered
				}
				close(bh.release)
				wg.Wait()

				assert.Equal(t, int64(maxAttempts), authErrs.Load(), fmt.Sprintf("%s: only maxAttempts concurrent logins should reach password verification", desc))
				assert.Equal(t, int64(totalCalls-maxAttempts), rateErrs.Load(), fmt.Sprintf("%s: remaining concurrent logins must be rate limited", desc))
			},
		},
		{
			desc: "database error does not trigger rate limit",
			run: func(t *testing.T, desc string) {
				setNow(time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))
				dbErrRepo := failingUserRepo{
					UserRepository: usmocks.NewUserRepository(usersList),
					err:            dbutil.ErrRetrieveEntity,
				}
				svc := newLimitedSvc(dbErrRepo, nil, nil, 2, 10*time.Minute)

				for i := 0; i < 5; i++ {
					_, err := svc.Login(context.Background(), user)
					assert.True(t, errors.Contains(err, errors.ErrAuthentication), fmt.Sprintf("%s: expected %s got %s", desc, errors.ErrAuthentication, err))
					assert.False(t, errors.Contains(err, users.ErrRateLimited), fmt.Sprintf("%s: unexpected %s", desc, err))
				}
			},
		},
		{
			desc: "token issuance failure after valid password clears counter",
			run: func(t *testing.T, desc string) {
				setNow(time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))
				issueErr := errors.New("auth unavailable")
				authSvc := failingIssueAuthClient{
					AuthClient: mocks.NewAuthService(platformOwner.ID, usersList, nil),
					err:        issueErr,
				}
				svc := newLimitedSvc(usmocks.NewUserRepository(usersList), nil, authSvc, 2, 10*time.Minute)

				for i := 0; i < 5; i++ {
					_, err := svc.Login(context.Background(), user)
					assert.True(t, errors.Contains(err, issueErr), fmt.Sprintf("%s: expected %s got %s", desc, issueErr, err))
					assert.False(t, errors.Contains(err, users.ErrRateLimited), fmt.Sprintf("%s: unexpected %s", desc, err))
				}
			},
		},
		{
			desc: "password reset unlocks a rate-limited account",
			run: func(t *testing.T, desc string) {
				setNow(time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))
				authSvc := mocks.NewAuthService(platformOwner.ID, usersList, nil)
				svc := newLimitedSvc(usmocks.NewUserRepository(usersList), nil, authSvc, 2, 15*time.Minute)

				for i := 0; i < 2; i++ {
					_, err := svc.Login(context.Background(), users.User{Email: user.Email, Password: wrong})
					assert.True(t, errors.Contains(err, errors.ErrAuthentication), fmt.Sprintf("%s: expected %s got %s", desc, errors.ErrAuthentication, err))
				}
				_, err := svc.Login(context.Background(), user)
				require.True(t, errors.Contains(err, users.ErrRateLimited), fmt.Sprintf("%s: expected %s got %s", desc, users.ErrRateLimited, err))

				resetToken, err := authSvc.Issue(context.Background(), user.ID, user.Email, domain.RecoveryKey)
				require.NoError(t, err, desc)
				err = svc.ResetPassword(context.Background(), resetToken, newPassword)
				require.NoError(t, err, desc)

				// Owner can immediately log in with the new password without waiting for window expiry.
				_, err = svc.Login(context.Background(), users.User{Email: user.Email, Password: newPassword})
				assert.NoError(t, err, desc)
			},
		},
		{
			desc: "password change clears failed login counter",
			run: func(t *testing.T, desc string) {
				setNow(time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))
				svc := newLimitedSvc(usmocks.NewUserRepository(usersList), nil, nil, 2, 15*time.Minute)

				ownerToken, err := svc.Login(context.Background(), platformOwner)
				require.NoError(t, err, desc)

				for i := 0; i < 2; i++ {
					_, err := svc.Login(context.Background(), users.User{Email: user.Email, Password: wrong})
					assert.True(t, errors.Contains(err, errors.ErrAuthentication), fmt.Sprintf("%s: expected %s got %s", desc, errors.ErrAuthentication, err))
				}
				_, err = svc.Login(context.Background(), user)
				require.True(t, errors.Contains(err, users.ErrRateLimited), fmt.Sprintf("%s: expected %s got %s", desc, users.ErrRateLimited, err))

				err = svc.ChangePassword(context.Background(), ownerToken, user.Email, newPassword, "")
				require.NoError(t, err, desc)

				// User can immediately log in after ChangePassword clears the counter.
				_, err = svc.Login(context.Background(), users.User{Email: user.Email, Password: newPassword})
				assert.NoError(t, err, desc)
			},
		},
		{
			desc: "unknown emails are not tracked and cannot affect existing users",
			run: func(t *testing.T, desc string) {
				setNow(time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))
				svc := newLimitedSvc(usmocks.NewUserRepository(usersList), nil, nil, 2, 10*time.Minute)

				for i := 0; i < 2; i++ {
					_, err := svc.Login(context.Background(), users.User{Email: user.Email, Password: wrong})
					assert.True(t, errors.Contains(err, errors.ErrAuthentication), fmt.Sprintf("%s: expected %s got %s", desc, errors.ErrAuthentication, err))
				}

				for i := 0; i < 20; i++ {
					_, err := svc.Login(context.Background(), users.User{
						Email:    fmt.Sprintf("invented%d@example.com", i),
						Password: wrong,
					})
					assert.True(t, errors.Contains(err, errors.ErrAuthentication), fmt.Sprintf("%s: expected %s got %s", desc, errors.ErrAuthentication, err))
					assert.False(t, errors.Contains(err, users.ErrRateLimited), fmt.Sprintf("%s: unexpected %s", desc, err))
				}
				for i := 0; i < 10; i++ {
					_, err := svc.Login(context.Background(), users.User{
						Email:    "unknown@example.com",
						Password: wrong,
					})
					assert.True(t, errors.Contains(err, errors.ErrAuthentication), fmt.Sprintf("%s: expected %s got %s", desc, errors.ErrAuthentication, err))
					assert.False(t, errors.Contains(err, users.ErrRateLimited), fmt.Sprintf("%s: unexpected %s", desc, err))
				}

				_, err := svc.Login(context.Background(), user)
				assert.True(t, errors.Contains(err, users.ErrRateLimited), fmt.Sprintf("%s: existing user must remain limited", desc))
			},
		},
	}

	for _, tc := range cases {
		tc.run(t, tc.desc)
	}
}
