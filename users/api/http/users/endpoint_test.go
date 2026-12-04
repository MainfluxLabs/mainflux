// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package users_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/pkg/events"
	"github.com/MainfluxLabs/mainflux/pkg/mocks"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"github.com/MainfluxLabs/mainflux/users"
	httpapi "github.com/MainfluxLabs/mainflux/users/api/http"
	svcusers "github.com/MainfluxLabs/mainflux/users/api/http/users"
	usmocks "github.com/MainfluxLabs/mainflux/users/mocks"
	rediscache "github.com/MainfluxLabs/mainflux/users/redis"
	"github.com/opentracing/opentracing-go/mocktracer"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
)

const (
	contentType        = "application/json"
	path               = "http://localhost"
	validEmail         = "user@example.com"
	platformOwnerEmail = "admin@example.com"
	invalidEmail       = "userexample.com"
	validPass          = "brave-ocean-lantern"
	invalidToken       = "invalid"
	invalidPass        = "wrong"
	prefix             = "fe6b4e92-cc98-425e-b0aa-"
	userNum            = 101
	emailKey           = "email"
	idKey              = "id"
	ascKey             = "asc"
	descKey            = "desc"
	wrongValue         = "wrong_value"
	maxEmailSize       = 1024
	emptyValue         = ""
	emptyJson          = "{}"
	validData          = `{"limit":5,"offset":0}`
	descData           = `{"limit":5,"offset":0,"dir":"desc","order":"email"}`
	ascData            = `{"limit":5,"offset":0,"dir":"asc","order":"email"}`
	invalidOrderData   = `{"limit":5,"offset":0,"dir":"asc","order":"wrong"}`
	zeroLimitData      = `{"limit":0,"offset":0}`
	invalidDirData     = `{"limit":5,"offset":0,"dir":"wrong"}`
	invalidLimitData   = `{"limit":210,"offset":0}`
	invalidData        = `{"limit": "invalid"}`

	inviteDuration = 7 * 24 * time.Hour
)

var (
	user                  = users.User{Email: validEmail, ID: "574106f7-030e-4881-8ab0-151195c29f94", Password: validPass, Status: "enabled"}
	platformOwner         = users.User{Email: platformOwnerEmail, ID: "371106m2-131g-5286-2mc1-540295c29f95", Password: validPass, Status: "enabled", Role: domain.PlatformOwner}
	platformAdmin         = users.User{Email: "platform-admin@example.com", ID: "574106f7-030e-4881-8ab0-151195c29f97", Password: validPass, Status: "enabled", Role: domain.PlatformAdmin}
	newUser               = users.User{Email: "newuser@example.com", Password: validPass, Status: "enabled"}
	usersList             = []users.User{platformOwner, user}
	metadata              = map[string]any{"key": "value"}
	notFoundRes           = toJSON(apiutil.ErrorRes{Err: dbutil.ErrNotFound.Error()})
	unauthRes             = toJSON(apiutil.ErrorRes{Err: errors.ErrAuthentication.Error()})
	weakPassword          = toJSON(apiutil.ErrorRes{Err: users.ErrPasswordTooShort.Error()})
	malformedRes          = toJSON(apiutil.ErrorRes{Err: errors.ErrMalformedEntity.Error()})
	unsupportedRes        = toJSON(apiutil.ErrorRes{Err: apiutil.ErrUnsupportedContentType.Error()})
	missingTokRes         = toJSON(apiutil.ErrorRes{Err: apiutil.ErrBearerToken.Error()})
	missingEmailRes       = toJSON(apiutil.ErrorRes{Err: apiutil.ErrMissingEmail.Error()})
	missingPassRes        = toJSON(apiutil.ErrorRes{Err: apiutil.ErrMissingPass.Error()})
	invalidRestPassRes    = toJSON(apiutil.ErrorRes{Err: apiutil.ErrInvalidResetPass.Error()})
	invalidCurrentPassRes = toJSON(apiutil.ErrorRes{Err: errors.ErrInvalidPassword.Error()})
	idProvider            = uuid.New()
	invalidEmailData      = fmt.Sprintf(`{"limit":5,"offset":0,"email":"%s"}`, strings.Repeat("a", maxEmailSize+1)+"@example.com")

	verification = users.EmailVerification{
		User:      users.User{Email: "example@verify.com", Password: validPass},
		Token:     "697463fd-2708-4ca9-bf3f-c4d5d8da18f5",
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
)

type selfRegisterReq struct {
	User         users.User `json:"user,omitempty"`
	RedirectPath string     `json:"redirect_path,omitempty"`
}

type passwordResetReq struct {
	Email        string `json:"email,omitempty"`
	RedirectPath string `json:"redirect_path,omitempty"`
}

type testRequest struct {
	client      *http.Client
	method      string
	url         string
	contentType string
	token       string
	body        io.Reader
}

func (tr testRequest) make() (*http.Response, error) {
	req, err := http.NewRequest(tr.method, tr.url, tr.body)
	if err != nil {
		return nil, err
	}
	if tr.token != "" {
		req.Header.Set("Authorization", apiutil.BearerPrefix+tr.token)
	}
	if tr.contentType != "" {
		req.Header.Set("Content-Type", tr.contentType)
	}

	req.Header.Set("Referer", "http://localhost")
	return tr.client.Do(req)
}

func newService() users.Service {
	return newServiceWithUsers(usersList)
}

func newServiceWithUsers(userList []users.User) users.Service {
	usersRepo := usmocks.NewUserRepository(userList)
	verificationsRepo := usmocks.NewEmailVerificationRepository(verificationsList)
	invitesRepo := usmocks.NewPlatformInvitesRepository()
	identityRepo := usmocks.NewIdentityRepository()
	hasher := usmocks.NewHasher()
	auth := mocks.NewAuthService(platformOwner.ID, userList, nil)
	email := usmocks.NewEmailer()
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
	}
	return users.New(usersRepo, verificationsRepo, invitesRepo, identityRepo, hasher, usmocks.NewLegacyHasher(), auth, email, idProvider, logger.NewMock(), c)
}

func newServer(svc users.Service) *httptest.Server {
	ac := mocks.NewAuthService(platformOwner.ID, usersList, nil)
	mux := httpapi.MakeHandler(svc, ac, mocktracer.New(), logger.NewMock())
	return httptest.NewServer(mux)
}

func toJSON(data any) string {
	jsonData, _ := json.Marshal(data)
	return string(jsonData)
}

