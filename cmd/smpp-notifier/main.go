// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/MainfluxLabs/mainflux"
	authapi "github.com/MainfluxLabs/mainflux/auth/api/grpc"
	"github.com/MainfluxLabs/mainflux/consumers"
	"github.com/MainfluxLabs/mainflux/consumers/notifiers"
	"github.com/MainfluxLabs/mainflux/consumers/notifiers/api"
	httpapi "github.com/MainfluxLabs/mainflux/consumers/notifiers/api/http"
	"github.com/MainfluxLabs/mainflux/consumers/notifiers/events"
	"github.com/MainfluxLabs/mainflux/consumers/notifiers/postgres"
	mfsmpp "github.com/MainfluxLabs/mainflux/consumers/notifiers/smpp"
	"github.com/MainfluxLabs/mainflux/consumers/notifiers/tracing"
	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/clients"
	clientsgrpc "github.com/MainfluxLabs/mainflux/pkg/clients/grpc"
	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	mfevents "github.com/MainfluxLabs/mainflux/pkg/events"
	"github.com/MainfluxLabs/mainflux/pkg/jaeger"
	"github.com/MainfluxLabs/mainflux/pkg/messaging/nats"
	"github.com/MainfluxLabs/mainflux/pkg/servers"
	servershttp "github.com/MainfluxLabs/mainflux/pkg/servers/http"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	thingsapi "github.com/MainfluxLabs/mainflux/things/api/grpc"
	kitprometheus "github.com/go-kit/kit/metrics/prometheus"
	"github.com/jmoiron/sqlx"
	"github.com/opentracing/opentracing-go"
	stdprometheus "github.com/prometheus/client_golang/prometheus"
	"golang.org/x/sync/errgroup"
)

const (
	svcName      = "smpp-notifier"
	stopWaitTime = 5 * time.Second

	defLogLevel              = "error"
	defSourceAddr            = ""
	defJaegerURL             = ""
	defBrokerURL             = "nats://localhost:4222"
	defNATSJetStreamMaxAge   = "168h"
	defNATSJetStreamMaxBytes = "8589934592"
	defDBHost                = "localhost"
	defDBPort                = "5432"
	defDBUser                = "mainflux"
	defDBPass                = "mainflux"
	defDB                    = "smpp-notifiers"
	defDBSSLMode             = "disable"
	defDBSSLCert             = ""
	defDBSSLKey              = ""
	defDBSSLRootCert         = ""
	defThingsTLS             = "false"
	defThingsCACerts         = ""
	defHTTPPort              = "9024"
	defMetricsPort           = "9315"
	defServerCert            = ""
	defServerKey             = ""
	defThingsGRPCURL         = "localhost:8183"
	defThingsGRPCTimeout     = "1s"
	defAuthGRPCURL           = "localhost:8181"
	defAuthGRPCTimeout       = "1s"
	defESURL                 = "redis://localhost:6379/0"
	defESStreamMaxLen        = "100000"
	defESBufferSize          = "10000"

	defSMPPAddress    = ""
	defSMPPUsername   = ""
	defSMPPPassword   = ""
	defSMPPSystemType = ""
	defSMPPSrcAddrTON = "0"
	defSMPPDstAddrTON = "0"
	defSMPPSrcAddrNPI = "0"
	defSMPPDstAddrNPI = "0"

	envLogLevel              = "MF_SMPP_NOTIFIER_LOG_LEVEL"
	envSourceAddr            = "MF_SMPP_NOTIFIER_SOURCE_ADDR"
	envJaegerURL             = "MF_JAEGER_URL"
	envBrokerURL             = "MF_BROKER_URL"
	envNATSJetStreamMaxAge   = "MF_NATS_JETSTREAM_MAX_AGE"
	envNATSJetStreamMaxBytes = "MF_NATS_JETSTREAM_MAX_BYTES"
	envDBHost                = "MF_SMPP_NOTIFIER_DB_HOST"
	envDBPort                = "MF_SMPP_NOTIFIER_DB_PORT"
	envDBUser                = "MF_SMPP_NOTIFIER_DB_USER"
	envDBPass                = "MF_SMPP_NOTIFIER_DB_PASS"
	envDB                    = "MF_SMPP_NOTIFIER_DB"
	envDBSSLMode             = "MF_SMPP_NOTIFIER_DB_SSL_MODE"
	envDBSSLCert             = "MF_SMPP_NOTIFIER_DB_SSL_CERT"
	envDBSSLKey              = "MF_SMPP_NOTIFIER_DB_SSL_KEY"
	envDBSSLRootCert         = "MF_SMPP_NOTIFIER_DB_SSL_ROOT_CERT"
	envThingsTLS             = "MF_SMPP_NOTIFIER_THINGS_TLS"
	envThingsCACerts         = "MF_SMPP_NOTIFIER_THINGS_CA_CERTS"
	envHTTPPort              = "MF_SMPP_NOTIFIER_PORT"
	envMetricsPort           = "MF_SMPP_NOTIFIER_METRICS_PORT"
	envServerCert            = "MF_SMPP_NOTIFIER_SERVER_CERT"
	envServerKey             = "MF_SMPP_NOTIFIER_SERVER_KEY"
	envThingsGRPCURL         = "MF_THINGS_GRPC_URL"
	envThingsGRPCTimeout     = "MF_THINGS_GRPC_TIMEOUT"
	envAuthGRPCURL           = "MF_AUTH_GRPC_URL"
	envAuthGRPCTimeout       = "MF_AUTH_GRPC_TIMEOUT"
	envESURL                 = "MF_SMPP_NOTIFIER_ES_URL"
	envESStreamMaxLen        = "MF_SMPP_NOTIFIER_ES_STREAM_MAXLEN"
	envESBufferSize          = "MF_SMPP_NOTIFIER_ES_BUFFER_SIZE"

	envSMPPAddress    = "MF_SMPP_ADDRESS"
	envSMPPUsername   = "MF_SMPP_USERNAME"
	envSMPPPassword   = "MF_SMPP_PASSWORD"
	envSMPPSystemType = "MF_SMPP_SYSTEM_TYPE"
	envSMPPSrcAddrTON = "MF_SMPP_SRC_ADDR_TON"
	envSMPPDstAddrTON = "MF_SMPP_DST_ADDR_TON"
	envSMPPSrcAddrNPI = "MF_SMPP_SRC_ADDR_NPI"
	envSMPPDstAddrNPI = "MF_SMPP_DST_ADDR_NPI"
)

