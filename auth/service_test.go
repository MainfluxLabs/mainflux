// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package auth_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/MainfluxLabs/mainflux/auth"
	"github.com/MainfluxLabs/mainflux/auth/jwt"
	"github.com/MainfluxLabs/mainflux/auth/mocks"
	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	thmocks "github.com/MainfluxLabs/mainflux/pkg/mocks"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"github.com/MainfluxLabs/mainflux/things"
	"github.com/MainfluxLabs/mainflux/users"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	redirectPathInvite = "/view-invite"

	secret             = "secret"
	email              = "test@example.com"
	platformOwnerEmail = "admin@example.com"
	ownerEmail         = "owner@test.com"
	viewerEmail        = "viewer@test.com"
	editorEmail        = "editor@test.com"
	adminEmail         = "admin@test.com"
	unregisteredEmail  = "unregistered@test.com"
	id                 = "testID"
	ownerID            = "ownerID"
	adminID            = "adminID"
	editorID           = "editorID"
	viewerID           = "viewerID"
	platformOwnerID    = "platformOwnerID"
	description        = "description"
	name               = "name"
	invalid            = "invalid"
	n                  = 10

	loginDuration      = 30 * time.Minute
	maxSessionDuration = 168 * time.Hour
	inviteDuration     = 7 * 24 * time.Hour
)

var (
	org           = auth.Org{Name: name, Description: description}
	memberships   = []auth.OrgMembership{{MemberID: "1", Email: adminEmail, Role: auth.Admin}, {MemberID: "2", Email: editorEmail, Role: auth.Editor}, {MemberID: "3", Email: viewerEmail, Role: auth.Viewer}}
	usersByEmails = map[string]users.User{adminEmail: {ID: adminID, Email: adminEmail}, editorEmail: {ID: editorID, Email: editorEmail}, viewerEmail: {ID: viewerID, Email: viewerEmail}, ownerEmail: {ID: ownerID, Email: ownerEmail}}
	usersByIDs    = map[string]users.User{adminID: {ID: adminID, Email: adminEmail}, editorID: {ID: editorID, Email: editorEmail}, viewerID: {ID: viewerID, Email: viewerEmail}, ownerID: {ID: ownerID, Email: ownerEmail}}
	idProvider    = uuid.New()
	metricsResult = auth.MetricsResult{StatusCode: http.StatusOK, Body: []byte(`{"status":"success"}`)}
)

func newService() auth.Service {
	keyRepo := mocks.NewKeyRepository()
	idMockProvider := uuid.NewMock()
	membsRepo := mocks.NewOrgMembershipsRepository()
	orgRepo := mocks.NewOrgRepository(membsRepo)
	roleRepo := mocks.NewRolesRepository()
	invitesRepo := mocks.NewInvitesRepository()
	emailerMock := mocks.NewEmailer()

	for i := 1; i <= 10; i++ {
		uEmail := fmt.Sprintf("example%d@test.com", i)
		uID := fmt.Sprintf("example%d", i)

		user := users.User{
			ID:    uID,
			Email: uEmail,
		}

		usersByEmails[uEmail] = user
		usersByIDs[uID] = user
	}

	uc := mocks.NewUsersService(usersByIDs, usersByEmails)
	tc := thmocks.NewThingsService(nil, nil, createGroups())
	t := jwt.New(secret)

	return auth.New(orgRepo, tc, uc, keyRepo, mocks.NewSessionRepository(), roleRepo, membsRepo, invitesRepo, emailerMock, mocks.NewMetricsReader(metricsResult), idMockProvider, t, loginDuration, maxSessionDuration, inviteDuration)
}

// newServiceWithMaxSessionDuration builds a service whose sessions are capped
// sooner than the default, so the hard cap can be reached in a test.
func newServiceWithMaxSessionDuration(maxDuration time.Duration) auth.Service {
	membsRepo := mocks.NewOrgMembershipsRepository()

	return auth.New(mocks.NewOrgRepository(membsRepo), thmocks.NewThingsService(nil, nil, createGroups()),
		mocks.NewUsersService(usersByIDs, usersByEmails), mocks.NewKeyRepository(), mocks.NewSessionRepository(),
		mocks.NewRolesRepository(), membsRepo, mocks.NewInvitesRepository(), mocks.NewEmailer(), nil,
		uuid.NewMock(), jwt.New(secret), loginDuration, maxDuration, inviteDuration)
}

// failingGroupMembershipsRemoval is a things client whose group memberships removal fails.
type failingGroupMembershipsRemoval struct {
	domain.ThingsClient
}

func (failingGroupMembershipsRemoval) RemoveGroupMembershipsByOrg(context.Context, string, ...string) error {
	return dbutil.ErrRemoveEntity
}

func newServiceWithThings(tc domain.ThingsClient) auth.Service {
	membsRepo := mocks.NewOrgMembershipsRepository()
	orgRepo := mocks.NewOrgRepository(membsRepo)
	uc := mocks.NewUsersService(usersByIDs, usersByEmails)
	keyRepo := mocks.NewKeyRepository()
	sessionRepo := mocks.NewSessionRepository()
	roleRepo := mocks.NewRolesRepository()
	invitesRepo := mocks.NewInvitesRepository()
	emailerMock := mocks.NewEmailer()
	t := jwt.New(secret)

	return auth.New(orgRepo, tc, uc, keyRepo, sessionRepo, roleRepo, membsRepo, invitesRepo,
		emailerMock, nil, uuid.NewMock(), t, loginDuration, maxSessionDuration, inviteDuration)
}

func TestRefreshSessionMaxDuration(t *testing.T) {
	svc := newServiceWithMaxSessionDuration(time.Minute)

	issuedAt := time.Now().Add(-10 * time.Minute)
	_, secret, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: issuedAt, IssuerID: id, Subject: email})
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	_, err = svc.Identify(context.Background(), secret)
	assert.True(t, errors.Contains(err, errors.ErrAuthentication), fmt.Sprintf("a token past the session cap expected to be rejected, got %s", err))

	_, err = svc.RefreshToken(context.Background(), secret)
	assert.True(t, errors.Contains(err, auth.ErrSessionExpired), fmt.Sprintf("expected the session cap to be enforced, got %s", err))

	_, err = svc.Identify(context.Background(), secret)
	assert.True(t, errors.Contains(err, errors.ErrAuthentication), fmt.Sprintf("the capped token expected to be rejected, got %s", err))
}

func createGroups() map[string]things.Group {
	groups := make(map[string]things.Group, n)
	for i := 0; i < n; i++ {
		groupId := fmt.Sprintf(id+"-%d", i)
		groups[groupId] = things.Group{
			ID:          groupId,
			Name:        fmt.Sprintf(name+"-%d", i),
			Description: fmt.Sprintf(description+"-%d", i),
			Metadata:    map[string]any{"meta": "data"},
		}
	}

	return groups
}

func TestIssue(t *testing.T) {
	svc := newService()
	_, secret, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: id, Subject: email})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	impersonator := &domain.Identity{ID: ownerID, Email: ownerEmail}
	_, impersonatedSecret, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: id, Subject: email, Impersonator: impersonator})
	assert.Nil(t, err, fmt.Sprintf("Issuing impersonated login key expected to succeed: %s", err))

	cases := []struct {
		desc  string
		key   auth.Key
		token string
		err   error
	}{
		{
			desc: "issue login key",
			key: auth.Key{
				Type:     auth.LoginKey,
				IssuedAt: time.Now(),
				IssuerID: id,
				Subject:  email,
			},
			token: secret,
			err:   nil,
		},
		{
			desc: "issue login key with no issuer",
			key: auth.Key{
				Type:     auth.LoginKey,
				IssuedAt: time.Now(),
			},
			token: secret,
			err:   apiutil.ErrInvalidAPIKey,
		},
		{
			desc: "issue login key with no time",
			key: auth.Key{
				Type: auth.LoginKey,
			},
			token: secret,
			err:   auth.ErrInvalidKeyIssuedAt,
		},
		{
			desc: "issue API key",
			key: auth.Key{
				Type:     auth.APIKey,
				IssuedAt: time.Now(),
			},
			token: secret,
			err:   nil,
		},
		{
			desc: "issue API key with an invalid token",
			key: auth.Key{
				Type:     auth.APIKey,
				IssuedAt: time.Now(),
			},
			token: "invalid",
			err:   errors.ErrAuthentication,
		},
		{
			desc: "issue API key with an impersonated token",
			key: auth.Key{
				Type:     auth.APIKey,
				IssuedAt: time.Now(),
			},
			token: impersonatedSecret,
			err:   errors.ErrAuthorization,
		},
		{
			desc: "issue API key with no time",
			key: auth.Key{
				Type: auth.APIKey,
			},
			token: secret,
			err:   auth.ErrInvalidKeyIssuedAt,
		},
		{
			desc: "issue recovery key",
			key: auth.Key{
				Type:     auth.RecoveryKey,
				IssuedAt: time.Now(),
			},
			token: "",
			err:   nil,
		},
		{
			desc: "issue recovery with no issue time",
			key: auth.Key{
				Type: auth.RecoveryKey,
			},
			token: secret,
			err:   auth.ErrInvalidKeyIssuedAt,
		},
	}

	for _, tc := range cases {
		_, _, err := svc.Issue(context.Background(), tc.token, tc.key)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s expected %s got %s\n", tc.desc, tc.err, err))
	}
}

