// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package sdk

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/MainfluxLabs/mainflux/pkg/errors"
)

const notifiersEndpoint = "notifiers"

func (sdk mfSDK) CreateSMTPNotifiers(notifiers []Notifier, groupID, token string) ([]Notifier, error) {
	return sdk.createNotifiers(sdk.smtpNotifierURL, notifiers, groupID, token)
}

func (sdk mfSDK) ListSMTPNotifiersByGroup(groupID string, pm PageMetadata, token string) (NotifiersPage, error) {
	return sdk.listNotifiersByGroup(sdk.smtpNotifierURL, groupID, pm, token)
}

func (sdk mfSDK) SearchSMTPNotifiersByGroup(groupID string, pm PageMetadata, token string) (NotifiersPage, error) {
	return sdk.searchNotifiersByGroup(sdk.smtpNotifierURL, groupID, pm, token)
}

func (sdk mfSDK) GetSMTPNotifier(id, token string) (Notifier, error) {
	return sdk.getNotifier(sdk.smtpNotifierURL, id, token)
}

func (sdk mfSDK) UpdateSMTPNotifier(notifier Notifier, notifierID, token string) error {
	return sdk.updateNotifier(sdk.smtpNotifierURL, notifier, notifierID, token)
}

func (sdk mfSDK) DeleteSMTPNotifiers(ids []string, token string) error {
	return sdk.deleteNotifiers(sdk.smtpNotifierURL, ids, token)
}

func (sdk mfSDK) CreateSMPPNotifiers(notifiers []Notifier, groupID, token string) ([]Notifier, error) {
	return sdk.createNotifiers(sdk.smppNotifierURL, notifiers, groupID, token)
}

func (sdk mfSDK) ListSMPPNotifiersByGroup(groupID string, pm PageMetadata, token string) (NotifiersPage, error) {
	return sdk.listNotifiersByGroup(sdk.smppNotifierURL, groupID, pm, token)
}

func (sdk mfSDK) SearchSMPPNotifiersByGroup(groupID string, pm PageMetadata, token string) (NotifiersPage, error) {
	return sdk.searchNotifiersByGroup(sdk.smppNotifierURL, groupID, pm, token)
}

func (sdk mfSDK) GetSMPPNotifier(id, token string) (Notifier, error) {
	return sdk.getNotifier(sdk.smppNotifierURL, id, token)
}

func (sdk mfSDK) UpdateSMPPNotifier(notifier Notifier, notifierID, token string) error {
	return sdk.updateNotifier(sdk.smppNotifierURL, notifier, notifierID, token)
}

func (sdk mfSDK) DeleteSMPPNotifiers(ids []string, token string) error {
	return sdk.deleteNotifiers(sdk.smppNotifierURL, ids, token)
}

func (sdk mfSDK) createNotifiers(baseURL string, notifiers []Notifier, groupID, token string) ([]Notifier, error) {
	data, err := json.Marshal(notifiers)
	if err != nil {
		return []Notifier{}, err
	}

	url := fmt.Sprintf("%s/groups/%s/%s", baseURL, groupID, notifiersEndpoint)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		return []Notifier{}, err
	}

	resp, err := sdk.sendRequest(req, token, string(CTJSON))
	if err != nil {
		return []Notifier{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		return []Notifier{}, errors.Wrap(ErrFailedCreation, errors.New(resp.Status))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return []Notifier{}, err
	}

	var ns createNotifiersRes
	if err := json.Unmarshal(body, &ns); err != nil {
		return []Notifier{}, err
	}

	return ns.Notifiers, nil
}

func (sdk mfSDK) listNotifiersByGroup(baseURL, groupID string, pm PageMetadata, token string) (NotifiersPage, error) {
	endpoint := fmt.Sprintf("groups/%s/%s", groupID, notifiersEndpoint)
	url, err := sdk.withQueryParams(baseURL, endpoint, pm)
	if err != nil {
		return NotifiersPage{}, err
	}

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return NotifiersPage{}, err
	}

	resp, err := sdk.sendRequest(req, token, string(CTJSON))
	if err != nil {
		return NotifiersPage{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return NotifiersPage{}, errors.Wrap(ErrFailedFetch, errors.New(resp.Status))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return NotifiersPage{}, err
	}

	var np NotifiersPage
	if err := json.Unmarshal(body, &np); err != nil {
		return NotifiersPage{}, err
	}

	return np, nil
}

func (sdk mfSDK) searchNotifiersByGroup(baseURL, groupID string, pm PageMetadata, token string) (NotifiersPage, error) {
	data, err := json.Marshal(pm)
	if err != nil {
		return NotifiersPage{}, err
	}

	url := fmt.Sprintf("%s/groups/%s/%s/search", baseURL, groupID, notifiersEndpoint)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		return NotifiersPage{}, err
	}

	resp, err := sdk.sendRequest(req, token, string(CTJSON))
	if err != nil {
		return NotifiersPage{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return NotifiersPage{}, errors.Wrap(ErrFailedFetch, errors.New(resp.Status))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return NotifiersPage{}, err
	}

	var np NotifiersPage
	if err := json.Unmarshal(body, &np); err != nil {
		return NotifiersPage{}, err
	}

	return np, nil
}

func (sdk mfSDK) getNotifier(baseURL, id, token string) (Notifier, error) {
	url := fmt.Sprintf("%s/%s/%s", baseURL, notifiersEndpoint, id)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return Notifier{}, err
	}

	resp, err := sdk.sendRequest(req, token, string(CTJSON))
	if err != nil {
		return Notifier{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return Notifier{}, errors.Wrap(ErrFailedFetch, errors.New(resp.Status))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return Notifier{}, err
	}

	var n Notifier
	if err := json.Unmarshal(body, &n); err != nil {
		return Notifier{}, err
	}

	return n, nil
}

func (sdk mfSDK) updateNotifier(baseURL string, notifier Notifier, notifierID, token string) error {
	data, err := json.Marshal(notifier)
	if err != nil {
		return err
	}

	url := fmt.Sprintf("%s/%s/%s", baseURL, notifiersEndpoint, notifierID)
	req, err := http.NewRequest(http.MethodPut, url, bytes.NewReader(data))
	if err != nil {
		return err
	}

	resp, err := sdk.sendRequest(req, token, string(CTJSON))
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return errors.Wrap(ErrFailedUpdate, errors.New(resp.Status))
	}

	return nil
}

func (sdk mfSDK) deleteNotifiers(baseURL string, ids []string, token string) error {
	data, err := json.Marshal(deleteNotifiersReq{NotifierIDs: ids})
	if err != nil {
		return err
	}

	url := fmt.Sprintf("%s/%s", baseURL, notifiersEndpoint)
	req, err := http.NewRequest(http.MethodPatch, url, bytes.NewReader(data))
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
