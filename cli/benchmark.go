// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"errors"
	"fmt"
	"maps"
	mathrand "math/rand"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	coapapi "github.com/MainfluxLabs/mainflux/coap/api"
	"github.com/MainfluxLabs/mainflux/pkg/apiutil"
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
	errMTLSRequiresHTTPS    = errors.New("mtls requires an https HTTP adapter URL")
	errInvalidRules         = errors.New("rules must be between 0 and 100")
	errInvalidRulesPerThing = errors.New("rules per thing must be between 1 and 3")
	errInvalidScripts       = errors.New("scripts must be between 0 and 100")
	errInvalidMQTT          = errors.New("mqtt must be between 0 and 100")
	errInvalidWS            = errors.New("ws must be between 0 and 100")
	errInvalidCoAP          = errors.New("coap must be between 0 and 100")
	errInvalidProtocols     = errors.New("mqtt, ws and coap must not exceed 100 in total")
	errInvalidWebhookURL    = errors.New("webhook URL must be an absolute HTTP URL")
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
	benchWebhookURL    string
)

// ECDSA P-256 keys are issued because the certs service generates them faster than RSA keys.
const (
	benchCertKeyType = "ecdsa"
	benchCertKeyBits = 256
	benchCertTTL     = "8760h"
)

const (
	benchTimeout      = 30 * time.Second
	benchDrainTimeout = 5 * time.Second
	benchMQTTQoS      = 1
	benchWSPath       = "/mqtt"
	benchSubtopic     = "telemetry"
	// benchSentField carries the send time because the message timestamps are backfilled.
	benchSentField = "sent_ns"
)

const (
	benchMQTTPort  = "1883"
	benchMQTTSPort = "8883"
	benchCoAPPort  = "5683"
	benchCoAPSPort = "5684"
)

const (
	benchRuleScript    = "return mfx.message.payload.co2 > 1400"
	benchMaxAlarmLevel = 5
)

// benchVariant pairs a JSON timestamp field with the transformer time format
// that parses it, so every supported format is exercised.
type benchVariant struct {
	timeField  string
	timeFormat string
	// encode returns the timestamp as a JSON value in the variant's time format.
	encode func(time.Time) string
}

var benchVariants = []benchVariant{
	{
		timeField:  "time",
		timeFormat: "unix",
		encode:     func(t time.Time) string { return strconv.FormatInt(t.Unix(), 10) },
	},
	{
		timeField:  "ts",
		timeFormat: "unix_ms",
		encode:     func(t time.Time) string { return strconv.FormatInt(t.UnixMilli(), 10) },
	},
	{
		timeField:  "timestamp",
		timeFormat: "unix_us",
		encode:     func(t time.Time) string { return strconv.FormatInt(t.UnixMicro(), 10) },
	},
	{
		timeField:  "reading_time",
		timeFormat: "rfc3339",
		encode:     func(t time.Time) string { return strconv.Quote(t.UTC().Format(time.RFC3339)) },
	},
	{
		timeField:  "t",
		timeFormat: "iso8601",
		encode: func(t time.Time) string {
			return strconv.Quote(t.UTC().Format("2006-01-02T15:04:05"))
		},
	},
}

// benchSentPattern matches the send time that every message carries.
var benchSentPattern = regexp.MustCompile(`"` + benchSentField + `":(\d+)`)

// benchThingTypes cycles through the valid thing types for provisioned devices.
var benchThingTypes = []string{"device", "sensor", "actuator", "controller", "gateway"}

// benchRuleTemplate holds the conditions of a threshold rule and the operator that joins them.
type benchRuleTemplate struct {
	operator   string
	conditions []domain.Condition
}

// benchRuleTemplates lists the threshold rules from which every selected thing draws its rules.
var benchRuleTemplates = []benchRuleTemplate{
	{
		conditions: []domain.Condition{benchThreshold("temperature", ">", 30)},
	},
	{
		operator: "AND",
		conditions: []domain.Condition{
			benchThreshold("battery", "<", 10),
			benchThreshold("rssi", "<", -90),
		},
	},
	{
		operator: "OR",
		conditions: []domain.Condition{
			benchThreshold("temperature", ">", 33),
			benchThreshold("battery", "<", 5),
		},
	},
}

