//
// Copyright (c) 2019
// Mainflux
//
// SPDX-License-Identifier: Apache-2.0
//

package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	_ "time/tzdata"

	"github.com/MainfluxLabs/mainflux"
	authapi "github.com/MainfluxLabs/mainflux/auth/api/grpc"
	"github.com/MainfluxLabs/mainflux/downlinks"
	"github.com/MainfluxLabs/mainflux/downlinks/api"
	httpapi "github.com/MainfluxLabs/mainflux/downlinks/api/http"
	"github.com/MainfluxLabs/mainflux/downlinks/events"
	"github.com/MainfluxLabs/mainflux/downlinks/postgres"
	"github.com/MainfluxLabs/mainflux/downlinks/tracing"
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
	svcName      = "downlinks"
	stopWaitTime = 5 * time.Second

	defLogLevel              = "error"
	defDBHost                = "localhost"
	defDBPort                = "5432"
	defDBUser                = "mainflux"
	defDBPass                = "mainflux"
	defDB                    = svcName
	defDBSSLMode             = "disable"
	defDBSSLCert             = ""
	defDBSSLKey              = ""
	defDBSSLRootCert         = ""
	defClientTLS             = "false"
	defCACerts               = ""
	defHTTPPort              = "9025"
	defMetricsPort           = "9316"
	defJaegerURL             = ""
	defServerCert            = ""
	defServerKey             = ""
	defThingsGRPCURL         = "localhost:8183"
	defThingsGRPCTimeout     = "1s"
	defAuthGRPCURL           = "localhost:8181"
	defAuthGRPCTimeout       = "1s"
	defESURL                 = "redis://localhost:6379/0"
	defESStreamMaxLen        = "100000"
	defESBufferSize          = "10000"
	defBrokerURL             = "nats://localhost:4222"
	defNATSJetStreamMaxAge   = "168h"
	defNATSJetStreamMaxBytes = "8589934592"

	envLogLevel              = "MF_DOWNLINKS_LOG_LEVEL"
	envDBHost                = "MF_DOWNLINKS_DB_HOST"
	envDBPort                = "MF_DOWNLINKS_DB_PORT"
	envDBUser                = "MF_DOWNLINKS_DB_USER"
	envDBPass                = "MF_DOWNLINKS_DB_PASS"
	envDB                    = "MF_DOWNLINKS_DB"
	envDBSSLMode             = "MF_DOWNLINKS_DB_SSL_MODE"
	envDBSSLCert             = "MF_DOWNLINKS_DB_SSL_CERT"
	envDBSSLKey              = "MF_DOWNLINKS_DB_SSL_KEY"
	envDBSSLRootCert         = "MF_DOWNLINKS_DB_SSL_ROOT_CERT"
	envClientTLS             = "MF_DOWNLINKS_CLIENT_TLS"
	envCACerts               = "MF_DOWNLINKS_CA_CERTS"
	envHTTPPort              = "MF_DOWNLINKS_HTTP_PORT"
	envMetricsPort           = "MF_DOWNLINKS_METRICS_PORT"
	envServerCert            = "MF_DOWNLINKS_SERVER_CERT"
	envServerKey             = "MF_DOWNLINKS_SERVER_KEY"
	envJaegerURL             = "MF_JAEGER_URL"
	envThingsGRPCURL         = "MF_THINGS_GRPC_URL"
	envThingsGRPCTimeout     = "MF_THINGS_GRPC_TIMEOUT"
	envAuthGRPCURL           = "MF_AUTH_GRPC_URL"
	envAuthGRPCTimeout       = "MF_AUTH_GRPC_TIMEOUT"
	envESURL                 = "MF_DOWNLINKS_ES_URL"
	envESStreamMaxLen        = "MF_DOWNLINKS_ES_STREAM_MAXLEN"
	envESBufferSize          = "MF_DOWNLINKS_ES_BUFFER_SIZE"
	envBrokerURL             = "MF_BROKER_URL"
	envNATSJetStreamMaxAge   = "MF_NATS_JETSTREAM_MAX_AGE"
	envNATSJetStreamMaxBytes = "MF_NATS_JETSTREAM_MAX_BYTES"
)

type config struct {
	logLevel          string
	dbConfig          postgres.Config
	httpConfig        servers.Config
	metricsConfig     servers.Config
	thingsConfig      clients.Config
	authConfig        clients.Config
	jaegerURL         string
	thingsGRPCTimeout time.Duration
	authGRPCTimeout   time.Duration
	esURL             string
	esStreamMaxLen    int64
	esBufferSize      int
	brokerURL         string
	jetStreamConfig   nats.StreamConfig
}

