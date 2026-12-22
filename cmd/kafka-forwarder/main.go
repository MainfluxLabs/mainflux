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
	"github.com/MainfluxLabs/mainflux/kafka-forwarder/events"
	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/clients"
	clientsgrpc "github.com/MainfluxLabs/mainflux/pkg/clients/grpc"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	mfevents "github.com/MainfluxLabs/mainflux/pkg/events"
	"github.com/MainfluxLabs/mainflux/pkg/jaeger"
	"github.com/MainfluxLabs/mainflux/pkg/messaging/nats"
	"github.com/MainfluxLabs/mainflux/pkg/servers"
	servershttp "github.com/MainfluxLabs/mainflux/pkg/servers/http"
	thingsapi "github.com/MainfluxLabs/mainflux/things/api/grpc"
	kitprometheus "github.com/go-kit/kit/metrics/prometheus"
	stdprometheus "github.com/prometheus/client_golang/prometheus"
	"golang.org/x/sync/errgroup"
)

const (
	svcName      = "kafka-forwarder"
	stopWaitTime = 5 * time.Second

	defLogLevel               = "error"
	defBrokerURL              = "nats://localhost:4222"
	defNATSJetStreamMaxAge    = "168h"
	defNATSJetStreamMaxBytes  = "8589934592"
	defHTTPPort               = "9035"
	defJaegerURL              = ""
	defClientTLS              = "false"
	defCACerts                = ""
	defThingsGRPCURL          = "localhost:8183"
	defThingsGRPCTimeout      = "1s"
	defBrokers                = "localhost:9092"
	defTopicPrefix            = "mainflux.messages"
	defTopicPartitions        = "-1"
	defTopicReplicationFactor = "-1"
	defOrgs                   = ""
	defFormat                 = forwarder.FormatJSON
	defBatchSize              = "100"
	defBatchTimeout           = "100ms"
	defRetryDelay             = "5s"
	defWriteTimeout           = "10s"
	defDialTimeout            = "10s"
	defSASLMechanism          = forwarder.SASLNone
	defUsername               = ""
	defPassword               = ""
	defKafkaTLS               = "false"
	defKafkaCACerts           = ""
	defKafkaTLSSkipVerify     = "false"
	defESURL                  = "redis://localhost:6379/0"

	envBrokerURL              = "MF_BROKER_URL"
	envNATSJetStreamMaxAge    = "MF_NATS_JETSTREAM_MAX_AGE"
	envNATSJetStreamMaxBytes  = "MF_NATS_JETSTREAM_MAX_BYTES"
	envLogLevel               = "MF_KAFKA_FORWARDER_LOG_LEVEL"
	envHTTPPort               = "MF_KAFKA_FORWARDER_HTTP_PORT"
	envJaegerURL              = "MF_JAEGER_URL"
	envClientTLS              = "MF_KAFKA_FORWARDER_CLIENT_TLS"
	envCACerts                = "MF_KAFKA_FORWARDER_CA_CERTS"
	envThingsGRPCURL          = "MF_THINGS_GRPC_URL"
	envThingsGRPCTimeout      = "MF_THINGS_GRPC_TIMEOUT"
	envBrokers                = "MF_KAFKA_FORWARDER_BROKERS"
	envTopicPrefix            = "MF_KAFKA_FORWARDER_TOPIC_PREFIX"
	envTopicPartitions        = "MF_KAFKA_FORWARDER_TOPIC_PARTITIONS"
	envTopicReplicationFactor = "MF_KAFKA_FORWARDER_TOPIC_REPLICATION_FACTOR"
	envOrgs                   = "MF_KAFKA_FORWARDER_ORGS"
	envFormat                 = "MF_KAFKA_FORWARDER_FORMAT"
	envBatchSize              = "MF_KAFKA_FORWARDER_BATCH_SIZE"
	envBatchTimeout           = "MF_KAFKA_FORWARDER_BATCH_TIMEOUT"
	envRetryDelay             = "MF_KAFKA_FORWARDER_RETRY_DELAY"
	envWriteTimeout           = "MF_KAFKA_FORWARDER_WRITE_TIMEOUT"
	envDialTimeout            = "MF_KAFKA_FORWARDER_DIAL_TIMEOUT"
	envSASLMechanism          = "MF_KAFKA_FORWARDER_SASL_MECHANISM"
	envUsername               = "MF_KAFKA_FORWARDER_USERNAME"
	envPassword               = "MF_KAFKA_FORWARDER_PASSWORD"
	envKafkaTLS               = "MF_KAFKA_FORWARDER_KAFKA_TLS"
	envKafkaCACerts           = "MF_KAFKA_FORWARDER_KAFKA_CA_CERTS"
	envKafkaTLSSkipVerify     = "MF_KAFKA_FORWARDER_KAFKA_TLS_SKIP_VERIFY"
	envESURL                  = "MF_KAFKA_FORWARDER_ES_URL"
)

