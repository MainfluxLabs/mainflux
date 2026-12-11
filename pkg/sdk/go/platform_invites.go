// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package sdk

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/MainfluxLabs/mainflux/pkg/errors"
)

const (
	invitesEndpoint      = "invites"
	redirectPathRegister = "/auth/register"
)

func (sdk mfSDK) CreatePlatformInvite(pi PlatformInvite, token string) (string, error) {
	cpr := createPlatformInviteReq{Email: pi.InviteeEmail, RedirectPath: redirectPathRegister}
	if pi.OrgInvite != nil {
		cpr.OrgID = pi.OrgInvite.OrgID
		cpr.Role = pi.OrgInvite.InviteeRole
		cpr.GroupInvites = pi.OrgInvite.GroupInvites
	}

	data, err := json.Marshal(cpr)
	if err != nil {
		return "", err
	}

	url := fmt.Sprintf("%s/%s", sdk.usersURL, invitesEndpoint)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		return "", err
	}

	resp, err := sdk.sendRequest(req, token, string(CTJSON))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		return "", errors.Wrap(ErrFailedCreation, errors.New(resp.Status))
	}

	id := strings.TrimPrefix(resp.Header.Get("Location"), fmt.Sprintf("/%s/", invitesEndpoint))
	return id, nil
}

func (sdk mfSDK) GetPlatformInvite(inviteID string) (PlatformInvite, error) {
	url := fmt.Sprintf("%s/%s/%s", sdk.usersURL, invitesEndpoint, inviteID)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return PlatformInvite{}, err
	}

	resp, err := sdk.sendRequest(req, "", string(CTJSON))
	if err != nil {
		return PlatformInvite{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return PlatformInvite{}, errors.Wrap(ErrFailedFetch, errors.New(resp.Status))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return PlatformInvite{}, err
	}

	var pi PlatformInvite
	if err := json.Unmarshal(body, &pi); err != nil {
		return PlatformInvite{}, err
	}

	return pi, nil
}

func (sdk mfSDK) ListPlatformInvites(pm PageMetadata, token string) (PlatformInvitesPage, error) {
	url, err := sdk.withQueryParams(sdk.usersURL, invitesEndpoint, pm)
	if err != nil {
		return PlatformInvitesPage{}, err
	}

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return PlatformInvitesPage{}, err
	}

	resp, err := sdk.sendRequest(req, token, string(CTJSON))
	if err != nil {
		return PlatformInvitesPage{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return PlatformInvitesPage{}, errors.Wrap(ErrFailedFetch, errors.New(resp.Status))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return PlatformInvitesPage{}, err
	}

	var pip PlatformInvitesPage
	if err := json.Unmarshal(body, &pip); err != nil {
		return PlatformInvitesPage{}, err
	}

	return pip, nil
}

func (sdk mfSDK) RevokePlatformInvite(inviteID, token string) error {
	url := fmt.Sprintf("%s/%s/%s", sdk.usersURL, invitesEndpoint, inviteID)
	req, err := http.NewRequest(http.MethodDelete, url, nil)
	if err != nil {
		return err
	}

	resp, err := sdk.sendRequest(req, token, string(CTJSON))
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		return errors.Wrap(ErrFailedRemoval, errors.New(resp.Status))
	}

	return nil
}

func (sdk mfSDK) RegisterByInvite(u User, inviteID string) (string, error) {
	data, err := json.Marshal(registerByInviteReq{User: u, RedirectPath: redirectPath})
	if err != nil {
		return "", err
	}

	url := fmt.Sprintf("%s/%s/invite/%s", sdk.usersURL, registrationEndpoint, inviteID)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		return "", err
	}

	resp, err := sdk.sendRequest(req, "", string(CTJSON))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		return "", errors.Wrap(ErrFailedCreation, errors.New(resp.Status))
	}

	id := strings.TrimPrefix(resp.Header.Get("Location"), fmt.Sprintf("/%s/", usersEndpoint))
	return id, nil
}
