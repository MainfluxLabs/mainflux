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

	"github.com/MainfluxLabs/mainflux"
	authapi "github.com/MainfluxLabs/mainflux/auth/api/grpc"
	"github.com/MainfluxLabs/mainflux/filestore"
	"github.com/MainfluxLabs/mainflux/filestore/api"
	httpapi "github.com/MainfluxLabs/mainflux/filestore/api/http"
	"github.com/MainfluxLabs/mainflux/filestore/events"
	"github.com/MainfluxLabs/mainflux/filestore/postgres"
	"github.com/MainfluxLabs/mainflux/filestore/store"
	"github.com/MainfluxLabs/mainflux/filestore/tracing"
	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/clients"
	clientsgrpc "github.com/MainfluxLabs/mainflux/pkg/clients/grpc"
	domain "github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	mfevents "github.com/MainfluxLabs/mainflux/pkg/events"
	"github.com/MainfluxLabs/mainflux/pkg/jaeger"
	"github.com/MainfluxLabs/mainflux/pkg/servers"
	servershttp "github.com/MainfluxLabs/mainflux/pkg/servers/http"
	thingsapi "github.com/MainfluxLabs/mainflux/things/api/grpc"
	kitprometheus "github.com/go-kit/kit/metrics/prometheus"
	"github.com/jmoiron/sqlx"
	"github.com/opentracing/opentracing-go"
	stdprometheus "github.com/prometheus/client_golang/prometheus"
	"golang.org/x/sync/errgroup"
)

const (
	svcName      = "filestore"
	stopWaitTime = 5 * time.Second

	defLogLevel          = "error"
	defHTTPPort          = "9024"
	defMetricsPort       = "9312"
	defJaegerURL         = ""
	defServerCert        = ""
	defServerKey         = ""
	defCACerts           = ""
	defThingsGRPCURL     = "localhost:8183"
	defThingsGRPCTimeout = "1s"
	defAuthGRPCURL       = "localhost:8181"
	defAuthGRPCTimeout   = "1s"
	defClientTLS         = "false"
	defDBHost            = "localhost"
	defDBPort            = "5432"
	defDBUser            = "mainflux"
	defDBPass            = "mainflux"
	defDB                = svcName
	defDBSSLMode         = "disable"
	defDBSSLCert         = ""
	defDBSSLKey          = ""
	defDBSSLRootCert     = ""
	defESURL             = "redis://localhost:6379/0"
	defESStreamMaxLen    = "100000"
	defESBufferSize      = "10000"
	defFilesPath         = "files"
	defUploadLimitMiB    = "1024"
	maxUploadLimitMiB    = "1024"
	defBackend           = "local"
	defSeaweedURL        = "http://localhost:8888"
	defSeaweedPrefix     = "filestore"
	defSeaweedTimeout    = "30s"
	defSeaweedChunkMiB   = "4"
	maxSeaweedChunkMiB   = "256"

	envDBHost            = "MF_FILESTORE_DB_HOST"
	envDBPort            = "MF_FILESTORE_DB_PORT"
	envDBUser            = "MF_FILESTORE_DB_USER"
	envDBPass            = "MF_FILESTORE_DB_PASS"
	envDB                = "MF_FILESTORE_DB"
	envDBSSLMode         = "MF_FILESTORE_DB_SSL_MODE"
	envDBSSLCert         = "MF_FILESTORE_DB_SSL_CERT"
	envDBSSLKey          = "MF_FILESTORE_DB_SSL_KEY"
	envDBSSLRootCert     = "MF_FILESTORE_DB_SSL_ROOT_CERT"
	envLogLevel          = "MF_FILESTORE_LOG_LEVEL"
	envHTTPPort          = "MF_FILESTORE_HTTP_PORT"
	envMetricsPort       = "MF_FILESTORE_METRICS_PORT"
	envServerCert        = "MF_FILESTORE_SERVER_CERT"
	envServerKey         = "MF_FILESTORE_SERVER_KEY"
	envJaegerURL         = "MF_JAEGER_URL"
	envCACerts           = "MF_FILESTORE_CA_CERTS"
	envClientTLS         = "MF_FILESTORE_CLIENT_TLS"
	envThingsGRPCURL     = "MF_THINGS_GRPC_URL"
	envThingsGRPCTimeout = "MF_THINGS_GRPC_TIMEOUT"
	envAuthGRPCURL       = "MF_AUTH_GRPC_URL"
	envAuthGRPCTimeout   = "MF_AUTH_GRPC_TIMEOUT"
	envESURL             = "MF_FILESTORE_ES_URL"
	envESStreamMaxLen    = "MF_FILESTORE_ES_STREAM_MAXLEN"
	envESBufferSize      = "MF_FILESTORE_ES_BUFFER_SIZE"
	envSeaweedTimeout    = "MF_FILESTORE_SEAWEED_TIMEOUT"
	envSeaweedChunkMiB   = "MF_FILESTORE_SEAWEED_CHUNK_MIB"
	envSeaweedPrefix     = "MF_FILESTORE_SEAWEED_PREFIX"
	envBackend           = "MF_FILESTORE_BACKEND"
	envSeaweedURL        = "MF_FILESTORE_SEAWEED_URL"
	envFilesPath         = "MF_FILESTORE_FILES_PATH"
	envUploadLimitMiB    = "MF_FILESTORE_UPLOAD_LIMIT_MIB"
)

