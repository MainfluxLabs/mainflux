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
