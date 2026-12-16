// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package sdk

import (
	"fmt"
	"net/http"

	"github.com/MainfluxLabs/mainflux/pkg/errors"
)

const sessionsEndpoint = "sessions"

func (sdk mfSDK) Logout(token string) error {
	return sdk.logout("logout", token)
}

func (sdk mfSDK) LogoutAll(token string) error {
	return sdk.logout("logout-all", token)
}

func (sdk mfSDK) logout(action, token string) error {
	url := fmt.Sprintf("%s/%s/%s", sdk.authURL, sessionsEndpoint, action)
	req, err := http.NewRequest(http.MethodPost, url, nil)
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
