// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package invites_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/MainfluxLabs/mainflux/auth"
	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/mocks"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"github.com/MainfluxLabs/mainflux/users"
	httpapi "github.com/MainfluxLabs/mainflux/users/api/http"
	usmocks "github.com/MainfluxLabs/mainflux/users/mocks"
	"github.com/opentracing/opentracing-go/mocktracer"
	"github.com/stretchr/testify/assert"
	"golang.org/x/oauth2"
)

const (
	contentType        = "application/json"
	validEmail         = "user@example.com"
	platformOwnerEmail = "admin@example.com"
	validPass          = "brave-ocean-lantern"

	inviteDuration     = 7 * 24 * time.Hour
	inviteRedirectPath = "/register/invite"
	maxEmailSize       = 254
)

var (
	user          = users.User{Email: validEmail, ID: "574106f7-030e-4881-8ab0-151195c29f94", Password: validPass, Status: "enabled"}
	platformOwner = users.User{Email: platformOwnerEmail, ID: "371106m2-131g-5286-2mc1-540295c29f95", Password: validPass, Status: "enabled"}
	usersList     = []users.User{platformOwner, user}
	idProvider    = uuid.New()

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

type platformInviteReq struct {
	Email        string               `json:"email,omitempty"`
	OrgID        string               `json:"org_id,omitempty"`
	Role         string               `json:"role,omitempty"`
	GroupInvites []domain.GroupInvite `json:"group_invites,omitempty"`
	RedirectPath string               `json:"redirect_path,omitempty"`
}

type platformInvitesPageRes struct {
	Total   uint64                 `json:"total"`
	Invites []users.PlatformInvite `json:"invites"`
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
	usersRepo := usmocks.NewUserRepository(usersList)
	verificationsRepo := usmocks.NewEmailVerificationRepository(verificationsList)
	invitesRepo := usmocks.NewPlatformInvitesRepository()
	identityRepo := usmocks.NewIdentityRepository()
	hasher := usmocks.NewHasher()
	auth := mocks.NewAuthService(platformOwner.ID, usersList, nil)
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
		LoginRateLimit: users.LoginRateLimitConfig{
			MaxAttempts: 5,
			Window:      15 * time.Minute,
			Now:         time.Now,
		},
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

func TestCreatePlatformInvite(t *testing.T) {
	svc := newService()
	ts := newServer(svc)
	defer ts.Close()

	client := ts.Client()

	tokenPlatformOwner, err := svc.Login(context.Background(), platformOwner)
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s\n", err))

	tokenRegular, err := svc.Login(context.Background(), user)
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s\n", err))

	cases := []struct {
		desc        string
		req         string
		contentType string
		status      int
		token       string
	}{
		{
			"create platform invite",
			toJSON(platformInviteReq{Email: "new@user.com", RedirectPath: inviteRedirectPath}),
			contentType,
			http.StatusCreated,
			tokenPlatformOwner,
		},
		{
			"create platform invite as regular user",
			toJSON(platformInviteReq{Email: "new@user.com", RedirectPath: inviteRedirectPath}),
			contentType,
			http.StatusForbidden,
			tokenRegular,
		},
		{
			"create platform invite with invalid auth token",
			toJSON(platformInviteReq{Email: "new@user.com", RedirectPath: inviteRedirectPath}),
			contentType,
			http.StatusUnauthorized,
			"invalid",
		},
		{
			"create platform invite with org admin role and group invites",
			toJSON(platformInviteReq{
				Email: "new@user.com",
				OrgID: "orgID",
				Role:  domain.OrgAdmin,
				GroupInvites: []domain.GroupInvite{
					{
						GroupID:    "groupID",
						MemberRole: domain.GroupViewer,
					},
				},
				RedirectPath: inviteRedirectPath,
			}),
			contentType,
			http.StatusBadRequest,
			tokenPlatformOwner,
		},
		{
			"create platform invite with empty redirect path",
			toJSON(platformInviteReq{Email: "new@user.com", RedirectPath: ""}),
			contentType,
			http.StatusBadRequest,
			tokenPlatformOwner,
		},
		{
			"create platform invite with empty email",
			toJSON(platformInviteReq{Email: "", RedirectPath: inviteRedirectPath}),
			contentType,
			http.StatusBadRequest,
			tokenPlatformOwner,
		},
		{
			"create platform invite with empty auth token",
			toJSON(platformInviteReq{Email: "new@user.com", RedirectPath: inviteRedirectPath}),
			contentType,
			http.StatusUnauthorized,
			"",
		},
		{
			"create platform invite with empty request",
			"",
			contentType,
			http.StatusBadRequest,
			tokenPlatformOwner,
		},
		{
			"create platform invite with invalid request fromat",
			"{,",
			contentType,
			http.StatusBadRequest,
			tokenPlatformOwner,
		},
	}

	for _, tc := range cases {
		req := testRequest{
			client:      client,
			method:      http.MethodPost,
			url:         fmt.Sprintf("%s/invites", ts.URL),
			contentType: tc.contentType,
			body:        strings.NewReader(tc.req),
			token:       tc.token,
		}

		res, err := req.make()
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))

		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status code %d got %d", tc.desc, tc.status, res.StatusCode))
	}
}

