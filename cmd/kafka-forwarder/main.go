// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/MainfluxLabs/mainflux"
	forwarder "github.com/MainfluxLabs/mainflux/kafka-forwarder"
	"github.com/MainfluxLabs/mainflux/kafka-forwarder/api"
	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/pkg/messaging/nats"
	"github.com/MainfluxLabs/mainflux/pkg/servers"
	servershttp "github.com/MainfluxLabs/mainflux/pkg/servers/http"
	kitprometheus "github.com/go-kit/kit/metrics/prometheus"
	stdprometheus "github.com/prometheus/client_golang/prometheus"
	"golang.org/x/sync/errgroup"
)

const (
	svcName      = "kafka-forwarder"
	stopWaitTime = 5 * time.Second

	defLogLevel      = "error"
	defBrokerURL     = "nats://localhost:4222"
	defHTTPPort      = "9034"
	defBrokers       = "localhost:9092"
	defTopic         = "mainflux.messages"
	defFormat        = forwarder.FormatJSON
	defBatchSize     = "100"
	defBatchTimeout  = "100ms"
	defRetryDelay    = "5s"
	defWriteTimeout  = "10s"
	defDialTimeout   = "10s"
	defSASLMechanism = forwarder.SASLNone
	defUsername      = ""
	defPassword      = ""
	defClientTLS     = "false"
	defCACerts       = ""
	defTLSSkipVerify = "false"

	envBrokerURL     = "MF_BROKER_URL"
	envLogLevel      = "MF_KAFKA_FORWARDER_LOG_LEVEL"
	envHTTPPort      = "MF_KAFKA_FORWARDER_HTTP_PORT"
	envBrokers       = "MF_KAFKA_FORWARDER_BROKERS"
	envTopic         = "MF_KAFKA_FORWARDER_TOPIC"
	envFormat        = "MF_KAFKA_FORWARDER_FORMAT"
	envBatchSize     = "MF_KAFKA_FORWARDER_BATCH_SIZE"
	envBatchTimeout  = "MF_KAFKA_FORWARDER_BATCH_TIMEOUT"
	envRetryDelay    = "MF_KAFKA_FORWARDER_RETRY_DELAY"
	envWriteTimeout  = "MF_KAFKA_FORWARDER_WRITE_TIMEOUT"
	envDialTimeout   = "MF_KAFKA_FORWARDER_DIAL_TIMEOUT"
	envSASLMechanism = "MF_KAFKA_FORWARDER_SASL_MECHANISM"
	envUsername      = "MF_KAFKA_FORWARDER_USERNAME"
	envPassword      = "MF_KAFKA_FORWARDER_PASSWORD"
	envClientTLS     = "MF_KAFKA_FORWARDER_CLIENT_TLS"
	envCACerts       = "MF_KAFKA_FORWARDER_CA_CERTS"
	envTLSSkipVerify = "MF_KAFKA_FORWARDER_TLS_SKIP_VERIFY"
)

var subscriptions = map[string]string{
	nats.SubjectMessages:             svcName + "-messages",
	nats.SubjectMessagesWithSubtopic: svcName + "-messages-subtopic",
}

type config struct {
	httpConfig     servers.Config
	brokerURL      string
	logLevel       string
	format         string
	kafkaConfig    forwarder.Config
	consumerConfig forwarder.ConsumerConfig
}