func TestSelfRegister(t *testing.T) {
	svc := newService()
	ts := newServer(svc)
	defer ts.Close()
	client := ts.Client()

	data := toJSON(selfRegisterReq{
		User:         newUser,
		RedirectPath: path,
	})

	invalidData := toJSON(selfRegisterReq{
		User:         users.User{Email: invalidEmail, Password: validPass},
		RedirectPath: path,
	})

	invalidPasswordData := toJSON(selfRegisterReq{
		User:         users.User{Email: validEmail, Password: invalidPass},
		RedirectPath: path,
	})

	invalidFieldData := fmt.Sprintf(`{"email": "%s", "pass": "%s"}`, user.Email, user.Password)

	existingUserData := toJSON(selfRegisterReq{
		User:         user,
		RedirectPath: path,
	})

	cases := []struct {
		desc        string
		req         string
		contentType string
		status      int
		token       string
	}{
		{"register new user", data, contentType, http.StatusCreated, ""},
		{"register user with pending e-mail confirmation", data, contentType, http.StatusCreated, ""},
		{"register existing user", existingUserData, contentType, http.StatusConflict, ""},
		{"register user with invalid email address", invalidData, contentType, http.StatusBadRequest, ""},
		{"register user with weak password", invalidPasswordData, contentType, http.StatusBadRequest, ""},
		{"register user with invalid request format", "{", contentType, http.StatusBadRequest, ""},
		{"register user with empty JSON request", "{}", contentType, http.StatusBadRequest, ""},
		{"register user with empty request", "", contentType, http.StatusBadRequest, ""},
		{"register user with invalid field name", invalidFieldData, contentType, http.StatusBadRequest, ""},
		{"register user with missing content type", data, "", http.StatusUnsupportedMediaType, ""},
	}

	for _, tc := range cases {
		req := testRequest{
			client:      client,
			method:      http.MethodPost,
			url:         fmt.Sprintf("%s/register", ts.URL),
			contentType: tc.contentType,
			token:       tc.token,
			body:        strings.NewReader(tc.req),
		}
		res, err := req.make()
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status code %d got %d", tc.desc, tc.status, res.StatusCode))
	}
}

func TestVerifyEmail(t *testing.T) {
	svc := newService()
	ts := newServer(svc)
	defer ts.Close()
	client := ts.Client()

	cases := []struct {
		desc              string
		confirmationToken string
		status            int
	}{
		{"confirm valid verification", verification.Token, http.StatusCreated},
		{"confirm verification with already registered e-mail", duplicateVerification.Token, http.StatusConflict},
		{"confirm expired verification", expiredVerification.Token, http.StatusBadRequest},
		{"confirm verification with invalid token", "5d9f400e-6a5b-49e8-9b99-54f797ce27eb", http.StatusUnauthorized},
	}
	for _, tc := range cases {
		req := testRequest{
			client: client,
			method: http.MethodPost,
			url:    fmt.Sprintf("%s/register/verify?token=%s", ts.URL, tc.confirmationToken),
		}
		res, err := req.make()
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status code %d got %d", tc.desc, tc.status, res.StatusCode))
	}
}

func TestRegister(t *testing.T) {
	svc := newService()
	ts := newServer(svc)
	defer ts.Close()
	client := ts.Client()
	data := toJSON(newUser)
	invalidData := toJSON(users.User{Email: invalidEmail, Password: validPass})
	invalidPasswordData := toJSON(users.User{Email: validEmail, Password: invalidPass})
	invalidFieldData := fmt.Sprintf(`{"email": "%s", "pass": "%s"}`, user.Email, user.Password)

	cases := []struct {
		desc        string
		req         string
		contentType string
		status      int
		token       string
	}{
		{"create new user", data, contentType, http.StatusCreated, platformOwner.Email},
		{"create user with empty token", data, contentType, http.StatusForbidden, ""},
		{"create existing user", data, contentType, http.StatusConflict, platformOwner.Email},
		{"create user with invalid email address", invalidData, contentType, http.StatusBadRequest, platformOwner.Email},
		{"create user with weak password", invalidPasswordData, contentType, http.StatusBadRequest, platformOwner.Email},
		{"create new user with unauthorized access", data, contentType, http.StatusUnauthorized, "wrong"},
		{"create existing user with unauthorized access", data, contentType, http.StatusUnauthorized, "wrong"},
		{"create user with invalid request format", "{", contentType, http.StatusBadRequest, platformOwner.Email},
		{"create user with empty JSON request", "{}", contentType, http.StatusBadRequest, platformOwner.Email},
		{"create user with empty request", "", contentType, http.StatusBadRequest, platformOwner.Email},
		{"create user with invalid field name", invalidFieldData, contentType, http.StatusBadRequest, platformOwner.Email},
		{"create user with missing content type", data, "", http.StatusUnsupportedMediaType, platformOwner.Email},
	}

	for _, tc := range cases {
		req := testRequest{
			client:      client,
			method:      http.MethodPost,
			url:         fmt.Sprintf("%s/users", ts.URL),
			contentType: tc.contentType,
			token:       tc.token,
			body:        strings.NewReader(tc.req),
		}
		res, err := req.make()
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status code %d got %d", tc.desc, tc.status, res.StatusCode))
	}
}

func TestLogin(t *testing.T) {
	svc := newService()
	ts := newServer(svc)
	defer ts.Close()
	client := ts.Client()

	auth := mocks.NewAuthService("", usersList, nil)

	data := toJSON(user)
	invalidEmailData := toJSON(users.User{
		Email:    invalidEmail,
		Password: validPass,
	})
	invalidData := toJSON(users.User{
		Email:    validEmail,
		Password: "invalid_password",
	})
	nonexistentData := toJSON(users.User{
		Email:    "non-existentuser@example.com",
		Password: validPass,
	})
	belowPolicyPassData := toJSON(users.User{
		Email:    validEmail,
		Password: "short",
	})

	token, err := auth.Issue(context.Background(), user.ID, user.Email, 0)
	require.Nil(t, err, fmt.Sprintf("issue token for user got unexpected error: %s", err))
	tokenData := toJSON(map[string]string{"token": token})

	cases := []struct {
		desc        string
		req         string
		contentType string
		status      int
		res         string
	}{
		{"login with valid credentials", data, contentType, http.StatusCreated, tokenData},
		{"login with invalid credentials", invalidData, contentType, http.StatusUnauthorized, unauthRes},
		{"login with password below register policy", belowPolicyPassData, contentType, http.StatusUnauthorized, unauthRes},
		{"login with invalid email address", invalidEmailData, contentType, http.StatusBadRequest, malformedRes},
		{"login non-existent user", nonexistentData, contentType, http.StatusUnauthorized, unauthRes},
		{"login with invalid request format", "{", contentType, http.StatusBadRequest, malformedRes},
		{"login with empty JSON request", "{}", contentType, http.StatusBadRequest, malformedRes},
		{"login with empty request", "", contentType, http.StatusBadRequest, malformedRes},
		{"login with missing content type", data, "", http.StatusUnsupportedMediaType, unsupportedRes},
	}

	for _, tc := range cases {
		req := testRequest{
			client:      client,
			method:      http.MethodPost,
			url:         fmt.Sprintf("%s/tokens", ts.URL),
			contentType: tc.contentType,
			body:        strings.NewReader(tc.req),
		}
		res, err := req.make()
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		body, err := io.ReadAll(res.Body)
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		token := strings.Trim(string(body), "\n")

		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status code %d got %d", tc.desc, tc.status, res.StatusCode))
		assert.Equal(t, tc.res, token, fmt.Sprintf("%s: expected body %s got %s", tc.desc, tc.res, token))
	}
}