func TestRefresh(t *testing.T) {
	svc := newService()

	loginKey := auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: id, Subject: email}
	_, loginSecret, err := svc.Issue(context.Background(), "", loginKey)
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	_, apiSecret, err := svc.Issue(context.Background(), loginSecret, auth.Key{Type: auth.APIKey, IssuedAt: time.Now(), IssuerID: id, Subject: email})
	assert.Nil(t, err, fmt.Sprintf("Issuing API key expected to succeed: %s", err))

	_, recoverySecret, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.RecoveryKey, IssuedAt: time.Now(), IssuerID: id, Subject: email})
	assert.Nil(t, err, fmt.Sprintf("Issuing recovery key expected to succeed: %s", err))

	cases := []struct {
		desc  string
		token string
		err   error
	}{
		{
			desc:  "refresh a valid login key",
			token: loginSecret,
			err:   nil,
		},
		{
			desc:  "refresh an API key",
			token: apiSecret,
			err:   errors.ErrAuthentication,
		},
		{
			desc:  "refresh a recovery key",
			token: recoverySecret,
			err:   errors.ErrAuthentication,
		},
		{
			desc:  "refresh an invalid token",
			token: "invalid",
			err:   errors.ErrAuthentication,
		},
		{
			desc:  "refresh an empty token",
			token: "",
			err:   errors.ErrAuthentication,
		},
	}

	for _, tc := range cases {
		_, err := svc.RefreshToken(context.Background(), tc.token)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s expected %s got %s\n", tc.desc, tc.err, err))
	}
}

func TestRefreshRotatesToken(t *testing.T) {
	svc := newService()

	_, secret, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: id, Subject: email})
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	rotated, err := svc.RefreshToken(context.Background(), secret)
	require.Nil(t, err, fmt.Sprintf("Refreshing login key expected to succeed: %s", err))
	assert.NotEqual(t, secret, rotated, "expected rotation to mint a different token")

	identity, err := svc.Identify(context.Background(), rotated)
	assert.Nil(t, err, fmt.Sprintf("Identifying rotated key expected to succeed: %s", err))
	assert.Equal(t, id, identity.ID, fmt.Sprintf("expected id %s got %s", id, identity.ID))
	assert.Equal(t, email, identity.Email, fmt.Sprintf("expected email %s got %s", email, identity.Email))

	_, err = svc.Identify(context.Background(), secret)
	assert.True(t, errors.Contains(err, errors.ErrAuthentication), fmt.Sprintf("the rotated-away token expected to be rejected, got %s", err))
}

func TestRefreshReuseKillsSession(t *testing.T) {
	svc := newService()

	_, secret, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: id, Subject: email})
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	rotated, err := svc.RefreshToken(context.Background(), secret)
	require.Nil(t, err, fmt.Sprintf("Refreshing login key expected to succeed: %s", err))

	_, err = svc.RefreshToken(context.Background(), secret)
	assert.True(t, errors.Contains(err, auth.ErrSessionReuse), fmt.Sprintf("expected reuse to be detected, got %s", err))

	_, err = svc.Identify(context.Background(), rotated)
	assert.True(t, errors.Contains(err, errors.ErrAuthentication), fmt.Sprintf("the killed family's token expected to be rejected, got %s", err))

	_, err = svc.RefreshToken(context.Background(), rotated)
	assert.True(t, errors.Contains(err, auth.ErrSessionReuse), fmt.Sprintf("expected refresh on a killed session to fail, got %s", err))
}

func TestRefreshReuseDoesNotKillOtherSessions(t *testing.T) {
	svc := newService()

	_, first, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: id, Subject: email})
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	_, second, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: id, Subject: email})
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	_, err = svc.RefreshToken(context.Background(), first)
	require.Nil(t, err, fmt.Sprintf("Refreshing login key expected to succeed: %s", err))

	_, err = svc.RefreshToken(context.Background(), first)
	assert.True(t, errors.Contains(err, auth.ErrSessionReuse), fmt.Sprintf("expected reuse to be detected, got %s", err))

	_, err = svc.RefreshToken(context.Background(), second)
	assert.Nil(t, err, fmt.Sprintf("the other session expected to survive: %s", err))
}

// Only one of two refreshes racing on the same token may rotate it, or the
// family is left with two usable tokens and a theft goes unnoticed.
func TestRefreshConcurrentRotationYieldsOneWinner(t *testing.T) {
	svc := newService()

	_, secret, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: id, Subject: email})
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	const racers = 8
	var wg sync.WaitGroup
	results := make([]error, racers)
	tokens := make([]string, racers)

	wg.Add(racers)
	for i := 0; i < racers; i++ {
		go func(i int) {
			defer wg.Done()
			tokens[i], results[i] = svc.RefreshToken(context.Background(), secret)
		}(i)
	}
	wg.Wait()

	winners := 0
	for i, err := range results {
		if err == nil {
			winners++
			assert.NotEmpty(t, tokens[i], "a winning rotation must return a token")
			continue
		}
		assert.True(t, errors.Contains(err, auth.ErrSessionReuse), fmt.Sprintf("losers must be reported as reuse, got %s", err))
	}

	assert.Equal(t, 1, winners, fmt.Sprintf("expected exactly one rotation to win, got %d", winners))
}

func TestLogout(t *testing.T) {
	svc := newService()

	_, first, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: id, Subject: email})
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	_, second, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: id, Subject: email})
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	err = svc.Logout(context.Background(), first)
	assert.Nil(t, err, fmt.Sprintf("Logout expected to succeed: %s", err))

	_, err = svc.Identify(context.Background(), first)
	assert.True(t, errors.Contains(err, errors.ErrAuthentication), fmt.Sprintf("the logged out token expected to be rejected, got %s", err))

	_, err = svc.Identify(context.Background(), second)
	assert.Nil(t, err, fmt.Sprintf("the other session's token expected to survive logout: %s", err))

	_, err = svc.RefreshToken(context.Background(), first)
	assert.NotNil(t, err, "expected the logged out session to be unextendable")

	_, err = svc.RefreshToken(context.Background(), second)
	assert.Nil(t, err, fmt.Sprintf("the other session expected to survive logout: %s", err))
}

func TestLogoutAll(t *testing.T) {
	svc := newService()

	_, first, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: id, Subject: email})
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	_, second, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: id, Subject: email})
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	err = svc.LogoutAll(context.Background(), first)
	assert.Nil(t, err, fmt.Sprintf("LogoutAll expected to succeed: %s", err))

	for _, token := range []string{first, second} {
		_, err = svc.Identify(context.Background(), token)
		assert.True(t, errors.Contains(err, errors.ErrAuthentication), fmt.Sprintf("a logged out token expected to be rejected, got %s", err))

		_, err = svc.RefreshToken(context.Background(), token)
		assert.NotNil(t, err, "expected every session to be unextendable")
	}

	_, own, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: id, Subject: email})
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	impersonator := &domain.Identity{ID: ownerID, Email: ownerEmail}
	_, impersonated, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: id, Subject: email, Impersonator: impersonator})
	require.Nil(t, err, fmt.Sprintf("Issuing impersonated login key expected to succeed: %s", err))

	err = svc.LogoutAll(context.Background(), impersonated)
	assert.Nil(t, err, fmt.Sprintf("LogoutAll from an impersonated session expected to succeed: %s", err))

	_, err = svc.Identify(context.Background(), impersonated)
	assert.True(t, errors.Contains(err, errors.ErrAuthentication), fmt.Sprintf("the impersonated token expected to be rejected, got %s", err))

	_, err = svc.Identify(context.Background(), own)
	assert.Nil(t, err, fmt.Sprintf("the impersonated user's own session expected to stay alive: %s", err))
}

// RevokeSessions is the path another service takes after a credential
// change, so unlike LogoutAll it must work from a user ID alone, with no token
// of that user's in hand.
func TestRevokeSessions(t *testing.T) {
	svc := newService()

	_, first, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: id, Subject: email})
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	_, second, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: id, Subject: email})
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	impersonator := &domain.Identity{ID: id, Email: email}
	_, impersonated, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: ownerID, Subject: ownerEmail, Impersonator: impersonator})
	require.Nil(t, err, fmt.Sprintf("Issuing impersonated login key expected to succeed: %s", err))

	err = svc.RevokeSessions(context.Background(), id)
	assert.Nil(t, err, fmt.Sprintf("RevokeSessions expected to succeed: %s", err))

	for _, token := range []string{first, second, impersonated} {
		_, err = svc.Identify(context.Background(), token)
		assert.True(t, errors.Contains(err, errors.ErrAuthentication), fmt.Sprintf("a revoked token expected to be rejected, got %s", err))

		_, err = svc.RefreshToken(context.Background(), token)
		assert.NotNil(t, err, "expected every session of the user to be unextendable")
	}

	err = svc.RevokeSessions(context.Background(), "")
	assert.True(t, errors.Contains(err, apiutil.ErrMissingUserID), fmt.Sprintf("expected an empty user id to be rejected, got %s", err))
}

// Revoking one user must not touch another's sessions.
func TestRevokeSessionsIsScopedToUser(t *testing.T) {
	svc := newService()

	_, other, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: "other-user", Subject: "other@example.com"})
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	err = svc.RevokeSessions(context.Background(), id)
	require.Nil(t, err, fmt.Sprintf("RevokeSessions expected to succeed: %s", err))

	_, err = svc.RefreshToken(context.Background(), other)
	assert.Nil(t, err, fmt.Sprintf("another user's session expected to survive: %s", err))
}