func main() {
	cfg := loadConfig()
	ctx, cancel := context.WithCancel(context.Background())
	g, ctx := errgroup.WithContext(ctx)

	logger, err := logger.New(os.Stdout, cfg.logLevel)
	if err != nil {
		log.Fatal(err)
	}

	writer, err := forwarder.NewWriter(cfg.kafkaConfig)
	if err != nil {
		logger.Error(fmt.Sprintf("Failed to create Kafka writer: %s", err))
		os.Exit(1)
	}
	defer writer.Close()

	svc, err := newService(writer, cfg.format, logger)
	if err != nil {
		logger.Error(fmt.Sprintf("Failed to create Kafka forwarder: %s", err))
		os.Exit(1)
	}

	conn, js, err := nats.Connect(cfg.brokerURL)
	if err != nil {
		logger.Error(fmt.Sprintf("Failed to connect to message broker: %s", err))
		os.Exit(1)
	}
	defer conn.Close()

	for subject, durable := range subscriptions {
		g.Go(func() error {
			return forwarder.Consume(ctx, js, subject, durable, svc, cfg.consumerConfig, logger)
		})
	}

	g.Go(func() error {
		return servershttp.Start(ctx, api.MakeHandler(svcName), cfg.httpConfig, logger)
	})

	g.Go(func() error {
		if sig := errors.SignalHandler(ctx); sig != nil {
			cancel()
			logger.Info(fmt.Sprintf("Kafka forwarder service shutdown by signal: %s", sig))
		}
		return nil
	})

	if err := g.Wait(); err != nil {
		logger.Error(fmt.Sprintf("Kafka forwarder service terminated: %s", err))
	}
}

func loadConfig() config {
	batchSize, err := strconv.Atoi(mainflux.Env(envBatchSize, defBatchSize))
	if err != nil {
		log.Fatalf("Invalid %s value: %s", envBatchSize, err.Error())
	}

	kafkaConfig := forwarder.Config{
		Brokers:       strings.Split(mainflux.Env(envBrokers, defBrokers), ","),
		Topic:         mainflux.Env(envTopic, defTopic),
		BatchSize:     batchSize,
		WriteTimeout:  envDuration(envWriteTimeout, defWriteTimeout),
		DialTimeout:   envDuration(envDialTimeout, defDialTimeout),
		SASLMechanism: mainflux.Env(envSASLMechanism, defSASLMechanism),
		Username:      mainflux.Env(envUsername, defUsername),
		Password:      mainflux.Env(envPassword, defPassword),
		ClientTLS:     envBool(envClientTLS, defClientTLS),
		CACerts:       mainflux.Env(envCACerts, defCACerts),
		TLSSkipVerify: envBool(envTLSSkipVerify, defTLSSkipVerify),
	}

	consumerConfig := forwarder.ConsumerConfig{
		BatchSize:    batchSize,
		BatchTimeout: envDuration(envBatchTimeout, defBatchTimeout),
		RetryDelay:   envDuration(envRetryDelay, defRetryDelay),
	}

	httpConfig := servers.Config{
		ServerName:   svcName,
		Port:         mainflux.Env(envHTTPPort, defHTTPPort),
		StopWaitTime: stopWaitTime,
	}

	return config{
		brokerURL:      mainflux.Env(envBrokerURL, defBrokerURL),
		logLevel:       mainflux.Env(envLogLevel, defLogLevel),
		format:         mainflux.Env(envFormat, defFormat),
		kafkaConfig:    kafkaConfig,
		consumerConfig: consumerConfig,
		httpConfig:     httpConfig,
	}
}

func envDuration(key, fallback string) time.Duration {
	d, err := time.ParseDuration(mainflux.Env(key, fallback))
	if err != nil {
		log.Fatalf("Invalid %s value: %s", key, err.Error())
	}

	return d
}

func envBool(key, fallback string) bool {
	b, err := strconv.ParseBool(mainflux.Env(key, fallback))
	if err != nil {
		log.Fatalf("Invalid %s value: %s", key, err.Error())
	}

	return b
}

func newService(writer forwarder.Writer, format string, logger logger.Logger) (forwarder.Service, error) {
	svc, err := forwarder.New(writer, format)
	if err != nil {
		return nil, err
	}

	svc = api.LoggingMiddleware(svc, logger)
	svc = api.MetricsMiddleware(
		svc,
		kitprometheus.NewCounterFrom(stdprometheus.CounterOpts{
			Namespace: "kafka",
			Subsystem: "message_forwarder",
			Name:      "request_count",
			Help:      "Number of requests received.",
		}, []string{"method"}),
		kitprometheus.NewSummaryFrom(stdprometheus.SummaryOpts{
			Namespace: "kafka",
			Subsystem: "message_forwarder",
			Name:      "request_latency_microseconds",
			Help:      "Total duration of requests in microseconds.",
		}, []string{"method"}),
	)

	return svc, nil
}