type config struct {
	httpConfig        servers.Config
	brokerURL         string
	jetStreamConfig   nats.StreamConfig
	logLevel          string
	jaegerURL         string
	thingsConfig      clients.Config
	thingsGRPCTimeout time.Duration
	routing           forwarder.Routing
	kafkaConfig       forwarder.Config
	consumerConfig    forwarder.ConsumerConfig
	esURL             string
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

	creator, err := forwarder.NewTopicCreator(cfg.kafkaConfig)
	if err != nil {
		logger.Error(fmt.Sprintf("Failed to create Kafka topic creator: %s", err))
		os.Exit(1)
	}

	thingsTracer, thingsCloser := jaeger.Init("kafka_forwarder_things", cfg.jaegerURL, logger)
	defer thingsCloser.Close()

	thingsConn := clientsgrpc.Connect(cfg.thingsConfig, logger)
	defer thingsConn.Close()

	things := thingsapi.NewClient(thingsConn, thingsTracer, cfg.thingsGRPCTimeout)

	svc, err := newService(writer, creator, things, cfg.routing, logger)
	if err != nil {
		logger.Error(fmt.Sprintf("Failed to create Kafka forwarder: %s", err))
		os.Exit(1)
	}

	sub, err := nats.NewPullSubscriber(cfg.brokerURL, nats.SubjectKafka, svcName, 2*forwarder.MaxWriteTime(cfg.kafkaConfig), cfg.jetStreamConfig)
	if err != nil {
		logger.Error(fmt.Sprintf("Failed to connect to message broker: %s", err))
		os.Exit(1)
	}
	defer sub.Close()

	g.Go(func() error {
		forwarder.Consume(ctx, sub, svc, cfg.consumerConfig, logger)
		return nil
	})

	g.Go(func() error {
		return subscribeToThingsES(ctx, svc, cfg, logger)
	})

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
	batchSize := envInt(envBatchSize, defBatchSize)

	kafkaConfig := forwarder.Config{
		Brokers:                strings.Split(mainflux.Env(envBrokers, defBrokers), ","),
		BatchSize:              batchSize,
		WriteTimeout:           envDuration(envWriteTimeout, defWriteTimeout),
		DialTimeout:            envDuration(envDialTimeout, defDialTimeout),
		TopicPartitions:        envInt(envTopicPartitions, defTopicPartitions),
		TopicReplicationFactor: envInt(envTopicReplicationFactor, defTopicReplicationFactor),
		SASLMechanism:          mainflux.Env(envSASLMechanism, defSASLMechanism),
		Username:               mainflux.Env(envUsername, defUsername),
		Password:               mainflux.Env(envPassword, defPassword),
		ClientTLS:              envBool(envKafkaTLS, defKafkaTLS),
		CACerts:                mainflux.Env(envKafkaCACerts, defKafkaCACerts),
		TLSSkipVerify:          envBool(envKafkaTLSSkipVerify, defKafkaTLSSkipVerify),
	}

	routing := forwarder.Routing{
		Format:      mainflux.Env(envFormat, defFormat),
		TopicPrefix: mainflux.Env(envTopicPrefix, defTopicPrefix),
		Orgs:        strings.FieldsFunc(mainflux.Env(envOrgs, defOrgs), func(r rune) bool { return r == ',' || r == ' ' }),
	}

	thingsConfig := clients.Config{
		ClientTLS:  envBool(envClientTLS, defClientTLS),
		CaCerts:    mainflux.Env(envCACerts, defCACerts),
		URL:        mainflux.Env(envThingsGRPCURL, defThingsGRPCURL),
		ClientName: clients.Things,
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

	jetStreamMaxBytes, err := strconv.ParseInt(mainflux.Env(envNATSJetStreamMaxBytes, defNATSJetStreamMaxBytes), 10, 64)
	if err != nil {
		log.Fatalf("Invalid %s value: %s", envNATSJetStreamMaxBytes, err.Error())
	}

	return config{
		brokerURL:         mainflux.Env(envBrokerURL, defBrokerURL),
		jetStreamConfig:   nats.StreamConfig{MaxAge: envDuration(envNATSJetStreamMaxAge, defNATSJetStreamMaxAge), MaxBytes: jetStreamMaxBytes},
		logLevel:          mainflux.Env(envLogLevel, defLogLevel),
		jaegerURL:         mainflux.Env(envJaegerURL, defJaegerURL),
		thingsConfig:      thingsConfig,
		thingsGRPCTimeout: envDuration(envThingsGRPCTimeout, defThingsGRPCTimeout),
		routing:           routing,
		kafkaConfig:       kafkaConfig,
		consumerConfig:    consumerConfig,
		httpConfig:        httpConfig,
		esURL:             mainflux.Env(envESURL, defESURL),
	}
}

func envInt(key, fallback string) int {
	i, err := strconv.Atoi(mainflux.Env(key, fallback))
	if err != nil {
		log.Fatalf("Invalid %s value: %s", key, err.Error())
	}

	return i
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

func subscribeToThingsES(ctx context.Context, svc forwarder.Service, cfg config, logger logger.Logger) error {
	subscriber, err := mfevents.NewSubscriber(mfevents.SubscriberConfig{
		URL:    cfg.esURL,
		Stream: mfevents.ThingsStream,
		Name:   svcName,
	}, logger)
	if err != nil {
		return err
	}

	defer func() {
		if err := subscriber.Close(); err != nil {
			logger.Error(fmt.Sprintf("Failed to close subscriber: %s", err))
		}
	}()

	return subscriber.Subscribe(ctx, events.NewEventHandler(svc))
}

func newService(writer forwarder.Writer, creator forwarder.TopicCreator, things forwarder.Things, routing forwarder.Routing, logger logger.Logger) (forwarder.Service, error) {
	svc, err := forwarder.New(writer, creator, things, routing, logger)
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
