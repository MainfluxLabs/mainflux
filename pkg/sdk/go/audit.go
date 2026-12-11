// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package sdk

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/MainfluxLabs/mainflux/pkg/errors"
)

const eventsEndpoint = "events"

func (sdk mfSDK) ListEvents(pm PageMetadata, token string) (EventsPage, error) {
	url, err := sdk.withQueryParams(sdk.auditURL, eventsEndpoint, pm)
	if err != nil {
		return EventsPage{}, err
	}

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return EventsPage{}, err
	}

	resp, err := sdk.sendRequest(req, token, string(CTJSON))
	if err != nil {
		return EventsPage{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return EventsPage{}, errors.Wrap(ErrFailedFetch, errors.New(resp.Status))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return EventsPage{}, err
	}

	var ep EventsPage
	if err := json.Unmarshal(body, &ep); err != nil {
		return EventsPage{}, err
	}

	return ep, nil
}

func (sdk mfSDK) ListEventsByOrg(orgID string, pm PageMetadata, token string) (EventsPage, error) {
	endpoint := fmt.Sprintf("orgs/%s/%s", orgID, eventsEndpoint)
	url, err := sdk.withQueryParams(sdk.auditURL, endpoint, pm)
	if err != nil {
		return EventsPage{}, err
	}

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return EventsPage{}, err
	}

	resp, err := sdk.sendRequest(req, token, string(CTJSON))
	if err != nil {
		return EventsPage{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return EventsPage{}, errors.Wrap(ErrFailedFetch, errors.New(resp.Status))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return EventsPage{}, err
	}

	var ep EventsPage
	if err := json.Unmarshal(body, &ep); err != nil {
		return EventsPage{}, err
	}

	return ep, nil
}

func (sdk mfSDK) ListEventsByGroup(groupID string, pm PageMetadata, token string) (EventsPage, error) {
	endpoint := fmt.Sprintf("groups/%s/%s", groupID, eventsEndpoint)
	url, err := sdk.withQueryParams(sdk.auditURL, endpoint, pm)
	if err != nil {
		return EventsPage{}, err
	}

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return EventsPage{}, err
	}

	resp, err := sdk.sendRequest(req, token, string(CTJSON))
	if err != nil {
		return EventsPage{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return EventsPage{}, errors.Wrap(ErrFailedFetch, errors.New(resp.Status))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return EventsPage{}, err
	}

	var ep EventsPage
	if err := json.Unmarshal(body, &ep); err != nil {
		return EventsPage{}, err
	}

	return ep, nil
}
