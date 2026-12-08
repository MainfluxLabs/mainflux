// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package sdk_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/MainfluxLabs/mainflux/auth"
	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/mocks"
	sdk "github.com/MainfluxLabs/mainflux/pkg/sdk/go"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"github.com/MainfluxLabs/mainflux/users"
	httpapi "github.com/MainfluxLabs/mainflux/users/api/http"
	usmocks "github.com/MainfluxLabs/mainflux/users/mocks"
	"github.com/opentracing/opentracing-go/mocktracer"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
)

const (
	invalidEmail = "userexample.com"
	userEmail    = "user@example.com"
	validPass    = "brave-ocean-lantern"
	registerUser = "register@example.com"

	inviteDuration = 7 * 24 * time.Hour
)

var (
	user          = users.User{Email: userEmail, ID: "574106f7-030e-4881-8ab0-151195c29f94", Password: validPass}
	otherUser     = users.User{Email: otherEmail, ID: "371106m2-131g-5286-2mc1-540295c29f96", Password: validPass}
	platformOwner = users.User{Email: platformOwnerEmail, ID: "371106m2-131g-5286-2mc1-540295c29f95", Password: validPass, Role: auth.PlatformOwner}

	usersList = []users.User{platformOwner, user, otherUser}
	orgsList  = []auth.Org{{ID: orgID, OwnerID: user.ID}}

	verification = users.EmailVerification{
		User:      users.User{Email: "verify@example.com", Password: validPass},
		Token:     "email-verification-token",
		CreatedAt: time.Now(),
		ExpiresAt: time.Now().Add(time.Hour),
	}
	verificationsList = []users.EmailVerification{verification}
)

func newUserService() users.Service {
	usersRepo := usmocks.NewUserRepository(usersList)
	verificationsRepo := usmocks.NewEmailVerificationRepository(verificationsList)
	platformInvitesRepo := usmocks.NewPlatformInvitesRepository()
	identityRepo := usmocks.NewIdentityRepository()
	hasher := usmocks.NewHasher()
	idProvider := uuid.New()
	platformOwner.ID, _ = idProvider.ID()
	auth := mocks.NewAuthService(platformOwner.ID, usersList, orgsList)
	emailer := usmocks.NewEmailer()
	oauthGoogleCfg := oauth2.Config{}
	oauthGithubCfg := oauth2.Config{}
	cfgURLs := users.ConfigURLs{}
	c := users.Config{
		InviteDuration:      inviteDuration,
		EmailVerifyEnabled:  true,
		SelfRegisterEnabled: true,
		GoogleOAuth:         oauthGoogleCfg,
		GitHubOAuth:         oauthGithubCfg,
		URLs:                cfgURLs,
		LoginRateLimit: users.LoginRateLimitConfig{
			MaxAttempts: 5,
			Window:      15 * time.Minute,
			Now:         time.Now,
		},
	}
	return users.New(usersRepo, verificationsRepo, platformInvitesRepo, identityRepo, hasher, usmocks.NewLegacyHasher(), auth, emailer, idProvider, logger.NewMock(), c)
}

func newUserServer(svc users.Service) *httptest.Server {
	logger := logger.NewMock()
	mux := httpapi.MakeHandler(svc, mocks.NewAuthService(platformOwner.ID, usersList, orgsList), mocktracer.New(), logger)
	return httptest.NewServer(mux)
}

