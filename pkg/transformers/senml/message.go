package senml

import protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"

// Message represents a resolved (normalized) SenML record.
type Message struct {
	Subtopic    string   `json:"subtopic,omitempty" db:"subtopic" bson:"subtopic,omitempty"`
	ThingID     string   `json:"thing_id,omitempty" db:"thing_id" bson:"thing_id"`
	Protocol    string   `json:"protocol,omitempty" db:"protocol" bson:"protocol"`
	Name        string   `json:"name,omitempty" db:"name" bson:"name,omitempty"`
	Unit        string   `json:"unit,omitempty" db:"unit" bson:"unit,omitempty"`
	Time        int64    `json:"time,omitempty" db:"time" bson:"time,omitempty"`
	UpdateTime  float64  `json:"update_time,omitempty" db:"update_time" bson:"update_time,omitempty"`
	Value       *float64 `json:"value,omitempty" db:"value" bson:"value,omitempty"`
	StringValue *string  `json:"string_value,omitempty" db:"string_value" bson:"string_value,omitempty"`
	DataValue   *string  `json:"data_value,omitempty" db:"data_value" bson:"data_value,omitempty"`
	BoolValue   *bool    `json:"bool_value,omitempty" db:"bool_value" bson:"bool_value,omitempty"`
	Sum         *float64 `json:"sum,omitempty" db:"sum" bson:"sum,omitempty"`
	Lat         *float64 `json:"lat,omitempty" db:"lat" bson:"lat,omitempty"`
	Lon         *float64 `json:"lon,omitempty" db:"lon" bson:"lon,omitempty"`
}

// Location returns the message position, or nil when it has none.
func (msg Message) Location() *protomfx.Location {
	if msg.Lat == nil || msg.Lon == nil {
		return nil
	}

	return &protomfx.Location{
		Lat: *msg.Lat,
		Lon: *msg.Lon,
	}
}