type config struct {
	brokerURL         string
	jetStreamConfig   nats.StreamConfig
	logLevel          string
	dbConfig          postgres.Config
	httpConfig        servers.Config
	metricsConfig     servers.Config
	thingsConfig      clients.Config
	authConfig        clients.Config
	smppConf          mfsmpp.Config
	from              string
	jaegerURL         string
	thingsGRPCTimeout time.Duration
	authGRPCTimeout   time.Duration
	esURL             string
	esStreamMaxLen    int64
	esBufferSize      int
}

func main() {
	cfg := loadConfig()
	ctx, cancel := context.WithCancel(context.Background())
	g, ctx := errgroup.WithContext(ctx)

	logger, err := logger.New(os.Stdout, cfg.logLevel)
	if err != nil {
		log.Fatal(err)
	}

	db := connectToDB(cfg.dbConfig, logger)
	defer db.Close()

	pubSub, err := nats.NewPubSub(cfg.brokerURL, svcName, cfg.jetStreamConfig, logger)
	if err != nil {
		logger.Error(fmt.Sprintf("Failed to connect to message broker: %s", err))
		os.Exit(1)
	}
	defer pubSub.Close()

	notifiersTracer, notifiersCloser := jaeger.Init(svcName, cfg.jaegerURL, logger)
	defer notifiersCloser.Close()

	thingsTracer, thingsCloser := jaeger.Init("smpp_things", cfg.jaegerURL, logger)
	defer thingsCloser.Close()

	thConn := clientsgrpc.Connect(cfg.thingsConfig, logger)
	defer thConn.Close()

	tc := thingsapi.NewClient(thConn, thingsTracer, cfg.thingsGRPCTimeout)

	authTracer, authCloser := jaeger.Init("smpp_auth", cfg.jaegerURL, logger)
	defer authCloser.Close()

	authConn := clientsgrpc.Connect(cfg.authConfig, logger)
	defer authConn.Close()

	auth := authapi.NewClient(authConn, authTracer, cfg.authGRPCTimeout)

	dbTracer, dbCloser := jaeger.Init("smpp_db", cfg.jaegerURL, logger)
	defer dbCloser.Close()

	eventPub, err := mfevents.NewPublisher(mfevents.PublisherConfig{
		URL:                  cfg.esURL,
		Stream:               mfevents.SMPPNotifierStream,
		MaxLen:               cfg.esStreamMaxLen,
		BufferSize:           cfg.esBufferSize,
		DrainInitialInterval: mfevents.DefDrainInitialInterval,
		DrainMaxBackoff:      mfevents.DefDrainMaxBackoff,
		ShutdownDrainTimeout: mfevents.DefShutdownDrainTimeout,
	}, logger)
	if err != nil {
		logger.Error(fmt.Sprintf("Failed to initialise event publisher: %s", err))
		os.Exit(1)
	}
	defer func() {
		if err := eventPub.Close(); err != nil {
			logger.Error(fmt.Sprintf("Failed to close event publisher: %s", err))
		}
	}()

	svc := newService(cfg, logger, dbTracer, db, tc, eventPub)

	if err = consumers.Notifications(svcName, pubSub, svc, nats.SubjectSmpp); err != nil {
		logger.Error(fmt.Sprintf("Failed to create SMPP notifier: %s", err))
	}

	g.Go(func() error {
		return servershttp.Start(ctx, httpapi.MakeHandler(notifiersTracer, svc, auth, logger), cfg.httpConfig, logger)
	})

	g.Go(func() error {
		return servershttp.StartMetrics(ctx, cfg.metricsConfig, logger)
	})

	g.Go(func() error {
		return subscribeToThingsES(ctx, svc, cfg, logger)
	})

	g.Go(func() error {
		if sig := errors.SignalHandler(ctx); sig != nil {
			cancel()
			logger.Info(fmt.Sprintf("SMPP notifier service shutdown by signal: %s", sig))
		}
		return nil
	})

	if err := g.Wait(); err != nil {
		logger.Error(fmt.Sprintf("SMPP notifier service terminated: %s", err))
	}

}