// benchPublisher holds the credentials, protocol and message format for one device.
type benchPublisher struct {
	thingID  string
	groupID  string
	external bool
	keyValue string
	// internalKey derives the DTLS pre-shared key and matches the certificate common name.
	internalKey  string
	variant      int
	subtopicPath string
	protocol     benchProto
	// cert authenticates the device over mutual TLS instead of the Authorization header.
	cert *tls.Certificate
}

// NewBenchmarkCmd returns the benchmark command.
func NewBenchmarkCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "benchmark <username> <password>",
		Short: "Provision entities and run a multi-protocol JSON message load benchmark",
		Long: `Provisions orgs, groups, profiles with transformers, things, rules and webhooks,
then publishes backfilled JSON messages over HTTP, MQTT, MQTT over WebSocket and CoAP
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

			runID := strings.ToLower(rand.Text()[:6])
			publishers, err := benchProvision(runID, token)
			if err != nil {
				logError(err)
				return
			}
			fmt.Printf("provisioned %d things across %d orgs and %d groups\n",
				len(publishers), benchOrgs, benchOrgs*benchGroups)

			rules, err := benchCreateRules(runID, publishers, token)
			if err != nil {
				logError(err)
				return
			}
			webhooks, err := benchCreateWebhooks(runID, publishers, token)
			if err != nil {
				logError(err)
				return
			}
			fmt.Printf("created %d rules and %d webhooks\n", rules, webhooks)

			benchRun(publishers)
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
		"Number of rules with distinct conditions per selected thing")
	flags.IntVar(&benchScripts, "scripts", 10,
		"Percentage of selected things whose first rule has a Lua script condition")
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
	flags.StringVar(&benchWebhookURL, "webhook-url", "",
		"URL that receives the messages of every thing (disabled when empty)")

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
	case benchWebhookURL != "" && !benchIsHTTPURL(benchWebhookURL):
		return errInvalidWebhookURL
	default:
		return nil
	}
}

// benchIsHTTPURL reports whether s is an absolute HTTP or HTTPS URL.
func benchIsHTTPURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// benchProvision creates the orgs, groups, transformer profiles and things,
// and returns one publisher per thing.
func benchProvision(runID, token string) ([]benchPublisher, error) {
	type slot struct {
		groupID   string
		profileID string
		variant   int
	}
	var slots []slot

	groupIdx := 0
	for o := 0; o < benchOrgs; o++ {
		org := mfxsdk.Org{Name: fmt.Sprintf("bench-%s-org-%d", runID, o)}
		orgID, err := sdk.CreateOrg(org, token)
		if err != nil {
			return nil, fmt.Errorf("create org: %w", err)
		}

		for g := 0; g < benchGroups; g++ {
			group := mfxsdk.Group{Name: fmt.Sprintf("bench-%s-group-%d-%d", runID, o, g)}
			groupID, err := sdk.CreateGroup(group, orgID, token)
			if err != nil {
				return nil, fmt.Errorf("create group: %w", err)
			}

			variant := groupIdx % len(benchVariants)
			profileID, err := sdk.CreateProfile(mfxsdk.Profile{
				Name:   fmt.Sprintf("bench-%s-profile-%d-%d", runID, o, g),
				Config: benchProfileConfig(variant),
			}, groupID, token)
			if err != nil {
				return nil, fmt.Errorf("create profile: %w", err)
			}

			slots = append(slots, slot{
				groupID:   groupID,
				profileID: profileID,
				variant:   variant,
			})
			groupIdx++
		}
	}

	publishers := make([]benchPublisher, 0, benchThings)
	for i := 0; i < benchThings; i++ {
		s := slots[i%len(slots)]

		thingID, err := sdk.CreateThing(mfxsdk.Thing{
			Name: fmt.Sprintf("bench-%s-device-%03d", runID, i),
			Type: benchThingTypes[i%len(benchThingTypes)],
		}, s.profileID, token)
		if err != nil {
			return nil, fmt.Errorf("create thing: %w", err)
		}

		thing, err := sdk.GetThing(thingID, token)
		if err != nil {
			return nil, fmt.Errorf("get thing: %w", err)
		}

		p := benchPublisher{
			thingID:      thingID,
			groupID:      s.groupID,
			keyValue:     thing.Key,
			internalKey:  thing.Key,
			variant:      s.variant,
			subtopicPath: benchSubtopicPath(i),
		}
		// Odd indexes use an external key so that half of the things, rounded down, use one.
		if i%2 == 1 {
			extKey := rand.Text()
			if err := sdk.UpdateExternalThingKey(extKey, thingID, token); err != nil {
				return nil, fmt.Errorf("set external key: %w", err)
			}
			p.external = true
			p.keyValue = extKey
		}
		publishers = append(publishers, p)
	}

	if benchMTLS {
		for _, i := range mathrand.Perm(len(publishers))[:len(publishers)/2] {
			cert, err := benchIssueCert(publishers[i].thingID, token)
			if err != nil {
				return nil, err
			}
			publishers[i].cert = &cert
		}
	}
	benchAssignProtocols(publishers)

	return publishers, nil
}

// benchSubtopicPath returns an empty, a shared or a per-thing subtopic path in turn.
func benchSubtopicPath(i int) string {
	switch i % 3 {
	case 1:
		return "/" + benchSubtopic
	case 2:
		return fmt.Sprintf("/%s/%d", benchSubtopic, i)
	default:
		return ""
	}
}

// benchAssignProtocols assigns the protocol shares to random things. Under mutual TLS, MQTT is
// assigned to things with certificates because the proxy then requires one on every MQTT
// connection, and the other protocols are assigned to things without certificates.
func benchAssignProtocols(publishers []benchPublisher) {
	var plain, certified []int
	for _, i := range mathrand.Perm(len(publishers)) {
		if publishers[i].cert == nil {
			plain = append(plain, i)
			continue
		}
		certified = append(certified, i)
	}

	if benchMTLS {
		benchAssignShares(publishers, certified, benchProtoMQTT)
		benchAssignShares(publishers, plain, benchProtoWS, benchProtoCoAP)
		return
	}
	benchAssignShares(publishers, plain, benchProtoMQTT, benchProtoWS, benchProtoCoAP)
}

// benchAssignShares assigns the shares of the protocols to consecutive things of the pool.
func benchAssignShares(publishers []benchPublisher, pool []int, protos ...benchProto) {
	shares := [benchProtoCount]int{
		benchProtoMQTT: benchMQTT,
		benchProtoWS:   benchWS,
		benchProtoCoAP: benchCoAP,
	}
	assigned, share := 0, 0
	for _, proto := range protos {
		share += shares[proto]
		// The cumulative share is rounded so that small runs still cover the protocols.
		end := (len(pool)*share + 50) / 100
		for _, i := range pool[assigned:end] {
			publishers[i].protocol = proto
		}
		assigned = end
	}
}

// benchCreateRules creates alarm rules with distinct conditions for a random selection of things.
func benchCreateRules(runID string, publishers []benchPublisher, token string) (int, error) {
	// A rule references only things of its own group.
	byGroup := map[string][]int{}
	for _, i := range mathrand.Perm(len(publishers))[:len(publishers)*benchRules/100] {
		byGroup[publishers[i].groupID] = append(byGroup[publishers[i].groupID], i)
	}

	created := 0
	for groupID, indexes := range byGroup {
		var scriptID string
		if benchScripts > 0 {
			scripts, err := sdk.CreateScripts([]mfxsdk.Script{{
				Name:   fmt.Sprintf("bench-%s-script", runID),
				Script: benchRuleScript,
			}}, groupID, token)
			if err != nil {
				return 0, fmt.Errorf("create script: %w", err)
			}
			scriptID = scripts[0].ID
		}

		var rules []mfxsdk.Rule
		for _, i := range indexes {
			for k, t := range mathrand.Perm(len(benchRuleTemplates))[:benchRulesPerThing] {
				rule := mfxsdk.Rule{
					Name: fmt.Sprintf("bench-%s-rule-%03d-%d", runID, i, k),
					Input: mfxsdk.RuleInput{
						Type:     "message",
						ThingIDs: []string{publishers[i].thingID},
					},
					Conditions: benchRuleTemplates[t].conditions,
					Operator:   benchRuleTemplates[t].operator,
					Actions: []mfxsdk.RuleAction{{
						Type:  "alarm",
						Level: int32(1 + len(rules)%benchMaxAlarmLevel),
					}},
				}

				// Only the first rule of a thing may use the script, so that its rules differ.
				if k == 0 && mathrand.Intn(100) < benchScripts {
					rule.Conditions = []domain.Condition{{Type: "script", ScriptID: scriptID}}
					rule.Operator = ""
				}
				rules = append(rules, rule)
			}
		}

		if _, err := sdk.CreateRules(rules, groupID, token); err != nil {
			return 0, fmt.Errorf("create rules: %w", err)
		}
		created += len(rules)
	}

	return created, nil
}

// benchThreshold returns a threshold condition on the field.
func benchThreshold(field, comparator string, threshold float64) domain.Condition {
	return domain.Condition{
		Type:       "threshold",
		Field:      field,
		Comparator: comparator,
		Threshold:  &threshold,
	}
}

// benchCreateWebhooks creates one webhook per thing and returns the number of created webhooks.
func benchCreateWebhooks(runID string, publishers []benchPublisher, token string) (int, error) {
	if benchWebhookURL == "" {
		return 0, nil
	}

	for i, p := range publishers {
		wh := mfxsdk.Webhook{
			Name: fmt.Sprintf("bench-%s-webhook-%03d", runID, i),
			Url:  benchWebhookURL,
		}
		if _, err := sdk.CreateWebhooks([]mfxsdk.Webhook{wh}, p.thingID, token); err != nil {
			return 0, fmt.Errorf("create webhook: %w", err)
		}
	}

	return len(publishers), nil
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

// benchProfileConfig builds a JSON profile config whose transformer parses the
// variant's timestamp field.
func benchProfileConfig(variant int) map[string]any {
	v := benchVariants[variant]
	return map[string]any{
		"content_type":    "application/json",
		"write_enabled":   true,
		"rule_enabled":    benchRules > 0,
		"webhook_enabled": benchWebhookURL != "",
		"transformer": map[string]any{
			"time_field":    v.timeField,
			"time_format":   v.timeFormat,
			"time_location": "UTC",
		},
	}
}

// benchRun floods the protocol adapters with backfilled JSON messages until the
// configured number of messages is sent.
func benchRun(publishers []benchPublisher) {
	backfill := time.Duration(benchBackfillDays) * 24 * time.Hour

	var stats [benchProtoCount]benchStats
	var total benchStats
	for _, p := range publishers {
		stats[p.protocol].devices++
	}
	total.devices = len(publishers)
	failures := benchFailures{counts: map[string]int64{}}
	var latencies benchLatencies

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
			send, closeSender := benchSender(p, &latencies)
			defer closeSender()
			st := &stats[p.protocol]

			// An equal share at a fixed interval makes every history cover the backfill window.
			quota := benchMessages / int64(len(publishers))
			if int64(i) < benchMessages%int64(len(publishers)) {
				quota++
			}
			if quota == 0 {
				return
			}
			interval := backfill / time.Duration(quota)
			ts := start.Add(-backfill + interval)

			for left := quota; left > 0; {
				// Requests carry a random number of messages so that both single object
				// and JSON array payloads are exercised.
				n := min(int64(1+rng.Intn(benchBatch)), left)

				if limiter != nil {
					// WaitN fails only when n exceeds the burst, which equals benchBatch.
					if err := limiter.WaitN(context.Background(), int(n)); err != nil {
						return
					}
				}
				body := benchBatchBody(p.variant, int(n), ts, interval, rng)
				ts = ts.Add(time.Duration(n) * interval)
				left -= n

				bytes := int64(len(body))
				cause := send(body)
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

	benchReport(&stats, &total, &failures, &latencies, time.Since(start))
}

// benchReport prints the provisioning summary, the counters per protocol, the failed requests per
// cause and the delivery latency.
func benchReport(stats *[benchProtoCount]benchStats, total *benchStats, failures *benchFailures,
	latencies *benchLatencies, elapsed time.Duration) {
	line := strings.Repeat("─", 62)
	rule := "  " + strings.Repeat("─", 60)
	header := "  %-14s %8s %10s %12s %12s\n"
	row := "  %-14s %8d %10d %12d %12d\n"

	fmt.Printf("\n%s\n", line)
	fmt.Println("  Mainflux Benchmark — Results")
	fmt.Println(line)
	fmt.Printf("  orgs / groups / devices     %d / %d / %d\n",
		benchOrgs, benchOrgs*benchGroups, total.devices)
	fmt.Printf("  transformer formats         %d\n", len(benchVariants))
	fmt.Printf("  backfill window             %d days\n", benchBackfillDays)
	fmt.Printf("  max batch                   %d messages per request\n", benchBatch)
	fmt.Println(rule)

	fmt.Printf(header, "protocol", "devices", "requests", "msgs sent", "msgs failed")
	for i := range stats {
		s := &stats[i]
		if s.devices == 0 {
			continue
		}
		fmt.Printf(row, benchProtoNames[i], s.devices, s.requests.Load(), s.sent.Load(),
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

	if samples := latencies.sorted(); len(samples) > 0 {
		pct := func(p int) time.Duration {
			return samples[(len(samples)-1)*p/100].Round(time.Microsecond)
		}
		fmt.Printf("  delivered MQTT requests     %d\n", len(samples))
		fmt.Printf("  latency p50 / p95 / p99     %s / %s / %s\n", pct(50), pct(95), pct(99))
		fmt.Println(rule)
	}

	secs := elapsed.Seconds()
	fmt.Printf("  data sent                   %.2f MB\n", float64(total.bytes.Load())/1e6)
	fmt.Printf("  duration                    %s\n", elapsed.Round(time.Millisecond))
	fmt.Printf("  throughput                  %.0f msg/s, %.0f req/s\n",
		float64(total.sent.Load())/secs, float64(total.requests.Load())/secs)
	fmt.Println(line)
}

// benchProto identifies the protocol over which a device publishes.
type benchProto int

const (
	benchProtoHTTP benchProto = iota
	benchProtoMQTT
	benchProtoWS
	benchProtoCoAP
	benchProtoCount
)

var benchProtoNames = [benchProtoCount]string{"HTTP", "MQTT", "MQTT over WS", "CoAP"}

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

// benchLatencies holds the delivery latency of every received MQTT request.
type benchLatencies struct {
	mu      sync.Mutex
	samples []time.Duration
}

func (bl *benchLatencies) add(d time.Duration) {
	bl.mu.Lock()
	defer bl.mu.Unlock()
	bl.samples = append(bl.samples, d)
}

func (bl *benchLatencies) sorted() []time.Duration {
	bl.mu.Lock()
	defer bl.mu.Unlock()
	slices.Sort(bl.samples)
	return bl.samples
}

// benchSender returns the publish and close functions of the publisher's protocol.
func benchSender(p benchPublisher, latencies *benchLatencies) (func(string) string, func()) {
	switch p.protocol {
	case benchProtoMQTT:
		brokerURL := benchURL(benchMQTTURL, "tcp", benchMQTTPort, "ssl", benchMQTTSPort, "")
		return benchMQTTSender(p, brokerURL, latencies)
	case benchProtoWS:
		brokerURL := benchURL(benchWSURL, "ws", "", "wss", "", benchWSPath)
		return benchMQTTSender(p, brokerURL, latencies)
	case benchProtoCoAP:
		return benchCoAPSender(p)
	default:
		client := benchClient(p)
		send := func(body string) string { return benchPublish(client, p, body) }
		return send, client.CloseIdleConnections
	}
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

// benchPublish posts one request and returns its failure cause, or an empty string on success.
func benchPublish(client *http.Client, p benchPublisher, body string) string {
	url := HTTPAdapterURL + "/messages" + p.subtopicPath
	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		return "HTTP invalid request"
	}
	// The proxy takes the thing key from the client certificate and rejects a differing header.
	if p.cert == nil {
		req.Header.Set("Authorization", benchAuthorization(p))
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return "HTTP connection error"
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		return fmt.Sprintf("HTTP %d %s", resp.StatusCode, http.StatusText(resp.StatusCode))
	}

	return ""
}

// benchMQTTSender publishes over MQTT and measures delivery through a subscription.
func benchMQTTSender(p benchPublisher, brokerURL string,
	latencies *benchLatencies) (func(string) string, func()) {
	topic := benchMessagesTopic(p)
	var published, delivered atomic.Int64

	username, password := benchKeyType(p), p.keyValue
	tlsConf := &tls.Config{
		InsecureSkipVerify: !TLSVerification,
	}
	// The proxy requires the internal key from the certificate common name as the password.
	if p.cert != nil {
		username, password = domain.KeyTypeInternal, p.internalKey
		tlsConf.Certificates = []tls.Certificate{*p.cert}
	}

	opts := mqtt.NewClientOptions().
		AddBroker(brokerURL).
		SetClientID("bench-" + p.thingID).
		SetUsername(username).
		SetPassword(password).
		SetAutoReconnect(false).
		SetTLSConfig(tlsConf)
	// The proxy admits a WebSocket upgrade without a client certificate only with the thing key.
	if p.protocol == benchProtoWS {
		opts.SetHTTPHeaders(http.Header{"Authorization": {benchAuthorization(p)}})
	}
	client := mqtt.NewClient(opts)

	onMessage := func(_ mqtt.Client, m mqtt.Message) {
		if sent, ok := benchSentAt(m.Payload()); ok {
			latencies.add(time.Since(sent))
			delivered.Add(1)
		}
	}

	send := func(body string) string {
		if !client.IsConnectionOpen() {
			if !benchWait(client.Connect()) {
				return "MQTT connection error"
			}
			if !benchWait(client.Subscribe(topic, benchMQTTQoS, onMessage)) {
				// The next request connects again because a connection without the
				// subscription receives no messages.
				client.Disconnect(0)
				return "MQTT subscribe error"
			}
		}
		if !benchWait(client.Publish(topic, benchMQTTQoS, false, body)) {
			return "MQTT publish error"
		}
		published.Add(1)
		return ""
	}

	closeSender := func() {
		deadline := time.Now().Add(benchDrainTimeout)
		for delivered.Load() < published.Load() && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		client.Disconnect(250)
	}

	return send, closeSender
}

// benchWait reports whether the MQTT token completes without an error within the timeout.
func benchWait(t mqtt.Token) bool {
	return t.WaitTimeout(benchTimeout) && t.Error() == nil
}

// benchSentAt returns the send time of the first message in the payload.
func benchSentAt(payload []byte) (time.Time, bool) {
	m := benchSentPattern.FindSubmatch(payload)
	if m == nil {
		return time.Time{}, false
	}
	ns, err := strconv.ParseInt(string(m[1]), 10, 64)
	if err != nil {
		return time.Time{}, false
	}

	return time.Unix(0, ns), true
}

// benchCoAPSender posts over DTLS with the derived pre-shared key or over plain CoAP.
func benchCoAPSender(p benchPublisher) (func(string) string, func()) {
	addr, secure := benchCoAPAddr()
	path := benchMessagesTopic(p)

	var opts []message.Option
	if !secure {
		opts = []message.Option{
			{ID: message.URIQuery, Value: []byte("auth=" + p.keyValue)},
			{ID: message.URIQuery, Value: []byte("type=" + benchKeyType(p))},
		}
	}

	var conn *coapclient.Conn
	dial := func() (*coapclient.Conn, error) {
		if !secure {
			return coapudp.Dial(addr)
		}
		psk := coapapi.DerivePSK(p.internalKey)
		return coapdtls.Dial(addr, &piondtls.Config{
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
		resp, err := conn.Post(ctx, path, message.AppJSON, strings.NewReader(body), opts...)
		if err != nil {
			// The next request dials again because the session may be lost.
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

// benchMessagesTopic returns the MQTT topic and CoAP path of the publisher's messages.
func benchMessagesTopic(p benchPublisher) string {
	return "things/" + p.thingID + "/messages" + p.subtopicPath
}

// benchKeyType returns the thing key type that MQTT and CoAP carry.
func benchKeyType(p benchPublisher) string {
	if p.external {
		return domain.KeyTypeExternal
	}
	return domain.KeyTypeInternal
}

// benchAuthorization returns the Authorization header value that carries the thing key.
func benchAuthorization(p benchPublisher) string {
	if p.external {
		return apiutil.ThingKeyPrefixExternal + p.keyValue
	}
	return apiutil.ThingKeyPrefixInternal + p.keyValue
}

// benchURL returns the flag URL, or a URL on the HTTP adapter host with the scheme and port that
// match its TLS use, where an empty port keeps the HTTP adapter port.
func benchURL(flagURL, scheme, port, secureScheme, securePort, path string) string {
	if flagURL != "" {
		return flagURL
	}
	u, err := url.Parse(HTTPAdapterURL)
	if err != nil {
		return ""
	}
	if u.Scheme == "https" {
		scheme, port = secureScheme, securePort
	}
	host := u.Host
	if port != "" {
		host = net.JoinHostPort(u.Hostname(), port)
	}
	return scheme + "://" + host + path
}

// benchCoAPAddr returns the host and port of the CoAP adapter and whether it uses DTLS.
func benchCoAPAddr() (string, bool) {
	u, err := url.Parse(benchURL(benchCoAPURL, "coap", benchCoAPPort, "coaps", benchCoAPSPort, ""))
	if err != nil {
		return "", false
	}
	return u.Host, u.Scheme == "coaps"
}

// benchBatchBody builds the request body for one publisher, a JSON object for a single
// message and a JSON array otherwise, with timestamps that start at ts and advance by interval.
func benchBatchBody(variant, n int, ts time.Time, interval time.Duration,
	rng *mathrand.Rand) string {
	sent := time.Now().UnixNano()
	if n == 1 {
		return benchItem(variant, ts, sent, rng)
	}

	var b strings.Builder
	b.WriteByte('[')
	for i := 0; i < n; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(benchItem(variant, ts.Add(time.Duration(i)*interval), sent, rng))
	}
	b.WriteByte(']')
	return b.String()
}

// benchItem builds a multi-field JSON message carrying the variant's timestamp
// field in the matching format.
func benchItem(variant int, ts time.Time, sent int64, rng *mathrand.Rand) string {
	format := `"temperature":%.2f,"humidity":%d,"pressure":%d,"co2":%d,` +
		`"voltage":%.3f,"current":%.3f,"battery":%d,"rssi":%d,"status":"ok"`
	fields := fmt.Sprintf(format,
		15+rng.Float64()*20, 30+rng.Intn(60), 980+rng.Intn(60), 400+rng.Intn(1200),
		3+rng.Float64(), rng.Float64()*2, rng.Intn(100), -40-rng.Intn(60))

	v := benchVariants[variant]
	return fmt.Sprintf(`{"%s":%s,"%s":%d,%s}`,
		v.timeField, v.encode(ts), benchSentField, sent, fields)
}
