// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	mathrand "math/rand"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	coapapi "github.com/MainfluxLabs/mainflux/coap/api"
	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
	"github.com/MainfluxLabs/mainflux/pkg/cron"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	mfxsdk "github.com/MainfluxLabs/mainflux/pkg/sdk/go"
	mqtt "github.com/eclipse/paho.mqtt.golang"
	piondtls "github.com/pion/dtls/v3"
	coapdtls "github.com/plgd-dev/go-coap/v3/dtls"
	"github.com/plgd-dev/go-coap/v3/message"
	"github.com/plgd-dev/go-coap/v3/message/codes"
	coapudp "github.com/plgd-dev/go-coap/v3/udp"
	coapclient "github.com/plgd-dev/go-coap/v3/udp/client"
	"github.com/spf13/cobra"
	"golang.org/x/time/rate"
)

var (
	errInvalidOrgs          = errors.New("orgs must be at least 1")
	errInvalidGroups        = errors.New("groups must be at least 1")
	errInvalidThings        = errors.New("things must be at least 1")
	errInvalidBackfillDays  = errors.New("backfill days must be at least 1")
	errInvalidBatch         = errors.New("batch must be at least 1")
	errInvalidRules         = errors.New("rules must be between 0 and 100")
	errInvalidRulesPerThing = fmt.Errorf("rules per thing must be between 1 and %d",
		len(benchRuleTemplates))
	errInvalidScripts    = errors.New("scripts must be between 0 and 100")
	errInvalidMQTT       = errors.New("mqtt must be between 0 and 100")
	errInvalidWS         = errors.New("ws must be between 0 and 100")
	errInvalidCoAP       = errors.New("coap must be between 0 and 100")
	errInvalidProtocols  = errors.New("mqtt, ws and coap must not exceed 100 in total")
	errMTLSRequiresHTTPS = errors.New("mtls requires an https HTTP adapter URL")

	errInvalidDownlinkTarget = errors.New("downlink target must be an absolute HTTP URL")
	errInvalidModbusTarget   = errors.New("modbus target must be in the host:port form")
	errInvalidWebhookTarget  = errors.New("webhook target must be an absolute HTTP URL")
	errInvalidFiles          = errors.New("files must not be negative")
)

var (
	benchOrgs          int
	benchGroups        int
	benchThings        int
	benchMessages      int64
	benchBackfillDays  int
	benchBatch         int
	benchRate          int
	benchMTLS          bool
	benchRules         int
	benchRulesPerThing int
	benchScripts       int
	benchMQTT          int
	benchMQTTURL       string
	benchWS            int
	benchWSURL         string
	benchCoAP          int
	benchCoAPURL       string
	benchDownlinkURL   string
	benchModbusAddr    string
	benchWebhookURL    string
	benchFilesPerThing int
)

// The modbus service connects to a target once per second and drops reads that wait longer than
// 15 seconds.
const (
	benchMaxModbusClients = 12
	benchPollMinutes      = 1
)

// benchModbusClients read and write the holding registers of the Modbus simulator.
var benchModbusClients = []mfxsdk.ModbusClient{
	{
		Name:         "Holding Registers",
		FunctionCode: "ReadHoldingRegisters",
		// The modbus service publishes every field as an object that holds its value and unit, so the
		// field names differ from the message fields, whose paths a reader query casts to numbers.
		DataFields: []mfxsdk.ModbusField{
			{Name: "oil_temperature", Type: "float32", Address: 0},
			{Name: "cabinet_humidity", Type: "uint16", Address: 2},
			{Name: "line_pressure", Type: "uint16", Address: 3},
			{Name: "tank_level", Type: "uint16", Address: 4},
			{Name: "supply_voltage", Type: "float32", ByteOrder: "CDAB", Address: 5},
			{Name: "motor_current", Type: "float32", ByteOrder: "DCBA", Address: 7},
			{Name: "ups_charge", Type: "uint16", Address: 9},
			{Name: "drive_torque", Type: "int16", Address: 10},
			{Name: "meter_energy", Type: "uint32", Unit: "Wh", ByteOrder: "BADC", Address: 11},
			{Name: "offset", Type: "int32", Address: 13},
			{Name: "enabled", Type: "bool", Address: 15},
			{Name: "serial", Type: "string", Address: 16, Length: 4},
		},
	},
	{
		Name:         "Write Holding Registers",
		FunctionCode: "WriteHoldingRegisters",
		DataFields: []mfxsdk.ModbusField{
			{Name: "setpoint", Type: "float32", Address: 30, Value: 22.5},
			{Name: "mode", Type: "uint16", Address: 32, Value: 2},
			{Name: "limit", Type: "int32", Address: 33, Value: -500},
		},
	},
}

// benchIntegrationCounts holds the number of downlinks, Modbus clients and webhooks created.
type benchIntegrationCounts struct {
	downlinks int
	modbus    int
	webhooks  int
}

const (
	benchTimeout    = 30 * time.Second
	benchMQTTQoS    = 1
	benchMQTTPort   = "1883"
	benchMQTTSPort  = "8883"
	benchWSPath     = "/mqtt"
	benchCoAPPort   = "5683"
	benchCoAPSPort  = "5684"
	benchCoAPScheme = "coaps"
)

// ECDSA P-256 keys are issued because the certs service generates them faster than RSA keys.
const (
	benchCertKeyType = "ecdsa"
	benchCertKeyBits = 256
	benchCertTTL     = "8760h"
)

// benchVariant pairs a JSON timestamp field with the transformer time format
// that parses it, so every supported format is exercised.
type benchVariant struct {
	label      string
	timeField  string
	timeFormat string
	// encode returns the timestamp in the variant's time format, as a number or a string.
	encode func(time.Time) any
}

var benchVariants = []benchVariant{
	{
		label:      "Unix Seconds",
		timeField:  "time",
		timeFormat: "unix",
		encode:     func(t time.Time) any { return t.Unix() },
	},
	{
		label:      "Unix Milliseconds",
		timeField:  "ts",
		timeFormat: "unix_ms",
		encode:     func(t time.Time) any { return t.UnixMilli() },
	},
	{
		label:      "Unix Microseconds",
		timeField:  "timestamp",
		timeFormat: "unix_us",
		encode:     func(t time.Time) any { return t.UnixMicro() },
	},
	{
		label:      "RFC 3339",
		timeField:  "reading_time",
		timeFormat: "rfc3339",
		encode:     func(t time.Time) any { return t.UTC().Format(time.RFC3339) },
	},
	{
		label:      "ISO 8601",
		timeField:  "t",
		timeFormat: "iso8601",
		encode:     func(t time.Time) any { return t.UTC().Format("2006-01-02T15:04:05") },
	},
}

