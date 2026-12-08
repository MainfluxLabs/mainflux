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

const (
	rulesEndpoint   = "rules"
	scriptsEndpoint = "scripts"
)

func (sdk mfSDK) CreateRules(rules []Rule, groupID, token string) ([]Rule, error) {
	data, err := json.Marshal(createRulesReq{Rules: rules})
	if err != nil {
		return []Rule{}, err
	}

	url := fmt.Sprintf("%s/groups/%s/%s", sdk.rulesURL, groupID, rulesEndpoint)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		return []Rule{}, err
	}

	resp, err := sdk.sendRequest(req, token, string(CTJSON))
	if err != nil {
		return []Rule{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		return []Rule{}, errors.Wrap(ErrFailedCreation, errors.New(resp.Status))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return []Rule{}, err
	}

	var rs createRulesRes
	if err := json.Unmarshal(body, &rs); err != nil {
		return []Rule{}, err
	}

	return rs.Rules, nil
}

func (sdk mfSDK) CreateScripts(scripts []Script, groupID, token string) ([]Script, error) {
	data, err := json.Marshal(createScriptsReq{Scripts: scripts})
	if err != nil {
		return []Script{}, err
	}

	url := fmt.Sprintf("%s/groups/%s/%s", sdk.rulesURL, groupID, scriptsEndpoint)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		return []Script{}, err
	}

	resp, err := sdk.sendRequest(req, token, string(CTJSON))
	if err != nil {
		return []Script{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		return []Script{}, errors.Wrap(ErrFailedCreation, errors.New(resp.Status))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return []Script{}, err
	}

	var ss createScriptsRes
	if err := json.Unmarshal(body, &ss); err != nil {
		return []Script{}, err
	}

	return ss.Scripts, nil
}
