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
	runsEndpoint    = "runs"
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

func (sdk mfSDK) GetRule(id, token string) (Rule, error) {
	url := fmt.Sprintf("%s/%s/%s", sdk.rulesURL, rulesEndpoint, id)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return Rule{}, err
	}

	resp, err := sdk.sendRequest(req, token, string(CTJSON))
	if err != nil {
		return Rule{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return Rule{}, errors.Wrap(ErrFailedFetch, errors.New(resp.Status))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return Rule{}, err
	}

	var r Rule
	if err := json.Unmarshal(body, &r); err != nil {
		return Rule{}, err
	}

	return r, nil
}

func (sdk mfSDK) ListRulesByThing(thingID string, pm PageMetadata, token string) (RulesPage, error) {
	endpoint := fmt.Sprintf("things/%s/%s", thingID, rulesEndpoint)
	url, err := sdk.withQueryParams(sdk.rulesURL, endpoint, pm)
	if err != nil {
		return RulesPage{}, err
	}

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return RulesPage{}, err
	}

	resp, err := sdk.sendRequest(req, token, string(CTJSON))
	if err != nil {
		return RulesPage{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return RulesPage{}, errors.Wrap(ErrFailedFetch, errors.New(resp.Status))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return RulesPage{}, err
	}

	var rp RulesPage
	if err := json.Unmarshal(body, &rp); err != nil {
		return RulesPage{}, err
	}

	return rp, nil
}

func (sdk mfSDK) ListRulesByGroup(groupID string, pm PageMetadata, token string) (RulesPage, error) {
	endpoint := fmt.Sprintf("groups/%s/%s", groupID, rulesEndpoint)
	url, err := sdk.withQueryParams(sdk.rulesURL, endpoint, pm)
	if err != nil {
		return RulesPage{}, err
	}

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return RulesPage{}, err
	}

	resp, err := sdk.sendRequest(req, token, string(CTJSON))
	if err != nil {
		return RulesPage{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return RulesPage{}, errors.Wrap(ErrFailedFetch, errors.New(resp.Status))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return RulesPage{}, err
	}

	var rp RulesPage
	if err := json.Unmarshal(body, &rp); err != nil {
		return RulesPage{}, err
	}

	return rp, nil
}

func (sdk mfSDK) ListThingIDsByRule(ruleID, token string) ([]string, error) {
	url := fmt.Sprintf("%s/%s/%s/things", sdk.rulesURL, rulesEndpoint, ruleID)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return []string{}, err
	}

	resp, err := sdk.sendRequest(req, token, string(CTJSON))
	if err != nil {
		return []string{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return []string{}, errors.Wrap(ErrFailedFetch, errors.New(resp.Status))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return []string{}, err
	}

	var ti thingIDsRes
	if err := json.Unmarshal(body, &ti); err != nil {
		return []string{}, err
	}

	return ti.ThingIDs, nil
}