func TestRefresh(t *testing.T) {
	svc := newService()
	ts := newServer(svc)
	defer ts.Close()
	client := ts.Client()

	auth := mocks.NewAuthService("", usersList, nil)

	token, err := auth.Issue(context.Background(), user.ID, user.Email, 0)
	require.Nil(t, err, fmt.Sprintf("issue token for user got unexpected error: %s", err))
	tokenData := toJSON(map[string]string{"token": token})

	cases := []struct {
		desc   string
		token  string
		status int
		res    string
	}{
		{"refresh with a valid token", token, http.StatusCreated, tokenData},
		{"refresh with an invalid token", "invalid", http.StatusUnauthorized, unauthRes},
		{"refresh without a token", "", http.StatusUnauthorized, missingTokRes},
	}

	for _, tc := range cases {
		req := testRequest{
			client:      client,
			method:      http.MethodPost,
			url:         fmt.Sprintf("%s/tokens/refresh", ts.URL),
			contentType: contentType,
			token:       tc.token,
		}
		res, err := req.make()
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		body, err := io.ReadAll(res.Body)
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		data := strings.Trim(string(body), "\n")

		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status code %d got %d", tc.desc, tc.status, res.StatusCode))
		assert.Equal(t, tc.res, data, fmt.Sprintf("%s: expected body %s got %s", tc.desc, tc.res, data))
	}
}

func TestUser(t *testing.T) {
	svc := newService()
	ts := newServer(svc)
	defer ts.Close()
	client := ts.Client()

	auth := mocks.NewAuthService("", usersList, nil)

	token, err := auth.Issue(context.Background(), user.ID, user.Email, 0)
	require.Nil(t, err, fmt.Sprintf("issue token got unexpected error: %s", err))

	cases := []struct {
		desc   string
		token  string
		status int
		res    string
	}{
		{"user info with valid token", token, http.StatusOK, ""},
		{"user info with invalid token", "", http.StatusUnauthorized, ""},
	}

	for _, tc := range cases {
		req := testRequest{
			client: client,
			method: http.MethodGet,
			url:    fmt.Sprintf("%s/users/%s", ts.URL, user.ID),
			token:  tc.token,
		}
		res, err := req.make()
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		body, err := io.ReadAll(res.Body)
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		token := strings.Trim(string(body), "\n")

		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status code %d got %d", tc.desc, tc.status, res.StatusCode))
		assert.Equal(t, tc.res, "", fmt.Sprintf("%s: expected body %s got %s", tc.desc, tc.res, token))
	}
}

func TestImpersonate(t *testing.T) {
	svc := newService()
	ts := newServer(svc)
	defer ts.Close()
	client := ts.Client()

	disabledUserID, err := svc.Register(context.Background(), platformOwner.Email, newUser)
	require.Nil(t, err, fmt.Sprintf("registering user expected to succeed: %s", err))
	err = svc.DisableUser(context.Background(), platformOwner.Email, disabledUserID)
	require.Nil(t, err, fmt.Sprintf("disabling user expected to succeed: %s", err))

	impersonatedToken, err := svc.Impersonate(context.Background(), platformOwner.Email, user.ID)
	require.Nil(t, err, fmt.Sprintf("impersonating user expected to succeed: %s", err))

	cases := []struct {
		desc   string
		token  string
		id     string
		status int
	}{
		{"impersonate user as platform owner", platformOwner.Email, user.ID, http.StatusCreated},
		{"impersonate user as regular user", user.Email, platformOwner.ID, http.StatusForbidden},
		{"impersonate user without token", emptyValue, user.ID, http.StatusUnauthorized},
		{"impersonate non-existing user as platform owner", platformOwner.Email, wrongValue, http.StatusNotFound},
		{"impersonate self as platform owner", platformOwner.Email, platformOwner.ID, http.StatusForbidden},
		{"impersonate disabled user as platform owner", platformOwner.Email, disabledUserID, http.StatusConflict},
		{"impersonate user from an impersonated session", impersonatedToken, user.ID, http.StatusForbidden},
	}

	for _, tc := range cases {
		req := testRequest{
			client: client,
			method: http.MethodPost,
			url:    fmt.Sprintf("%s/users/%s/impersonate", ts.URL, tc.id),
			token:  tc.token,
		}
		res, err := req.make()
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status code %d got %d", tc.desc, tc.status, res.StatusCode))
	}
}