// The script condition holds for about a sixth of the messages.
const (
	benchRuleScript     = "return mfx.message.payload.co2 > 1400"
	benchRuleScriptName = "High CO2"
	benchMaxAlarmLevel  = 5
)

// benchPlace holds the position of a landmark at which a device stands.
type benchPlace struct {
	lat float64
	lon float64
}

// benchLandmarks hold landmarks of the centre of Belgrade, ordered along the driving loop.
var benchLandmarks = []benchPlace{
	{lat: 44.8232, lon: 20.4505}, // Kalemegdan Fortress
	{lat: 44.8194, lon: 20.4580}, // Students Square
	{lat: 44.8163, lon: 20.4602}, // Republic Square
	{lat: 44.8178, lon: 20.4650}, // Skadarlija
	{lat: 44.8117, lon: 20.4655}, // National Assembly
	{lat: 44.8091, lon: 20.4710}, // Church of Saint Mark
	{lat: 44.8086, lon: 20.4736}, // Tašmajdan Park
	{lat: 44.8037, lon: 20.4715}, // Nikola Tesla Museum
	{lat: 44.7981, lon: 20.4689}, // Church of Saint Sava
	{lat: 44.8023, lon: 20.4664}, // Slavija Square
	{lat: 44.8085, lon: 20.4567}, // Old Railway Station
	{lat: 44.8077, lon: 20.4486}, // Belgrade Waterfront
	{lat: 44.8140, lon: 20.4560}, // Zeleni Venac
}

const (
	benchMetersPerDegree = 111320.0
	// benchGPSNoise is the maximum position error in meters of one GPS reading.
	benchGPSNoise = 4.0
	// benchSpacing is the distance in meters between devices that share a landmark.
	benchSpacing = 120.0
	// benchGoldenAngle is the golden angle in radians.
	benchGoldenAngle = 2.399963
	// benchMobileEvery is the interval of the device indexes at which a device is mobile.
	benchMobileEvery = 5
	// benchPathStep is the distance in meters between the reported positions of a mobile device.
	benchPathStep = 70.0
)

// benchRuleTemplate holds the conditions of a threshold rule and the operator that joins them.
type benchRuleTemplate struct {
	name       string
	operator   string
	conditions []domain.Condition
}

// benchRuleTemplates hold threshold rules on the fields of every message, with a single condition
// and with conditions joined by AND and by OR. Each rule holds for at most a quarter of the
// messages.
var benchRuleTemplates = []benchRuleTemplate{
	{
		name:       "High Temperature",
		conditions: []domain.Condition{benchThreshold("temperature", ">", 30)},
	},
	{
		name:     "Low Battery and Weak Signal",
		operator: "AND",
		conditions: []domain.Condition{
			benchThreshold("battery", "<", 10),
			benchThreshold("rssi", "<", -90),
		},
	},
	{
		name:     "Overheating or Critical Battery",
		operator: "OR",
		conditions: []domain.Condition{
			benchThreshold("temperature", ">", 33),
			benchThreshold("battery", "<", 5),
		},
	},
}

// benchThingTypes hold the types that consecutive things take in turn.
var benchThingTypes = []string{"sensor", "gateway", "device", "controller", "actuator"}

// benchPurpose holds the message fields of the things of one profile purpose.
type benchPurpose struct {
	name string
	// fields returns the purpose's measurements of one message.
	fields func(rng *mathrand.Rand) map[string]any
	// scripted reports whether the messages carry the field of the script rule condition.
	scripted bool
}

// benchPurposes hold the purposes of the profiles that every group holds, so that every group
// holds the city and industrial measurements of the dashboard templates of both use cases.
var benchPurposes = []benchPurpose{
	{
		name: "Environment Monitoring",
		fields: func(rng *mathrand.Rand) map[string]any {
			return map[string]any{
				"temperature": benchRound(15+rng.Float64()*20, 2),
				"humidity":    30 + rng.Intn(60),
				"pressure":    980 + rng.Intn(60),
				"co2":         400 + rng.Intn(1200),
				"noise_db":    benchRound(35+rng.Float64()*50, 1),
				"pm2_5":       benchRound(2+rng.Float64()*58, 1),
			}
		},
		scripted: true,
	},
	{
		name: "Energy Metering",
		fields: func(rng *mathrand.Rand) map[string]any {
			// energy_wh holds the energy of one interval, so that it adds up across messages.
			return map[string]any{
				"temperature": benchRound(15+rng.Float64()*20, 2),
				"voltage":     benchRound(3+rng.Float64(), 3),
				"current":     benchRound(rng.Float64()*2, 3),
				"power":       benchRound(50+rng.Float64()*450, 1),
				"energy_wh":   benchRound(rng.Float64()*50, 2),
				"vibration":   benchRound(0.1+rng.Float64()*7.9, 2),
				"uptime":      rng.Intn(2592000),
				"relay_on":    rng.Intn(2) == 1,
			}
		},
	},
	{
		name: "Smart City",
		fields: func(rng *mathrand.Rand) map[string]any {
			return map[string]any{
				"temperature":   benchRound(15+rng.Float64()*20, 2),
				"fill_level":    rng.Intn(101),
				"vehicle_count": rng.Intn(41),
				"occupied":      rng.Intn(2) == 1,
			}
		},
	},
}

// benchThreshold returns a threshold condition that compares the field against the threshold.
func benchThreshold(field, comparator string, threshold float64) domain.Condition {
	return domain.Condition{
		Type:       "threshold",
		Field:      field,
		Comparator: comparator,
		Threshold:  &threshold,
	}
}

// benchRuleCounts holds the number of provisioned rules per condition type.
type benchRuleCounts struct {
	threshold int
	script    int
}

// benchSubtopic is the subtopic that a third of the things publish to and that another third
// extends with the thing number, while the remaining things publish without a subtopic.
const benchSubtopic = "telemetry"

// benchPublisher holds the credentials, protocol and message format for one device.
type benchPublisher struct {
	thingID string
	groupID string
	// external reports whether keyValue is an external key instead of the internal key.
	external bool
	keyValue string
	// thingKey is the internal key, which the file store requires and from which the DTLS
	// pre-shared key is derived.
	thingKey string
	purpose  int
	variant  int
	// dataField is the dot-separated path of the object that holds each message.
	dataField string
	subtopic  string
	// cert authenticates the device over mutual TLS instead of the Authorization header.
	cert *tls.Certificate
	// brokerCert passes the client certificate verification of a proxy in front of the MQTT
	// adapter, while the MQTT credentials still authenticate the device.
	brokerCert   *tls.Certificate
	protocol     benchProto
	integrations benchIntegrations
}