func TestCreateUser(t *testing.T) {
	svc := newUserService()
	ts := newUserServer(svc)
	defer ts.Close()
	sdkConf := sdk.Config{
		UsersURL:        ts.URL,
		MsgContentType:  contentType,
		TLSVerification: false,
	}

	sdkUser := sdk.User{Email: registerUser, Password: validPass}

	token, err := svc.Login(context.Background(), platformOwner)
	require.Nil(t, err, fmt.Sprintf("unexpected error login: %s", err))

	mainfluxSDK := sdk.NewSDK(sdkConf)
	cases := []struct {
		desc  string
		user  sdk.User
		token string
		err   error
	}{
		{
			desc:  "create new user",
			user:  sdkUser,
			token: token,
			err:   nil,
		},
		{
			desc:  "create existing user",
			user:  sdkUser,
			token: token,
			err:   createError(sdk.ErrFailedCreation, http.StatusConflict),
		},
		{
			desc:  "create user with invalid email address",
			user:  sdk.User{Email: invalidEmail, Password: validPass},
			token: token,
			err:   createError(sdk.ErrFailedCreation, http.StatusBadRequest),
		},
		{
			desc:  "create user with empty password",
			user:  sdk.User{Email: registerUser, Password: ""},
			token: token,
			err:   createError(sdk.ErrFailedCreation, http.StatusBadRequest),
		},
		{
			desc:  "create user with password that is too short",
			user:  sdk.User{Email: registerUser, Password: "short"},
			token: token,
			err:   createError(sdk.ErrFailedCreation, http.StatusBadRequest),
		},
		{
			desc:  "create user without password",
			user:  sdk.User{Email: registerUser},
			token: token,
			err:   createError(sdk.ErrFailedCreation, http.StatusBadRequest),
		},
		{
			desc:  "create user without email",
			user:  sdk.User{Password: validPass},
			token: token,
			err:   createError(sdk.ErrFailedCreation, http.StatusBadRequest),
		},
		{
			desc:  "create empty user",
			user:  sdk.User{},
			token: token,
			err:   createError(sdk.ErrFailedCreation, http.StatusBadRequest),
		},
	}

	for _, tc := range cases {
		_, err := mainfluxSDK.CreateUser(tc.user, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
	}
}

func TestRegisterUser(t *testing.T) {
	svc := newUserService()
	ts := newUserServer(svc)
	defer ts.Close()

	sdkConf := sdk.Config{
		UsersURL:        ts.URL,
		MsgContentType:  contentType,
		TLSVerification: false,
	}
	sdkUser := sdk.User{Email: registerUser, Password: validPass}
	mainfluxSDK := sdk.NewSDK(sdkConf)

	cases := []struct {
		desc string
		user sdk.User
		err  error
	}{
		{
			desc: "register new user",
			user: sdkUser,
			err:  nil,
		},
		{
			desc: "register user with pending e-mail confirmation",
			user: sdkUser,
			err:  nil,
		},
		{
			desc: "register existing user",
			user: sdk.User{Email: user.Email, Password: user.Password},
			err:  createError(sdk.ErrFailedCreation, http.StatusConflict),
		},
		{
			desc: "register user with invalid email address",
			user: sdk.User{Email: invalidEmail, Password: validPass},
			err:  createError(sdk.ErrFailedCreation, http.StatusBadRequest),
		},
		{
			desc: "register user with empty password",
			user: sdk.User{Email: registerUser, Password: ""},
			err:  createError(sdk.ErrFailedCreation, http.StatusBadRequest),
		},
		{
			desc: "register user without password",
			user: sdk.User{Email: registerUser},
			err:  createError(sdk.ErrFailedCreation, http.StatusBadRequest),
		},
		{
			desc: "register user without email",
			user: sdk.User{Password: validPass},
			err:  createError(sdk.ErrFailedCreation, http.StatusBadRequest),
		},
		{
			desc: "register empty user",
			user: sdk.User{},
			err:  createError(sdk.ErrFailedCreation, http.StatusBadRequest),
		},
	}

	for _, tc := range cases {
		_, err := mainfluxSDK.RegisterUser(tc.user)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
	}
}

func TestCreateToken(t *testing.T) {
	svc := newUserService()
	ts := newUserServer(svc)
	defer ts.Close()
	sdkConf := sdk.Config{
		UsersURL:        ts.URL,
		MsgContentType:  contentType,
		TLSVerification: false,
	}

	mainfluxSDK := sdk.NewSDK(sdkConf)
	sdkUser := sdk.User{Email: userEmail, Password: validPass}

	token, err := svc.Login(context.Background(), users.User{Email: sdkUser.Email, Password: sdkUser.Password})
	require.Nil(t, err, fmt.Sprintf("unexpected error login: %s", err))

	cases := []struct {
		desc  string
		user  sdk.User
		token string
		err   error
	}{
		{
			desc:  "create token for user",
			user:  sdkUser,
			token: token,
			err:   nil,
		},
		{
			desc:  "create token for non existing user",
			user:  sdk.User{Email: registerUser, Password: validPass},
			token: "",
			err:   createError(sdk.ErrFailedCreation, http.StatusUnauthorized),
		},
		{
			desc:  "create user with empty email",
			user:  sdk.User{Email: "", Password: validPass},
			token: "",
			err:   createError(sdk.ErrFailedCreation, http.StatusBadRequest),
		},
	}
	for _, tc := range cases {
		token, err := mainfluxSDK.CreateToken(tc.user)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.token, token, fmt.Sprintf("%s: expected response: %s, got:  %s", tc.desc, token, tc.token))
	}
}

func newUsersSDK(url string) sdk.SDK {
	return sdk.NewSDK(sdk.Config{
		UsersURL:        url,
		MsgContentType:  contentType,
		TLSVerification: false,
	})
}