func TestListUsers(t *testing.T) {
	svc := newService()
	ts := newServer(svc)
	defer ts.Close()
	client := ts.Client()

	token, err := svc.Login(context.Background(), platformOwner)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	var data []viewUserRes
	data = append(data,
		viewUserRes{platformOwner.ID, platformOwner.Email, domain.PlatformOwner},
		viewUserRes{user.ID, user.Email, ""},
	)
	for i := 1; i < userNum; i++ {
		id := fmt.Sprintf("%s%012d", prefix, i)
		email := fmt.Sprintf("users%d@example.com", i)
		user := users.User{
			ID:       id,
			Email:    email,
			Password: validPass,
			Status:   "enabled",
		}
		usersList, err := svc.Register(context.Background(), token, user)
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

		data = append(data, viewUserRes{usersList, email, ""})
	}

	sort.Slice(data, func(i, j int) bool {
		return data[i].ID > data[j].ID
	})

	dataByEmailAsc := make([]viewUserRes, len(data))
	copy(dataByEmailAsc, data)
	sort.Slice(dataByEmailAsc, func(i, j int) bool {
		return dataByEmailAsc[i].Email < dataByEmailAsc[j].Email
	})

	dataByEmailDesc := make([]viewUserRes, len(data))
	copy(dataByEmailDesc, data)
	sort.Slice(dataByEmailDesc, func(i, j int) bool {
		return dataByEmailDesc[i].Email > dataByEmailDesc[j].Email
	})

	dataByIDAsc := make([]viewUserRes, len(data))
	copy(dataByIDAsc, data)
	sort.Slice(dataByIDAsc, func(i, j int) bool {
		return dataByIDAsc[i].ID < dataByIDAsc[j].ID
	})

	cases := []struct {
		desc   string
		url    string
		token  string
		status int
		res    []viewUserRes
	}{
		{
			desc:   "get list of users",
			url:    fmt.Sprintf("%s/users%s", ts.URL, ""),
			token:  token,
			status: http.StatusOK,
			res:    data[0:10],
		},
		{
			desc:   "get list of users with limit",
			url:    fmt.Sprintf("%s/users?offset=%d&limit=%d", ts.URL, 0, 10),
			token:  token,
			status: http.StatusOK,
			res:    data[0:10],
		},
		{
			desc:   "get list of users with invalid token",
			url:    fmt.Sprintf("%s/users?offset=%d&limit=%d", ts.URL, 0, 5),
			token:  invalidToken,
			status: http.StatusUnauthorized,
			res:    nil,
		},
		{
			desc:   "get list of users with empty token",
			url:    fmt.Sprintf("%s/users?offset=%d&limit=%d", ts.URL, 0, 1),
			token:  "",
			status: http.StatusUnauthorized,
			res:    nil,
		},
		{
			desc:   "get list of users with invalid offset",
			url:    fmt.Sprintf("%s/users?offset=%d&limit=%d", ts.URL, -1, 5),
			token:  token,
			status: http.StatusBadRequest,
			res:    nil,
		},
		{
			desc:   "get list of users with invalid limit",
			url:    fmt.Sprintf("%s/users?offset=%d&limit=%d", ts.URL, 1, -5),
			token:  token,
			status: http.StatusBadRequest,
			res:    nil,
		},
		{
			desc:   "get list of users with zero limit",
			url:    fmt.Sprintf("%s/users?offset=%d&limit=%d", ts.URL, 1, 0),
			token:  token,
			status: http.StatusBadRequest,
			res:    nil,
		},
		{
			desc:   "get list of users without offset",
			url:    fmt.Sprintf("%s/users?limit=%d", ts.URL, 5),
			token:  token,
			status: http.StatusOK,
			res:    data[0:5],
		},
		{
			desc:   "get list of users with redundant query params",
			url:    fmt.Sprintf("%s/users?offset=%d&limit=%d&value=something", ts.URL, 0, 5),
			token:  token,
			status: http.StatusOK,
			res:    data[0:5],
		},
		{
			desc:   "get list of users with limit greater than max",
			url:    fmt.Sprintf("%s/users?offset=%d&limit=%d", ts.URL, 0, 210),
			token:  token,
			status: http.StatusBadRequest,
			res:    nil,
		},
		{
			desc:   "get list of users with invalid number of params",
			url:    fmt.Sprintf("%s/users?offset=%d&limit=%d&limit=%d&offset=%d", ts.URL, 4, 4, 5, 5),
			token:  token,
			status: http.StatusBadRequest,
			res:    nil,
		},
		{
			desc:   "get list of users with invalid offset",
			url:    fmt.Sprintf("%s/users?offset=%s&limit=%d", ts.URL, "s", 5),
			token:  token,
			status: http.StatusBadRequest,
			res:    nil,
		},
		{
			desc:   "get list of users with invalid limit",
			url:    fmt.Sprintf("%s/users?offset=%d&limit=%s", ts.URL, 0, "s"),
			token:  token,
			status: http.StatusBadRequest,
			res:    nil,
		},
		{
			desc:   "get list of users sorted by email ascendant",
			token:  token,
			url:    fmt.Sprintf("%s/users?order=%s&dir=%s", ts.URL, emailKey, ascKey),
			status: http.StatusOK,
			res:    dataByEmailAsc[0:10],
		},
		{
			desc:   "get list of users sorted by email descendent",
			token:  token,
			url:    fmt.Sprintf("%s/users?order=%s&dir=%s", ts.URL, emailKey, descKey),
			status: http.StatusOK,
			res:    dataByEmailDesc[0:10],
		},
		{
			desc:   "get list of users sorted by id ascendant",
			token:  token,
			url:    fmt.Sprintf("%s/users?order=%s&dir=%s", ts.URL, idKey, ascKey),
			status: http.StatusOK,
			res:    dataByIDAsc[0:10],
		},
		{
			desc:   "get list of users sorted by id descendent",
			token:  token,
			url:    fmt.Sprintf("%s/users?order=%s&dir=%s", ts.URL, idKey, descKey),
			status: http.StatusOK,
			res:    data[0:10],
		},
	}
	for _, tc := range cases {
		req := testRequest{
			client: client,
			method: http.MethodGet,
			url:    tc.url,
			token:  tc.token,
		}
		res, err := req.make()
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		var data userRes
		err = json.NewDecoder(res.Body).Decode(&data)
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status code %d got %d", tc.desc, tc.status, res.StatusCode))
		assert.ElementsMatch(t, tc.res, data.Users, fmt.Sprintf("%s: expected body %v got %v", tc.desc, tc.res, data.Users))
	}

}