// NewBenchmarkCmd returns the benchmark command.
func NewBenchmarkCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "benchmark <username> <password>",
		Short: "Provision entities and run an HTTP, MQTT, WebSocket and CoAP JSON message load benchmark",
		Long: `Provisions orgs, groups, profiles with transformers, things, rules, integrations and
files, then publishes backfilled JSON messages over HTTP, MQTT, MQTT over WebSocket and CoAP
until the configured number of messages is sent.`,
		Run: func(cmd *cobra.Command, args []string) {
			if len(args) != 2 {
				logUsage(cmd.Use)
				return
			}
			if err := validateBenchFlags(); err != nil {
				logError(err)
				return
			}

			user := mfxsdk.User{
				Email:    args[0],
				Password: args[1],
			}
			token, err := sdk.CreateToken(user)
			if err != nil {
				logError(err)
				return
			}

			publishers, err := benchProvision(token)
			if err != nil {
				logError(err)
				return
			}
			rules, err := benchCreateRules(publishers, token)
			if err != nil {
				logError(err)
				return
			}
			integrations, err := benchCreateIntegrations(publishers, token)
			if err != nil {
				logError(err)
				return
			}
			groups := benchOrgs * benchGroups
			fmt.Printf("provisioned %d things across %d orgs, %d groups and %d profiles with %d rules\n",
				len(publishers), benchOrgs, groups, groups*len(benchPurposes), rules.threshold+rules.script)
			fmt.Printf("attached %d downlinks, %d Modbus clients and %d webhooks\n",
				integrations.downlinks, integrations.modbus, integrations.webhooks)
			files, err := benchUploadFiles(publishers)
			if err != nil {
				logError(err)
				return
			}
			fmt.Printf("uploaded %d files\n", files)

			benchRun(publishers, rules)
		},
	}

	flags := cmd.Flags()
	flags.IntVar(&benchOrgs, "orgs", 3, "Number of orgs to create")
	flags.IntVar(&benchGroups, "groups", 5, "Number of groups per org")
	flags.IntVar(&benchThings, "things", 100, "Number of things to create")
	flags.Int64Var(&benchMessages, "messages", 10000, "Number of messages to send")
	flags.IntVar(&benchBackfillDays, "backfill-days", 30,
		"Spread message timestamps over the last N days")
	flags.IntVar(&benchBatch, "batch", 100, "Maximum number of messages per request")
	flags.IntVar(&benchRate, "rate", 0,
		"Approximate maximum messages per second (0 disables the limit)")
	flags.BoolVar(&benchMTLS, "mtls", false,
		"Authenticate a random half of the things with client certificates over mutual TLS")
	flags.IntVar(&benchRules, "rules", 70,
		"Percentage of things that are assigned rules with an alarm action")
	flags.IntVar(&benchRulesPerThing, "rules-per-thing", 1,
		"Number of rules with distinct conditions that each selected thing is assigned")
	flags.IntVar(&benchScripts, "scripts", 10,
		"Percentage of rules whose condition is a Lua script")
	flags.IntVar(&benchMQTT, "mqtt", 25,
		"Percentage of things that publish over MQTT instead of HTTP")
	flags.StringVar(&benchMQTTURL, "mqtt-url", "",
		"MQTT broker URL (derived from the HTTP adapter URL when empty)")
	flags.IntVar(&benchWS, "ws", 25,
		"Percentage of things that publish over MQTT over WebSocket instead of HTTP")
	flags.StringVar(&benchWSURL, "ws-url", "",
		"MQTT over WebSocket URL (derived from the HTTP adapter URL when empty)")
	flags.IntVar(&benchCoAP, "coap", 25,
		"Percentage of things that publish over CoAP instead of HTTP")
	flags.StringVar(&benchCoAPURL, "coap-url", "",
		"CoAP adapter URL (derived from the HTTP adapter URL when empty)")
	flags.StringVar(&benchDownlinkURL, "downlink-target", "",
		"URL that the downlinks service polls for each thing (disabled when empty)")
	flags.StringVar(&benchModbusAddr, "modbus-target", "",
		"Modbus TCP host:port or host:first-last port range that the modbus service polls "+
			"(disabled when empty)")
	flags.StringVar(&benchWebhookURL, "webhook-target", "",
		"URL that receives the messages of each thing (disabled when empty)")
	flags.IntVar(&benchFilesPerThing, "files", 5,
		"Number of small files of random formats that each thing uploads to the file store")

	return cmd
}

// validateBenchFlags rejects flag values that leave no entity to provision, no time window to
// backfill, or no TLS connection to carry client certificates.
func validateBenchFlags() error {
	switch {
	case benchOrgs < 1:
		return errInvalidOrgs
	case benchGroups < 1:
		return errInvalidGroups
	case benchThings < 1:
		return errInvalidThings
	case benchBackfillDays < 1:
		return errInvalidBackfillDays
	case benchBatch < 1:
		return errInvalidBatch
	case benchMTLS && !strings.HasPrefix(HTTPAdapterURL, "https://"):
		return errMTLSRequiresHTTPS
	case benchRules < 0 || benchRules > 100:
		return errInvalidRules
	case benchRulesPerThing < 1 || benchRulesPerThing > len(benchRuleTemplates):
		return errInvalidRulesPerThing
	case benchScripts < 0 || benchScripts > 100:
		return errInvalidScripts
	case benchMQTT < 0 || benchMQTT > 100:
		return errInvalidMQTT
	case benchWS < 0 || benchWS > 100:
		return errInvalidWS
	case benchCoAP < 0 || benchCoAP > 100:
		return errInvalidCoAP
	case benchMQTT+benchWS+benchCoAP > 100:
		return errInvalidProtocols
	case benchDownlinkURL != "" && !benchIsHTTPURL(benchDownlinkURL):
		return errInvalidDownlinkTarget
	case benchModbusAddr != "" && len(benchModbusPorts()) == 0:
		return errInvalidModbusTarget
	case benchWebhookURL != "" && !benchIsHTTPURL(benchWebhookURL):
		return errInvalidWebhookTarget
	case benchFilesPerThing < 0:
		return errInvalidFiles
	default:
		return nil
	}
}