// A revoked token keeps a valid signature until it expires, so without a
// session check it could log its owner out over and over.
func TestLogoutRejectsRevokedToken(t *testing.T) {
	svc := newService()

	_, secret, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: id, Subject: email})
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	require.Nil(t, svc.Logout(context.Background(), secret), "Logout expected to succeed")

	err = svc.Logout(context.Background(), secret)
	assert.True(t, errors.Contains(err, errors.ErrAuthentication), fmt.Sprintf("expected a revoked token to be rejected, got %s", err))

	err = svc.LogoutAll(context.Background(), secret)
	assert.True(t, errors.Contains(err, errors.ErrAuthentication), fmt.Sprintf("expected a revoked token to be rejected, got %s", err))

	_, next, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: id, Subject: email})
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	assert.True(t, errors.Contains(svc.LogoutAll(context.Background(), secret), errors.ErrAuthentication), "expected a revoked token to stay rejected")

	_, err = svc.RefreshToken(context.Background(), next)
	assert.Nil(t, err, fmt.Sprintf("the new session expected to survive, got %s", err))
}

func TestRevoke(t *testing.T) {
	svc := newService()
	_, secret, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: id, Subject: email})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	key := auth.Key{
		Type:     auth.APIKey,
		IssuedAt: time.Now(),
		IssuerID: id,
		Subject:  email,
	}
	newKey, _, err := svc.Issue(context.Background(), secret, key)
	assert.Nil(t, err, fmt.Sprintf("Issuing user's key expected to succeed: %s", err))

	cases := []struct {
		desc  string
		id    string
		token string
		err   error
	}{
		{
			desc:  "revoke login key",
			id:    newKey.ID,
			token: secret,
			err:   nil,
		},
		{
			desc:  "revoke non-existing login key",
			id:    newKey.ID,
			token: secret,
			err:   dbutil.ErrNotFound,
		},
		{
			desc:  "revoke with empty login key",
			id:    newKey.ID,
			token: "",
			err:   errors.ErrAuthentication,
		},
	}

	for _, tc := range cases {
		err := svc.Revoke(context.Background(), tc.token, tc.id)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s expected %s got %s\n", tc.desc, tc.err, err))
	}
}

func TestRevokeAPIKeys(t *testing.T) {
	svc := newService()
	_, secret, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: id, Subject: email})
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	_, otherSecret, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: ownerID, Subject: ownerEmail})
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	_, apiKey, err := svc.Issue(context.Background(), secret, auth.Key{Type: auth.APIKey, IssuedAt: time.Now()})
	require.Nil(t, err, fmt.Sprintf("Issuing API key expected to succeed: %s", err))
	_, otherAPIKey, err := svc.Issue(context.Background(), otherSecret, auth.Key{Type: auth.APIKey, IssuedAt: time.Now()})
	require.Nil(t, err, fmt.Sprintf("Issuing API key expected to succeed: %s", err))

	cases := []struct {
		desc   string
		userID string
		err    error
	}{
		{
			desc:   "revoke API keys",
			userID: id,
			err:    nil,
		},
		{
			desc:   "revoke API keys of user without API keys",
			userID: id,
			err:    nil,
		},
		{
			desc:   "revoke API keys without user id",
			userID: "",
			err:    apiutil.ErrMissingUserID,
		},
	}

	for _, tc := range cases {
		err := svc.RevokeAPIKeys(context.Background(), tc.userID)
		msg := fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err)
		assert.True(t, errors.Contains(err, tc.err), msg)
	}

	_, err = svc.Identify(context.Background(), apiKey)
	msg := fmt.Sprintf("revoked API key: expected %s got %s\n", errors.ErrAuthentication, err)
	assert.True(t, errors.Contains(err, errors.ErrAuthentication), msg)

	_, err = svc.Identify(context.Background(), secret)
	assert.Nil(t, err, fmt.Sprintf("login key of the user expected to survive: %s", err))

	_, err = svc.Identify(context.Background(), otherAPIKey)
	assert.Nil(t, err, fmt.Sprintf("API key of another user expected to survive: %s", err))
}

func TestRetrieve(t *testing.T) {
	svc := newService()
	_, secret, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), Subject: email, IssuerID: id})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	key := auth.Key{
		ID:       "id",
		Type:     auth.APIKey,
		IssuerID: id,
		Subject:  email,
		IssuedAt: time.Now(),
	}

	_, userToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: id, Subject: email})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	apiKey, apiToken, err := svc.Issue(context.Background(), secret, key)
	assert.Nil(t, err, fmt.Sprintf("Issuing login's key expected to succeed: %s", err))

	_, resetToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.RecoveryKey, IssuedAt: time.Now()})
	assert.Nil(t, err, fmt.Sprintf("Issuing reset key expected to succeed: %s", err))

	_, loggedOutToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: id, Subject: email})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	err = svc.Logout(context.Background(), loggedOutToken)
	assert.Nil(t, err, fmt.Sprintf("Logout expected to succeed: %s", err))

	cases := []struct {
		desc  string
		id    string
		token string
		err   error
	}{
		{
			desc:  "retrieve login key",
			id:    apiKey.ID,
			token: userToken,
			err:   nil,
		},
		{
			desc:  "retrieve non-existing login key",
			id:    "invalid",
			token: userToken,
			err:   dbutil.ErrNotFound,
		},
		{
			desc:  "retrieve with wrong login key",
			id:    apiKey.ID,
			token: "wrong",
			err:   errors.ErrAuthentication,
		},
		{
			desc:  "retrieve with API token",
			id:    apiKey.ID,
			token: apiToken,
			err:   errors.ErrAuthentication,
		},
		{
			desc:  "retrieve with reset token",
			id:    apiKey.ID,
			token: resetToken,
			err:   errors.ErrAuthentication,
		},
		{
			desc:  "retrieve with logged out login token",
			id:    apiKey.ID,
			token: loggedOutToken,
			err:   errors.ErrAuthentication,
		},
	}

	for _, tc := range cases {
		_, err := svc.RetrieveKey(context.Background(), tc.token, tc.id)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s expected %s got %s\n", tc.desc, tc.err, err))
	}
}

func TestIdentify(t *testing.T) {
	svc := newService()

	_, loginSecret, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: id, Subject: email})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	_, recoverySecret, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.RecoveryKey, IssuedAt: time.Now(), IssuerID: id, Subject: email})
	assert.Nil(t, err, fmt.Sprintf("Issuing reset key expected to succeed: %s", err))

	_, apiSecret, err := svc.Issue(context.Background(), loginSecret, auth.Key{Type: auth.APIKey, IssuerID: id, Subject: email, IssuedAt: time.Now(), ExpiresAt: time.Now().Add(time.Minute)})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	exp1 := time.Now().Add(-2 * time.Second)
	_, expSecret, err := svc.Issue(context.Background(), loginSecret, auth.Key{Type: auth.APIKey, IssuedAt: time.Now(), ExpiresAt: exp1})
	assert.Nil(t, err, fmt.Sprintf("Issuing expired login key expected to succeed: %s", err))

	invalidSecret, err := jwt.New(secret).Issue(auth.Key{Type: 22, IssuedAt: time.Now(), IssuerID: id, Subject: email})
	assert.Nil(t, err, fmt.Sprintf("Signing a key of an unknown type expected to succeed: %s", err))

	tokenizer := jwt.New(secret)

	unknownSessionSecret, err := tokenizer.Issue(auth.Key{ID: "unknown", Type: auth.LoginKey, IssuedAt: time.Now(), ExpiresAt: time.Now().Add(time.Minute), IssuerID: ownerID, Subject: ownerEmail})
	assert.Nil(t, err, fmt.Sprintf("Signing a login key without a session expected to succeed: %s", err))

	loginKey, err := tokenizer.Parse(loginSecret)
	assert.Nil(t, err, fmt.Sprintf("Parsing login key expected to succeed: %s", err))

	otherUserSecret, err := tokenizer.Issue(auth.Key{ID: loginKey.ID, Type: auth.LoginKey, IssuedAt: time.Now(), ExpiresAt: time.Now().Add(time.Minute), IssuerID: ownerID, Subject: ownerEmail})
	assert.Nil(t, err, fmt.Sprintf("Signing a login key with another user's session expected to succeed: %s", err))

	impersonator := &domain.Identity{ID: ownerID, Email: ownerEmail}
	_, impersonatedSecret, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: id, Subject: email, Impersonator: impersonator})
	assert.Nil(t, err, fmt.Sprintf("Issuing impersonated login key expected to succeed: %s", err))

	refreshedImpersonatedSecret, err := svc.RefreshToken(context.Background(), impersonatedSecret)
	assert.Nil(t, err, fmt.Sprintf("Refreshing impersonated login key expected to succeed: %s", err))

	cases := []struct {
		desc string
		key  string
		idt  auth.Identity
		err  error
	}{
		{
			desc: "identify login key",
			key:  loginSecret,
			idt:  auth.Identity{ID: id, Email: email},
			err:  nil,
		},
		{
			desc: "identify refreshed impersonated login key",
			key:  refreshedImpersonatedSecret,
			idt:  auth.Identity{ID: id, Email: email, Impersonator: impersonator},
			err:  nil,
		},
		{
			desc: "identify login key without a session",
			key:  unknownSessionSecret,
			idt:  auth.Identity{},
			err:  errors.ErrAuthentication,
		},
		{
			desc: "identify login key with another user's session",
			key:  otherUserSecret,
			idt:  auth.Identity{},
			err:  errors.ErrAuthentication,
		},
		{
			desc: "identify recovery key",
			key:  recoverySecret,
			idt:  auth.Identity{},
			err:  errors.ErrAuthentication,
		},
		{
			desc: "identify API key",
			key:  apiSecret,
			idt:  auth.Identity{ID: id, Email: email},
			err:  nil,
		},
		{
			desc: "identify expired API key",
			key:  expSecret,
			idt:  auth.Identity{},
			err:  auth.ErrAPIKeyExpired,
		},
		{
			desc: "identify expired key",
			key:  invalidSecret,
			idt:  auth.Identity{},
			err:  errors.ErrAuthentication,
		},
		{
			desc: "identify invalid key",
			key:  "invalid",
			idt:  auth.Identity{},
			err:  errors.ErrAuthentication,
		},
	}

	for _, tc := range cases {
		idt, err := svc.Identify(context.Background(), tc.key)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s expected %s got %s\n", tc.desc, tc.err, err))
		assert.Equal(t, tc.idt, idt, fmt.Sprintf("%s expected %v got %v\n", tc.desc, tc.idt, idt))
	}

	// The first use of the expired API key already removed it.
	_, err = svc.Identify(context.Background(), expSecret)
	assert.True(t, errors.Contains(err, auth.ErrAPIKeyExpired), fmt.Sprintf("expected %s got %s\n", auth.ErrAPIKeyExpired, err))
	assert.False(t, errors.Contains(err, dbutil.ErrNotFound), fmt.Sprintf("expected no %s got %s\n", dbutil.ErrNotFound, err))
}