func TestSearchUsers(t *testing.T) {
	svc := newService()
	ts := newServer(svc)
	defer ts.Close()

	token, err := svc.Login(context.Background(), platformOwner)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	var data []viewUserRes
	data = append(data,
		viewUserRes{platformOwner.ID, platformOwner.Email, domain.PlatformOwner},
		viewUserRes{user.ID, user.Email, ""},
	)
	for i := 1; i < userNum; i++ {
		id := fmt.Sprintf("%s%012d", prefix, i)
		email := fmt.Sprintf("users%d@example.com", i)
		user := users.User{
			ID:       id,
			Email:    email,
			Password: validPass,
			Status:   "enabled",
		}
		usersList, err := svc.Register(context.Background(), token, user)
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

		data = append(data, viewUserRes{usersList, email, ""})
	}

	sort.Slice(data, func(i, j int) bool {
		return data[i].ID > data[j].ID
	})

	dataByEmailAsc := make([]viewUserRes, len(data))
	copy(dataByEmailAsc, data)
	sort.Slice(dataByEmailAsc, func(i, j int) bool {
		return dataByEmailAsc[i].Email < dataByEmailAsc[j].Email
	})

	dataByEmailDesc := make([]viewUserRes, len(data))
	copy(dataByEmailDesc, data)
	sort.Slice(dataByEmailDesc, func(i, j int) bool {
		return dataByEmailDesc[i].Email > dataByEmailDesc[j].Email
	})

	cases := []struct {
		desc   string
		auth   string
		status int
		req    string
		res    []viewUserRes
	}{
		{
			desc:   "search users",
			auth:   token,
			status: http.StatusOK,
			req:    validData,
			res:    data[0:5],
		},
		{
			desc:   "search users ordered by email ascendant",
			auth:   token,
			status: http.StatusOK,
			req:    ascData,
			res:    dataByEmailAsc[0:5],
		},
		{
			desc:   "search users ordered by email descendent",
			auth:   token,
			status: http.StatusOK,
			req:    descData,
			res:    dataByEmailDesc[0:5],
		},
		{
			desc:   "search users with invalid order",
			auth:   token,
			status: http.StatusBadRequest,
			req:    invalidOrderData,
			res:    nil,
		},
		{
			desc:   "search users with invalid dir",
			auth:   token,
			status: http.StatusBadRequest,
			req:    invalidDirData,
			res:    nil,
		},
		{
			desc:   "search users with invalid token",
			auth:   wrongValue,
			status: http.StatusUnauthorized,
			req:    validData,
			res:    nil,
		},
		{
			desc:   "search users with invalid email filter",
			auth:   token,
			status: http.StatusBadRequest,
			req:    invalidEmailData,
			res:    nil,
		},
		{
			desc:   "search users with invalid data",
			auth:   token,
			status: http.StatusBadRequest,
			req:    invalidData,
			res:    nil,
		},
		{
			desc:   "search users with empty token",
			auth:   emptyValue,
			status: http.StatusUnauthorized,
			req:    validData,
			res:    nil,
		},
		{
			desc:   "search users with zero limit",
			auth:   token,
			status: http.StatusOK,
			req:    zeroLimitData,
			res:    data[0:10],
		},
		{
			desc:   "search users with limit greater than max",
			auth:   token,
			status: http.StatusBadRequest,
			req:    invalidLimitData,
			res:    nil,
		},
		{
			desc:   "search users with empty JSON body",
			auth:   token,
			status: http.StatusOK,
			req:    emptyJson,
			res:    data[0:10],
		},
		{
			desc:   "search users with no body",
			auth:   token,
			status: http.StatusOK,
			req:    emptyValue,
			res:    data[0:10],
		},
	}

	for _, tc := range cases {
		req := testRequest{
			client: ts.Client(),
			method: http.MethodPost,
			url:    fmt.Sprintf("%s/users/search", ts.URL),
			token:  tc.auth,
			body:   strings.NewReader(tc.req),
		}
		res, err := req.make()
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		var out userRes
		json.NewDecoder(res.Body).Decode(&out)
		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status code %d got %d", tc.desc, tc.status, res.StatusCode))
		assert.ElementsMatch(t, tc.res, out.Users, fmt.Sprintf("%s: expected body %v got %v", tc.desc, tc.res, out.Users))
	}
}

func TestUpdateUser(t *testing.T) {
	svc := newService()
	ts := newServer(svc)
	defer ts.Close()
	client := ts.Client()

	token, err := svc.Login(context.Background(), user)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	data := toJSON(metadata)
	emptyData := toJSON(map[string]any{})

	cases := []struct {
		desc     string
		token    string
		metadata string
		status   int
	}{
		{
			desc:     "update existing users metadata",
			token:    token,
			metadata: data,
			status:   http.StatusOK,
		},
		{
			desc:     "update existing users metadata with empty metadata",
			token:    token,
			metadata: emptyData,
			status:   http.StatusOK,
		},
		{
			desc:     "update existing users metadata with empty token",
			token:    "",
			metadata: data,
			status:   http.StatusUnauthorized,
		},
		{
			desc:     "update existing users metadata with invalid token",
			token:    invalidToken,
			metadata: data,
			status:   http.StatusUnauthorized,
		},
	}

	for _, tc := range cases {
		req := testRequest{
			client: client,
			method: http.MethodPut,
			url:    fmt.Sprintf("%s/users", ts.URL),
			token:  tc.token,
			body:   strings.NewReader(tc.metadata),
		}

		res, err := req.make()
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status code %d got %d", tc.desc, tc.status, res.StatusCode))
	}

}

func TestEnableUser(t *testing.T) {
	svc := newService()
	ts := newServer(svc)
	defer ts.Close()
	client := ts.Client()

	platformOwnerToken, err := svc.Login(context.Background(), platformOwner)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	err = svc.DisableUser(context.Background(), platformOwnerToken, user.ID)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	alreadyEnabledRes := toJSON(apiutil.ErrorRes{Err: users.ErrAlreadyEnabledUser.Error()})

	cases := []struct {
		desc   string
		id     string
		token  string
		status int
		res    string
	}{
		{
			desc:   "enable user with invalid token",
			id:     user.ID,
			token:  invalidToken,
			status: http.StatusUnauthorized,
			res:    unauthRes,
		},
		{
			desc:   "enable non-existing user",
			id:     wrongValue,
			token:  platformOwnerToken,
			status: http.StatusNotFound,
			res:    notFoundRes,
		},
		{
			desc:   "enable disabled user",
			id:     user.ID,
			token:  platformOwnerToken,
			status: http.StatusNoContent,
			res:    emptyValue,
		},
		{
			desc:   "enable already enabled user",
			id:     user.ID,
			token:  platformOwnerToken,
			status: http.StatusConflict,
			res:    alreadyEnabledRes,
		},
	}

	for _, tc := range cases {
		req := testRequest{
			client: client,
			method: http.MethodPost,
			url:    fmt.Sprintf("%s/users/%s/enable", ts.URL, tc.id),
			token:  tc.token,
		}

		res, err := req.make()
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		body, err := io.ReadAll(res.Body)
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		data := strings.Trim(string(body), "\n")

		msg := fmt.Sprintf("%s: expected status code %d got %d", tc.desc, tc.status, res.StatusCode)
		assert.Equal(t, tc.status, res.StatusCode, msg)
		msg = fmt.Sprintf("%s: expected body %s got %s", tc.desc, tc.res, data)
		assert.Equal(t, tc.res, data, msg)
	}
}