// benchProvision creates the orgs, groups, profiles and things and returns one publisher per thing.
func benchProvision(token string) ([]benchPublisher, error) {
	// A slot is one profile of a group, and every group holds one profile per purpose.
	type slot struct {
		groupID   string
		profileID string
		purpose   int
		variant   int
		dataField string
	}
	var slots []slot

	// The run time in the org names tells the orgs of consecutive runs apart.
	runTime := time.Now().Format("02 Jan 15:04")
	for o := 0; o < benchOrgs; o++ {
		name := fmt.Sprintf("Org %d · %s", o+1, runTime)
		orgID, err := sdk.CreateOrg(mfxsdk.Org{Name: name}, token)
		if err != nil {
			return nil, fmt.Errorf("create org: %w", err)
		}

		for g := 0; g < benchGroups; g++ {
			group := mfxsdk.Group{Name: fmt.Sprintf("Group %d", o*benchGroups+g+1)}
			groupID, err := sdk.CreateGroup(group, orgID, token)
			if err != nil {
				return nil, fmt.Errorf("create group: %w", err)
			}

			for purpose := range benchPurposes {
				// Consecutive profiles take consecutive transformer formats and data fields.
				variant := len(slots) % len(benchVariants)
				dataField := benchDataFields[len(slots)%len(benchDataFields)]
				profileID, err := sdk.CreateProfile(mfxsdk.Profile{
					Name:   benchPurposes[purpose].name,
					Config: benchProfileConfig(variant, dataField),
				}, groupID, token)
				if err != nil {
					return nil, fmt.Errorf("create profile: %w", err)
				}

				slots = append(slots, slot{
					groupID:   groupID,
					profileID: profileID,
					purpose:   purpose,
					variant:   variant,
					dataField: dataField,
				})
			}
		}
	}

	// Each thing is planned before its creation because its name describes the plan, and the things
	// are assigned to the profiles in turn.
	publishers := make([]benchPublisher, benchThings)
	slotThings := make([][]int, len(slots))
	for i := range publishers {
		slotIndex := i % len(slots)
		slotThings[slotIndex] = append(slotThings[slotIndex], i)
		s := slots[slotIndex]
		publishers[i] = benchPublisher{
			groupID:   s.groupID,
			purpose:   s.purpose,
			variant:   s.variant,
			dataField: s.dataField,
			// Odd indexes use an external key so that half of the things, rounded down, use one.
			external:     i%2 == 1,
			integrations: benchIntegrationsOf(i),
		}
		switch i % 3 {
		case 1:
			publishers[i].subtopic = benchSubtopic
		case 2:
			publishers[i].subtopic = benchSubtopic + "/" + strconv.Itoa(i+1)
		}
	}
	mtls := make([]bool, benchThings)
	if benchMTLS {
		for _, i := range mathrand.Perm(benchThings)[:benchThings/2] {
			mtls[i] = true
		}
	}
	benchAssignProtocols(publishers, mtls)
	if benchMTLS {
		for i := range publishers {
			// A proxy that verifies client certificates requires the MQTT password to equal the
			// certificate common name, which holds the internal key.
			if publishers[i].protocol == benchProtoMQTT {
				publishers[i].external = false
			}
		}
	}

	for s, sl := range slots {
		indexes := slotThings[s]
		var things []mfxsdk.Thing
		for _, i := range indexes {
			p := publishers[i]
			t := mfxsdk.Thing{
				Name: benchThingName(i, p, mtls[i]),
				Type: benchThingTypes[i%len(benchThingTypes)],
			}
			if p.external {
				t.ExternalKey = rand.Text()
			}
			things = append(things, t)
		}
		if len(things) == 0 {
			continue
		}

		created, err := sdk.CreateThings(things, sl.profileID, token)
		if err != nil {
			return nil, fmt.Errorf("create things: %w", err)
		}

		for n, i := range indexes {
			p := &publishers[i]
			p.thingID = created[n].ID
			p.thingKey = created[n].Key
			p.keyValue = created[n].Key
			if p.external {
				p.keyValue = things[n].ExternalKey
			}
		}
	}

	// Only the things that present a certificate obtain one.
	for i := range publishers {
		p := &publishers[i]
		hasBrokerCert := benchHasBrokerCert(*p, mtls[i])
		if !mtls[i] && !hasBrokerCert {
			continue
		}

		cert, err := benchIssueCert(p.thingID, token)
		if err != nil {
			return nil, err
		}
		if mtls[i] {
			p.cert = &cert
			continue
		}
		p.brokerCert = &cert
	}

	return publishers, nil
}

// benchHasBrokerCert reports whether the thing presents a certificate to the proxy in front of the
// MQTT adapter while authenticating with its key.
func benchHasBrokerCert(p benchPublisher, mtls bool) bool {
	isMQTT := p.protocol == benchProtoMQTT || p.protocol == benchProtoWS
	return benchMTLS && !mtls && isMQTT
}

// benchAssignProtocols assigns the protocol shares of the things that do not use mutual TLS to
// random ones of these things.
func benchAssignProtocols(publishers []benchPublisher, mtls []bool) {
	var candidates []int
	for _, i := range mathrand.Perm(len(publishers)) {
		if !mtls[i] {
			candidates = append(candidates, i)
		}
	}

	shares := [benchProtoCount]int{
		benchProtoMQTT: benchMQTT,
		benchProtoWS:   benchWS,
		benchProtoCoAP: benchCoAP,
	}
	eligible := len(candidates)
	for proto := benchProtoMQTT; proto < benchProtoCount; proto++ {
		n := eligible * shares[proto] / 100
		for _, i := range candidates[:n] {
			publishers[i].protocol = proto
		}
		candidates = candidates[n:]
	}
}

// benchIntegrations holds the integrations that are attached to one thing.
type benchIntegrations struct {
	downlink bool
	modbus   bool
	webhook  bool
}

// benchIntegrationsOf returns the integrations of the thing at index i.
func benchIntegrationsOf(i int) benchIntegrations {
	return benchIntegrations{
		downlink: benchDownlinkURL != "",
		modbus:   i < len(benchModbusPorts())*(benchMaxModbusClients/len(benchModbusClients)),
		webhook:  benchWebhookURL != "",
	}
}

// benchModbusPorts returns the ports of the Modbus target.
func benchModbusPorts() []string {
	_, ports := benchModbusTargets()
	return ports
}

// benchModbusTargets returns the host and the ports of the Modbus target, which holds either one
// port or an inclusive port range.
func benchModbusTargets() (string, []string) {
	host, port, err := net.SplitHostPort(benchModbusAddr)
	if err != nil || host == "" {
		return "", nil
	}

	first, last, isRange := strings.Cut(port, "-")
	from, err := strconv.Atoi(first)
	if err != nil {
		return "", nil
	}
	to := from
	if isRange {
		if to, err = strconv.Atoi(last); err != nil || to < from {
			return "", nil
		}
	}

	var ports []string
	for p := from; p <= to; p++ {
		ports = append(ports, strconv.Itoa(p))
	}
	return host, ports
}