func (sdk mfSDK) UpdateRule(rule Rule, ruleID, token string) error {
	data, err := json.Marshal(rule)
	if err != nil {
		return err
	}

	url := fmt.Sprintf("%s/%s/%s", sdk.rulesURL, rulesEndpoint, ruleID)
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

func (sdk mfSDK) AssignThingsToRule(thingIDs []string, ruleID, token string) error {
	data, err := json.Marshal(ruleThingsReq{ThingIDs: thingIDs})
	if err != nil {
		return err
	}

	url := fmt.Sprintf("%s/%s/%s/things", sdk.rulesURL, rulesEndpoint, ruleID)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(data))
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

func (sdk mfSDK) UnassignThingsFromRule(thingIDs []string, ruleID, token string) error {
	data, err := json.Marshal(ruleThingsReq{ThingIDs: thingIDs})
	if err != nil {
		return err
	}

	url := fmt.Sprintf("%s/%s/%s/things", sdk.rulesURL, rulesEndpoint, ruleID)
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

func (sdk mfSDK) DeleteRules(ids []string, token string) error {
	data, err := json.Marshal(deleteRulesReq{RuleIDs: ids})
	if err != nil {
		return err
	}

	url := fmt.Sprintf("%s/%s", sdk.rulesURL, rulesEndpoint)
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

func (sdk mfSDK) ListRuleRunsByRule(ruleID string, pm PageMetadata, token string) (RuleRunsPage, error) {
	endpoint := fmt.Sprintf("rules/%s/%s", ruleID, runsEndpoint)
	url, err := sdk.withQueryParams(sdk.rulesURL, endpoint, pm)
	if err != nil {
		return RuleRunsPage{}, err
	}

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return RuleRunsPage{}, err
	}

	resp, err := sdk.sendRequest(req, token, string(CTJSON))
	if err != nil {
		return RuleRunsPage{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return RuleRunsPage{}, errors.Wrap(ErrFailedFetch, errors.New(resp.Status))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return RuleRunsPage{}, err
	}

	var rp RuleRunsPage
	if err := json.Unmarshal(body, &rp); err != nil {
		return RuleRunsPage{}, err
	}

	return rp, nil
}

func (sdk mfSDK) ListRuleRunsByThing(thingID string, pm PageMetadata, token string) (RuleRunsPage, error) {
	endpoint := fmt.Sprintf("things/%s/%s", thingID, runsEndpoint)
	url, err := sdk.withQueryParams(sdk.rulesURL, endpoint, pm)
	if err != nil {
		return RuleRunsPage{}, err
	}

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return RuleRunsPage{}, err
	}

	resp, err := sdk.sendRequest(req, token, string(CTJSON))
	if err != nil {
		return RuleRunsPage{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return RuleRunsPage{}, errors.Wrap(ErrFailedFetch, errors.New(resp.Status))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return RuleRunsPage{}, err
	}

	var rp RuleRunsPage
	if err := json.Unmarshal(body, &rp); err != nil {
		return RuleRunsPage{}, err
	}

	return rp, nil
}

func (sdk mfSDK) DeleteRuleRuns(ids []string, token string) error {
	data, err := json.Marshal(deleteRuleRunsReq{RunIDs: ids})
	if err != nil {
		return err
	}

	url := fmt.Sprintf("%s/%s", sdk.rulesURL, runsEndpoint)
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

func (sdk mfSDK) ListScriptsByGroup(groupID string, pm PageMetadata, token string) (ScriptsPage, error) {
	endpoint := fmt.Sprintf("groups/%s/%s", groupID, scriptsEndpoint)
	url, err := sdk.withQueryParams(sdk.rulesURL, endpoint, pm)
	if err != nil {
		return ScriptsPage{}, err
	}

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return ScriptsPage{}, err
	}

	resp, err := sdk.sendRequest(req, token, string(CTJSON))
	if err != nil {
		return ScriptsPage{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return ScriptsPage{}, errors.Wrap(ErrFailedFetch, errors.New(resp.Status))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return ScriptsPage{}, err
	}

	var sp ScriptsPage
	if err := json.Unmarshal(body, &sp); err != nil {
		return ScriptsPage{}, err
	}

	return sp, nil
}

func (sdk mfSDK) GetScript(id, token string) (Script, error) {
	url := fmt.Sprintf("%s/%s/%s", sdk.rulesURL, scriptsEndpoint, id)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return Script{}, err
	}

	resp, err := sdk.sendRequest(req, token, string(CTJSON))
	if err != nil {
		return Script{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return Script{}, errors.Wrap(ErrFailedFetch, errors.New(resp.Status))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return Script{}, err
	}

	var sc Script
	if err := json.Unmarshal(body, &sc); err != nil {
		return Script{}, err
	}

	return sc, nil
}

func (sdk mfSDK) UpdateScript(script Script, scriptID, token string) error {
	data, err := json.Marshal(script)
	if err != nil {
		return err
	}

	url := fmt.Sprintf("%s/%s/%s", sdk.rulesURL, scriptsEndpoint, scriptID)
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

func (sdk mfSDK) DeleteScripts(ids []string, token string) error {
	data, err := json.Marshal(deleteScriptsReq{ScriptIDs: ids})
	if err != nil {
		return err
	}

	url := fmt.Sprintf("%s/%s", sdk.rulesURL, scriptsEndpoint)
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