func TestIdentifyRecovery(t *testing.T) {
	svc := newService()

	_, loginSecret, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: id, Subject: email})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	_, recoverySecret, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.RecoveryKey, IssuedAt: time.Now(), IssuerID: id, Subject: email})
	assert.Nil(t, err, fmt.Sprintf("Issuing reset key expected to succeed: %s", err))

	_, apiSecret, err := svc.Issue(context.Background(), loginSecret, auth.Key{Type: auth.APIKey, IssuerID: id, Subject: email, IssuedAt: time.Now(), ExpiresAt: time.Now().Add(time.Minute)})
	assert.Nil(t, err, fmt.Sprintf("Issuing API key expected to succeed: %s", err))

	cases := []struct {
		desc string
		key  string
		idt  auth.Identity
		err  error
	}{
		{
			desc: "identify recovery key",
			key:  recoverySecret,
			idt:  auth.Identity{ID: id, Email: email},
			err:  nil,
		},
		{
			desc: "identify login key",
			key:  loginSecret,
			idt:  auth.Identity{},
			err:  errors.ErrAuthentication,
		},
		{
			desc: "identify API key",
			key:  apiSecret,
			idt:  auth.Identity{},
			err:  errors.ErrAuthentication,
		},
		{
			desc: "identify invalid key",
			key:  "invalid",
			idt:  auth.Identity{},
			err:  errors.ErrAuthentication,
		},
	}

	for _, tc := range cases {
		idt, err := svc.IdentifyRecovery(context.Background(), tc.key)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s expected %s got %s\n", tc.desc, tc.err, err))
		assert.Equal(t, tc.idt, idt, fmt.Sprintf("%s expected %v got %v\n", tc.desc, tc.idt, idt))
	}
}

func TestAuthorize(t *testing.T) {
	svc := newService()

	_, adminToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: adminID, Subject: adminEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	err = svc.AssignRole(context.Background(), adminID, auth.PlatformAdmin)
	require.Nil(t, err, fmt.Sprintf("saving role expected to succeed: %s", err))

	pr := auth.AuthzReq{Token: adminToken, Subject: auth.PlatformSub}
	err = svc.Authorize(context.Background(), pr)
	require.Nil(t, err, fmt.Sprintf("authorizing initial %v authz request expected to succeed: %s", pr, err))
}

func TestQueryMetrics(t *testing.T) {
	svc := newService()

	_, adminToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: adminID, Subject: adminEmail})
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	err = svc.AssignRole(context.Background(), adminID, auth.PlatformAdmin)
	require.Nil(t, err, fmt.Sprintf("saving role expected to succeed: %s", err))

	_, viewerToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: viewerID, Subject: viewerEmail})
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	params := url.Values{"query": []string{"up"}}

	cases := []struct {
		desc     string
		token    string
		endpoint string
		res      auth.MetricsResult
		err      error
	}{
		{
			desc:     "query metrics as platform admin",
			token:    adminToken,
			endpoint: auth.MetricsQuery,
			res:      metricsResult,
			err:      nil,
		},
		{
			desc:     "query metrics range as platform admin",
			token:    adminToken,
			endpoint: auth.MetricsQueryRange,
			res:      metricsResult,
			err:      nil,
		},
		{
			desc:     "query metrics as user without platform role",
			token:    viewerToken,
			endpoint: auth.MetricsQuery,
			res:      auth.MetricsResult{},
			err:      errors.ErrAuthorization,
		},
		{
			desc:     "query metrics with invalid token",
			token:    invalid,
			endpoint: auth.MetricsQuery,
			res:      auth.MetricsResult{},
			err:      errors.ErrAuthentication,
		},
	}

	for _, tc := range cases {
		res, err := svc.QueryMetrics(context.Background(), tc.token, tc.endpoint, params)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, res, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, res))
	}
}

func TestCreateOrg(t *testing.T) {
	svc := newService()

	_, ownerToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: ownerID, Subject: ownerEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	cases := []struct {
		desc  string
		token string
		org   auth.Org
		err   error
	}{
		{
			desc:  "create org",
			token: ownerToken,
			org:   org,
			err:   nil,
		}, {
			desc:  "create org with wrong credentials",
			token: "invalid",
			org:   org,
			err:   errors.ErrAuthentication,
		}, {
			desc:  "create org without credentials",
			token: "",
			org:   org,
			err:   errors.ErrAuthentication,
		},
		{
			desc:  "create org without name and description",
			token: ownerToken,
			org:   auth.Org{},
			err:   nil,
		},
	}

	for _, tc := range cases {
		_, err := svc.CreateOrg(context.Background(), tc.token, tc.org)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s expected %s got %s\n", tc.desc, tc.err, err))
	}

}

func TestListOrgs(t *testing.T) {
	svc := newService()

	_, ownerToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: ownerID, Subject: ownerEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	_, platformOwnerToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: platformOwnerID, Subject: platformOwnerEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	for i := 0; i < n; i++ {
		org.Name = fmt.Sprintf("org-%d", i)
		org.Description = fmt.Sprintf("description-%d", i)
		_, err := svc.CreateOrg(context.Background(), ownerToken, org)
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))
	}

	err = svc.AssignRole(context.Background(), platformOwnerID, auth.PlatformOwner)
	require.Nil(t, err, fmt.Sprintf("saving role expected to succeed: %s", err))

	cases := []struct {
		desc  string
		token string
		meta  auth.PageMetadata
		size  uint64
		err   error
	}{
		{
			desc:  "list orgs",
			token: ownerToken,
			meta: auth.PageMetadata{
				Offset: 0,
				Limit:  n,
			},
			size: n,
			err:  nil,
		}, {
			desc:  "list orgs as system admin",
			token: platformOwnerToken,
			meta: auth.PageMetadata{
				Offset: 0,
				Limit:  n,
			},
			size: n,
			err:  nil,
		}, {
			desc:  "list orgs with wrong credentials",
			token: invalid,
			meta:  auth.PageMetadata{},
			size:  0,
			err:   errors.ErrAuthentication,
		}, {
			desc:  "list orgs without credentials",
			token: "",
			meta:  auth.PageMetadata{},
			size:  0,
			err:   errors.ErrAuthentication,
		}, {
			desc:  "list half of total orgs",
			token: ownerToken,
			meta: auth.PageMetadata{
				Offset: n / 2,
				Limit:  n,
			},
			size: n / 2,
			err:  nil,
		}, {
			desc:  "list last org",
			token: ownerToken,
			meta: auth.PageMetadata{
				Offset: n - 1,
				Limit:  n,
			},
			size: 1,
			err:  nil,
		},
	}

	for _, tc := range cases {
		page, err := svc.ListOrgs(context.Background(), tc.token, tc.meta)
		size := uint64(len(page.Orgs))
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s expected %s got %s\n", tc.desc, tc.err, err))
		assert.Equal(t, tc.size, size, fmt.Sprintf("%s: expected %d got %d\n", tc.desc, tc.size, size))
	}
}

func TestRemoveOrg(t *testing.T) {
	svc := newService()

	_, ownerToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: ownerID, Subject: ownerEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	_, viewerToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: viewerID, Subject: viewerEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	_, editorToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: editorID, Subject: editorEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	_, adminToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: adminID, Subject: adminEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	res, err := svc.CreateOrg(context.Background(), ownerToken, org)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

	_, err = svc.CreateOrgMemberships(context.Background(), ownerToken, res.ID, memberships...)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

	cases := []struct {
		desc  string
		token string
		id    string
		err   error
	}{
		{
			desc:  "remove org with wrong credentials",
			token: invalid,
			id:    res.ID,
			err:   errors.ErrAuthentication,
		},
		{
			desc:  "remove org without credentials",
			token: "",
			id:    res.ID,
			err:   errors.ErrAuthentication,
		},
		{
			desc:  "remove non-existing org",
			token: ownerToken,
			id:    invalid,
			err:   dbutil.ErrNotFound,
		},
		{
			desc:  "remove org as viewer",
			token: viewerToken,
			id:    res.ID,
			err:   errors.ErrAuthorization,
		},
		{
			desc:  "remove org as editor",
			token: editorToken,
			id:    res.ID,
			err:   errors.ErrAuthorization,
		},
		{
			desc:  "remove org as admin",
			token: adminToken,
			id:    res.ID,
			err:   errors.ErrAuthorization,
		},
		{
			desc:  "remove org as owner",
			token: ownerToken,
			id:    res.ID,
			err:   nil,
		},
		{
			desc:  "remove removed org",
			token: ownerToken,
			id:    res.ID,
			err:   dbutil.ErrNotFound,
		},
		{
			desc:  "remove non-existing org",
			token: ownerToken,
			id:    invalid,
			err:   dbutil.ErrNotFound,
		},
	}

	for _, tc := range cases {
		err := svc.RemoveOrgs(context.Background(), tc.token, tc.id)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s expected %s got %s\n", tc.desc, tc.err, err))
	}
}

