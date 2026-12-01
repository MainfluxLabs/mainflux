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

const modbusClientsEndpoint = "clients"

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