// benchThingName describes the kind, the number, the protocol, the key type and the certificate
// use of the thing at index i, with the number padded so that names sort in creation order. A
// tracker drives the loop and a sensor stands at a landmark.
func benchThingName(i int, p benchPublisher, mtls bool) string {
	kind := "sensor"
	if benchMobile(i) {
		kind = "tracker"
	}

	auth := "internal"
	if p.external {
		auth = "external"
	}
	switch {
	case mtls:
		auth = "mtls"
	case benchHasBrokerCert(p, mtls):
		auth += "-cert"
	}

	number := fmt.Sprintf("%0*d", len(strconv.Itoa(benchThings)), i+1)
	return strings.Join([]string{kind, number, benchProtoSlugs[p.protocol], auth}, "-")
}

// benchCreateIntegrations creates the downlinks, Modbus clients and webhooks of the publishers.
func benchCreateIntegrations(publishers []benchPublisher,
	token string) (benchIntegrationCounts, error) {
	var counts benchIntegrationCounts
	scheduler := cron.Scheduler{
		Frequency: cron.MinutelyFreq,
		Minute:    benchPollMinutes,
	}
	modbusHost, modbusPorts := benchModbusTargets()

	for i, p := range publishers {
		if p.integrations.downlink {
			// The downlinks service limits the request rate per URL.
			if _, err := sdk.CreateDownlinks([]mfxsdk.Downlink{{
				Name:      "Simulator Poll",
				Url:       strings.TrimSuffix(benchDownlinkURL, "/") + "/" + p.thingID,
				Method:    http.MethodGet,
				Scheduler: scheduler,
			}}, p.thingID, token); err != nil {
				return counts, fmt.Errorf("create downlink: %w", err)
			}
			counts.downlinks++
		}

		if p.integrations.modbus {
			clients := slices.Clone(benchModbusClients)
			for c := range clients {
				clients[c].IPAddress = modbusHost
				// The modbus service limits the request rate per port, so things share ports evenly.
				clients[c].Port = modbusPorts[i%len(modbusPorts)]
				clients[c].Scheduler = scheduler
			}
			if _, err := sdk.CreateModbusClients(clients, p.thingID, token); err != nil {
				return counts, fmt.Errorf("create modbus clients: %w", err)
			}
			counts.modbus += len(clients)
		}

		if p.integrations.webhook {
			if _, err := sdk.CreateWebhooks([]mfxsdk.Webhook{{
				Name: "Simulator Webhook",
				Url:  benchWebhookURL,
			}}, p.thingID, token); err != nil {
				return counts, fmt.Errorf("create webhook: %w", err)
			}
			counts.webhooks++
		}
	}

	return counts, nil
}

// benchIsHTTPURL reports whether s is an absolute http or https URL with a host.
func benchIsHTTPURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// benchCreateRules assigns alarm rules with distinct conditions on the fields of their purpose to a
// random selection of things.
func benchCreateRules(publishers []benchPublisher, token string) (benchRuleCounts, error) {
	selected := mathrand.Perm(len(publishers))[:len(publishers)*benchRules/100]
	total := len(selected) * benchRulesPerThing

	// Rules are created per group because a rule references only things of its own group.
	var order []string
	byGroup := map[string][]int{}
	scriptableByGroup := map[string]int{}
	scriptable := 0
	for _, i := range selected {
		g := publishers[i].groupID
		if _, ok := byGroup[g]; !ok {
			order = append(order, g)
		}
		byGroup[g] = append(byGroup[g], i)
		if benchPurposes[publishers[i].purpose].scripted {
			scriptableByGroup[g]++
			scriptable++
		}
	}
	// A thing holds at most one script rule because all script rules share one condition.
	scripted := min(total*benchScripts/100, scriptable)

	n, s := 0, 0
	for _, groupID := range order {
		var scriptID string
		needsScript := s < scripted && scriptableByGroup[groupID] > 0
		if needsScript {
			scripts, err := sdk.CreateScripts([]mfxsdk.Script{{
				Name:   benchRuleScriptName,
				Script: benchRuleScript,
			}}, groupID, token)
			if err != nil {
				return benchRuleCounts{}, fmt.Errorf("create script: %w", err)
			}
			scriptID = scripts[0].ID
		}

		var rules []mfxsdk.Rule
		for _, i := range byGroup[groupID] {
			purpose := benchPurposes[publishers[i].purpose]
			templates := mathrand.Perm(len(benchRuleTemplates))[:benchRulesPerThing]
			for k, t := range templates {
				rule := benchRuleTemplates[t].rule(publishers[i].thingID)
				isScript := k == 0 && purpose.scripted && s < scripted
				if isScript {
					rule.Name = benchRuleScriptName
					rule.Conditions = []domain.Condition{{Type: "script", ScriptID: scriptID}}
					rule.Operator = ""
					s++
				}
				rule.Actions[0].Level = int32(1 + n%benchMaxAlarmLevel)
				rules = append(rules, rule)
				n++
			}
		}

		if _, err := sdk.CreateRules(rules, groupID, token); err != nil {
			return benchRuleCounts{}, fmt.Errorf("create rules: %w", err)
		}
	}

	return benchRuleCounts{threshold: total - scripted, script: scripted}, nil
}

// rule returns the alarm rule of the template for the messages of the thing.
func (t benchRuleTemplate) rule(thingID string) mfxsdk.Rule {
	return mfxsdk.Rule{
		Name: t.name,
		Input: mfxsdk.RuleInput{
			Type:     "message",
			ThingIDs: []string{thingID},
		},
		Conditions: t.conditions,
		Operator:   t.operator,
		Actions:    []mfxsdk.RuleAction{{Type: "alarm"}},
	}
}

// benchIssueCert issues a client certificate for the thing through the certs service.
func benchIssueCert(thingID, token string) (tls.Certificate, error) {
	c, err := sdk.IssueCert(thingID, benchCertKeyBits, benchCertKeyType, benchCertTTL, token)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("issue certificate: %w", err)
	}

	cert, err := tls.X509KeyPair([]byte(c.Certificate), []byte(c.PrivateKey))
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("parse certificate: %w", err)
	}

	return cert, nil
}

// benchDataFields hold the transformer data fields of consecutive profiles, where the empty data
// field takes each message from the payload root.
var benchDataFields = []string{"", "data", "", "uplink.decoded"}

// benchProfileConfig builds a JSON profile config whose transformer takes each message from the
// data field and parses the variant's timestamp field.
func benchProfileConfig(variant int, dataField string) map[string]any {
	v := benchVariants[variant]
	return map[string]any{
		"content_type":    "application/json",
		"write_enabled":   true,
		"rule_enabled":    benchRules > 0,
		"webhook_enabled": benchWebhookURL != "",
		"transformer": map[string]any{
			"data_field":    dataField,
			"time_field":    v.timeField,
			"time_format":   v.timeFormat,
			"time_location": "UTC",
		},
	}
}