func TestUpdateOrg(t *testing.T) {
	svc := newService()

	_, ownerToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: ownerID, Subject: ownerEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	_, viewerToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: viewerID, Subject: viewerEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	_, editorToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: editorID, Subject: editorEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	_, adminToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: adminID, Subject: adminEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	res, err := svc.CreateOrg(context.Background(), ownerToken, org)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

	_, err = svc.CreateOrgMemberships(context.Background(), ownerToken, res.ID, memberships...)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

	upOrg := auth.Org{
		ID:          res.ID,
		Name:        "updated_name",
		Description: "updated_description",
	}

	cases := []struct {
		desc  string
		token string
		org   auth.Org
		err   error
	}{
		{
			desc:  "update org as viewer",
			token: viewerToken,
			org:   upOrg,
			err:   errors.ErrAuthorization,
		},
		{
			desc:  "update org as editor",
			token: editorToken,
			org:   upOrg,
			err:   errors.ErrAuthorization,
		},
		{
			desc:  "update org as admin",
			token: adminToken,
			org:   upOrg,
			err:   nil,
		},
		{
			desc:  "update org as owner",
			token: ownerToken,
			org:   upOrg,
			err:   nil,
		},
		{
			desc:  "update org with wrong credentials",
			token: invalid,
			org:   upOrg,
			err:   errors.ErrAuthentication,
		},
		{
			desc:  "update org without credentials",
			token: "",
			org:   upOrg,
			err:   errors.ErrAuthentication,
		},
		{
			desc:  "update non-existing org",
			token: ownerToken,
			org:   auth.Org{},
			err:   dbutil.ErrNotFound,
		},
	}

	for _, tc := range cases {
		_, err := svc.UpdateOrg(context.Background(), tc.token, tc.org)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s expected %s got %s\n", tc.desc, tc.err, err))
	}
}

func TestViewOrg(t *testing.T) {
	svc := newService()

	_, ownerToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: ownerID, Subject: ownerEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	_, viewerToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: viewerID, Subject: viewerEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	_, editorToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: editorID, Subject: editorEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	_, adminToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: adminID, Subject: adminEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	_, platformOwnerToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: platformOwnerID, Subject: platformOwnerEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	or, err := svc.CreateOrg(context.Background(), ownerToken, org)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

	_, err = svc.CreateOrgMemberships(context.Background(), ownerToken, or.ID, memberships...)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

	err = svc.AssignRole(context.Background(), platformOwnerID, auth.PlatformOwner)
	require.Nil(t, err, fmt.Sprintf("saving role expected to succeed: %s", err))

	orgRes := auth.Org{
		ID:          or.ID,
		OwnerID:     or.OwnerID,
		Name:        or.Name,
		Description: or.Description,
	}

	cases := []struct {
		desc  string
		token string
		orgID string
		org   auth.Org
		err   error
	}{
		{
			desc:  "view org as owner",
			token: ownerToken,
			orgID: or.ID,
			org:   orgRes,
			err:   nil,
		},
		{
			desc:  "view org as viewer",
			token: viewerToken,
			orgID: or.ID,
			org:   orgRes,
			err:   nil,
		},
		{
			desc:  "view org as editor",
			token: editorToken,
			orgID: or.ID,
			org:   orgRes,
			err:   nil,
		},
		{
			desc:  "view org as admin",
			token: adminToken,
			orgID: or.ID,
			org:   orgRes,
			err:   nil,
		},
		{
			desc:  "view org as system admin",
			token: platformOwnerToken,
			orgID: or.ID,
			org:   orgRes,
			err:   nil,
		},
		{
			desc:  "view org with wrong credentials",
			token: invalid,
			orgID: or.ID,
			org:   auth.Org{},
			err:   errors.ErrAuthentication,
		},
		{
			desc:  "view org without credentials",
			token: "",
			orgID: or.ID,
			org:   auth.Org{},
			err:   errors.ErrAuthentication,
		},
		{
			desc:  "view org without ID",
			token: ownerToken,
			orgID: "",
			org:   auth.Org{},
			err:   dbutil.ErrNotFound,
		},
		{
			desc:  "view non-existing org",
			token: ownerToken,
			orgID: invalid,
			org:   auth.Org{},
			err:   dbutil.ErrNotFound,
		},
	}

	for _, tc := range cases {
		res, err := svc.ViewOrg(context.Background(), tc.token, tc.orgID)
		org := auth.Org{
			ID:          res.ID,
			OwnerID:     res.OwnerID,
			Name:        res.Name,
			Description: res.Description,
		}
		assert.Equal(t, tc.org, org, fmt.Sprintf("%s expected %s got %s\n", tc.desc, tc.org, org))
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s expected %s got %s\n", tc.desc, tc.err, err))
	}
}

func TestCreateOrgMemberships(t *testing.T) {
	svc := newService()

	_, ownerToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: ownerID, Subject: ownerEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	_, viewerToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: viewerID, Subject: viewerEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	_, editorToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: editorID, Subject: editorEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	_, adminToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: adminID, Subject: adminEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	or, err := svc.CreateOrg(context.Background(), ownerToken, org)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

	mb := []auth.OrgMembership{
		{
			MemberID: "example1",
			Email:    "example1@test.com",
			Role:     auth.Viewer,
		},
		{
			MemberID: "example2",
			Email:    "example2@test.com",
			Role:     auth.Viewer,
		},
	}
	cases := []struct {
		desc        string
		token       string
		orgID       string
		memberships []auth.OrgMembership
		err         error
	}{
		{
			desc:        "create org memberships as owner",
			token:       ownerToken,
			orgID:       or.ID,
			memberships: memberships,
			err:         nil,
		},
		{
			desc:        "create org memberships as admin",
			token:       adminToken,
			orgID:       or.ID,
			memberships: mb,
			err:         nil,
		},
		{
			desc:        "create org memberships as editor",
			token:       editorToken,
			orgID:       or.ID,
			memberships: mb,
			err:         errors.ErrAuthorization,
		},
		{
			desc:        "create org memberships as viewer",
			token:       viewerToken,
			orgID:       or.ID,
			memberships: mb,
			err:         errors.ErrAuthorization,
		},
		{
			desc:        "create org memberships with wrong credentials",
			token:       invalid,
			orgID:       or.ID,
			memberships: mb,
			err:         errors.ErrAuthentication,
		},
		{
			desc:        "create org memberships without credentials",
			token:       "",
			orgID:       or.ID,
			memberships: mb,
			err:         errors.ErrAuthentication,
		},
		{
			desc:        "create org memberships without org id",
			token:       ownerToken,
			orgID:       "",
			memberships: memberships,
			err:         dbutil.ErrNotFound,
		},
	}

	ctx := context.Background()
	for _, tc := range cases {
		_, err := svc.CreateOrgMemberships(ctx, tc.token, tc.orgID, tc.memberships...)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s expected %s got %s\n", tc.desc, tc.err, err))
	}
}

func TestRemoveOrgMemberships(t *testing.T) {
	svc := newService()

	_, ownerToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: ownerID, Subject: ownerEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	_, viewerToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: viewerID, Subject: viewerEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	_, editorToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: editorID, Subject: editorEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	_, adminToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: adminID, Subject: adminEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	or, err := svc.CreateOrg(context.Background(), ownerToken, org)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

	_, err = svc.CreateOrgMemberships(context.Background(), ownerToken, or.ID, memberships...)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

	cases := []struct {
		desc     string
		token    string
		orgID    string
		memberID string
		err      error
	}{
		{
			desc:     "remove org membership as viewer",
			token:    viewerToken,
			orgID:    or.ID,
			memberID: editorID,
			err:      errors.ErrAuthorization,
		},
		{
			desc:     "remove org membership as editor",
			token:    editorToken,
			orgID:    or.ID,
			memberID: viewerID,
			err:      errors.ErrAuthorization,
		},
		{
			desc:     "remove org membership as admin",
			token:    adminToken,
			orgID:    or.ID,
			memberID: viewerID,
			err:      nil,
		},
		{
			desc:     "remove owner from org as admin",
			token:    adminToken,
			orgID:    or.ID,
			memberID: ownerID,
			err:      errors.ErrAuthorization,
		},
		{
			desc:     "remove org membership as owner",
			token:    ownerToken,
			orgID:    or.ID,
			memberID: editorID,
			err:      nil,
		},
		{
			desc:     "remove org membership with wrong credentials",
			token:    invalid,
			orgID:    or.ID,
			memberID: editorID,
			err:      errors.ErrAuthentication,
		},
		{
			desc:     "remove org membership without credentials",
			token:    "",
			orgID:    or.ID,
			memberID: editorID,
			err:      errors.ErrAuthentication,
		},
		{
			desc:     "remove membership from non-existing org",
			token:    ownerToken,
			orgID:    invalid,
			memberID: editorID,
			err:      dbutil.ErrNotFound,
		},
	}

	for _, tc := range cases {
		err := svc.RemoveOrgMemberships(context.Background(), tc.token, tc.orgID, tc.memberID)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s expected %s got %s\n", tc.desc, tc.err, err))
	}
}