func login(t *testing.T, svc users.Service, u users.User) string {
	token, err := svc.Login(context.Background(), u)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	return token
}

func TestGetUserProfile(t *testing.T) {
	svc := newUserService()
	ts := newUserServer(svc)
	defer ts.Close()
	mainfluxSDK := newUsersSDK(ts.URL)

	userToken := login(t, svc, user)

	cases := []struct {
		desc  string
		token string
		err   error
		res   sdk.User
	}{
		{
			desc:  "get user profile",
			token: userToken,
			err:   nil,
			res:   sdk.User{ID: user.ID, Email: user.Email},
		},
		{
			desc:  "get user profile with empty token",
			token: emptyValue,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   sdk.User{},
		},
		{
			desc:  "get user profile with invalid token",
			token: wrongValue,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   sdk.User{},
		},
	}

	for _, tc := range cases {
		res, err := mainfluxSDK.GetUserProfile(tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, res, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, res))
	}
}

func TestSearchUsers(t *testing.T) {
	svc := newUserService()
	ts := newUserServer(svc)
	defer ts.Close()
	mainfluxSDK := newUsersSDK(ts.URL)

	ownerToken := login(t, svc, platformOwner)

	cases := []struct {
		desc  string
		pm    sdk.PageMetadata
		token string
		err   error
		res   []sdk.User
	}{
		{
			desc:  "search users by email",
			pm:    sdk.PageMetadata{Offset: offset, Limit: limit, Email: user.Email},
			token: ownerToken,
			err:   nil,
			res:   []sdk.User{{ID: user.ID, Email: user.Email}},
		},
		{
			desc:  "search users by status",
			pm:    sdk.PageMetadata{Offset: offset, Limit: limit, Status: users.DisabledStatusKey},
			token: ownerToken,
			err:   nil,
			res:   []sdk.User{},
		},
		{
			desc:  "search users with invalid status",
			pm:    sdk.PageMetadata{Offset: offset, Limit: limit, Status: wrongValue},
			token: ownerToken,
			err:   createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			res:   nil,
		},
		{
			desc:  "search users with limit greater than max",
			pm:    sdk.PageMetadata{Offset: offset, Limit: invalidLimit},
			token: ownerToken,
			err:   createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			res:   nil,
		},
		{
			desc:  "search users with empty token",
			pm:    sdk.PageMetadata{Offset: offset, Limit: limit},
			token: emptyValue,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   nil,
		},
		{
			desc:  "search users with invalid token",
			pm:    sdk.PageMetadata{Offset: offset, Limit: limit},
			token: wrongValue,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   nil,
		},
	}

	for _, tc := range cases {
		page, err := mainfluxSDK.SearchUsers(tc.pm, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, page.Users, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, page.Users))
	}
}

