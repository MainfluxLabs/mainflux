// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package sdk_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/modbus"
	httpapi "github.com/MainfluxLabs/mainflux/modbus/api/http"
	mbmocks "github.com/MainfluxLabs/mainflux/modbus/mocks"
	"github.com/MainfluxLabs/mainflux/pkg/cron"
	"github.com/MainfluxLabs/mainflux/pkg/mocks"
	sdk "github.com/MainfluxLabs/mainflux/pkg/sdk/go"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	"github.com/MainfluxLabs/mainflux/things"
	"github.com/opentracing/opentracing-go/mocktracer"
	"github.com/stretchr/testify/assert"
)

func newModbusServer() *httptest.Server {
	ths := mocks.NewThingsServiceClient(
		nil,
		map[string]things.Thing{
			token:   {ID: thingID, GroupID: groupID},
			thingID: {ID: thingID, GroupID: groupID},
		},
		map[string]things.Group{token: {ID: groupID}},
	)
	ac := mocks.NewAuthService("", usersList, nil)
	svc := modbus.New(ths, mocks.NewPublisher(), mbmocks.NewClientRepository(),
		uuid.NewMock(), logger.NewMock())
	return httptest.NewServer(httpapi.MakeHandler(mocktracer.New(), svc, ac, logger.NewMock()))
}

func TestCreateModbusClients(t *testing.T) {
	ts := newModbusServer()
	defer ts.Close()

	sdkConf := sdk.Config{
		ModbusURL:       ts.URL,
		MsgContentType:  contentType,
		TLSVerification: false,
	}

	mainfluxSDK := sdk.NewSDK(sdkConf)

	clients := []sdk.ModbusClient{
		{
			Name:         "read-client",
			IPAddress:    "192.168.1.1",
			Port:         "502",
			SlaveID:      1,
			FunctionCode: modbus.ReadHoldingRegistersFunc,
			Scheduler: cron.Scheduler{
				Frequency: cron.MinutelyFreq,
				Minute:    5,
				TimeZone:  "UTC",
			},
			DataFields: []sdk.ModbusField{
				{
					Name:      "temperature",
					Type:      modbus.Float32Type,
					Unit:      "C",
					Scale:     0.1,
					ByteOrder: modbus.ByteOrderABCD,
					Address:   0,
					Length:    2,
				},
				{
					Name:      "serial",
					Type:      modbus.StringType,
					ByteOrder: modbus.ByteOrderABCD,
					Address:   10,
					Length:    8,
				},
			},
			Metadata: metadata,
		},
		{
			Name:         "write-client",
			IPAddress:    "192.168.1.1",
			Port:         "502",
			SlaveID:      1,
			FunctionCode: modbus.WriteCoilsFunc,
			Scheduler: cron.Scheduler{
				Frequency: cron.MinutelyFreq,
				Minute:    5,
				TimeZone:  "UTC",
			},
			DataFields: []sdk.ModbusField{
				{
					Name:      "pump",
					Type:      modbus.BoolType,
					ByteOrder: modbus.ByteOrderABCD,
					Address:   1,
					Length:    1,
					Value:     true,
				},
			},
			Metadata: metadata,
		},
	}
	createdClients := append([]sdk.ModbusClient{}, clients...)
	for i := range createdClients {
		createdClients[i].ID = fmt.Sprintf("%s%012d", uuid.Prefix, i+1)
		createdClients[i].GroupID = groupID
		createdClients[i].ThingID = thingID
	}

	cases := []struct {
		desc    string
		clients []sdk.ModbusClient
		token   string
		err     error
		res     []sdk.ModbusClient
	}{
		{
			desc:    "create new Modbus clients",
			clients: clients,
			token:   token,
			err:     nil,
			res:     createdClients,
		},
		{
			desc:    "create Modbus clients with empty list",
			clients: []sdk.ModbusClient{},
			token:   token,
			err:     createError(sdk.ErrFailedCreation, http.StatusBadRequest),
			res:     []sdk.ModbusClient{},
		},
		{
			desc:    "create Modbus clients with invalid request",
			clients: []sdk.ModbusClient{{Name: "client"}},
			token:   token,
			err:     createError(sdk.ErrFailedCreation, http.StatusBadRequest),
			res:     []sdk.ModbusClient{},
		},
		{
			desc:    "create Modbus clients with empty token",
			clients: clients,
			token:   emptyValue,
			err:     createError(sdk.ErrFailedCreation, http.StatusUnauthorized),
			res:     []sdk.ModbusClient{},
		},
		{
			desc:    "create Modbus clients with invalid token",
			clients: clients,
			token:   wrongValue,
			err:     createError(sdk.ErrFailedCreation, http.StatusUnauthorized),
			res:     []sdk.ModbusClient{},
		},
	}

	for _, tc := range cases {
		res, err := mainfluxSDK.CreateModbusClients(tc.clients, thingID, tc.token)
		assert.Equal(t, tc.err, err,
			fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, res, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, res))
	}
}
