package protoutil

import (
	"encoding/json"

	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	protomfx "github.com/MainfluxLabs/mainflux/pkg/proto"
)

var errInvalidRecords = errors.New("message does not contain exactly one record")

// ProtoConfigToDomain converts proto Config to domain Config.
func ProtoConfigToDomain(c *protomfx.Config) *domain.ProfileConfig {
	if c == nil {
		return nil
	}

	tr := domain.Transformer{}
	if c.Transformer != nil {
		tr = domain.Transformer{
			DataFilters:  c.Transformer.GetDataFilters(),
			DataField:    c.Transformer.GetDataField(),
			TimeField:    c.Transformer.GetTimeField(),
			TimeFormat:   c.Transformer.GetTimeFormat(),
			TimeLocation: c.Transformer.GetTimeLocation(),
			LatField:     c.Transformer.GetLatField(),
			LonField:     c.Transformer.GetLonField(),
			LatLonField:  c.Transformer.GetLatLonField(),
		}
	}

	return &domain.ProfileConfig{
		ContentType:    c.GetContentType(),
		Transformer:    tr,
		WriteEnabled:   c.GetWriteEnabled(),
		WebhookEnabled: c.GetWebhookEnabled(),
		RuleEnabled:    c.GetRuleEnabled(),
		KafkaEnabled:   c.GetKafkaEnabled(),
	}
}

// DomainConfigToProto converts domain Config to proto Config for use with messaging.
func DomainConfigToProto(c *domain.ProfileConfig) *protomfx.Config {
	if c == nil {
		return nil
	}

	cfg := &protomfx.Config{
		ContentType: c.ContentType,
		Transformer: &protomfx.Transformer{
			DataFilters:  c.Transformer.DataFilters,
			DataField:    c.Transformer.DataField,
			TimeField:    c.Transformer.TimeField,
			TimeFormat:   c.Transformer.TimeFormat,
			TimeLocation: c.Transformer.TimeLocation,
			LatField:     c.Transformer.LatField,
			LonField:     c.Transformer.LonField,
			LatLonField:  c.Transformer.LatLonField,
		},
		WriteEnabled:   c.WriteEnabled,
		WebhookEnabled: c.WebhookEnabled,
		RuleEnabled:    c.RuleEnabled,
		KafkaEnabled:   c.KafkaEnabled,
	}

	return cfg
}

// Map a map[string]any representing a JSON message to a *protomfx.Message.
func JSONMapMessageToProto(msg map[string]any) *protomfx.Message {
	if len(msg) == 0 {
		return nil
	}

	created, ok := msg["created"].(int64)
	if !ok {
		return nil
	}

	thingID, ok := msg["thing_id"].(string)
	if !ok {
		return nil
	}

	protocol, ok := msg["protocol"].(string)
	if !ok {
		return nil
	}

	payloadMap, ok := msg["payload"].(map[string]any)
	if !ok {
		return nil
	}

	payload, err := json.Marshal(payloadMap)
	if err != nil {
		return nil
	}

	subtopic, ok := msg["subtopic"].(string)
	if !ok {
		return nil
	}

	return &protomfx.Message{
		ThingId:  thingID,
		Subtopic: subtopic,
		Protocol: protocol,
		Created:  created,
		Records: []*protomfx.Record{
			{
				Payload:  payload,
				Time:     created,
				Location: mapLocationToProto(msg),
			},
		},
	}
}

func mapLocationToProto(msg map[string]any) *protomfx.Location {
	lat, ok := msg["lat"].(float64)
	if !ok {
		return nil
	}

	lon, ok := msg["lon"].(float64)
	if !ok {
		return nil
	}

	return &protomfx.Location{
		Lat: lat,
		Lon: lon,
	}
}

// Map a *protomfx.Message representing a JSON message to a map[string]any with a decoded payload.
func ProtoJSONMessageToMap(msg *protomfx.Message) (map[string]any, error) {
	if len(msg.GetRecords()) != 1 {
		return nil, errInvalidRecords
	}

	var payload map[string]any
	if err := json.Unmarshal(msg.GetRecords()[0].GetPayload(), &payload); err != nil {
		return nil, err
	}

	m := map[string]any{
		"thing_id": msg.ThingId,
		"subtopic": msg.Subtopic,
		"protocol": msg.Protocol,
		"created":  msg.Created,
		"payload":  payload,
	}

	if location := msg.GetRecords()[0].GetLocation(); location != nil {
		m["lat"] = location.Lat
		m["lon"] = location.Lon
	}

	return m, nil
}
