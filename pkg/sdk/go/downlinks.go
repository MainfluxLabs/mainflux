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

const downlinksEndpoint = "downlinks"

func (sdk mfSDK) CreateDownlinks(dls []Downlink, thingID, token string) ([]Downlink, error) {
	data, err := json.Marshal(dls)
	if err != nil {
		return []Downlink{}, err
	}

	url := fmt.Sprintf("%s/things/%s/%s", sdk.downlinksURL, thingID, downlinksEndpoint)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		return []Downlink{}, err
	}

	resp, err := sdk.sendRequest(req, token, string(CTJSON))
	if err != nil {
		return []Downlink{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		return []Downlink{}, errors.Wrap(ErrFailedCreation, errors.New(resp.Status))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return []Downlink{}, err
	}

	var ds createDownlinksRes
	if err := json.Unmarshal(body, &ds); err != nil {
		return []Downlink{}, err
	}

	return ds.Downlinks, nil
}

func (sdk mfSDK) ListDownlinksByThing(thingID string, pm PageMetadata, token string) (DownlinksPage, error) {
	endpoint := fmt.Sprintf("things/%s/%s", thingID, downlinksEndpoint)
	url, err := sdk.withQueryParams(sdk.downlinksURL, endpoint, pm)
	if err != nil {
		return DownlinksPage{}, err
	}

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return DownlinksPage{}, err
	}

	resp, err := sdk.sendRequest(req, token, string(CTJSON))
	if err != nil {
		return DownlinksPage{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return DownlinksPage{}, errors.Wrap(ErrFailedFetch, errors.New(resp.Status))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return DownlinksPage{}, err
	}

	var dp DownlinksPage
	if err := json.Unmarshal(body, &dp); err != nil {
		return DownlinksPage{}, err
	}

	return dp, nil
}

func (sdk mfSDK) ListDownlinksByGroup(groupID string, pm PageMetadata, token string) (DownlinksPage, error) {
	endpoint := fmt.Sprintf("groups/%s/%s", groupID, downlinksEndpoint)
	url, err := sdk.withQueryParams(sdk.downlinksURL, endpoint, pm)
	if err != nil {
		return DownlinksPage{}, err
	}

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return DownlinksPage{}, err
	}

	resp, err := sdk.sendRequest(req, token, string(CTJSON))
	if err != nil {
		return DownlinksPage{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return DownlinksPage{}, errors.Wrap(ErrFailedFetch, errors.New(resp.Status))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return DownlinksPage{}, err
	}

	var dp DownlinksPage
	if err := json.Unmarshal(body, &dp); err != nil {
		return DownlinksPage{}, err
	}

	return dp, nil
}

func (sdk mfSDK) GetDownlink(id, token string) (Downlink, error) {
	url := fmt.Sprintf("%s/%s/%s", sdk.downlinksURL, downlinksEndpoint, id)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return Downlink{}, err
	}

	resp, err := sdk.sendRequest(req, token, string(CTJSON))
	if err != nil {
		return Downlink{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return Downlink{}, errors.Wrap(ErrFailedFetch, errors.New(resp.Status))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return Downlink{}, err
	}

	var dl Downlink
	if err := json.Unmarshal(body, &dl); err != nil {
		return Downlink{}, err
	}

	return dl, nil
}

func (sdk mfSDK) UpdateDownlink(downlink Downlink, downlinkID, token string) error {
	data, err := json.Marshal(downlink)
	if err != nil {
		return err
	}

	url := fmt.Sprintf("%s/%s/%s", sdk.downlinksURL, downlinksEndpoint, downlinkID)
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

func (sdk mfSDK) DeleteDownlinks(ids []string, token string) error {
	data, err := json.Marshal(deleteDownlinksReq{DownlinkIDs: ids})
	if err != nil {
		return err
	}

	url := fmt.Sprintf("%s/%s", sdk.downlinksURL, downlinksEndpoint)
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