func TestRemoveOrgMembershipsWithFailedGroupMembershipsRemoval(t *testing.T) {
	tc := failingGroupMembershipsRemoval{
		ThingsClient: thmocks.NewThingsService(nil, nil, createGroups()),
	}
	svc := newServiceWithThings(tc)

	key := auth.Key{
		Type:     auth.LoginKey,
		IssuedAt: time.Now(),
		IssuerID: ownerID,
		Subject:  ownerEmail,
	}
	_, ownerToken, err := svc.Issue(context.Background(), "", key)
	require.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	or, err := svc.CreateOrg(context.Background(), ownerToken, org)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

	_, err = svc.CreateOrgMemberships(context.Background(), ownerToken, or.ID, memberships...)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

	err = svc.RemoveOrgMemberships(context.Background(), ownerToken, or.ID, viewerID)
	msg := fmt.Sprintf("expected %s got %s\n", dbutil.ErrRemoveEntity, err)
	assert.True(t, errors.Contains(err, dbutil.ErrRemoveEntity), msg)

	om, err := svc.ViewOrgMembership(context.Background(), ownerToken, or.ID, viewerID)
	require.Nil(t, err, fmt.Sprintf("org membership expected to remain: %s\n", err))
	assert.Equal(t, auth.Viewer, om.Role, fmt.Sprintf("expected %s got %s\n", auth.Viewer, om.Role))
}

func TestUpdateOrgMemberships(t *testing.T) {
	svc := newService()

	_, ownerToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: ownerID, Subject: ownerEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	_, viewerToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: viewerID, Subject: viewerEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	_, editorToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: editorID, Subject: editorEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	_, adminToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: adminID, Subject: adminEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	or, err := svc.CreateOrg(context.Background(), ownerToken, org)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

	_, err = svc.CreateOrgMemberships(context.Background(), ownerToken, or.ID, memberships...)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

	orgOwner := auth.OrgMembership{Email: ownerEmail, Role: auth.Owner}

	cases := []struct {
		desc       string
		token      string
		orgID      string
		membership auth.OrgMembership
		err        error
	}{
		{
			desc:       "update org membership as viewer",
			token:      viewerToken,
			orgID:      or.ID,
			membership: memberships[1],
			err:        errors.ErrAuthorization,
		},
		{
			desc:       "update org membership as editor",
			token:      editorToken,
			orgID:      or.ID,
			membership: memberships[2],
			err:        errors.ErrAuthorization,
		},
		{
			desc:       "update org membership as admin",
			token:      adminToken,
			orgID:      or.ID,
			membership: memberships[2],
			err:        nil,
		},
		{
			desc:       "update org membership as owner",
			token:      ownerToken,
			orgID:      or.ID,
			membership: memberships[1],
			err:        nil,
		},
		{
			desc:       "update org owner role as owner",
			token:      ownerToken,
			orgID:      or.ID,
			membership: orgOwner,
			err:        errors.ErrAuthorization,
		},
		{
			desc:       "update org owner role as admin",
			token:      adminToken,
			orgID:      or.ID,
			membership: orgOwner,
			err:        errors.ErrAuthorization,
		},
		{
			desc:       "update org membership with wrong credentials",
			token:      invalid,
			orgID:      or.ID,
			membership: memberships[1],
			err:        errors.ErrAuthentication,
		},
		{
			desc:       "update org membership without credentials",
			token:      "",
			orgID:      or.ID,
			membership: memberships[1],
			err:        errors.ErrAuthentication,
		},
		{
			desc:       "update org membership with non-existing org",
			token:      ownerToken,
			orgID:      invalid,
			membership: memberships[1],
			err:        dbutil.ErrNotFound,
		},
	}

	for _, tc := range cases {
		_, err := svc.UpdateOrgMemberships(context.Background(), tc.token, tc.orgID, tc.membership)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s expected %s got %s\n", tc.desc, tc.err, err))
	}
}

func TestListOrgMemberships(t *testing.T) {
	svc := newService()

	_, ownerToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: ownerID, Subject: ownerEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	_, viewerToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: viewerID, Subject: viewerEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	_, editorToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: editorID, Subject: editorEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	_, adminToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: adminID, Subject: adminEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	_, platformOwnerToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: platformOwnerID, Subject: platformOwnerEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	or, err := svc.CreateOrg(context.Background(), ownerToken, org)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

	_, err = svc.CreateOrgMemberships(context.Background(), ownerToken, or.ID, memberships...)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))
	var n uint64 = 4

	err = svc.AssignRole(context.Background(), platformOwnerID, auth.PlatformOwner)
	require.Nil(t, err, fmt.Sprintf("saving role expected to succeed: %s", err))

	cases := []struct {
		desc  string
		token string
		orgID string
		meta  auth.PageMetadata
		size  uint64
		err   error
	}{
		{
			desc:  "list org memberships as owner",
			token: ownerToken,
			orgID: or.ID,
			meta: auth.PageMetadata{
				Offset: 0,
				Limit:  n,
			},
			size: n,
			err:  nil,
		},
		{
			desc:  "list org memberships as admin",
			token: adminToken,
			orgID: or.ID,
			meta: auth.PageMetadata{
				Offset: 0,
				Limit:  n,
			},
			size: n,
			err:  nil,
		},
		{
			desc:  "list org memberships as editor",
			token: editorToken,
			orgID: or.ID,
			meta: auth.PageMetadata{
				Offset: 0,
				Limit:  n,
			},
			size: n,
			err:  nil,
		},
		{
			desc:  "list org memberships as viewer",
			token: viewerToken,
			orgID: or.ID,
			meta: auth.PageMetadata{
				Offset: 0,
				Limit:  n,
			},
			size: n,
			err:  nil,
		},
		{
			desc:  "list org memberships as system admin",
			token: platformOwnerToken,
			orgID: or.ID,
			meta: auth.PageMetadata{
				Offset: 0,
				Limit:  n,
			},
			size: n,
			err:  nil,
		},
		{
			desc:  "list half org memberships",
			token: viewerToken,
			orgID: or.ID,
			meta: auth.PageMetadata{
				Offset: 0,
				Limit:  n / 2,
			},
			size: n / 2,
			err:  nil,
		},
		{
			desc:  "list last org membership",
			token: viewerToken,
			orgID: or.ID,
			meta: auth.PageMetadata{
				Offset: n - 1,
				Limit:  1,
			},
			size: 1,
			err:  nil,
		},
		{
			desc:  "list org memberships with wrong credentials",
			token: invalid,
			orgID: or.ID,
			meta:  auth.PageMetadata{},
			size:  0,
			err:   errors.ErrAuthentication,
		},
		{
			desc:  "list org memberships without credentials",
			token: "",
			orgID: or.ID,
			meta:  auth.PageMetadata{},
			size:  0,
			err:   errors.ErrAuthentication,
		},
		{
			desc:  "list memberships from non-existing org",
			token: ownerToken,
			orgID: invalid,
			meta:  auth.PageMetadata{},
			size:  0,
			err:   dbutil.ErrNotFound,
		},
	}

	for _, tc := range cases {
		page, err := svc.ListOrgMemberships(context.Background(), tc.token, tc.orgID, tc.meta)
		size := uint64(len(page.OrgMemberships))
		assert.Equal(t, tc.size, size, fmt.Sprintf("%s expected %d got %d\n", tc.desc, tc.size, size))
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s expected %s got %s\n", tc.desc, tc.err, err))
	}
}

func TestCreateOrgInvite(t *testing.T) {
	svc := newService()

	_, ownerToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: ownerID, Subject: ownerEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	_, viewerToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: viewerID, Subject: viewerEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	_, editorToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: editorID, Subject: editorEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	_, adminToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: adminID, Subject: adminEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	_, platformOwnerToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: platformOwnerID, Subject: platformOwnerEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	or, err := svc.CreateOrg(context.Background(), ownerToken, org)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

	_, err = svc.CreateOrgMemberships(context.Background(), ownerToken, or.ID, memberships...)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

	err = svc.AssignRole(context.Background(), platformOwnerID, auth.PlatformOwner)
	require.Nil(t, err, fmt.Sprintf("saving role expected to succeed: %s", err))

	cases := []struct {
		desc       string
		token      string
		orgID      string
		membership auth.OrgMembership
		err        error
	}{
		{
			desc:  "create org invite as platform owner",
			token: platformOwnerToken,
			orgID: or.ID,
			membership: auth.OrgMembership{
				Role:  auth.Viewer,
				Email: "example1@test.com",
			},
			err: nil,
		},
		{
			desc:  "create org invite as org owner",
			token: ownerToken,
			orgID: or.ID,
			membership: auth.OrgMembership{
				Role:  auth.Viewer,
				Email: "example2@test.com",
			},
			err: nil,
		},
		{
			desc:  "create org invite as org admin",
			token: adminToken,
			orgID: or.ID,
			membership: auth.OrgMembership{
				Role:  auth.Viewer,
				Email: "example3@test.com",
			},
			err: nil,
		},
		{
			desc:  "create org invite as org editor",
			token: editorToken,
			orgID: or.ID,
			membership: auth.OrgMembership{
				Role:  auth.Viewer,
				Email: "example4@test.com",
			},
			err: errors.ErrAuthorization,
		},
		{
			desc:  "create org invite as org viewer",
			token: viewerToken,
			orgID: or.ID,
			membership: auth.OrgMembership{
				Role:  auth.Viewer,
				Email: "example5@test.com",
			},
			err: errors.ErrAuthorization,
		},
		{
			desc:  "create org invite with pending invite to same org",
			token: adminToken,
			orgID: or.ID,
			membership: auth.OrgMembership{
				Role:  auth.Viewer,
				Email: "example3@test.com",
			},
			err: dbutil.ErrConflict,
		},
		{
			desc:  "create org invite towards invitee who is already a member of org",
			token: adminToken,
			orgID: or.ID,
			membership: auth.OrgMembership{
				Role:  auth.Viewer,
				Email: editorEmail,
			},
			err: auth.ErrOrgMembershipExists,
		},
		{
			desc:  "create org invite towards invitee with unregistered e-mail",
			token: adminToken,
			orgID: or.ID,
			membership: auth.OrgMembership{
				Role:  auth.Editor,
				Email: unregisteredEmail,
			},
			err: dbutil.ErrNotFound,
		},
	}

	for _, tc := range cases {
		_, err := svc.CreateOrgInvite(context.Background(), tc.token, auth.OrgInvite{
			InviteeEmail: tc.membership.Email,
			InviteeRole:  tc.membership.Role,
			OrgID:        tc.orgID,
		}, redirectPathInvite)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s expected %s got %s\n", tc.desc, tc.err, err))
	}
}