// benchRun floods the protocol adapters with backfilled JSON messages until the
// configured number of messages is sent.
func benchRun(publishers []benchPublisher, rules benchRuleCounts) {
	backfill := benchBackfill()

	var protoStats [benchProtoCount]benchStats
	var total benchStats
	for _, p := range publishers {
		protoStats[p.protocol].devices++
	}
	total.devices = len(publishers)
	failures := benchFailures{counts: map[string]int64{}}

	start := time.Now()

	// limiter throttles the total message rate so the writer and NATS are not overrun.
	var limiter *rate.Limiter
	if benchRate > 0 {
		limiter = rate.NewLimiter(rate.Limit(benchRate), benchBatch)
	}

	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				sent := total.sent.Load()
				elapsed := time.Since(start).Seconds()
				fmt.Printf("requests=%d sent=%d failed=%d data=%.2fMB rate=%.0f msg/s\n",
					total.requests.Load(), sent, total.failed.Load(),
					float64(total.bytes.Load())/1e6, float64(sent)/elapsed)
			}
		}
	}()

	// Each device publishes from its own goroutine, so concurrency follows the device count.
	var wg sync.WaitGroup
	for i, p := range publishers {
		wg.Add(1)
		go func(seed int64) {
			defer wg.Done()
			rng := mathrand.New(mathrand.NewSource(seed))
			send, closeSender := benchSender(p)
			defer closeSender()
			pst := &protoStats[p.protocol]
			// Every device sends an equal share of the messages at a fixed interval over the
			// whole backfill, so that all device histories cover the same time span.
			quota := benchMessages / int64(len(publishers))
			if int64(i) < benchMessages%int64(len(publishers)) {
				quota++
			}
			if quota == 0 {
				return
			}
			interval := backfill / time.Duration(quota)
			var sent int64
			stamp := func() time.Time {
				sent++
				return start.Add(-backfill + time.Duration(sent)*interval)
			}
			for sent < quota {
				// Requests carry a random number of messages so that both single object
				// and JSON array payloads are exercised.
				size := int64(1 + rng.Intn(benchBatch))
				n := min(size, quota-sent)

				if limiter != nil {
					// WaitN fails only when n exceeds the burst, which equals benchBatch.
					if err := limiter.WaitN(context.Background(), int(n)); err != nil {
						return
					}
				}
				body := benchBatchBody(p, i, int(n), stamp, rng)

				bytes := int64(len(body))
				cause := send(body)
				pst.record(n, bytes, cause)
				total.record(n, bytes, cause)
				if cause != "" {
					failures.add(cause)
				}
			}
		}(time.Now().UnixNano() + int64(i))
	}

	wg.Wait()
	close(done)

	benchReport(&protoStats, &total, &failures, rules, time.Since(start))
}

// benchReport prints the provisioning summary, the counters per protocol, and the failed requests
// per cause.
func benchReport(protoStats *[benchProtoCount]benchStats, total *benchStats,
	failures *benchFailures, rules benchRuleCounts, elapsed time.Duration) {
	line := strings.Repeat("─", 62)
	rule := "  " + strings.Repeat("─", 60)
	header := "  %-14s %8s %10s %12s %12s\n"
	row := "  %-14s %8d %10d %12d %12d\n"

	fmt.Printf("\n%s\n", line)
	fmt.Println("  Mainflux Benchmark — Results")
	fmt.Println(line)
	groups := benchOrgs * benchGroups
	fmt.Printf("  orgs / groups / profiles    %d / %d / %d\n",
		benchOrgs, groups, groups*len(benchPurposes))
	fmt.Printf("  devices                     %d\n", total.devices)
	fmt.Printf("  transformer formats         %d\n", len(benchVariants))
	fmt.Printf("  rules threshold / script    %d / %d\n", rules.threshold, rules.script)
	fmt.Printf("  backfill window             %d days\n", benchBackfillDays)
	fmt.Printf("  max batch                   %d messages per request\n", benchBatch)
	fmt.Println(rule)

	fmt.Printf(header, "protocol", "devices", "requests", "msgs sent", "msgs failed")
	for pr := range protoStats {
		s := &protoStats[pr]
		if s.devices == 0 {
			continue
		}
		fmt.Printf(row, benchProtoNames[pr], s.devices, s.requests.Load(), s.sent.Load(),
			s.failed.Load())
	}
	fmt.Printf(row, "total", total.devices, total.requests.Load(), total.sent.Load(),
		total.failed.Load())
	fmt.Println(rule)

	if len(failures.counts) == 0 {
		fmt.Println("  failed requests             none")
	} else {
		fmt.Println("  failed requests by cause")
		for _, cause := range slices.Sorted(maps.Keys(failures.counts)) {
			fmt.Printf("    %-26s%d\n", cause, failures.counts[cause])
		}
	}
	fmt.Println(rule)

	secs := elapsed.Seconds()
	fmt.Printf("  data sent                   %.2f MB\n", float64(total.bytes.Load())/1e6)
	fmt.Printf("  duration                    %s\n", elapsed.Round(time.Millisecond))
	fmt.Printf("  throughput                  %.0f msg/s, %.0f req/s\n",
		float64(total.sent.Load())/secs, float64(total.requests.Load())/secs)
	fmt.Println(line)
}

// benchProto identifies the protocol over which a device publishes its messages.
type benchProto int

const (
	benchProtoHTTP benchProto = iota
	benchProtoMQTT
	benchProtoWS
	benchProtoCoAP
	benchProtoCount
)

var benchProtoNames = [benchProtoCount]string{"HTTP", "MQTT", "MQTT over WS", "CoAP"}

// benchProtoSlugs hold the protocol names used in thing names.
var benchProtoSlugs = [benchProtoCount]string{"http", "mqtt", "ws", "coap"}

// benchStats holds the live counters of a set of devices.
type benchStats struct {
	devices  int
	requests atomic.Int64
	sent     atomic.Int64
	failed   atomic.Int64
	bytes    atomic.Int64
}

// record counts one request of n messages, which failed when cause is not empty.
func (s *benchStats) record(n, bytes int64, cause string) {
	s.requests.Add(1)
	if cause != "" {
		s.failed.Add(n)
		return
	}
	s.sent.Add(n)
	s.bytes.Add(bytes)
}

// benchFailures counts failed requests per cause.
type benchFailures struct {
	mu     sync.Mutex
	counts map[string]int64
}

func (bf *benchFailures) add(cause string) {
	bf.mu.Lock()
	defer bf.mu.Unlock()
	bf.counts[cause]++
}

// benchClient returns an HTTP client that presents the publisher's client certificate, if any.
func benchClient(p benchPublisher) *http.Client {
	// The SDK applies the same certificate verification mode.
	tlsConf := &tls.Config{
		InsecureSkipVerify: !TLSVerification,
	}
	if p.cert != nil {
		tlsConf.Certificates = []tls.Certificate{*p.cert}
	}

	return &http.Client{
		Timeout: benchTimeout,
		Transport: &http.Transport{
			MaxIdleConnsPerHost: 1,
			IdleConnTimeout:     60 * time.Second,
			TLSClientConfig:     tlsConf,
		},
	}
}