type config struct {
	logLevel          string
	jaegerURL         string
	thingsGRPCTimeout time.Duration
	authGRPCTimeout   time.Duration
	dbConfig          postgres.Config
	httpConfig        servers.Config
	metricsConfig     servers.Config
	thingsConfig      clients.Config
	authConfig        clients.Config
	esURL             string
	esStreamMaxLen    int64
	esBufferSize      int
	store             storeConfig
	uploadLimitMiB    int
}

type storeConfig struct {
	backend         string
	filesPath       string
	seaweedURL      string
	seaweedPrefix   string
	seaweedTimeout  time.Duration
	seaweedChunkMiB int
}

func main() {
	cfg := loadConfig()
	ctx, cancel := context.WithCancel(context.Background())
	g, ctx := errgroup.WithContext(ctx)

	logger, err := logger.New(os.Stdout, cfg.logLevel)
	if err != nil {
		log.Fatal(err)
	}

	// Create temp dir to support uploading large files
	tempDir := os.TempDir()
	if err := os.MkdirAll(tempDir, 1777); err != nil {
		log.Fatalf("Failed to create temporary directory %s: %s", tempDir, err)
	}

	db := connectToDB(cfg.dbConfig, logger)
	defer db.Close()

	fileStoreTracer, fileStoreCloser := jaeger.Init(svcName, cfg.jaegerURL, logger)
	defer fileStoreCloser.Close()

	thingsTracer, thingsCloser := jaeger.Init("filestore_things", cfg.jaegerURL, logger)
	defer thingsCloser.Close()

	thingsConn := clientsgrpc.Connect(cfg.thingsConfig, logger)
	defer thingsConn.Close()

	things := thingsapi.NewClient(thingsConn, thingsTracer, cfg.thingsGRPCTimeout)

	authTracer, authCloser := jaeger.Init("filestore_auth", cfg.jaegerURL, logger)
	defer authCloser.Close()

	authConn := clientsgrpc.Connect(cfg.authConfig, logger)
	defer authConn.Close()

	auth := authapi.NewClient(authConn, authTracer, cfg.authGRPCTimeout)

	dbTracer, dbCloser := jaeger.Init("filestore_db", cfg.jaegerURL, logger)
	defer dbCloser.Close()

	eventPub, err := mfevents.NewPublisher(mfevents.PublisherConfig{
		URL:                  cfg.esURL,
		Stream:               mfevents.FilestoreStream,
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

	svc := newService(things, dbTracer, db, cfg.store, eventPub, logger)

	g.Go(func() error {
		return subscribeToThingsES(ctx, svc, cfg, logger)
	})

	g.Go(func() error {
		return servershttp.Start(ctx, httpapi.MakeHandler(fileStoreTracer, svc, auth, cfg.uploadLimitMiB, logger), cfg.httpConfig, logger)
	})

	g.Go(func() error {
		return servershttp.StartMetrics(ctx, cfg.metricsConfig, logger)
	})

	g.Go(func() error {
		if sig := errors.SignalHandler(ctx); sig != nil {
			cancel()
			logger.Info(fmt.Sprintf("Filestore service shutdown by signal: %s", sig))
		}
		return nil
	})

	if err := g.Wait(); err != nil {
		logger.Error(fmt.Sprintf("Filestore service terminated: %s", err))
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

	maxUploadLimit, _ := strconv.Atoi(maxUploadLimitMiB)
	uploadLimitMiB, err := strconv.Atoi(mainflux.Env(envUploadLimitMiB, defUploadLimitMiB))
	if err != nil || uploadLimitMiB <= 0 || uploadLimitMiB > maxUploadLimit {
		log.Fatalf("Invalid %s: must be between 1 and %s", envUploadLimitMiB, maxUploadLimitMiB)
	}

	seaweedTimeout, err := time.ParseDuration(mainflux.Env(envSeaweedTimeout, defSeaweedTimeout))
	if err != nil {
		log.Fatalf("Invalid %s: %s", envSeaweedTimeout, err)
	}

	seaweedChunkMiB, err := strconv.Atoi(mainflux.Env(envSeaweedChunkMiB, defSeaweedChunkMiB))
	maxSeaweedChunk, _ := strconv.Atoi(maxSeaweedChunkMiB)
	maxChunkMiB := min(maxSeaweedChunk, uploadLimitMiB)
	if err != nil || seaweedChunkMiB <= 0 || seaweedChunkMiB > maxChunkMiB {
		log.Fatalf("Invalid %s: must be between 1 and %d", envSeaweedChunkMiB, maxChunkMiB)
	}

	storeConfig := storeConfig{
		backend:         mainflux.Env(envBackend, defBackend),
		filesPath:       mainflux.Env(envFilesPath, defFilesPath),
		seaweedURL:      mainflux.Env(envSeaweedURL, defSeaweedURL),
		seaweedPrefix:   mainflux.Env(envSeaweedPrefix, defSeaweedPrefix),
		seaweedTimeout:  seaweedTimeout,
		seaweedChunkMiB: seaweedChunkMiB,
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

	return config{
		logLevel:          mainflux.Env(envLogLevel, defLogLevel),
		jaegerURL:         mainflux.Env(envJaegerURL, defJaegerURL),
		thingsGRPCTimeout: thingsGRPCTimeout,
		authGRPCTimeout:   authGRPCTimeout,
		dbConfig:          dbConfig,
		httpConfig:        httpConfig,
		metricsConfig:     metricsConfig,
		thingsConfig:      thingsConfig,
		authConfig:        authConfig,
		esURL:             mainflux.Env(envESURL, defESURL),
		esStreamMaxLen:    esStreamMaxLen,
		esBufferSize:      esBufferSize,
		store:             storeConfig,
		uploadLimitMiB:    uploadLimitMiB,
	}
}

func buildStore(cfg storeConfig, logger logger.Logger) store.FileStore {
	switch cfg.backend {
	case "seaweedfs":
		fs, err := store.NewSeaweedFS(cfg.seaweedURL, cfg.seaweedPrefix, cfg.seaweedTimeout, cfg.seaweedChunkMiB)
		if err != nil {
			logger.Error(fmt.Sprintf("Failed to init SeaweedFS backend: %s", err))
			os.Exit(1)
		}
		return fs
	default:
		return store.NewLocal(cfg.filesPath)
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

func subscribeToThingsES(ctx context.Context, svc filestore.Service, cfg config, logger logger.Logger) error {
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

func newService(things domain.ThingsClient, dbTracer opentracing.Tracer, db *sqlx.DB, storeCfg storeConfig, eventPub mfevents.Publisher, logger logger.Logger) filestore.Service {
	thRepo := postgres.NewThingsRepository(db)
	thRepo = tracing.ThingsRepositoryMiddleware(dbTracer, thRepo)
	grRepo := postgres.NewGroupsRepository(db)
	grRepo = tracing.GroupsRepositoryMiddleware(dbTracer, grRepo)
	fs := buildStore(storeCfg, logger)
	svc := filestore.New(things, thRepo, grRepo, fs, logger)
	svc = events.NewEventStoreMiddleware(svc, things, eventPub)

	svc = api.LoggingMiddleware(svc, logger)
	svc = api.MetricsMiddleware(
		svc,
		kitprometheus.NewCounterFrom(stdprometheus.CounterOpts{
			Namespace: "filestore",
			Subsystem: "api",
			Name:      "request_count",
			Help:      "Number of requests received.",
		}, []string{"method"}),
		kitprometheus.NewSummaryFrom(stdprometheus.SummaryOpts{
			Namespace: "filestore",
			Subsystem: "api",
			Name:      "request_latency_microseconds",
			Help:      "Total duration of requests in microseconds.",
		}, []string{"method"}),
	)

	return svc
}