func TestVerifyEmail(t *testing.T) {
	svc := newUserService()
	ts := newUserServer(svc)
	defer ts.Close()
	mainfluxSDK := newUsersSDK(ts.URL)

	cases := []struct {
		desc  string
		token string
		err   error
	}{
		{
			desc:  "verify email with empty token",
			token: emptyValue,
			err:   createError(sdk.ErrFailedCreation, http.StatusBadRequest),
		},
		{
			desc:  "verify email with invalid token",
			token: wrongValue,
			err:   createError(sdk.ErrFailedCreation, http.StatusUnauthorized),
		},
		{
			desc:  "verify email",
			token: verification.Token,
			err:   nil,
		},
		{
			desc:  "verify email with consumed token",
			token: verification.Token,
			err:   createError(sdk.ErrFailedCreation, http.StatusUnauthorized),
		},
	}

	for _, tc := range cases {
		id, err := mainfluxSDK.VerifyEmail(tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		if tc.err == nil {
			assert.NotEmpty(t, id, fmt.Sprintf("%s: expected non-empty user ID", tc.desc))
		}
	}
}

func TestRequestPasswordReset(t *testing.T) {
	svc := newUserService()
	ts := newUserServer(svc)
	defer ts.Close()
	mainfluxSDK := newUsersSDK(ts.URL)

	cases := []struct {
		desc  string
		email string
		err   error
	}{
		{
			desc:  "request password reset",
			email: user.Email,
			err:   nil,
		},
		{
			desc:  "request password reset for non-existent user",
			email: registerUser,
			err:   createError(sdk.ErrFailedCreation, http.StatusNotFound),
		},
		{
			desc:  "request password reset with empty email",
			email: emptyValue,
			err:   createError(sdk.ErrFailedCreation, http.StatusBadRequest),
		},
	}

	for _, tc := range cases {
		err := mainfluxSDK.RequestPasswordReset(tc.email)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
	}
}

func TestResetPassword(t *testing.T) {
	svc := newUserService()
	ts := newUserServer(svc)
	defer ts.Close()
	mainfluxSDK := newUsersSDK(ts.URL)

	ac := mocks.NewAuthService("", usersList, nil)
	resetToken, err := ac.Issue(context.Background(), user.ID, user.Email, domain.RecoveryKey)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	newPass := "quiet-river-harbor"

	cases := []struct {
		desc     string
		token    string
		password string
		confPass string
		err      error
	}{
		{
			desc:     "reset password with invalid token",
			token:    wrongValue,
			password: newPass,
			confPass: newPass,
			err:      createError(sdk.ErrFailedUpdate, http.StatusUnauthorized),
		},
		{
			desc:     "reset password with empty token",
			token:    emptyValue,
			password: newPass,
			confPass: newPass,
			err:      createError(sdk.ErrFailedUpdate, http.StatusUnauthorized),
		},
		{
			desc:     "reset password with mismatched confirmation",
			token:    resetToken,
			password: newPass,
			confPass: validPass,
			err:      createError(sdk.ErrFailedUpdate, http.StatusBadRequest),
		},
		{
			desc:     "reset password",
			token:    resetToken,
			password: newPass,
			confPass: newPass,
			err:      nil,
		},
	}

	for _, tc := range cases {
		err := mainfluxSDK.ResetPassword(tc.token, tc.password, tc.confPass)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
	}
}

func TestRefreshToken(t *testing.T) {
	svc := newUserService()
	ts := newUserServer(svc)
	defer ts.Close()
	mainfluxSDK := newUsersSDK(ts.URL)

	userToken := login(t, svc, user)

	cases := []struct {
		desc  string
		token string
		err   error
	}{
		{
			desc:  "refresh token",
			token: userToken,
			err:   nil,
		},
		{
			desc:  "refresh token with empty token",
			token: emptyValue,
			err:   createError(sdk.ErrFailedCreation, http.StatusUnauthorized),
		},
		{
			desc:  "refresh token with invalid token",
			token: wrongValue,
			err:   createError(sdk.ErrFailedCreation, http.StatusUnauthorized),
		},
	}

	for _, tc := range cases {
		res, err := mainfluxSDK.RefreshToken(tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		if tc.err == nil {
			assert.NotEmpty(t, res, fmt.Sprintf("%s: expected non-empty token", tc.desc))
		}
	}
}

func TestDisableUser(t *testing.T) {
	svc := newUserService()
	ts := newUserServer(svc)
	defer ts.Close()
	mainfluxSDK := newUsersSDK(ts.URL)

	ownerToken := login(t, svc, platformOwner)

	cases := []struct {
		desc  string
		id    string
		token string
		err   error
	}{
		{
			desc:  "disable non-existent user",
			id:    wrongID,
			token: ownerToken,
			err:   createError(sdk.ErrFailedUpdate, http.StatusNotFound),
		},
		{
			desc:  "disable user with empty token",
			id:    user.ID,
			token: emptyValue,
			err:   createError(sdk.ErrFailedUpdate, http.StatusUnauthorized),
		},
		{
			desc:  "disable user with invalid token",
			id:    user.ID,
			token: wrongValue,
			err:   createError(sdk.ErrFailedUpdate, http.StatusUnauthorized),
		},
		{
			desc:  "disable user",
			id:    user.ID,
			token: ownerToken,
			err:   nil,
		},
	}

	for _, tc := range cases {
		err := mainfluxSDK.DisableUser(tc.id, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
	}
}

func TestEnableUser(t *testing.T) {
	svc := newUserService()
	ts := newUserServer(svc)
	defer ts.Close()
	mainfluxSDK := newUsersSDK(ts.URL)

	ownerToken := login(t, svc, platformOwner)
	err := mainfluxSDK.DisableUser(user.ID, ownerToken)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	cases := []struct {
		desc  string
		id    string
		token string
		err   error
	}{
		{
			desc:  "enable non-existent user",
			id:    wrongID,
			token: ownerToken,
			err:   createError(sdk.ErrFailedUpdate, http.StatusNotFound),
		},
		{
			desc:  "enable user with empty token",
			id:    user.ID,
			token: emptyValue,
			err:   createError(sdk.ErrFailedUpdate, http.StatusUnauthorized),
		},
		{
			desc:  "enable user with invalid token",
			id:    user.ID,
			token: wrongValue,
			err:   createError(sdk.ErrFailedUpdate, http.StatusUnauthorized),
		},
		{
			desc:  "enable user",
			id:    user.ID,
			token: ownerToken,
			err:   nil,
		},
	}

	for _, tc := range cases {
		err := mainfluxSDK.EnableUser(tc.id, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
	}
}

func TestAssignAdminRole(t *testing.T) {
	svc := newUserService()
	ts := newUserServer(svc)
	defer ts.Close()
	mainfluxSDK := newUsersSDK(ts.URL)

	ownerToken := login(t, svc, platformOwner)
	userToken := login(t, svc, user)

	cases := []struct {
		desc  string
		id    string
		token string
		err   error
	}{
		{
			desc:  "assign admin role without platform owner role",
			id:    otherUser.ID,
			token: userToken,
			err:   createError(sdk.ErrFailedUpdate, http.StatusForbidden),
		},
		{
			desc:  "assign admin role with empty token",
			id:    otherUser.ID,
			token: emptyValue,
			err:   createError(sdk.ErrFailedUpdate, http.StatusUnauthorized),
		},
		{
			desc:  "assign admin role with invalid token",
			id:    otherUser.ID,
			token: wrongValue,
			err:   createError(sdk.ErrFailedUpdate, http.StatusUnauthorized),
		},
		{
			desc:  "assign admin role",
			id:    otherUser.ID,
			token: ownerToken,
			err:   nil,
		},
		{
			desc:  "assign admin role to user with platform role",
			id:    otherUser.ID,
			token: ownerToken,
			err:   createError(sdk.ErrFailedUpdate, http.StatusConflict),
		},
	}

	for _, tc := range cases {
		err := mainfluxSDK.AssignAdminRole(tc.id, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
	}
}

func TestUnassignAdminRole(t *testing.T) {
	svc := newUserService()
	ts := newUserServer(svc)
	defer ts.Close()
	mainfluxSDK := newUsersSDK(ts.URL)

	ownerToken := login(t, svc, platformOwner)
	err := mainfluxSDK.AssignAdminRole(otherUser.ID, ownerToken)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	cases := []struct {
		desc  string
		id    string
		token string
		err   error
	}{
		{
			desc:  "unassign admin role with empty token",
			id:    otherUser.ID,
			token: emptyValue,
			err:   createError(sdk.ErrFailedUpdate, http.StatusUnauthorized),
		},
		{
			desc:  "unassign admin role with invalid token",
			id:    otherUser.ID,
			token: wrongValue,
			err:   createError(sdk.ErrFailedUpdate, http.StatusUnauthorized),
		},
		{
			desc:  "unassign admin role",
			id:    otherUser.ID,
			token: ownerToken,
			err:   nil,
		},
		{
			desc:  "unassign admin role from user without platform role",
			id:    otherUser.ID,
			token: ownerToken,
			err:   createError(sdk.ErrFailedUpdate, http.StatusNotFound),
		},
	}

	for _, tc := range cases {
		err := mainfluxSDK.UnassignAdminRole(tc.id, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
	}
}

func TestImpersonateUser(t *testing.T) {
	svc := newUserService()
	ts := newUserServer(svc)
	defer ts.Close()
	mainfluxSDK := newUsersSDK(ts.URL)

	ownerToken := login(t, svc, platformOwner)
	userToken := login(t, svc, user)

	cases := []struct {
		desc  string
		id    string
		token string
		err   error
	}{
		{
			desc:  "impersonate user",
			id:    user.ID,
			token: ownerToken,
			err:   nil,
		},
		{
			desc:  "impersonate non-existent user",
			id:    wrongID,
			token: ownerToken,
			err:   createError(sdk.ErrFailedCreation, http.StatusNotFound),
		},
		{
			desc:  "impersonate user without platform access",
			id:    otherUser.ID,
			token: userToken,
			err:   createError(sdk.ErrFailedCreation, http.StatusForbidden),
		},
		{
			desc:  "impersonate user with empty token",
			id:    user.ID,
			token: emptyValue,
			err:   createError(sdk.ErrFailedCreation, http.StatusUnauthorized),
		},
		{
			desc:  "impersonate user with invalid token",
			id:    user.ID,
			token: wrongValue,
			err:   createError(sdk.ErrFailedCreation, http.StatusUnauthorized),
		},
	}

	for _, tc := range cases {
		res, err := mainfluxSDK.ImpersonateUser(tc.id, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		if tc.err == nil {
			assert.NotEmpty(t, res, fmt.Sprintf("%s: expected non-empty token", tc.desc))
		}
	}
}