func TestViewPlatformInvite(t *testing.T) {
	svc := newService()
	ts := newServer(svc)
	defer ts.Close()

	client := ts.Client()

	tokenPlatformOwner, err := svc.Login(context.Background(), platformOwner)
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s\n", err))

	invite, err := svc.CreatePlatformInvite(context.Background(), tokenPlatformOwner, inviteRedirectPath, "new@user.com", auth.OrgInvite{})
	assert.Nil(t, err, fmt.Sprintf("Inviting platform member expected to succeed: %s\n", err))

	cases := []struct {
		desc     string
		inviteID string
		status   int
	}{
		{
			"view platform invite",
			invite.ID,
			http.StatusOK,
		},
		{
			"view platform invite with invalid id",
			"invalid-123",
			http.StatusNotFound,
		},
	}

	for _, tc := range cases {
		req := testRequest{
			client: client,
			method: http.MethodGet,
			url:    fmt.Sprintf("%s/invites/%s", ts.URL, tc.inviteID),
		}

		res, err := req.make()
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))

		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status code %d got %d", tc.desc, tc.status, res.StatusCode))
	}
}

func TestListPlatformInvites(t *testing.T) {
	svc := newService()
	ts := newServer(svc)
	defer ts.Close()

	client := ts.Client()

	tokenPlatformOwner, err := svc.Login(context.Background(), platformOwner)
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s\n", err))

	tokenRegular, err := svc.Login(context.Background(), user)
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s\n", err))

	_, err = svc.CreatePlatformInvite(context.Background(), tokenPlatformOwner, inviteRedirectPath, "new@user.com", auth.OrgInvite{})
	assert.Nil(t, err, fmt.Sprintf("Inviting platform member expected to succeed: %s\n", err))

	_, err = svc.CreatePlatformInvite(context.Background(), tokenPlatformOwner, inviteRedirectPath, "new1@user.com", auth.OrgInvite{})
	assert.Nil(t, err, fmt.Sprintf("Inviting platform member expected to succeed: %s\n", err))

	cases := []struct {
		desc   string
		query  string
		status int
		token  string
		emails []string
	}{
		{
			desc:   "view platform invites",
			status: http.StatusOK,
			token:  tokenPlatformOwner,
			emails: []string{"new@user.com", "new1@user.com"},
		},
		{
			desc:   "view platform invites as regular user",
			status: http.StatusForbidden,
			token:  tokenRegular,
		},
		{
			desc:   "view platform invites with empty auth token",
			status: http.StatusUnauthorized,
			token:  "",
		},
		{
			desc:   "view platform invites with invalid auth token",
			status: http.StatusUnauthorized,
			token:  "invalid123",
		},
		{
			desc:   "view platform invites filtered by email",
			query:  "?email=NEW1",
			status: http.StatusOK,
			token:  tokenPlatformOwner,
			emails: []string{"new1@user.com"},
		},
		{
			desc:   "view platform invites filtered by email without matches",
			query:  "?email=missing",
			status: http.StatusOK,
			token:  tokenPlatformOwner,
			emails: []string{},
		},
		{
			desc:   "view platform invites filtered by too long email",
			query:  "?email=" + strings.Repeat("a", maxEmailSize+1),
			status: http.StatusBadRequest,
			token:  tokenPlatformOwner,
		},
	}

	for _, tc := range cases {
		req := testRequest{
			client: client,
			method: http.MethodGet,
			url:    fmt.Sprintf("%s/invites%s", ts.URL, tc.query),
			token:  tc.token,
		}

		res, err := req.make()
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))

		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status code %d got %d", tc.desc, tc.status, res.StatusCode))

		if tc.status != http.StatusOK {
			continue
		}

		var page platformInvitesPageRes
		err = json.NewDecoder(res.Body).Decode(&page)
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))

		emails := []string{}
		for _, inv := range page.Invites {
			emails = append(emails, inv.InviteeEmail)
		}

		assert.ElementsMatch(t, tc.emails, emails, fmt.Sprintf("%s: expected emails %v got %v", tc.desc, tc.emails, emails))
		assert.Equal(t, uint64(len(tc.emails)), page.Total, fmt.Sprintf("%s: expected total %d got %d", tc.desc, len(tc.emails), page.Total))
	}
}

func TestRevokePlatformInvite(t *testing.T) {
	svc := newService()
	ts := newServer(svc)
	defer ts.Close()

	client := ts.Client()

	tokenPlatformOwner, err := svc.Login(context.Background(), platformOwner)
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s\n", err))

	tokenRegular, err := svc.Login(context.Background(), user)
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s\n", err))

	invite, err := svc.CreatePlatformInvite(context.Background(), tokenPlatformOwner, inviteRedirectPath, "new@user.com", auth.OrgInvite{})
	assert.Nil(t, err, fmt.Sprintf("Inviting platform member expected to succeed: %s\n", err))

	cases := []struct {
		desc     string
		inviteID string
		status   int
		token    string
	}{
		{
			"revoke platform invite",
			invite.ID,
			http.StatusNoContent,
			tokenPlatformOwner,
		},
		{
			"revoke platform invite as regular user",
			invite.ID,
			http.StatusForbidden,
			tokenRegular,
		},
		{
			"revoke platform invite with invalid invite id",
			"invalid123",
			http.StatusNotFound,
			tokenPlatformOwner,
		},
		{
			"revoke platform invite with empty invalid auth token",
			invite.ID,
			http.StatusUnauthorized,
			"invalid123",
		},
		{
			"revoke platform invite with empty auth token",
			invite.ID,
			http.StatusUnauthorized,
			"",
		},
	}

	for _, tc := range cases {
		req := testRequest{
			client: client,
			method: http.MethodDelete,
			url:    fmt.Sprintf("%s/invites/%s", ts.URL, tc.inviteID),
			token:  tc.token,
		}

		res, err := req.make()
		assert.Nil(t, err, fmt.Sprintf("%s: unexpected error %s", tc.desc, err))

		assert.Equal(t, tc.status, res.StatusCode, fmt.Sprintf("%s: expected status code %d got %d", tc.desc, tc.status, res.StatusCode))
	}
}