func TestDisableUser(t *testing.T) {
	svc := newService()
	ts := newServer(svc)
	defer ts.Close()
	client := ts.Client()

	platformOwnerToken, err := svc.Login(context.Background(), platformOwner)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	alreadyDisabledRes := toJSON(apiutil.ErrorRes{Err: users.ErrAlreadyDisabledUser.Error()})
	platformRoleRes := toJSON(apiutil.ErrorRes{Err: users.ErrPlatformRoleAssigned.Error()})

	cases := []struct {
		desc   string
		id     string
		token  string
		status int
		res    string
	}{
		{
			desc:   "disable user with platform role",
			id:     platformOwner.ID,
			token:  platformOwnerToken,
			status: http.StatusConflict,
			res:    platformRoleRes,
		},
		{
			desc:   "disable user with invalid token",
			id:     user.ID,
			token:  invalidToken,
			status: http.StatusUnauthorized,
			res:    unauthRes,
		},
		{
			desc:   "disable non-existing user",
			id:     wrongValue,
			token:  platformOwnerToken,
			status: http.StatusNotFound,
			res:    notFoundRes,
		},
		{
			desc:   "disable enabled user",
			id:     user.ID,
			token:  platformOwnerToken,
			status: http.StatusNoContent,
			res:    emptyValue,
		},
		{
			desc:   "disable already disabled user",
			id:     user.ID,
			token:  platformOwnerToken,
			status: http.StatusConflict,
			res:    alreadyDisabledRes,
		},
	}

	for _, tc := range cases {
		req := testRequest{
			client: client,
			method: http.MethodPost,
			url:    fmt.Sprintf("%s/users/%s/disable", ts.URL, tc.id),
			token:  tc.token,
		}

		res, err := req.make()
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		body, err := io.ReadAll(res.Body)
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		data := strings.Trim(string(body), "\n")

		msg := fmt.Sprintf("%s: expected status code %d got %d", tc.desc, tc.status, res.StatusCode)
		assert.Equal(t, tc.status, res.StatusCode, msg)
		msg = fmt.Sprintf("%s: expected body %s got %s", tc.desc, tc.res, data)
		assert.Equal(t, tc.res, data, msg)
	}
}

func TestPasswordResetRequest(t *testing.T) {
	svc := newService()
	ts := newServer(svc)
	defer ts.Close()
	client := ts.Client()

	data := toJSON(passwordResetReq{
		Email:        user.Email,
		RedirectPath: path,
	})

	nonexistentData := toJSON(passwordResetReq{
		Email:        "non-existentuser@example.com",
		RedirectPath: path,
	})

	expectedExisting := toJSON(struct {
		Msg string `json:"msg"`
	}{
		svcusers.MailSent,
	})

	cases := []struct {
		desc        string
		req         string
		contentType string
		status      int
		res         string
	}{
		{"password reset request with valid email", data, contentType, http.StatusCreated, expectedExisting},
		{"password reset request with invalid email", nonexistentData, contentType, http.StatusNotFound, notFoundRes},
		{"password reset request with invalid request format", "{", contentType, http.StatusBadRequest, malformedRes},
		{"password reset request with empty JSON request", "{}", contentType, http.StatusBadRequest, missingEmailRes},
		{"password reset request with empty request", "", contentType, http.StatusBadRequest, malformedRes},
		{"password reset request with missing content type", data, "", http.StatusUnsupportedMediaType, unsupportedRes},
	}

	for _, tc := range cases {
		req := testRequest{
			client:      client,
			method:      http.MethodPost,
			url:         fmt.Sprintf("%s/password/reset-request", ts.URL),
			contentType: tc.contentType,
			body:        strings.NewReader(tc.req),
		}
		res, err := req.make()
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		body, err := io.ReadAll(res.Body)
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		token := strings.Trim(string(body), "\n")

		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status code %d got %d", tc.desc, tc.status, res.StatusCode))
		assert.Equal(t, tc.res, token, fmt.Sprintf("%s: expected body %s got %s", tc.desc, tc.res, token))
	}
}

func TestPasswordReset(t *testing.T) {
	svc := newService()
	ts := newServer(svc)
	defer ts.Close()
	client := ts.Client()
	reqData := struct {
		Token    string `json:"token,omitempty"`
		Password string `json:"password,omitempty"`
		ConfPass string `json:"confirm_password,omitempty"`
	}{}

	auth := mocks.NewAuthService("", usersList, nil)

	token, err := auth.Issue(context.Background(), user.ID, user.Email, domain.RecoveryKey)
	require.Nil(t, err, fmt.Sprintf("issue user token error: %s", err))

	reqData.Password = user.Password
	reqData.ConfPass = user.Password
	reqData.Token = token
	reqExisting := toJSON(reqData)

	reqData.Token = "wrong"

	reqNoExist := toJSON(reqData)

	reqData.Token = token

	reqData.ConfPass = invalidPass
	reqPassNoMatch := toJSON(reqData)

	reqData.Password = invalidPass
	reqPassWeak := toJSON(reqData)

	cases := []struct {
		desc        string
		req         string
		contentType string
		status      int
		res         string
		tok         string
	}{
		{"password reset with valid token", reqExisting, contentType, http.StatusCreated, "{}", token},
		{"password reset with invalid token", reqNoExist, contentType, http.StatusUnauthorized, unauthRes, token},
		{"password reset with confirm password not matching", reqPassNoMatch, contentType, http.StatusBadRequest, invalidRestPassRes, token},
		{"password reset request with invalid request format", "{", contentType, http.StatusBadRequest, malformedRes, token},
		{"password reset request with empty JSON request", "{}", contentType, http.StatusBadRequest, missingPassRes, token},
		{"password reset request with empty request", "", contentType, http.StatusBadRequest, malformedRes, token},
		{"password reset request with missing content type", reqExisting, "", http.StatusUnsupportedMediaType, unsupportedRes, token},
		{"password reset with weak password", reqPassWeak, contentType, http.StatusBadRequest, weakPassword, token},
	}

	for _, tc := range cases {
		req := testRequest{
			client:      client,
			method:      http.MethodPut,
			url:         fmt.Sprintf("%s/password/reset", ts.URL),
			contentType: tc.contentType,
			body:        strings.NewReader(tc.req),
		}

		res, err := req.make()
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		body, err := io.ReadAll(res.Body)
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		token := strings.Trim(string(body), "\n")

		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status code %d got %d", tc.desc, tc.status, res.StatusCode))
		assert.Equal(t, tc.res, token, fmt.Sprintf("%s: expected body %s got %s", tc.desc, tc.res, token))
	}
}

