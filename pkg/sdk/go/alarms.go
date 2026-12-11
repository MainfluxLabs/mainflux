// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package sdk

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/MainfluxLabs/mainflux/pkg/errors"
)

const alarmsEndpoint = "alarms"

func (sdk mfSDK) ListAlarmsByThing(thingID string, pm PageMetadata, token string) (AlarmsPage, error) {
	endpoint := fmt.Sprintf("things/%s/%s", thingID, alarmsEndpoint)
	url, err := sdk.withQueryParams(sdk.alarmsURL, endpoint, pm)
	if err != nil {
		return AlarmsPage{}, err
	}

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return AlarmsPage{}, err
	}

	resp, err := sdk.sendRequest(req, token, string(CTJSON))
	if err != nil {
		return AlarmsPage{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return AlarmsPage{}, errors.Wrap(ErrFailedFetch, errors.New(resp.Status))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return AlarmsPage{}, err
	}

	var ap AlarmsPage
	if err := json.Unmarshal(body, &ap); err != nil {
		return AlarmsPage{}, err
	}

	return ap, nil
}

func (sdk mfSDK) ListAlarmsByGroup(groupID string, pm PageMetadata, token string) (AlarmsPage, error) {
	endpoint := fmt.Sprintf("groups/%s/%s", groupID, alarmsEndpoint)
	url, err := sdk.withQueryParams(sdk.alarmsURL, endpoint, pm)
	if err != nil {
		return AlarmsPage{}, err
	}

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return AlarmsPage{}, err
	}

	resp, err := sdk.sendRequest(req, token, string(CTJSON))
	if err != nil {
		return AlarmsPage{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return AlarmsPage{}, errors.Wrap(ErrFailedFetch, errors.New(resp.Status))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return AlarmsPage{}, err
	}

	var ap AlarmsPage
	if err := json.Unmarshal(body, &ap); err != nil {
		return AlarmsPage{}, err
	}

	return ap, nil
}

func (sdk mfSDK) ListAlarmsByOrg(orgID string, pm PageMetadata, token string) (AlarmsPage, error) {
	endpoint := fmt.Sprintf("orgs/%s/%s", orgID, alarmsEndpoint)
	url, err := sdk.withQueryParams(sdk.alarmsURL, endpoint, pm)
	if err != nil {
		return AlarmsPage{}, err
	}

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return AlarmsPage{}, err
	}

	resp, err := sdk.sendRequest(req, token, string(CTJSON))
	if err != nil {
		return AlarmsPage{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return AlarmsPage{}, errors.Wrap(ErrFailedFetch, errors.New(resp.Status))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return AlarmsPage{}, err
	}

	var ap AlarmsPage
	if err := json.Unmarshal(body, &ap); err != nil {
		return AlarmsPage{}, err
	}

	return ap, nil
}

func (sdk mfSDK) GetAlarm(id, token string) (Alarm, error) {
	url := fmt.Sprintf("%s/%s/%s", sdk.alarmsURL, alarmsEndpoint, id)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return Alarm{}, err
	}

	resp, err := sdk.sendRequest(req, token, string(CTJSON))
	if err != nil {
		return Alarm{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return Alarm{}, errors.Wrap(ErrFailedFetch, errors.New(resp.Status))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return Alarm{}, err
	}

	var a Alarm
	if err := json.Unmarshal(body, &a); err != nil {
		return Alarm{}, err
	}

	return a, nil
}

func (sdk mfSDK) UpdateAlarmStatus(status, alarmID, token string) error {
	data, err := json.Marshal(updateAlarmStatusReq{Status: status})
	if err != nil {
		return err
	}

	url := fmt.Sprintf("%s/%s/%s", sdk.alarmsURL, alarmsEndpoint, alarmID)
	req, err := http.NewRequest(http.MethodPatch, url, bytes.NewReader(data))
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

func (sdk mfSDK) DeleteAlarms(ids []string, token string) error {
	data, err := json.Marshal(deleteAlarmsReq{AlarmIDs: ids})
	if err != nil {
		return err
	}

	url := fmt.Sprintf("%s/%s", sdk.alarmsURL, alarmsEndpoint)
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

func (sdk mfSDK) ExportAlarmsByThing(thingID string, pm PageMetadata, convert, timeFormat, token string) ([]byte, error) {
	q, err := pm.query()
	if err != nil {
		return nil, err
	}

	params, err := url.ParseQuery(q)
	if err != nil {
		return nil, err
	}

	if convert != "" {
		params.Set("convert", convert)
	}

	if timeFormat != "" {
		params.Set("time_format", timeFormat)
	}

	endpoint := fmt.Sprintf("things/%s/%s/export", thingID, alarmsEndpoint)
	u := fmt.Sprintf("%s/%s?%s", sdk.alarmsURL, endpoint, params.Encode())
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}

	resp, err := sdk.sendRequest(req, token, string(CTJSON))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, errors.Wrap(ErrFailedFetch, errors.New(resp.Status))
	}

	return io.ReadAll(resp.Body)
}
