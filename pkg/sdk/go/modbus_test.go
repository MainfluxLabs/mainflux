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
	"github.com/stretchr/testify/require"
)

func newModbusServer() *httptest.Server {
	ths := mocks.NewThingsService(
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

func newModbusSDK(url string) sdk.SDK {
	return sdk.NewSDK(sdk.Config{
		ModbusURL:       url,
		MsgContentType:  contentType,
		TLSVerification: false,
	})
}

func testModbusClient() sdk.ModbusClient {
	return sdk.ModbusClient{
		Name:         "client",
		IPAddress:    "192.168.1.1",
		Port:         "502",
		SlaveID:      1,
		FunctionCode: modbus.ReadHoldingRegistersFunc,
		Scheduler: cron.Scheduler{
			Frequency: cron.MinutelyFreq,
			Minute:    5,
			TimeZone:  "UTC",
		},
		DataFields: []sdk.ModbusField{{
			Name:      "temperature",
			Type:      modbus.Float32Type,
			ByteOrder: modbus.ByteOrderABCD,
			Address:   0,
			Length:    2,
		}},
	}
}

func createTestModbusClient(t *testing.T, mainfluxSDK sdk.SDK) sdk.ModbusClient {
	clients, err := mainfluxSDK.CreateModbusClients([]sdk.ModbusClient{testModbusClient()}, thingID, token)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	return clients[0]
}

func TestImportModbusClientFromCSV(t *testing.T) {
	ts := newModbusServer()
	defer ts.Close()
	mainfluxSDK := newModbusSDK(ts.URL)

	client := testModbusClient()
	client.DataFields = nil
	fields := []byte("name,type,byte_order,address,length\ntemperature,float32,ABCD,0,2\n")

	created := testModbusClient()
	created.ID = fmt.Sprintf("%s%012d", uuid.Prefix, 1)
	created.GroupID = groupID
	created.ThingID = thingID

	cases := []struct {
		desc   string
		client sdk.ModbusClient
		fields []byte
		token  string
		err    error
		res    sdk.ModbusClient
	}{
		{
			desc:   "import Modbus client from CSV file",
			client: client,
			fields: fields,
			token:  token,
			err:    nil,
			res:    created,
		},
		{
			desc:   "import Modbus client from malformed CSV file",
			client: client,
			fields: []byte("name,type,address\ntemperature,float32,invalid\n"),
			token:  token,
			err:    createError(sdk.ErrFailedCreation, http.StatusBadRequest),
			res:    sdk.ModbusClient{},
		},
		{
			desc:   "import Modbus client from CSV file with empty token",
			client: client,
			fields: fields,
			token:  emptyValue,
			err:    createError(sdk.ErrFailedCreation, http.StatusUnauthorized),
			res:    sdk.ModbusClient{},
		},
		{
			desc:   "import Modbus client from CSV file with invalid token",
			client: client,
			fields: fields,
			token:  wrongValue,
			err:    createError(sdk.ErrFailedCreation, http.StatusUnauthorized),
			res:    sdk.ModbusClient{},
		},
	}

	for _, tc := range cases {
		res, err := mainfluxSDK.ImportModbusClientFromCSV(tc.client, tc.fields, thingID, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, res, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, res))
	}
}

func TestImportModbusClientFromJSON(t *testing.T) {
	ts := newModbusServer()
	defer ts.Close()
	mainfluxSDK := newModbusSDK(ts.URL)

	client := testModbusClient()
	client.DataFields = nil
	fields := []byte(`[{"name":"temperature","type":"float32","byte_order":"ABCD","address":0,"length":2}]`)

	created := testModbusClient()
	created.ID = fmt.Sprintf("%s%012d", uuid.Prefix, 1)
	created.GroupID = groupID
	created.ThingID = thingID

	cases := []struct {
		desc   string
		client sdk.ModbusClient
		fields []byte
		token  string
		err    error
		res    sdk.ModbusClient
	}{
		{
			desc:   "import Modbus client from JSON file",
			client: client,
			fields: fields,
			token:  token,
			err:    nil,
			res:    created,
		},
		{
			desc:   "import Modbus client from malformed JSON file",
			client: client,
			fields: []byte("{"),
			token:  token,
			err:    createError(sdk.ErrFailedCreation, http.StatusBadRequest),
			res:    sdk.ModbusClient{},
		},
		{
			desc:   "import Modbus client from JSON file with empty token",
			client: client,
			fields: fields,
			token:  emptyValue,
			err:    createError(sdk.ErrFailedCreation, http.StatusUnauthorized),
			res:    sdk.ModbusClient{},
		},
		{
			desc:   "import Modbus client from JSON file with invalid token",
			client: client,
			fields: fields,
			token:  wrongValue,
			err:    createError(sdk.ErrFailedCreation, http.StatusUnauthorized),
			res:    sdk.ModbusClient{},
		},
	}

	for _, tc := range cases {
		res, err := mainfluxSDK.ImportModbusClientFromJSON(tc.client, tc.fields, thingID, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, res, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, res))
	}
}