func TestPasswordChange(t *testing.T) {
	svc := newService()
	ts := newServer(svc)
	defer ts.Close()
	client := ts.Client()

	auth := mocks.NewAuthService("", usersList, nil)

	reqData := struct {
		Token    string `json:"token,omitempty"`
		Password string `json:"password,omitempty"`
		OldPassw string `json:"old_password,omitempty"`
	}{}

	token, err := auth.Issue(context.Background(), user.ID, user.Email, 0)
	require.Nil(t, err, fmt.Sprintf("issue token got unexpected error: %s", err))

	reqData.Password = user.Password
	reqData.OldPassw = user.Password
	reqData.Token = token
	dataResExisting := toJSON(reqData)

	reqNoExist := toJSON(reqData)

	reqData.OldPassw = invalidPass
	reqWrongPass := toJSON(reqData)

	reqData.OldPassw = user.Password
	reqData.Password = invalidPass
	reqWeakPass := toJSON(reqData)

	cases := []struct {
		desc        string
		req         string
		contentType string
		status      int
		res         string
		tok         string
	}{
		{"password change with valid token", dataResExisting, contentType, http.StatusCreated, "{}", token},
		{"password change with empty token", reqNoExist, contentType, http.StatusUnauthorized, missingTokRes, ""},
		{"password change with invalid old password", reqWrongPass, contentType, http.StatusBadRequest, invalidCurrentPassRes, token},
		{"password change with invalid new password", reqWeakPass, contentType, http.StatusBadRequest, weakPassword, token},
		{"password change with empty JSON request", "{}", contentType, http.StatusBadRequest, missingPassRes, token},
		{"password change empty request", "", contentType, http.StatusBadRequest, malformedRes, token},
		{"password change missing content type", dataResExisting, "", http.StatusUnsupportedMediaType, unsupportedRes, token},
	}

	for _, tc := range cases {
		req := testRequest{
			client:      client,
			method:      http.MethodPatch,
			url:         fmt.Sprintf("%s/password", ts.URL),
			contentType: tc.contentType,
			body:        strings.NewReader(tc.req),
			token:       tc.tok,
		}

		res, err := req.make()
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		body, err := io.ReadAll(res.Body)
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		token := strings.Trim(string(body), "\n")

		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status code %d got %d", tc.desc, tc.status, res.StatusCode))
		assert.Equal(t, tc.res, token, fmt.Sprintf("%s: expected body %s got %s", tc.desc, tc.res, token))
	}
}

func TestAssignAdminRole(t *testing.T) {
	disabledUser := users.User{
		ID:       "574106f7-030e-4881-8ab0-151195c29f98",
		Email:    "disabled-user@example.com",
		Password: "password",
		Status:   users.DisabledStatusKey,
	}
	svc := newServiceWithUsers([]users.User{platformOwner, user, platformAdmin, disabledUser})
	ts := newServer(svc)
	defer ts.Close()
	client := ts.Client()

	platformOwnerToken, err := svc.Login(context.Background(), platformOwner)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	platformAdminToken, err := svc.Login(context.Background(), platformAdmin)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	forbiddenRes := toJSON(apiutil.ErrorRes{Err: errors.ErrAuthorization.Error()})
	conflictRes := toJSON(apiutil.ErrorRes{Err: users.ErrPlatformRoleAssigned.Error()})
	disabledRes := toJSON(apiutil.ErrorRes{Err: users.ErrDisabledUser.Error()})

	cases := []struct {
		desc   string
		id     string
		token  string
		status int
		res    string
	}{
		{
			desc:   "assign admin role as platform admin",
			id:     user.ID,
			token:  platformAdminToken,
			status: http.StatusForbidden,
			res:    forbiddenRes,
		},
		{
			desc:   "assign admin role with invalid token",
			id:     user.ID,
			token:  invalidToken,
			status: http.StatusUnauthorized,
			res:    unauthRes,
		},
		{
			desc:   "assign admin role with empty token",
			id:     user.ID,
			token:  emptyValue,
			status: http.StatusUnauthorized,
			res:    missingTokRes,
		},
		{
			desc:   "assign admin role to non-existing user",
			id:     wrongValue,
			token:  platformOwnerToken,
			status: http.StatusNotFound,
			res:    notFoundRes,
		},
		{
			desc:   "assign admin role to disabled user",
			id:     disabledUser.ID,
			token:  platformOwnerToken,
			status: http.StatusConflict,
			res:    disabledRes,
		},
		{
			desc:   "assign admin role to platform owner",
			id:     platformOwner.ID,
			token:  platformOwnerToken,
			status: http.StatusConflict,
			res:    conflictRes,
		},
		{
			desc:   "assign admin role as platform owner",
			id:     user.ID,
			token:  platformOwnerToken,
			status: http.StatusNoContent,
			res:    emptyValue,
		},
	}

	for _, tc := range cases {
		req := testRequest{
			client: client,
			method: http.MethodPost,
			url:    fmt.Sprintf("%s/users/%s/admin", ts.URL, tc.id),
			token:  tc.token,
		}

		res, err := req.make()
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		body, err := io.ReadAll(res.Body)
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		data := strings.Trim(string(body), "\n")

		msg := fmt.Sprintf("%s: expected status code %d got %d", tc.desc, tc.status, res.StatusCode)
		assert.Equal(t, tc.status, res.StatusCode, msg)
		msg = fmt.Sprintf("%s: expected body %s got %s", tc.desc, tc.res, data)
		assert.Equal(t, tc.res, data, msg)
	}
}