// benchSender returns a function that publishes one request body over the publisher's protocol
// and returns its failure cause, and a function that releases the connection.
func benchSender(p benchPublisher) (func(body string) string, func()) {
	switch p.protocol {
	case benchProtoMQTT:
		brokerURL := benchPortURL(benchMQTTURL, "tcp", benchMQTTPort, "ssl", benchMQTTSPort)
		return benchMQTTSender(p, brokerURL)
	case benchProtoWS:
		return benchMQTTSender(p, benchWebSocketURL())
	case benchProtoCoAP:
		return benchCoAPSender(p)
	default:
		client := benchClient(p)
		send := func(body string) string { return benchPublish(client, p, body) }
		return send, client.CloseIdleConnections
	}
}

// benchMQTTSender publishes each request body as one message to the thing's messages topic
// through the MQTT broker at brokerURL.
func benchMQTTSender(p benchPublisher, brokerURL string) (func(body string) string, func()) {
	tlsConf := &tls.Config{InsecureSkipVerify: !TLSVerification}
	if p.brokerCert != nil {
		tlsConf.Certificates = []tls.Certificate{*p.brokerCert}
	}
	opts := mqtt.NewClientOptions().
		AddBroker(brokerURL).
		SetClientID("bench-" + p.thingID).
		SetUsername(p.keyTypeName()).
		SetPassword(p.keyValue).
		SetCleanSession(true).
		SetAutoReconnect(false).
		SetConnectTimeout(benchTimeout).
		SetTLSConfig(tlsConf)
	// A proxy that verifies client certificates admits a WebSocket upgrade without one only when
	// it carries the thing key.
	if p.protocol == benchProtoWS && p.brokerCert == nil {
		opts.SetHTTPHeaders(http.Header{"Authorization": {benchAuthorization(p)}})
	}
	client := mqtt.NewClient(opts)

	send := func(body string) string {
		if !client.IsConnectionOpen() {
			t := client.Connect()
			if !t.WaitTimeout(benchTimeout) || t.Error() != nil {
				return "MQTT connection error"
			}
		}
		t := client.Publish(benchMessagesPath(p), benchMQTTQoS, false, body)
		if !t.WaitTimeout(benchTimeout) {
			return "MQTT publish timeout"
		}
		if t.Error() != nil {
			return "MQTT publish error"
		}
		return ""
	}

	return send, func() { client.Disconnect(250) }
}

// benchCoAPSender posts each request body to the thing's messages path of the CoAP adapter, over
// DTLS with the derived pre-shared key or over plain CoAP with the key in the auth query.
func benchCoAPSender(p benchPublisher) (func(body string) string, func()) {
	dtls := benchCoAPDTLS()
	target := benchCoAPHost()

	var opts []message.Option
	if !dtls {
		opts = []message.Option{
			{ID: message.URIQuery, Value: []byte("auth=" + p.keyValue)},
			{ID: message.URIQuery, Value: []byte("type=" + p.keyTypeName())},
		}
	}

	var conn *coapclient.Conn
	dial := func() (*coapclient.Conn, error) {
		if !dtls {
			return coapudp.Dial(target)
		}
		psk := coapapi.DerivePSK(p.thingKey)
		return coapdtls.Dial(target, &piondtls.Config{
			PSK:             func([]byte) ([]byte, error) { return psk, nil },
			PSKIdentityHint: []byte(p.thingID),
			CipherSuites:    []piondtls.CipherSuiteID{piondtls.TLS_PSK_WITH_AES_128_GCM_SHA256},
		})
	}
	closeConn := func() {
		if conn != nil {
			conn.Close()
			conn = nil
		}
	}

	send := func(body string) string {
		if conn == nil {
			c, err := dial()
			if err != nil {
				return "CoAP connection error"
			}
			conn = c
		}
		ctx, cancel := context.WithTimeout(context.Background(), benchTimeout)
		defer cancel()
		path := benchMessagesPath(p)
		resp, err := conn.Post(ctx, path, message.AppJSON, strings.NewReader(body), opts...)
		if err != nil {
			// A new connection is dialed for the next request because the session may be lost.
			closeConn()
			return "CoAP request error"
		}
		defer conn.ReleaseMessage(resp)
		if resp.Code() != codes.Changed {
			return "CoAP " + resp.Code().String()
		}
		return ""
	}

	return send, closeConn
}

// benchMessagesPath returns the MQTT topic and CoAP path that publish messages to the publisher's
// subtopic.
func benchMessagesPath(p benchPublisher) string {
	path := "things/" + p.thingID + "/messages"
	if p.subtopic != "" {
		path += "/" + p.subtopic
	}
	return path
}

// keyTypeName returns the thing key type that the MQTT username and the CoAP type query carry.
func (p benchPublisher) keyTypeName() string {
	if p.external {
		return domain.KeyTypeExternal
	}
	return domain.KeyTypeInternal
}

// benchAdapterURL returns the hostname, the host and the TLS use of the HTTP adapter URL, from
// which the other protocol URLs are derived.
func benchAdapterURL() (hostname, host string, secure bool) {
	u, err := url.Parse(HTTPAdapterURL)
	if err != nil || u.Hostname() == "" {
		return "localhost", "localhost", false
	}
	return u.Hostname(), u.Host, u.Scheme == "https"
}

// benchPortURL returns the flag URL, or the URL of the port on the HTTP adapter host, with the
// secure scheme and port when the HTTP adapter uses HTTPS.
func benchPortURL(flagURL, scheme, port, secureScheme, securePort string) string {
	if flagURL != "" {
		return flagURL
	}
	hostname, _, secure := benchAdapterURL()
	if secure {
		return secureScheme + "://" + hostname + ":" + securePort
	}
	return scheme + "://" + hostname + ":" + port
}

// benchWebSocketURL returns the MQTT over WebSocket URL, which defaults to the MQTT path of the
// HTTP adapter host over TLS when the HTTP adapter uses HTTPS.
func benchWebSocketURL() string {
	if benchWSURL != "" {
		return benchWSURL
	}
	_, host, secure := benchAdapterURL()
	if secure {
		return "wss://" + host + benchWSPath
	}
	return "ws://" + host + benchWSPath
}

// benchCoAPAdapterURL returns the CoAP adapter URL, which uses DTLS when the HTTP adapter uses
// HTTPS.
func benchCoAPAdapterURL() string {
	return benchPortURL(benchCoAPURL, "coap", benchCoAPPort, benchCoAPScheme, benchCoAPSPort)
}