func loadConfig() config {
	thingsGRPCTimeout, err := time.ParseDuration(mainflux.Env(envThingsGRPCTimeout, defThingsGRPCTimeout))
	if err != nil {
		log.Fatalf("Invalid %s value: %s", envThingsGRPCTimeout, err.Error())
	}

	thingsTLS, err := strconv.ParseBool(mainflux.Env(envThingsTLS, defThingsTLS))
	if err != nil {
		log.Fatalf("Invalid value passed for %s\n", envThingsTLS)
	}

	saton, err := strconv.ParseUint(mainflux.Env(envSMPPSrcAddrTON, defSMPPSrcAddrTON), 10, 8)
	if err != nil {
		log.Fatalf("Invalid value passed for %s", envSMPPSrcAddrTON)
	}
	daton, err := strconv.ParseUint(mainflux.Env(envSMPPDstAddrTON, defSMPPDstAddrTON), 10, 8)
	if err != nil {
		log.Fatalf("Invalid value passed for %s", envSMPPDstAddrTON)
	}
	sanpi, err := strconv.ParseUint(mainflux.Env(envSMPPSrcAddrNPI, defSMPPSrcAddrNPI), 10, 8)
	if err != nil {
		log.Fatalf("Invalid value passed for %s", envSMPPSrcAddrNPI)
	}
	danpi, err := strconv.ParseUint(mainflux.Env(envSMPPDstAddrNPI, defSMPPDstAddrNPI), 10, 8)
	if err != nil {
		log.Fatalf("Invalid value passed for %s", envSMPPDstAddrNPI)
	}

	smppConf := mfsmpp.Config{
		Address:       mainflux.Env(envSMPPAddress, defSMPPAddress),
		Username:      mainflux.Env(envSMPPUsername, defSMPPUsername),
		Password:      mainflux.Env(envSMPPPassword, defSMPPPassword),
		SystemType:    mainflux.Env(envSMPPSystemType, defSMPPSystemType),
		SourceAddrTON: uint8(saton),
		DestAddrTON:   uint8(daton),
		SourceAddrNPI: uint8(sanpi),
		DestAddrNPI:   uint8(danpi),
	}

	dbConfig := postgres.Config{
		Host:        mainflux.Env(envDBHost, defDBHost),
		Port:        mainflux.Env(envDBPort, defDBPort),
		User:        mainflux.Env(envDBUser, defDBUser),
		Pass:        mainflux.Env(envDBPass, defDBPass),
		Name:        mainflux.Env(envDB, defDB),
		SSLMode:     mainflux.Env(envDBSSLMode, defDBSSLMode),
		SSLCert:     mainflux.Env(envDBSSLCert, defDBSSLCert),
		SSLKey:      mainflux.Env(envDBSSLKey, defDBSSLKey),
		SSLRootCert: mainflux.Env(envDBSSLRootCert, defDBSSLRootCert),
	}

	httpConfig := servers.Config{
		ServerName:   svcName,
		ServerCert:   mainflux.Env(envServerCert, defServerCert),
		ServerKey:    mainflux.Env(envServerKey, defServerKey),
		Port:         mainflux.Env(envHTTPPort, defHTTPPort),
		StopWaitTime: stopWaitTime,
	}

	metricsConfig := servers.Config{
		ServerName:   svcName + " metrics",
		Port:         mainflux.Env(envMetricsPort, defMetricsPort),
		StopWaitTime: stopWaitTime,
	}

	authGRPCTimeout, err := time.ParseDuration(mainflux.Env(envAuthGRPCTimeout, defAuthGRPCTimeout))
	if err != nil {
		log.Fatalf("Invalid %s value: %s", envAuthGRPCTimeout, err.Error())
	}

	thingsConfig := clients.Config{
		ClientTLS:  thingsTLS,
		CaCerts:    mainflux.Env(envThingsCACerts, defThingsCACerts),
		URL:        mainflux.Env(envThingsGRPCURL, defThingsGRPCURL),
		ClientName: clients.Things,
	}

	authConfig := clients.Config{
		ClientTLS:  thingsTLS,
		CaCerts:    mainflux.Env(envThingsCACerts, defThingsCACerts),
		URL:        mainflux.Env(envAuthGRPCURL, defAuthGRPCURL),
		ClientName: clients.Auth,
	}

	esStreamMaxLen, err := strconv.ParseInt(
		mainflux.Env(envESStreamMaxLen, defESStreamMaxLen), 10, 64,
	)
	if err != nil {
		log.Fatalf("Invalid %s value: %s", envESStreamMaxLen, err.Error())
	}

	esBufferSize, err := strconv.Atoi(mainflux.Env(envESBufferSize, defESBufferSize))
	if err != nil {
		log.Fatalf("Invalid %s value: %s", envESBufferSize, err.Error())
	}

	jetStreamMaxAge, err := time.ParseDuration(mainflux.Env(envNATSJetStreamMaxAge, defNATSJetStreamMaxAge))
	if err != nil {
		log.Fatalf("Invalid %s value: %s", envNATSJetStreamMaxAge, err.Error())
	}

	jetStreamMaxBytes, err := strconv.ParseInt(mainflux.Env(envNATSJetStreamMaxBytes, defNATSJetStreamMaxBytes), 10, 64)
	if err != nil {
		log.Fatalf("Invalid %s value: %s", envNATSJetStreamMaxBytes, err.Error())
	}

	return config{
		logLevel:          mainflux.Env(envLogLevel, defLogLevel),
		brokerURL:         mainflux.Env(envBrokerURL, defBrokerURL),
		jetStreamConfig:   nats.StreamConfig{MaxAge: jetStreamMaxAge, MaxBytes: jetStreamMaxBytes},
		smppConf:          smppConf,
		dbConfig:          dbConfig,
		httpConfig:        httpConfig,
		metricsConfig:     metricsConfig,
		thingsConfig:      thingsConfig,
		authConfig:        authConfig,
		from:              mainflux.Env(envSourceAddr, defSourceAddr),
		jaegerURL:         mainflux.Env(envJaegerURL, defJaegerURL),
		thingsGRPCTimeout: thingsGRPCTimeout,
		authGRPCTimeout:   authGRPCTimeout,
		esURL:             mainflux.Env(envESURL, defESURL),
		esStreamMaxLen:    esStreamMaxLen,
		esBufferSize:      esBufferSize,
	}

}