func TestRevokeInvite(t *testing.T) {
	svc := newService()

	_, ownerToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: ownerID, Subject: ownerEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	invitee := usersByEmails["example1@test.com"]

	_, thirdToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: usersByEmails["example2@test.com"].ID, Subject: ownerEmail})
	assert.Nil(t, err, fmt.Sprintf("unexpected error issuing login token: %s\n", err))

	testOrg, err := svc.CreateOrg(context.Background(), ownerToken, org)
	assert.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

	testInvite, err := svc.CreateOrgInvite(context.Background(), ownerToken, auth.OrgInvite{
		InviteeEmail: invitee.Email,
		InviteeRole:  auth.Viewer,
		OrgID:        testOrg.ID,
	}, redirectPathInvite)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))
	testInviteID := testInvite.ID

	cases := []struct {
		desc  string
		token string
		err   error
	}{
		{
			desc:  "revoke invite as unauthorized user",
			token: thirdToken,
			err:   errors.ErrAuthorization,
		},
		{
			desc:  "revoke invite as inviter",
			token: ownerToken,
			err:   nil,
		},
	}

	for _, tc := range cases {
		_, err := svc.RevokeOrgInvite(context.Background(), tc.token, testInviteID)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s expected %s got %s\n", tc.desc, tc.err, err))
	}

}

func TestRespondInvite(t *testing.T) {
	svc := newService()

	_, ownerToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: ownerID, Subject: ownerEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	_, unauthToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: "example4", Subject: "example4@test.com"})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	_, example1Token, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: "example1", Subject: "example1@test.com"})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	_, example2Token, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: "example2", Subject: "example2@test.com"})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	testOrg, err := svc.CreateOrg(context.Background(), ownerToken, org)
	assert.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

	testInvites := []auth.OrgInvite{}
	for i := range 3 {
		inv, err := svc.CreateOrgInvite(context.Background(), ownerToken, auth.OrgInvite{
			InviteeEmail: fmt.Sprintf("example%d@test.com", i+1),
			InviteeRole:  auth.Viewer,
			OrgID:        testOrg.ID,
		}, redirectPathInvite)

		require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))
		testInvites = append(testInvites, inv)
	}

	cases := []struct {
		desc     string
		token    string
		inviteID string
		accept   bool
		err      error
	}{
		{
			desc:     "respond to invite as unauthorized user",
			token:    unauthToken,
			inviteID: testInvites[0].ID,
			accept:   true,
			err:      errors.ErrAuthorization,
		},
		{
			desc:     "accept invite",
			token:    example1Token,
			inviteID: testInvites[0].ID,
			accept:   true,
			err:      nil,
		},
		{
			desc:     "accept already accepted invite",
			token:    example1Token,
			inviteID: testInvites[0].ID,
			accept:   true,
			err:      apiutil.ErrInvalidInviteState,
		},
		{
			desc:     "respond to already accepted invite as unauthorized user",
			token:    unauthToken,
			inviteID: testInvites[0].ID,
			accept:   true,
			err:      errors.ErrAuthorization,
		},
		{
			desc:     "decline invite",
			token:    example2Token,
			inviteID: testInvites[1].ID,
			accept:   false,
			err:      nil,
		},
	}

	for _, tc := range cases {
		_, err := svc.RespondOrgInvite(context.Background(), tc.token, tc.inviteID, tc.accept)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected: %s, got: %s\n", tc.desc, tc.err, err))
	}
}

func TestViewInvite(t *testing.T) {
	svc := newService()

	_, ownerToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: ownerID, Subject: ownerEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	err = svc.AssignRole(context.Background(), platformOwnerID, auth.PlatformOwner)
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	_, platformOwnerToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: platformOwnerID, Subject: platformOwnerEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	testOrg, err := svc.CreateOrg(context.Background(), ownerToken, org)
	assert.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

	inviter := usersByEmails["example1@test.com"]
	invitee := usersByEmails["example2@test.com"]

	_, inviterToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: inviter.ID, Subject: inviter.Email})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	_, inviteeToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: invitee.ID, Subject: invitee.Email})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	_, unauthToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: "example3", Subject: "example3@email.com"})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	inviterMembership := auth.OrgMembership{
		MemberID: inviter.ID,
		Email:    inviter.Email,
		Role:     auth.Admin,
	}
	_, err = svc.CreateOrgMemberships(context.Background(), ownerToken, testOrg.ID, inviterMembership)

	assert.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

	invite, err := svc.CreateOrgInvite(context.Background(), inviterToken, auth.OrgInvite{
		InviteeEmail: invitee.Email,
		InviteeRole:  auth.Viewer,
		OrgID:        testOrg.ID,
	}, redirectPathInvite)

	assert.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

	cases := []struct {
		desc  string
		token string
		err   error
	}{
		{
			desc:  "view invite as invitee",
			token: inviteeToken,
			err:   nil,
		},
		{
			desc:  "view invite as inviter",
			token: inviterToken,
			err:   nil,
		},
		{
			desc:  "view invite as platform owner",
			token: platformOwnerToken,
			err:   nil,
		},
		{
			desc:  "view invite as unauthorized user",
			token: unauthToken,
			err:   errors.ErrAuthorization,
		},
	}

	for _, tc := range cases {
		_, err := svc.ViewOrgInvite(context.Background(), tc.token, invite.ID)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected :%s, got :%s\n", tc.desc, tc.err, err))
	}

}