func TestUnassignAdminRole(t *testing.T) {
	svc := newServiceWithUsers([]users.User{platformOwner, user, platformAdmin})
	ts := newServer(svc)
	defer ts.Close()
	client := ts.Client()

	platformOwnerToken, err := svc.Login(context.Background(), platformOwner)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	platformAdminToken, err := svc.Login(context.Background(), platformAdmin)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	forbiddenRes := toJSON(apiutil.ErrorRes{Err: errors.ErrAuthorization.Error()})
	notAdminRes := toJSON(apiutil.ErrorRes{Err: users.ErrNotPlatformAdmin.Error()})

	cases := []struct {
		desc   string
		id     string
		token  string
		status int
		res    string
	}{
		{
			desc:   "unassign admin role as platform admin",
			id:     platformAdmin.ID,
			token:  platformAdminToken,
			status: http.StatusForbidden,
			res:    forbiddenRes,
		},
		{
			desc:   "unassign admin role with invalid token",
			id:     platformAdmin.ID,
			token:  invalidToken,
			status: http.StatusUnauthorized,
			res:    unauthRes,
		},
		{
			desc:   "unassign admin role with empty token",
			id:     platformAdmin.ID,
			token:  emptyValue,
			status: http.StatusUnauthorized,
			res:    missingTokRes,
		},
		{
			desc:   "unassign admin role from platform owner",
			id:     platformOwner.ID,
			token:  platformOwnerToken,
			status: http.StatusForbidden,
			res:    forbiddenRes,
		},
		{
			desc:   "unassign admin role from regular user",
			id:     user.ID,
			token:  platformOwnerToken,
			status: http.StatusNotFound,
			res:    notAdminRes,
		},
		{
			desc:   "unassign admin role as platform owner",
			id:     platformAdmin.ID,
			token:  platformOwnerToken,
			status: http.StatusNoContent,
			res:    emptyValue,
		},
	}

	for _, tc := range cases {
		req := testRequest{
			client: client,
			method: http.MethodDelete,
			url:    fmt.Sprintf("%s/users/%s/admin", ts.URL, tc.id),
			token:  tc.token,
		}

		res, err := req.make()
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		body, err := io.ReadAll(res.Body)
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))
		data := strings.Trim(string(body), "\n")

		msg := fmt.Sprintf("%s: expected status code %d got %d", tc.desc, tc.status, res.StatusCode)
		assert.Equal(t, tc.status, res.StatusCode, msg)
		msg = fmt.Sprintf("%s: expected body %s got %s", tc.desc, tc.res, data)
		assert.Equal(t, tc.res, data, msg)
	}
}

type viewUserRes struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Role  string `json:"role,omitempty"`
}

type pageRes struct {
	Total  uint64 `json:"total"`
	Offset uint64 `json:"offset"`
	Limit  uint64 `json:"limit"`
}

type userRes struct {
	pageRes
	Users []viewUserRes `json:"users"`
}

type recordingPublisher struct {
	mu     sync.Mutex
	events []events.Event
}

func (p *recordingPublisher) Publish(_ context.Context, e events.Event) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.events = append(p.events, e)
}

func (p *recordingPublisher) Close() error { return nil }

func (p *recordingPublisher) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.events)
}

func TestLoginRateLimit(t *testing.T) {
	rateLimitedRes := toJSON(apiutil.ErrorRes{Err: users.ErrRateLimited.Error()})

	newEnv := func(rlCfg users.LoginRateLimitConfig) (*httptest.Server, *recordingPublisher) {
		usersRepo := usmocks.NewUserRepository(usersList)
		verificationsRepo := usmocks.NewEmailVerificationRepository(verificationsList)
		invitesRepo := usmocks.NewPlatformInvitesRepository()
		identityRepo := usmocks.NewIdentityRepository()
		hasher := usmocks.NewHasher()
		ac := mocks.NewAuthService(platformOwner.ID, usersList, nil)
		c := users.Config{
			InviteDuration:      inviteDuration,
			EmailVerifyEnabled:  true,
			SelfRegisterEnabled: true,
			LoginRateLimit:      rlCfg,
		}
		pub := &recordingPublisher{}
		svc := users.New(usersRepo, verificationsRepo, invitesRepo, identityRepo, hasher, usmocks.NewLegacyHasher(), ac, usmocks.NewEmailer(), idProvider, logger.NewMock(), c)
		svc = rediscache.NewEventStoreMiddleware(svc, ac, pub, false)
		mux := httpapi.MakeHandler(svc, ac, mocktracer.New(), logger.NewMock())
		return httptest.NewServer(mux), pub
	}

	postLogin := func(t *testing.T, client *http.Client, url, email, pass string) (*http.Response, string) {
		t.Helper()
		payload := toJSON(users.User{Email: email, Password: pass})
		req, err := http.NewRequest(http.MethodPost, url+"/tokens", strings.NewReader(payload))
		require.NoError(t, err)
		req.Header.Set("Content-Type", contentType)
		res, err := client.Do(req)
		require.NoError(t, err)
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		require.NoError(t, err)
		return res, strings.TrimSpace(string(body))
	}

	t.Run("per-email limit returns 429 with Retry-After and stops user.login_fail events", func(t *testing.T) {
		now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
		ts, pub := newEnv(users.LoginRateLimitConfig{
			EmailMaxAttempts: 3,
			Window:           5 * time.Minute,
			Now:              func() time.Time { return now },
		})
		defer ts.Close()

		// Attempts under limit for an existing user return 401 and publish user.login_fail.
		for i := 0; i < 3; i++ {
			res, body := postLogin(t, ts.Client(), ts.URL, validEmail, "wrong-pass")
			assert.Equal(t, http.StatusUnauthorized, res.StatusCode)
			assert.Equal(t, unauthRes, body)
			assert.Empty(t, res.Header.Get("Retry-After"))
			assert.Equal(t, i+1, pub.count(), "attempts under limit must keep publishing user.login_fail")
		}

		// Unknown e-mails are not tracked or rate-limited.
		for i := 0; i < 5; i++ {
			res, body := postLogin(t, ts.Client(), ts.URL, "unknown@example.com", "wrong-pass")
			assert.Equal(t, http.StatusUnauthorized, res.StatusCode)
			assert.Equal(t, unauthRes, body)
		}

		// Advance 30.5s: remaining window is 269.5s -> Retry-After ceiling is 270.
		now = now.Add(30*time.Second + 500*time.Millisecond)
		res, body := postLogin(t, ts.Client(), ts.URL, validEmail, validPass)
		assert.Equal(t, http.StatusTooManyRequests, res.StatusCode)
		assert.Equal(t, apiutil.ContentTypeJSON, res.Header.Get("Content-Type"))
		assert.Equal(t, "270", res.Header.Get("Retry-After"))
		assert.Equal(t, rateLimitedRes, body)
		assert.Equal(t, 8, pub.count(), "rate-limited attempt must not publish user.login_fail")

		// Window expiry restores valid login.
		now = now.Add(5 * time.Minute)
		res, _ = postLogin(t, ts.Client(), ts.URL, validEmail, validPass)
		assert.Equal(t, http.StatusCreated, res.StatusCode)
	})
}