// benchCoAPDTLS reports whether the CoAP adapter URL uses DTLS.
func benchCoAPDTLS() bool {
	return strings.HasPrefix(benchCoAPAdapterURL(), benchCoAPScheme+"://")
}

// benchCoAPHost returns the host and port of the CoAP adapter URL.
func benchCoAPHost() string {
	u, err := url.Parse(benchCoAPAdapterURL())
	if err != nil {
		return "localhost:" + benchCoAPPort
	}
	return u.Host
}

// benchPublish posts one request to the subtopic and returns its failure cause, or an empty
// string on success.
func benchPublish(client *http.Client, p benchPublisher, body string) string {
	url := HTTPAdapterURL + "/messages"
	if p.subtopic != "" {
		url += "/" + p.subtopic
	}
	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		return "invalid request"
	}
	// The proxy takes the thing key from the client certificate and rejects a differing header.
	if p.cert == nil {
		req.Header.Set("Authorization", benchAuthorization(p))
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return "connection error"
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		return fmt.Sprintf("HTTP %d %s", resp.StatusCode, http.StatusText(resp.StatusCode))
	}

	return ""
}

// benchAuthorization returns the Authorization header value that carries the thing key.
func benchAuthorization(p benchPublisher) string {
	if p.external {
		return apiutil.ThingKeyPrefixExternal + p.keyValue
	}
	return apiutil.ThingKeyPrefixInternal + p.keyValue
}

// benchBatchBody builds the request body for one publisher, a JSON object for a
// single message and a JSON array otherwise, with a timestamp from stamp per message.
func benchBatchBody(p benchPublisher, device, n int, stamp func() time.Time,
	rng *mathrand.Rand) string {
	items := make([]any, n)
	for i := range items {
		item := benchItem(p.purpose, p.variant, device, stamp(), rng)
		items[i] = benchEnvelope(p.dataField, item)
	}

	var body any = items
	if n == 1 {
		body = items[0]
	}
	// Marshal does not fail on maps of numbers, strings and booleans.
	b, _ := json.Marshal(body)
	return string(b)
}

// benchEnvelope nests the message under the dot-separated data field, next to a field that the
// transformer discards.
func benchEnvelope(dataField string, item map[string]any) map[string]any {
	if dataField == "" {
		return item
	}

	keys := strings.Split(dataField, ".")
	for k := len(keys) - 1; k > 0; k-- {
		item = map[string]any{keys[k]: item}
	}
	return map[string]any{"port": 1, keys[0]: item}
}

// benchItem builds a multi-field message carrying the variant's timestamp field in the matching
// format, the measurements of the purpose, the device health fields and the device's coordinates.
func benchItem(purpose, variant, device int, ts time.Time, rng *mathrand.Rand) map[string]any {
	v := benchVariants[variant]
	item := benchPurposes[purpose].fields(rng)
	item[v.timeField] = v.encode(ts)
	item["battery"] = rng.Intn(100)
	item["rssi"] = -40 - rng.Intn(60)
	item["status"] = "ok"
	benchCoordinates(item, device, ts, rng)
	return item
}

// benchRound rounds the value to the number of decimals, so that payloads stay compact.
func benchRound(value float64, decimals int) float64 {
	scale := math.Pow(10, float64(decimals))
	return math.Round(value*scale) / scale
}

// benchBackfill returns the time span over which the message timestamps are spread.
func benchBackfill() time.Duration {
	return time.Duration(benchBackfillDays) * 24 * time.Hour
}

// benchMobile reports whether the device drives the loop instead of standing still.
func benchMobile(device int) bool {
	return device%benchMobileEvery == benchMobileEvery-1
}

// benchPosition returns the position of the device at ts, which is a landmark for a static device
// and a point on the driving loop for a mobile device.
func benchPosition(device int, ts time.Time) (float64, float64) {
	if benchMobile(device) {
		return benchLoopPosition(benchLoopDistance(device, ts))
	}

	place := benchLandmarks[device%len(benchLandmarks)]
	if device < len(benchLandmarks) {
		return place.lat, place.lon
	}
	// The golden angle spreads the devices that share a landmark over all directions.
	bearing := benchGoldenAngle * float64(device)
	distance := benchSpacing * float64(device/len(benchLandmarks))
	return benchOffset(place.lat, place.lon, distance, bearing)
}

// benchLoopDistance returns the distance in meters along the loop that the mobile device has driven
// at ts, as it drives one lap over the backfill. The mobile devices start at equal distances along
// the loop.
func benchLoopDistance(device int, ts time.Time) float64 {
	progress := math.Max(0, 1-float64(time.Since(ts))/float64(benchBackfill()))
	mobiles := max(1, benchThings/benchMobileEvery)
	start := float64(device/benchMobileEvery) / float64(mobiles) * benchLoopLength
	return start + progress*benchLoopLength
}

// benchReportsPosition reports whether the mobile device has passed a multiple of benchPathStep
// since its previous message, so that its reported positions lie benchPathStep apart however
// often it publishes.
func benchReportsPosition(device int, ts time.Time) bool {
	distance := benchLoopDistance(device, ts)
	messages := float64(benchMessages) / float64(benchThings)
	previous := distance - benchLoopLength/messages
	return math.Floor(distance/benchPathStep) > math.Floor(previous/benchPathStep)
}

// benchOffset returns the position at the distance in meters from the origin along the bearing.
func benchOffset(lat, lon, distance, bearing float64) (float64, float64) {
	dLat := distance * math.Cos(bearing) / benchMetersPerDegree
	dLon := distance * math.Sin(bearing) / (benchMetersPerDegree * math.Cos(lat*math.Pi/180))
	return lat + dLat, lon + dLon
}

// benchCoordinates adds the coordinate fields of a device's message at the message time, with
// devices alternating between the coordinate payload layouts.
func benchCoordinates(item map[string]any, device int, ts time.Time, rng *mathrand.Rand) {
	if benchMobile(device) && !benchReportsPosition(device, ts) {
		return
	}

	lat, lon := benchPosition(device, ts)
	// A mobile device advances less than the GPS error between messages, so noise would reverse its track.
	if !benchMobile(device) {
		lat, lon = benchOffset(lat, lon, benchGPSNoise*rng.Float64(), 2*math.Pi*rng.Float64())
	}
	lat, lon = benchRound(lat, 6), benchRound(lon, 6)

	switch device % 4 {
	case 0:
		item["lat"], item["lon"] = lat, lon
	case 1:
		item["location"] = map[string]any{"latitude": lat, "longitude": lon}
	case 2:
		item["gps"] = map[string]any{"lat": lat, "lng": lon}
	default:
		item["position"] = fmt.Sprintf("%.6f,%.6f", lat, lon)
	}
}