func TestListInvitesByUser(t *testing.T) {
	svc := newService()

	_, ownerToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: ownerID, Subject: ownerEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	err = svc.AssignRole(context.Background(), platformOwnerID, auth.PlatformOwner)
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	_, platformOwnerToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: platformOwnerID, Subject: platformOwnerEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	invitee := usersByEmails["example1@test.com"]

	_, inviteeToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: invitee.ID, Subject: invitee.Email})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	_, unauthToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: "example3", Subject: "example3@test.com"})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	n := uint64(5)

	for i := uint64(1); i <= n; i++ {
		org, err := svc.CreateOrg(context.Background(), ownerToken, auth.Org{
			Name: fmt.Sprintf("org%d", i),
		})

		assert.Nil(t, err, fmt.Sprintf("Creating Org expected to succeed: %s", err))

		_, err = svc.CreateOrgInvite(context.Background(), ownerToken, auth.OrgInvite{
			InviteeEmail: invitee.Email,
			InviteeRole:  auth.Viewer,
			OrgID:        org.ID,
		}, redirectPathInvite)

		assert.Nil(t, err, fmt.Sprintf("Unexpected error inviting Org member: %s", err))
	}

	cases := []struct {
		desc     string
		token    string
		pm       auth.PageMetadata
		userID   string
		userType string
		size     uint64
		err      error
	}{
		{
			desc:     "list all pending invites as invitee",
			token:    inviteeToken,
			pm:       auth.PageMetadata{Limit: n, Offset: 0},
			userID:   invitee.ID,
			userType: auth.UserTypeInvitee,
			size:     n,
			err:      nil,
		},
		{
			desc:     "list all pending invites as platform owner",
			token:    platformOwnerToken,
			pm:       auth.PageMetadata{Limit: n, Offset: 0},
			userID:   invitee.ID,
			userType: auth.UserTypeInvitee,
			size:     n,
			err:      nil,
		},
		{
			desc:     "list all pending invites as unauthorized user",
			token:    unauthToken,
			pm:       auth.PageMetadata{Limit: n, Offset: 0},
			userID:   invitee.ID,
			userType: auth.UserTypeInvitee,
			size:     0,
			err:      errors.ErrAuthorization,
		},
		{
			desc:     "list half of pending invites as invitee",
			token:    inviteeToken,
			pm:       auth.PageMetadata{Limit: n / 2, Offset: 0},
			userID:   invitee.ID,
			userType: auth.UserTypeInvitee,
			size:     n / 2,
			err:      nil,
		},
		{
			desc:     "list last pending invite as invitee",
			token:    inviteeToken,
			pm:       auth.PageMetadata{Limit: 1, Offset: n - 1},
			userID:   invitee.ID,
			userType: auth.UserTypeInvitee,
			size:     1,
			err:      nil,
		},
		{
			desc:     "list all sent invites as inviter",
			token:    ownerToken,
			pm:       auth.PageMetadata{Limit: n, Offset: 0},
			userID:   ownerID,
			userType: auth.UserTypeInviter,
			size:     n,
			err:      nil,
		},
		{
			desc:     "list all sent invites as platform owner",
			token:    platformOwnerToken,
			pm:       auth.PageMetadata{Limit: n, Offset: 0},
			userID:   ownerID,
			userType: auth.UserTypeInviter,
			size:     n,
			err:      nil,
		},
		{
			desc:     "list all sent invites as unauthorized user",
			token:    unauthToken,
			pm:       auth.PageMetadata{Limit: n, Offset: 0},
			userID:   ownerID,
			userType: auth.UserTypeInviter,
			size:     0,
			err:      errors.ErrAuthorization,
		},
		{
			desc:     "list half of sent invites as inviter",
			token:    ownerToken,
			pm:       auth.PageMetadata{Limit: n / 2, Offset: 0},
			userID:   ownerID,
			userType: auth.UserTypeInviter,
			size:     n / 2,
			err:      nil,
		},
		{
			desc:     "list last sent invite as inviter",
			token:    ownerToken,
			pm:       auth.PageMetadata{Limit: 1, Offset: n - 1},
			userID:   ownerID,
			userType: auth.UserTypeInviter,
			size:     1,
			err:      nil,
		},
		{
			desc:     "list invites filtered by inviter email as invitee",
			token:    inviteeToken,
			pm:       auth.PageMetadata{Limit: n, Offset: 0, Email: ownerEmail},
			userID:   invitee.ID,
			userType: auth.UserTypeInvitee,
			size:     n,
			err:      nil,
		},
		{
			desc:     "list invites filtered by email without matches as invitee",
			token:    inviteeToken,
			pm:       auth.PageMetadata{Limit: n, Offset: 0, Email: invitee.Email},
			userID:   invitee.ID,
			userType: auth.UserTypeInvitee,
			size:     0,
			err:      nil,
		},
		{
			desc:     "list sent invites filtered by part of invitee email as inviter",
			token:    ownerToken,
			pm:       auth.PageMetadata{Limit: n, Offset: 0, Email: "example1"},
			userID:   ownerID,
			userType: auth.UserTypeInviter,
			size:     n,
			err:      nil,
		},
		{
			desc:     "list sent invites filtered by email without matches as inviter",
			token:    ownerToken,
			pm:       auth.PageMetadata{Limit: n, Offset: 0, Email: ownerEmail},
			userID:   ownerID,
			userType: auth.UserTypeInviter,
			size:     0,
			err:      nil,
		},
		{
			desc:     "list invites filtered by email as user without invites",
			token:    unauthToken,
			pm:       auth.PageMetadata{Limit: n, Offset: 0, Email: ownerEmail},
			userID:   "example3",
			userType: auth.UserTypeInvitee,
			size:     0,
			err:      nil,
		},
	}

	for _, tc := range cases {
		invitesPage, err := svc.ListOrgInvitesByUser(context.Background(), tc.token, tc.userType, tc.userID, tc.pm)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s expected %s got %s\n", tc.desc, tc.err, err))

		invCount := uint64(len(invitesPage.Invites))

		assert.Equal(t, invCount, tc.size, fmt.Sprintf("%s: expected %d elements, got %d\n", tc.desc, tc.size, invCount))
	}
}

func TestBackup(t *testing.T) {
	svc := newService()

	_, ownerToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: ownerID, Subject: ownerEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	_, viewerToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: viewerID, Subject: viewerEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	_, platformOwnerToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: platformOwnerID, Subject: platformOwnerEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	or, err := svc.CreateOrg(context.Background(), ownerToken, org)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

	_, err = svc.CreateOrgMemberships(context.Background(), ownerToken, or.ID, memberships...)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))

	err = svc.AssignRole(context.Background(), platformOwnerID, auth.PlatformOwner)
	require.Nil(t, err, fmt.Sprintf("saving role expected to succeed: %s", err))

	cases := []struct {
		desc              string
		token             string
		orgSize           int
		orgMembershipSize int
		userRoleSize      int
		err               error
	}{
		{
			desc:              "backup all orgs, org memberships and org groups",
			token:             platformOwnerToken,
			orgSize:           1,
			orgMembershipSize: len(memberships) + 1,
			userRoleSize:      1,
			err:               nil,
		},
		{
			desc:              "backup with invalid credentials",
			token:             invalid,
			orgSize:           0,
			orgMembershipSize: 0,
			err:               errors.ErrAuthentication,
		},
		{
			desc:              "backup without credentials",
			token:             "",
			orgSize:           0,
			orgMembershipSize: 0,
			err:               errors.ErrAuthentication,
		},
		{
			desc:              "backup with unauthorised credentials",
			token:             viewerToken,
			orgSize:           0,
			orgMembershipSize: 0,
			err:               errors.ErrAuthorization,
		},
	}

	for _, tc := range cases {
		page, err := svc.Backup(context.Background(), tc.token)
		orgSize := len(page.Orgs)
		orgMembershipSize := len(page.OrgMemberships)
		userRoleSize := len(page.UserRoles)
		assert.Equal(t, tc.orgSize, orgSize, fmt.Sprintf("%s expected %d got %d\n", tc.desc, tc.orgSize, orgSize))
		assert.Equal(t, tc.orgMembershipSize, orgMembershipSize, fmt.Sprintf("%s expected %d got %d\n", tc.desc, tc.orgMembershipSize, orgMembershipSize))
		msg := fmt.Sprintf("%s expected %d got %d\n", tc.desc, tc.userRoleSize, userRoleSize)
		assert.Equal(t, tc.userRoleSize, userRoleSize, msg)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s expected %s got %s\n", tc.desc, tc.err, err))
	}
}

func TestRestore(t *testing.T) {
	svc := newService()

	_, platformOwnerToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: platformOwnerID, Subject: platformOwnerEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	_, viewerToken, err := svc.Issue(context.Background(), "", auth.Key{Type: auth.LoginKey, IssuedAt: time.Now(), IssuerID: viewerID, Subject: viewerEmail})
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))
	platformAdminKey := auth.Key{
		Type:     auth.LoginKey,
		IssuedAt: time.Now(),
		IssuerID: adminID,
		Subject:  adminEmail,
	}
	_, platformAdminToken, err := svc.Issue(context.Background(), "", platformAdminKey)
	assert.Nil(t, err, fmt.Sprintf("Issuing login key expected to succeed: %s", err))

	err = svc.AssignRole(context.Background(), platformOwnerID, auth.PlatformOwner)
	require.Nil(t, err, fmt.Sprintf("saving role expected to succeed: %s", err))
	err = svc.AssignRole(context.Background(), adminID, auth.PlatformAdmin)
	require.Nil(t, err, fmt.Sprintf("saving role expected to succeed: %s", err))

	var memberIDs []string
	for i := 0; i < n; i++ {
		memberID, err := idProvider.ID()
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))
		memberIDs = append(memberIDs, memberID)
	}

	orgs := []auth.Org{{ID: id, OwnerID: ownerID, Name: name}}
	var orgMemberships []auth.OrgMembership
	for _, memberID := range memberIDs {
		orgMemberships = append(orgMemberships, auth.OrgMembership{MemberID: memberID, OrgID: id})
	}

	userRoles := []auth.UserRole{
		{
			UserID: platformOwnerID,
			Role:   auth.PlatformAdmin,
		},
		{
			UserID: editorID,
			Role:   auth.PlatformAdmin,
		},
		{
			UserID: viewerID,
			Role:   auth.PlatformOwner,
		},
	}

	backup := auth.Backup{
		Orgs:           orgs,
		OrgMemberships: orgMemberships,
		UserRoles:      userRoles,
	}

	cases := []struct {
		desc   string
		token  string
		backup auth.Backup
		err    error
	}{
		{
			desc:   "restore all orgs, org memberships and org groups",
			token:  platformOwnerToken,
			backup: backup,
			err:    nil,
		},
		{
			desc:   "restore with invalid credentials",
			token:  invalid,
			backup: backup,
			err:    errors.ErrAuthentication,
		},
		{
			desc:   "restore without credentials",
			token:  "",
			backup: backup,
			err:    errors.ErrAuthentication,
		},
		{
			desc:   "restore with unauthorised credentials",
			token:  viewerToken,
			backup: backup,
			err:    errors.ErrAuthorization,
		},
		{
			desc:   "restore as platform admin",
			token:  platformAdminToken,
			backup: backup,
			err:    errors.ErrAuthorization,
		},
	}

	for _, tc := range cases {
		err := svc.Restore(context.Background(), tc.token, tc.backup)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s expected %s got %s\n", tc.desc, tc.err, err))
	}

	roles := map[string]string{
		platformOwnerID: auth.PlatformOwner,
		editorID:        auth.PlatformAdmin,
		viewerID:        "",
	}

	for userID, expected := range roles {
		role, err := svc.RetrieveRole(context.Background(), userID)
		require.Nil(t, err, fmt.Sprintf("unexpected error: %s\n", err))
		msg := fmt.Sprintf("%s: expected role %s got %s\n", userID, expected, role)
		assert.Equal(t, expected, role, msg)
	}
}
