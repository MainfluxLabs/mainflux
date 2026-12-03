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

	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
	"github.com/MainfluxLabs/mainflux/pkg/cron"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	mfxsdk "github.com/MainfluxLabs/mainflux/pkg/sdk/go"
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

// benchPublisher holds the credentials and message format for one device.
type benchPublisher struct {
	thingID string
	groupID string
	// external reports whether keyValue is an external key instead of the internal key.
	external bool
	keyValue string
	// thingKey is the internal key, which the file store requires.
	thingKey string
	purpose  int
	variant  int
	// dataField is the dot-separated path of the object that holds each message.
	dataField string
	// cert authenticates the device over mutual TLS instead of the Authorization header.
	cert         *tls.Certificate
	integrations benchIntegrations
}

// NewBenchmarkCmd returns the benchmark command.
func NewBenchmarkCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "benchmark <username> <password>",
		Short: "Provision entities and run an HTTP JSON message load benchmark",
		Long: `Provisions orgs, groups, profiles with transformers, things, rules, integrations and
files, then publishes backfilled JSON messages over the HTTP adapter until the configured
number of messages is sent.`,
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
	flags.IntVar(&benchBatch, "batch", 100, "Maximum number of messages per HTTP request")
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
	}
	mtls := make([]bool, benchThings)
	if benchMTLS {
		for _, i := range mathrand.Perm(benchThings)[:benchThings/2] {
			mtls[i] = true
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

	for i := range publishers {
		if !mtls[i] {
			continue
		}

		cert, err := benchIssueCert(publishers[i].thingID, token)
		if err != nil {
			return nil, err
		}
		publishers[i].cert = &cert
	}

	return publishers, nil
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

// benchThingName describes the number and the key type of the thing at index i, with the number
// padded so that names sort in creation order.
func benchThingName(i int, p benchPublisher, mtls bool) string {
	auth := "internal"
	if p.external {
		auth = "external"
	}
	if mtls {
		auth = "mtls"
	}

	number := fmt.Sprintf("%0*d", len(strconv.Itoa(benchThings)), i+1)
	return strings.Join([]string{"thing", number, auth}, "-")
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

// benchRun floods the HTTP adapter with backfilled JSON messages until the
// configured number of messages is sent.
func benchRun(publishers []benchPublisher, rules benchRuleCounts) {
	backfill := time.Duration(benchBackfillDays) * 24 * time.Hour

	var claimed int64
	var stats [benchAuthCount]benchStats
	var total benchStats
	for _, p := range publishers {
		stats[p.auth()].devices++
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
			client := benchClient(p)
			st := &stats[p.auth()]
			stamp := func() time.Time {
				return time.Now().Add(-time.Duration(rng.Int63n(int64(backfill))))
			}
			for {
				// Requests carry a random number of messages so that both single object
				// and JSON array payloads are exercised.
				size := int64(1 + rng.Intn(benchBatch))
				// Each batch is claimed before it is sent so that exactly benchMessages are sent.
				first := atomic.AddInt64(&claimed, size) - size
				if first >= benchMessages {
					return
				}
				n := min(size, benchMessages-first)

				if limiter != nil {
					// WaitN fails only when n exceeds the burst, which equals benchBatch.
					if err := limiter.WaitN(context.Background(), int(n)); err != nil {
						return
					}
				}
				body := benchBatchBody(p, int(n), stamp, rng)

				bytes := int64(len(body))
				cause := benchPublish(client, p, body)
				st.record(n, bytes, cause)
				total.record(n, bytes, cause)
				if cause != "" {
					failures.add(cause)
				}
			}
		}(time.Now().UnixNano() + int64(i))
	}

	wg.Wait()
	close(done)

	benchReport(&stats, &total, &failures, rules, time.Since(start))
}

// benchReport prints the provisioning summary, the counters per authentication type and the
// failed requests per cause.
func benchReport(stats *[benchAuthCount]benchStats, total *benchStats, failures *benchFailures,
	rules benchRuleCounts, elapsed time.Duration) {
	line := strings.Repeat("─", 62)
	rule := "  " + strings.Repeat("─", 60)
	header := "  %-14s %8s %10s %12s %12s\n"
	row := "  %-14s %8d %10d %12d %12d\n"

	fmt.Printf("\n%s\n", line)
	fmt.Println("  Mainflux HTTP Benchmark — Results")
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

	fmt.Printf(header, "auth", "devices", "requests", "msgs sent", "msgs failed")
	for a := range stats {
		s := &stats[a]
		if s.devices == 0 {
			continue
		}
		fmt.Printf(row, benchAuthNames[a], s.devices, s.requests.Load(), s.sent.Load(),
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

// benchAuth identifies how a device authenticates its requests.
type benchAuth int

const (
	benchAuthThing benchAuth = iota
	benchAuthExternal
	benchAuthMTLS
	benchAuthCount
)

var benchAuthNames = [benchAuthCount]string{"thing key", "external key", "mTLS"}

// auth returns how the publisher authenticates its requests.
func (p benchPublisher) auth() benchAuth {
	switch {
	case p.cert != nil:
		return benchAuthMTLS
	case p.external:
		return benchAuthExternal
	default:
		return benchAuthThing
	}
}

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
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			MaxIdleConnsPerHost: 1,
			IdleConnTimeout:     60 * time.Second,
			TLSClientConfig:     tlsConf,
		},
	}
}

// benchAdapterURL returns the hostname, the host and the TLS use of the HTTP adapter URL, from
// which the file store URL is derived.
func benchAdapterURL() (hostname, host string, secure bool) {
	u, err := url.Parse(HTTPAdapterURL)
	if err != nil || u.Hostname() == "" {
		return "localhost", "localhost", false
	}
	return u.Hostname(), u.Host, u.Scheme == "https"
}

// benchPublish posts one request and returns its failure cause, or an empty string on success.
func benchPublish(client *http.Client, p benchPublisher, body string) string {
	url := HTTPAdapterURL + "/messages"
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
func benchBatchBody(p benchPublisher, n int, stamp func() time.Time, rng *mathrand.Rand) string {
	items := make([]any, n)
	for i := range items {
		item := benchItem(p.purpose, p.variant, stamp(), rng)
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
// format, the measurements of the purpose and the device health fields.
func benchItem(purpose, variant int, ts time.Time, rng *mathrand.Rand) map[string]any {
	v := benchVariants[variant]
	item := benchPurposes[purpose].fields(rng)
	item[v.timeField] = v.encode(ts)
	item["battery"] = rng.Intn(100)
	item["rssi"] = -40 - rng.Intn(60)
	item["status"] = "ok"
	return item
}

// benchRound rounds the value to the number of decimals, so that payloads stay compact.
func benchRound(value float64, decimals int) float64 {
	scale := math.Pow(10, float64(decimals))
	return math.Round(value*scale) / scale
}