func connectToDB(dbConfig postgres.Config, logger logger.Logger) *sqlx.DB {
	db, err := postgres.Connect(dbConfig)
	if err != nil {
		logger.Error(fmt.Sprintf("Failed to connect to postgres: %s", err))
		os.Exit(1)
	}
	return db
}

func subscribeToThingsES(ctx context.Context, svc notifiers.Service, cfg config, logger logger.Logger) error {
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

	handler := events.NewEventHandler(svc)

	return subscriber.Subscribe(ctx, handler)
}

func newService(c config, logger logger.Logger, dbTracer opentracing.Tracer, db *sqlx.DB, tc domain.ThingsClient, eventPub mfevents.Publisher) notifiers.Service {
	idp := uuid.New()
	database := dbutil.NewDatabase(db)

	notifier := mfsmpp.New(c.smppConf, c.from)
	notifierRepo := postgres.NewNotifierRepository(database)
	notifierRepo = tracing.NotifierRepositoryMiddleware(dbTracer, notifierRepo)
	svc := notifiers.New(idp, notifier, notifierRepo, tc)
	svc = events.NewEventStoreMiddleware(svc, tc, eventPub)
	svc = api.LoggingMiddleware(svc, logger)
	svc = api.MetricsMiddleware(
		svc,
		kitprometheus.NewCounterFrom(stdprometheus.CounterOpts{
			Namespace: "notifier",
			Subsystem: "smpp",
			Name:      "request_count",
			Help:      "Number of requests received.",
		}, []string{"method"}),
		kitprometheus.NewSummaryFrom(stdprometheus.SummaryOpts{
			Namespace: "notifier",
			Subsystem: "smpp",
			Name:      "request_latency_microseconds",
			Help:      "Total duration of requests in microseconds.",
		}, []string{"method"}),
	)

	return svc
}
