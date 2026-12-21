// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package sdk

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"

	"github.com/MainfluxLabs/mainflux/pkg/errors"
)

const (
	modbusClientsEndpoint = "clients"
	modbusClientKey       = "client"
	modbusFileKey         = "file"
)

func (sdk mfSDK) CreateModbusClients(clients []ModbusClient, thingID, token string) ([]ModbusClient, error) {
	data, err := json.Marshal(clients)
	if err != nil {
		return []ModbusClient{}, err
	}

	url := fmt.Sprintf("%s/things/%s/%s", sdk.modbusURL, thingID, modbusClientsEndpoint)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		return []ModbusClient{}, err
	}

	resp, err := sdk.sendRequest(req, token, string(CTJSON))
	if err != nil {
		return []ModbusClient{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		return []ModbusClient{}, errors.Wrap(ErrFailedCreation, errors.New(resp.Status))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return []ModbusClient{}, err
	}

	var cs createModbusClientsRes
	if err := json.Unmarshal(body, &cs); err != nil {
		return []ModbusClient{}, err
	}

	return cs.Clients, nil
}

func (sdk mfSDK) ImportModbusClientFromCSV(client ModbusClient, fields []byte, thingID, token string) (ModbusClient, error) {
	return sdk.importModbusClient(client, fields, "csv", thingID, token)
}

func (sdk mfSDK) ImportModbusClientFromJSON(client ModbusClient, fields []byte, thingID, token string) (ModbusClient, error) {
	return sdk.importModbusClient(client, fields, "json", thingID, token)
}

func (sdk mfSDK) importModbusClient(client ModbusClient, fields []byte, format, thingID, token string) (ModbusClient, error) {
	data, err := json.Marshal(client)
	if err != nil {
		return ModbusClient{}, err
	}

	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	if err := w.WriteField(modbusClientKey, string(data)); err != nil {
		return ModbusClient{}, err
	}
	fw, err := w.CreateFormFile(modbusFileKey, "fields."+format)
	if err != nil {
		return ModbusClient{}, err
	}
	if _, err := fw.Write(fields); err != nil {
		return ModbusClient{}, err
	}
	if err := w.Close(); err != nil {
		return ModbusClient{}, err
	}

	url := fmt.Sprintf("%s/things/%s/%s/%s", sdk.modbusURL, thingID, modbusClientsEndpoint, format)
	req, err := http.NewRequest(http.MethodPost, url, &body)
	if err != nil {
		return ModbusClient{}, err
	}

	resp, err := sdk.sendRequest(req, token, w.FormDataContentType())
	if err != nil {
		return ModbusClient{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		return ModbusClient{}, errors.Wrap(ErrFailedCreation, errors.New(resp.Status))
	}

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return ModbusClient{}, err
	}

	var mc ModbusClient
	if err := json.Unmarshal(respBody, &mc); err != nil {
		return ModbusClient{}, err
	}

	return mc, nil
}

func (sdk mfSDK) ListModbusClientsByThing(thingID string, pm PageMetadata, token string) (ModbusClientsPage, error) {
	endpoint := fmt.Sprintf("things/%s/%s", thingID, modbusClientsEndpoint)
	url, err := sdk.withQueryParams(sdk.modbusURL, endpoint, pm)
	if err != nil {
		return ModbusClientsPage{}, err
	}

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return ModbusClientsPage{}, err
	}

	resp, err := sdk.sendRequest(req, token, string(CTJSON))
	if err != nil {
		return ModbusClientsPage{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return ModbusClientsPage{}, errors.Wrap(ErrFailedFetch, errors.New(resp.Status))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return ModbusClientsPage{}, err
	}

	var cp ModbusClientsPage
	if err := json.Unmarshal(body, &cp); err != nil {
		return ModbusClientsPage{}, err
	}

	return cp, nil
}

func (sdk mfSDK) ListModbusClientsByGroup(groupID string, pm PageMetadata, token string) (ModbusClientsPage, error) {
	endpoint := fmt.Sprintf("groups/%s/%s", groupID, modbusClientsEndpoint)
	url, err := sdk.withQueryParams(sdk.modbusURL, endpoint, pm)
	if err != nil {
		return ModbusClientsPage{}, err
	}

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return ModbusClientsPage{}, err
	}

	resp, err := sdk.sendRequest(req, token, string(CTJSON))
	if err != nil {
		return ModbusClientsPage{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return ModbusClientsPage{}, errors.Wrap(ErrFailedFetch, errors.New(resp.Status))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return ModbusClientsPage{}, err
	}

	var cp ModbusClientsPage
	if err := json.Unmarshal(body, &cp); err != nil {
		return ModbusClientsPage{}, err
	}

	return cp, nil
}

func (sdk mfSDK) GetModbusClient(id, token string) (ModbusClient, error) {
	url := fmt.Sprintf("%s/%s/%s", sdk.modbusURL, modbusClientsEndpoint, id)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return ModbusClient{}, err
	}

	resp, err := sdk.sendRequest(req, token, string(CTJSON))
	if err != nil {
		return ModbusClient{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return ModbusClient{}, errors.Wrap(ErrFailedFetch, errors.New(resp.Status))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return ModbusClient{}, err
	}

	var mc ModbusClient
	if err := json.Unmarshal(body, &mc); err != nil {
		return ModbusClient{}, err
	}

	return mc, nil
}

func (sdk mfSDK) UpdateModbusClient(client ModbusClient, clientID, token string) error {
	data, err := json.Marshal(client)
	if err != nil {
		return err
	}

	url := fmt.Sprintf("%s/%s/%s", sdk.modbusURL, modbusClientsEndpoint, clientID)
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

func (sdk mfSDK) DeleteModbusClients(ids []string, token string) error {
	data, err := json.Marshal(deleteModbusClientsReq{ClientIDs: ids})
	if err != nil {
		return err
	}

	url := fmt.Sprintf("%s/%s", sdk.modbusURL, modbusClientsEndpoint)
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

func (sdk mfSDK) ReadModbusRegister(register ModbusRegister, token string) (any, error) {
	data, err := json.Marshal(register)
	if err != nil {
		return nil, err
	}

	url := fmt.Sprintf("%s/read", sdk.modbusURL)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(data))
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

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var rr readModbusRegisterRes
	if err := json.Unmarshal(body, &rr); err != nil {
		return nil, err
	}

	return rr.Value, nil
}

func (sdk mfSDK) WriteModbusRegister(register ModbusRegister, token string) error {
	data, err := json.Marshal(register)
	if err != nil {
		return err
	}

	url := fmt.Sprintf("%s/write", sdk.modbusURL)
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
