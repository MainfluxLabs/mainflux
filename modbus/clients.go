package modbus

import (
	"context"

	"github.com/MainfluxLabs/mainflux/pkg/cron"
)

const (
	modbusProtocol = "modbus"

	ReadCoilsFunc            = "ReadCoils"            // 0x01
	ReadDiscreteInputsFunc   = "ReadDiscreteInputs"   // 0x02
	ReadHoldingRegistersFunc = "ReadHoldingRegisters" // 0x03
	ReadInputRegistersFunc   = "ReadInputRegisters"   // 0x04

	WriteCoilsFunc            = "WriteCoils"            // 0x05, 0x0F
	WriteHoldingRegistersFunc = "WriteHoldingRegisters" // 0x06, 0x10

	ByteOrderABCD = "ABCD" // Big-endian (standard network order)
	ByteOrderDCBA = "DCBA" // Little-endian (x86, ARM in little-endian mode)
	ByteOrderCDAB = "CDAB" // Middle-endian (PDP-style)
	ByteOrderBADC = "BADC" // Byte-swapped (less common, but used in some contexts)
)

type Client struct {
	ID           string
	GroupID      string
	ThingID      string
	Name         string
	IPAddress    string
	Port         string
	SlaveID      uint8
	FunctionCode string
	Scheduler    cron.Scheduler
	Metadata     map[string]any
	DataFields   []DataField
}

type DataField struct {
	Name      string  `json:"name"`
	Type      string  `json:"type"`
	Unit      string  `json:"unit"`
	Scale     float64 `json:"scale"`
	ByteOrder string  `json:"byte_order"`
	Address   uint16  `json:"address"`
	Length    uint16  `json:"length"`
	Value     any     `json:"value,omitempty"`
}

// ReadRequest describes an immediate Modbus read made on behalf of a thing, with no persisted
// client. Type, ByteOrder, Scale and Length apply to register function codes only.
// The value read is published as a message of the thing under Name, or under the address when Name is empty.
type ReadRequest struct {
	ThingID      string
	Name         string
	Unit         string
	IPAddress    string
	Port         string
	SlaveID      uint8
	FunctionCode string
	Address      uint16
	Type         string
	ByteOrder    string
	Scale        float64
	Length       uint16
}

// WriteRequest describes an immediate Modbus write made on behalf of a thing, with no persisted
// client. The write function code is derived from Type, not from any FunctionCode.
// The value read back after the write is published as a message of the thing under Name, or under the address when Name is empty.
type WriteRequest struct {
	ThingID   string
	Name      string
	Unit      string
	IPAddress string
	Port      string
	SlaveID   uint8
	Address   uint16
	Type      string
	ByteOrder string
	Scale     float64
	Value     any
}

type ClientsPage struct {
	PageMetadata
	Clients []Client
}

// ClientOrderFields maps API-facing order keys to SQL column expressions for the modbus clients table.
var ClientOrderFields = map[string]string{
	"id":   "id",
	"name": "LOWER(name)",
}

type ClientRepository interface {
	// Save persists multiple Modbus clients.
	// Clients are saved using a transaction.
	// If one client fails, then none will be saved.
	// Successful operation is indicated by non-nil error response.
	Save(ctx context.Context, dls ...Client) ([]Client, error)

	// RetrieveByThing retrieves clients related to
	// a certain thing identified by a given ID.
	RetrieveByThing(ctx context.Context, thingID string, pm PageMetadata) (ClientsPage, error)

	// RetrieveByGroup retrieves Modbus clients related to
	// a certain group identified by a given ID.
	RetrieveByGroup(ctx context.Context, groupID string, pm PageMetadata) (ClientsPage, error)

	// RetrieveByID retrieves a client having the provided ID.
	RetrieveByID(ctx context.Context, id string) (Client, error)

	// RetrieveAll retrieves all clients.
	RetrieveAll(ctx context.Context) ([]Client, error)

	// Update performs an update to the existing client.
	// A non-nil error is returned to indicate operation failure.
	Update(ctx context.Context, w Client) error

	// UpdateGroup updates the group ID of Modbus clients related to the given thing ID.
	UpdateGroup(ctx context.Context, thingID, groupID string) error

	// Remove removes Modbus clients having the provided IDs and returns the removed ones.
	Remove(ctx context.Context, ids ...string) ([]Client, error)

	// RemoveByThing removes Modbus clients related to
	// a certain thing identified by a given thing ID.
	RemoveByThing(ctx context.Context, thingID string) error

	// RemoveByGroup removes Modbus clients related to
	// a certain group identified by a given group ID.
	RemoveByGroup(ctx context.Context, groupID string) error
}
