package sdk_test

import (
	"fmt"
	"net/http"
	"testing"

	sdk "github.com/MainfluxLabs/mainflux/pkg/sdk/go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	group1 = sdk.Group{
		Name: "test",
	}
	group2 = sdk.Group{
		Name: "test2",
	}
)

func TestCreateGroups(t *testing.T) {
	svc := newThingsService()
	ts := newThingsServer(svc)
	defer ts.Close()

	sdkConf := sdk.Config{
		ThingsURL:       ts.URL,
		MsgContentType:  contentType,
		TLSVerification: false,
	}

	mainfluxSDK := sdk.NewSDK(sdkConf)

	groups := []sdk.Group{group1, group2}
	emptyGroups := []sdk.Group{}

	cases := []struct {
		desc   string
		groups []sdk.Group
		token  string
		err    error
		res    []sdk.Group
	}{
		{
			desc:   "create new groups",
			groups: groups,
			token:  token,
			err:    nil,
			res:    groups,
		},
		{
			desc:   "create groups with empty list",
			groups: emptyGroups,
			token:  token,
			err:    createError(sdk.ErrFailedCreation, http.StatusBadRequest),
			res:    emptyGroups,
		},
		{
			desc:   "create groups with invalid request",
			groups: []sdk.Group{{Name: emptyValue}},
			token:  token,
			err:    createError(sdk.ErrFailedCreation, http.StatusBadRequest),
			res:    emptyGroups,
		},
		{
			desc:   "create groups with empty token",
			groups: groups,
			token:  emptyValue,
			err:    createError(sdk.ErrFailedCreation, http.StatusUnauthorized),
			res:    emptyGroups,
		},
		{
			desc:   "create groups with invalid token",
			groups: groups,
			token:  wrongValue,
			err:    createError(sdk.ErrFailedCreation, http.StatusUnauthorized),
			res:    emptyGroups,
		},
	}

	for _, tc := range cases {
		res, err := mainfluxSDK.CreateGroups(tc.groups, orgID, tc.token)
		assert.Equal(t, tc.err, err,
			fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		require.Len(t, res, len(tc.res))

		for idx := range tc.res {
			assert.NotEmpty(t, res[idx].ID, fmt.Sprintf("%s: expected non-empty ID\n", tc.desc))
			assert.Equal(t, orgID, res[idx].OrgID,
				fmt.Sprintf("%s: expected org ID %s got %s\n", tc.desc, orgID, res[idx].OrgID))
			assert.Equal(t, tc.res[idx].Name, res[idx].Name,
				fmt.Sprintf("%s: expected name %s got %s\n",
					tc.desc, tc.res[idx].Name, res[idx].Name))
		}
	}
}

func TestDeleteGroups(t *testing.T) {
	svc := newThingsService()
	ts := newThingsServer(svc)
	defer ts.Close()
	sdkConf := sdk.Config{
		ThingsURL:       ts.URL,
		MsgContentType:  contentType,
		TLSVerification: false,
	}

	mainfluxSDK := sdk.NewSDK(sdkConf)
	id1, err := mainfluxSDK.CreateGroup(group1, orgID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))
	id2, err := mainfluxSDK.CreateGroup(group2, orgID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	grIDs := []string{id1, id2}

	cases := []struct {
		desc     string
		groupIDs []string
		token    string
		err      error
	}{
		{
			desc:     "delete groups with invalid token",
			groupIDs: grIDs,
			token:    wrongValue,
			err:      createError(sdk.ErrFailedRemoval, http.StatusUnauthorized),
		},
		{
			desc:     "delete non-existing groups",
			groupIDs: []string{wrongID},
			token:    token,
			err:      createError(sdk.ErrFailedRemoval, http.StatusNotFound),
		},
		{
			desc:     "delete groups without group ids",
			groupIDs: []string{},
			token:    token,
			err:      createError(sdk.ErrFailedRemoval, http.StatusBadRequest),
		},
		{
			desc:     "delete groups with empty group ids",
			groupIDs: []string{""},
			token:    token,
			err:      createError(sdk.ErrFailedRemoval, http.StatusBadRequest),
		},
		{
			desc:     "delete groups with empty token",
			groupIDs: grIDs,
			token:    "",
			err:      createError(sdk.ErrFailedRemoval, http.StatusUnauthorized),
		},
		{
			desc:     "delete existing groups",
			groupIDs: grIDs,
			token:    token,
			err:      nil,
		},
		{
			desc:     "delete deleted groups",
			groupIDs: grIDs,
			token:    token,
			err:      createError(sdk.ErrFailedRemoval, http.StatusNotFound),
		},
	}

	for _, tc := range cases {
		err := mainfluxSDK.DeleteGroups(tc.groupIDs, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
	}
}