func TestListModbusClientsByThing(t *testing.T) {
	ts := newModbusServer()
	defer ts.Close()
	mainfluxSDK := newModbusSDK(ts.URL)

	client := createTestModbusClient(t, mainfluxSDK)

	cases := []struct {
		desc    string
		thingID string
		token   string
		limit   uint64
		err     error
		res     []sdk.ModbusClient
	}{
		{
			desc:    "list Modbus clients by thing",
			thingID: thingID,
			token:   token,
			limit:   limit,
			err:     nil,
			res:     []sdk.ModbusClient{client},
		},
		{
			desc:    "list Modbus clients by thing with limit greater than max",
			thingID: thingID,
			token:   token,
			limit:   invalidLimit,
			err:     createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			res:     nil,
		},
		{
			desc:    "list Modbus clients by thing with empty token",
			thingID: thingID,
			token:   emptyValue,
			limit:   limit,
			err:     createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:     nil,
		},
		{
			desc:    "list Modbus clients by thing with invalid token",
			thingID: thingID,
			token:   wrongValue,
			limit:   limit,
			err:     createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:     nil,
		},
	}

	for _, tc := range cases {
		pm := sdk.PageMetadata{Offset: offset, Limit: tc.limit}
		page, err := mainfluxSDK.ListModbusClientsByThing(tc.thingID, pm, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, page.Clients, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, page.Clients))
	}
}

func TestListModbusClientsByGroup(t *testing.T) {
	ts := newModbusServer()
	defer ts.Close()
	mainfluxSDK := newModbusSDK(ts.URL)

	client := createTestModbusClient(t, mainfluxSDK)

	cases := []struct {
		desc    string
		groupID string
		token   string
		limit   uint64
		err     error
		res     []sdk.ModbusClient
	}{
		{
			desc:    "list Modbus clients by group",
			groupID: groupID,
			token:   token,
			limit:   limit,
			err:     nil,
			res:     []sdk.ModbusClient{client},
		},
		{
			desc:    "list Modbus clients by group with limit greater than max",
			groupID: groupID,
			token:   token,
			limit:   invalidLimit,
			err:     createError(sdk.ErrFailedFetch, http.StatusBadRequest),
			res:     nil,
		},
		{
			desc:    "list Modbus clients by group with empty token",
			groupID: groupID,
			token:   emptyValue,
			limit:   limit,
			err:     createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:     nil,
		},
		{
			desc:    "list Modbus clients by group with invalid token",
			groupID: groupID,
			token:   wrongValue,
			limit:   limit,
			err:     createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:     nil,
		},
	}

	for _, tc := range cases {
		pm := sdk.PageMetadata{Offset: offset, Limit: tc.limit}
		page, err := mainfluxSDK.ListModbusClientsByGroup(tc.groupID, pm, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, page.Clients, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, page.Clients))
	}
}