func main() {
	cfg := loadConfig()
	ctx, cancel := context.WithCancel(context.Background())
	g, ctx := errgroup.WithContext(ctx)

	logger, err := logger.New(os.Stdout, cfg.logLevel)
	if err != nil {
		log.Fatal(err.Error())
	}

	downlinksTracer, downlinksCloser := jaeger.Init(svcName, cfg.jaegerURL, logger)
	defer downlinksCloser.Close()

	thingsTracer, thingsCloser := jaeger.Init("downlinks_things", cfg.jaegerURL, logger)
	defer thingsCloser.Close()

	thingsConn := clientsgrpc.Connect(cfg.thingsConfig, logger)
	defer thingsConn.Close()

	things := thingsapi.NewClient(thingsConn, thingsTracer, cfg.thingsGRPCTimeout)

	authTracer, authCloser := jaeger.Init("downlinks_auth", cfg.jaegerURL, logger)
	defer authCloser.Close()

	authConn := clientsgrpc.Connect(cfg.authConfig, logger)
	defer authConn.Close()

	auth := authapi.NewClient(authConn, authTracer, cfg.authGRPCTimeout)

	dbTracer, dbCloser := jaeger.Init("downlinks_db", cfg.jaegerURL, logger)
	defer dbCloser.Close()

	db := connectToDB(cfg.dbConfig, logger)
	defer db.Close()

	pub, err := nats.NewPublisher(cfg.brokerURL, cfg.jetStreamConfig)
	if err != nil {
		logger.Error(fmt.Sprintf("Failed to connect to message broker: %s", err))
		os.Exit(1)
	}
	defer pub.Close()

	eventPub, err := mfevents.NewPublisher(mfevents.PublisherConfig{
		URL:                  cfg.esURL,
		Stream:               mfevents.DownlinksStream,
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

	svc := newService(things, auth, pub, dbTracer, db, eventPub, logger)

	g.Go(func() error {
		return subscribeToThingsES(ctx, svc, cfg, logger)
	})

	g.Go(func() error {
		return servershttp.Start(ctx, httpapi.MakeHandler(downlinksTracer, svc, auth, logger), cfg.httpConfig, logger)
	})

	g.Go(func() error {
		return servershttp.StartMetrics(ctx, cfg.metricsConfig, logger)
	})

	g.Go(func() error {
		return svc.LoadAndScheduleTasks(ctx)
	})

	g.Go(func() error {
		if sig := errors.SignalHandler(ctx); sig != nil {
			cancel()
			logger.Info(fmt.Sprintf("Downlinks service shutdown by signal: %s", sig))
		}
		return nil
	})

	if err := g.Wait(); err != nil {
		logger.Error(fmt.Sprintf("Downlinks service terminated: %s", err))
	}
}

func loadConfig() config {
	tls, err := strconv.ParseBool(mainflux.Env(envClientTLS, defClientTLS))
	if err != nil {
		log.Fatalf("Invalid value passed for %s\n", envClientTLS)
	}

	thingsGRPCTimeout, err := time.ParseDuration(mainflux.Env(envThingsGRPCTimeout, defThingsGRPCTimeout))
	if err != nil {
		log.Fatalf("Invalid %s value: %s", envThingsGRPCTimeout, err.Error())
	}

	authGRPCTimeout, err := time.ParseDuration(mainflux.Env(envAuthGRPCTimeout, defAuthGRPCTimeout))
	if err != nil {
		log.Fatalf("Invalid %s value: %s", envAuthGRPCTimeout, err.Error())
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

	thingsConfig := clients.Config{
		ClientTLS:  tls,
		CaCerts:    mainflux.Env(envCACerts, defCACerts),
		URL:        mainflux.Env(envThingsGRPCURL, defThingsGRPCURL),
		ClientName: clients.Things,
	}

	authConfig := clients.Config{
		ClientTLS:  tls,
		CaCerts:    mainflux.Env(envCACerts, defCACerts),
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
		dbConfig:          dbConfig,
		httpConfig:        httpConfig,
		metricsConfig:     metricsConfig,
		thingsConfig:      thingsConfig,
		authConfig:        authConfig,
		brokerURL:         mainflux.Env(envBrokerURL, defBrokerURL),
		jetStreamConfig:   nats.StreamConfig{MaxAge: jetStreamMaxAge, MaxBytes: jetStreamMaxBytes},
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

func subscribeToThingsES(ctx context.Context, svc downlinks.Service, cfg config, logger logger.Logger) error {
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

func newService(ts domain.ThingsClient, ac domain.AuthClient, pub downlinks.Publisher, dbTracer opentracing.Tracer, db *sqlx.DB, eventPub mfevents.Publisher, logger logger.Logger) downlinks.Service {
	database := dbutil.NewDatabase(db)
	downlinksRepo := postgres.NewDownlinkRepository(database)
	downlinksRepo = tracing.DownlinkRepositoryMiddleware(dbTracer, downlinksRepo)
	idProvider := uuid.New()
	svc := downlinks.New(ts, ac, pub, downlinksRepo, idProvider, logger)
	svc = events.NewEventStoreMiddleware(svc, ts, eventPub)
	svc = api.LoggingMiddleware(svc, logger)
	svc = api.MetricsMiddleware(
		svc,
		kitprometheus.NewCounterFrom(stdprometheus.CounterOpts{
			Namespace: "downlinks",
			Subsystem: "api",
			Name:      "request_count",
			Help:      "Number of requests received.",
		}, []string{"method"}),
		kitprometheus.NewSummaryFrom(stdprometheus.SummaryOpts{
			Namespace: "downlinks",
			Subsystem: "api",
			Name:      "request_latency_microseconds",
			Help:      "Total duration of requests in microseconds.",
		}, []string{"method"}),
	)

	return svc
}