func TestGetModbusClient(t *testing.T) {
	ts := newModbusServer()
	defer ts.Close()
	mainfluxSDK := newModbusSDK(ts.URL)

	client := createTestModbusClient(t, mainfluxSDK)

	cases := []struct {
		desc  string
		id    string
		token string
		err   error
		res   sdk.ModbusClient
	}{
		{
			desc:  "get existing Modbus client",
			id:    client.ID,
			token: token,
			err:   nil,
			res:   client,
		},
		{
			desc:  "get non-existent Modbus client",
			id:    wrongID,
			token: token,
			err:   createError(sdk.ErrFailedFetch, http.StatusNotFound),
			res:   sdk.ModbusClient{},
		},
		{
			desc:  "get Modbus client with empty token",
			id:    client.ID,
			token: emptyValue,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   sdk.ModbusClient{},
		},
		{
			desc:  "get Modbus client with invalid token",
			id:    client.ID,
			token: wrongValue,
			err:   createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
			res:   sdk.ModbusClient{},
		},
	}

	for _, tc := range cases {
		res, err := mainfluxSDK.GetModbusClient(tc.id, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
		assert.Equal(t, tc.res, res, fmt.Sprintf("%s: expected %v got %v\n", tc.desc, tc.res, res))
	}
}

func TestUpdateModbusClient(t *testing.T) {
	ts := newModbusServer()
	defer ts.Close()
	mainfluxSDK := newModbusSDK(ts.URL)

	client := createTestModbusClient(t, mainfluxSDK)
	updated := client
	updated.Name = "updated"

	cases := []struct {
		desc     string
		client   sdk.ModbusClient
		clientID string
		token    string
		err      error
	}{
		{
			desc:     "update existing Modbus client",
			client:   updated,
			clientID: client.ID,
			token:    token,
			err:      nil,
		},
		{
			desc:     "update non-existent Modbus client",
			client:   updated,
			clientID: wrongID,
			token:    token,
			err:      createError(sdk.ErrFailedUpdate, http.StatusNotFound),
		},
		{
			desc:     "update Modbus client with invalid request",
			client:   sdk.ModbusClient{Name: "client"},
			clientID: client.ID,
			token:    token,
			err:      createError(sdk.ErrFailedUpdate, http.StatusBadRequest),
		},
		{
			desc:     "update Modbus client with empty token",
			client:   updated,
			clientID: client.ID,
			token:    emptyValue,
			err:      createError(sdk.ErrFailedUpdate, http.StatusUnauthorized),
		},
		{
			desc:     "update Modbus client with invalid token",
			client:   updated,
			clientID: client.ID,
			token:    wrongValue,
			err:      createError(sdk.ErrFailedUpdate, http.StatusUnauthorized),
		},
	}

	for _, tc := range cases {
		err := mainfluxSDK.UpdateModbusClient(tc.client, tc.clientID, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
	}
}

func TestDeleteModbusClients(t *testing.T) {
	ts := newModbusServer()
	defer ts.Close()
	mainfluxSDK := newModbusSDK(ts.URL)

	client := createTestModbusClient(t, mainfluxSDK)

	cases := []struct {
		desc  string
		ids   []string
		token string
		err   error
	}{
		{
			desc:  "delete Modbus clients with empty token",
			ids:   []string{client.ID},
			token: emptyValue,
			err:   createError(sdk.ErrFailedRemoval, http.StatusUnauthorized),
		},
		{
			desc:  "delete Modbus clients with invalid token",
			ids:   []string{client.ID},
			token: wrongValue,
			err:   createError(sdk.ErrFailedRemoval, http.StatusUnauthorized),
		},
		{
			desc:  "delete non-existent Modbus clients",
			ids:   []string{wrongID},
			token: token,
			err:   createError(sdk.ErrFailedRemoval, http.StatusNotFound),
		},
		{
			desc:  "delete Modbus clients with empty list",
			ids:   []string{},
			token: token,
			err:   createError(sdk.ErrFailedRemoval, http.StatusBadRequest),
		},
		{
			desc:  "delete existing Modbus clients",
			ids:   []string{client.ID},
			token: token,
			err:   nil,
		},
	}

	for _, tc := range cases {
		err := mainfluxSDK.DeleteModbusClients(tc.ids, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
	}
}

func TestReadModbusRegister(t *testing.T) {
	ts := newModbusServer()
	defer ts.Close()
	mainfluxSDK := newModbusSDK(ts.URL)

	register := sdk.ModbusRegister{
		ThingID:      thingID,
		IPAddress:    "192.168.1.1",
		Port:         "502",
		FunctionCode: modbus.ReadHoldingRegistersFunc,
		Type:         modbus.Float32Type,
		ByteOrder:    modbus.ByteOrderABCD,
		Length:       2,
	}

	cases := []struct {
		desc     string
		register sdk.ModbusRegister
		token    string
		err      error
	}{
		{
			desc:     "read Modbus register with invalid request",
			register: sdk.ModbusRegister{ThingID: thingID},
			token:    token,
			err:      createError(sdk.ErrFailedFetch, http.StatusBadRequest),
		},
		{
			desc:     "read Modbus register with empty token",
			register: register,
			token:    emptyValue,
			err:      createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
		},
		{
			desc:     "read Modbus register with invalid token",
			register: register,
			token:    wrongValue,
			err:      createError(sdk.ErrFailedFetch, http.StatusUnauthorized),
		},
	}

	for _, tc := range cases {
		_, err := mainfluxSDK.ReadModbusRegister(tc.register, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
	}
}

func TestWriteModbusRegister(t *testing.T) {
	ts := newModbusServer()
	defer ts.Close()
	mainfluxSDK := newModbusSDK(ts.URL)

	register := sdk.ModbusRegister{
		ThingID:   thingID,
		IPAddress: "192.168.1.1",
		Port:      "502",
		Type:      modbus.BoolType,
		ByteOrder: modbus.ByteOrderABCD,
		Value:     true,
	}

	cases := []struct {
		desc     string
		register sdk.ModbusRegister
		token    string
		err      error
	}{
		{
			desc:     "write Modbus register with invalid request",
			register: sdk.ModbusRegister{ThingID: thingID},
			token:    token,
			err:      createError(sdk.ErrFailedUpdate, http.StatusBadRequest),
		},
		{
			desc:     "write Modbus register with empty token",
			register: register,
			token:    emptyValue,
			err:      createError(sdk.ErrFailedUpdate, http.StatusUnauthorized),
		},
		{
			desc:     "write Modbus register with invalid token",
			register: register,
			token:    wrongValue,
			err:      createError(sdk.ErrFailedUpdate, http.StatusUnauthorized),
		},
	}

	for _, tc := range cases {
		err := mainfluxSDK.WriteModbusRegister(tc.register, tc.token)
		assert.Equal(t, tc.err, err, fmt.Sprintf("%s: expected error %s, got %s", tc.desc, tc.err, err))
	}
}
