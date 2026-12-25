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
	"github.com/MainfluxLabs/mainflux/rules"
	"github.com/MainfluxLabs/mainflux/rules/api"
	httpapi "github.com/MainfluxLabs/mainflux/rules/api/http"
	"github.com/MainfluxLabs/mainflux/rules/events"
	"github.com/MainfluxLabs/mainflux/rules/postgres"
	rediscache "github.com/MainfluxLabs/mainflux/rules/redis"
	"github.com/MainfluxLabs/mainflux/rules/tracing"
	thingsapi "github.com/MainfluxLabs/mainflux/things/api/grpc"
	kitprometheus "github.com/go-kit/kit/metrics/prometheus"
	"github.com/go-redis/redis/v8"
	"github.com/jmoiron/sqlx"
	"github.com/opentracing/opentracing-go"
	stdprometheus "github.com/prometheus/client_golang/prometheus"
	"golang.org/x/sync/errgroup"
)

const (
	svcName      = "rules"
	stopWaitTime = 5 * time.Second

	defBrokerURL             = "nats://localhost:4222"
	defNATSJetStreamMaxAge   = "168h"
	defNATSJetStreamMaxBytes = "8589934592"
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
	defHTTPPort              = "9027"
	defJaegerURL             = ""
	defServerCert            = ""
	defServerKey             = ""
	defThingsGRPCURL         = "localhost:8183"
	defThingsGRPCTimeout     = "1s"
	defAuthGRPCURL           = "localhost:8181"
	defAuthGRPCTimeout       = "1s"
	defESURL                 = "redis://localhost:6379/0"
	defCacheURL              = "redis://localhost:6379/0"
	defESStreamMaxLen        = "100000"
	defESBufferSize          = "10000"

	envBrokerURL             = "MF_BROKER_URL"
	envNATSJetStreamMaxAge   = "MF_NATS_JETSTREAM_MAX_AGE"
	envNATSJetStreamMaxBytes = "MF_NATS_JETSTREAM_MAX_BYTES"
	envLogLevel              = "MF_RULES_LOG_LEVEL"
	envDBHost                = "MF_RULES_DB_HOST"
	envDBPort                = "MF_RULES_DB_PORT"
	envDBUser                = "MF_RULES_DB_USER"
	envDBPass                = "MF_RULES_DB_PASS"
	envDB                    = "MF_RULES_DB"
	envDBSSLMode             = "MF_RULES_DB_SSL_MODE"
	envDBSSLCert             = "MF_RULES_DB_SSL_CERT"
	envDBSSLKey              = "MF_RULES_DB_SSL_KEY"
	envDBSSLRootCert         = "MF_RULES_DB_SSL_ROOT_CERT"
	envClientTLS             = "MF_RULES_CLIENT_TLS"
	envCACerts               = "MF_RULES_CA_CERTS"
	envHTTPPort              = "MF_RULES_HTTP_PORT"
	envServerCert            = "MF_RULES_SERVER_CERT"
	envServerKey             = "MF_RULES_SERVER_KEY"
	envJaegerURL             = "MF_JAEGER_URL"
	envThingsGRPCURL         = "MF_THINGS_GRPC_URL"
	envThingsGRPCTimeout     = "MF_THINGS_GRPC_TIMEOUT"
	envAuthGRPCURL           = "MF_AUTH_GRPC_URL"
	envAuthGRPCTimeout       = "MF_AUTH_GRPC_TIMEOUT"
	envESURL                 = "MF_RULES_ES_URL"
	envCacheURL              = "MF_RULES_CACHE_URL"
	envESStreamMaxLen        = "MF_RULES_ES_STREAM_MAXLEN"
	envESBufferSize          = "MF_RULES_ES_BUFFER_SIZE"
)

type config struct {
	brokerURL         string
	jetStreamConfig   nats.StreamConfig
	logLevel          string
	dbConfig          postgres.Config
	httpConfig        servers.Config
	thingsConfig      clients.Config
	authConfig        clients.Config
	jaegerURL         string
	thingsGRPCTimeout time.Duration
	authGRPCTimeout   time.Duration
	esURL             string
	cacheURL          string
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

	rulesHttpTracer, rulesHttpCloser := jaeger.Init("rules_http", cfg.jaegerURL, logger)
	defer rulesHttpCloser.Close()

	dbTracer, dbCloser := jaeger.Init("rules_db", cfg.jaegerURL, logger)
	defer dbCloser.Close()

	thConn := clientsgrpc.Connect(cfg.thingsConfig, logger)
	defer thConn.Close()

	thingsTracer, thingsCloser := jaeger.Init("rules_things", cfg.jaegerURL, logger)
	defer thingsCloser.Close()

	ps, err := nats.NewPubSub(cfg.brokerURL, svcName, cfg.jetStreamConfig, logger)
	if err != nil {
		logger.Error(fmt.Sprintf("Failed to connect to message broker: %s", err))
		os.Exit(1)
	}
	defer ps.Close()

	tc := thingsapi.NewClient(thConn, thingsTracer, cfg.thingsGRPCTimeout)

	authTracer, authCloser := jaeger.Init("rules_auth", cfg.jaegerURL, logger)
	defer authCloser.Close()

	authConn := clientsgrpc.Connect(cfg.authConfig, logger)
	defer authConn.Close()

	auth := authapi.NewClient(authConn, authTracer, cfg.authGRPCTimeout)

	eventPub, err := mfevents.NewPublisher(mfevents.PublisherConfig{
		URL:                  cfg.esURL,
		Stream:               mfevents.RulesStream,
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

	cacheClient := connectToRedis(cfg.cacheURL, logger)
	defer cacheClient.Close()

	cacheTracer, cacheCloser := jaeger.Init("rules_cache", cfg.jaegerURL, logger)
	defer cacheCloser.Close()

	svc := newService(dbTracer, cacheTracer, db, cacheClient, tc, ps, eventPub, logger)

	if err = consumers.Messages(svcName, ps, svc, nats.SubjectRules); err != nil {
		logger.Error(fmt.Sprintf("Failed to create rule engine: %s", err))
	}
	if err = consumers.Alarms(svcName, ps, svc); err != nil {
		logger.Error(fmt.Sprintf("Failed to create rule engine: %s", err))
	}

	g.Go(func() error {
		return servershttp.Start(ctx, httpapi.MakeHandler(rulesHttpTracer, svc, auth, logger), cfg.httpConfig, logger)
	})

	g.Go(func() error {
		return subscribeToThingsES(ctx, svc, cfg, logger)
	})

	g.Go(func() error {
		if sig := errors.SignalHandler(ctx); sig != nil {
			cancel()
			logger.Info(fmt.Sprintf("Authentication service shutdown by signal: %s", sig))
		}
		return nil
	})
	if err := g.Wait(); err != nil {
		logger.Error(fmt.Sprintf("Authentication service terminated: %s", err))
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
		brokerURL:         mainflux.Env(envBrokerURL, defBrokerURL),
		jetStreamConfig:   nats.StreamConfig{MaxAge: jetStreamMaxAge, MaxBytes: jetStreamMaxBytes},
		logLevel:          mainflux.Env(envLogLevel, defLogLevel),
		dbConfig:          dbConfig,
		httpConfig:        httpConfig,
		thingsConfig:      thingsConfig,
		authConfig:        authConfig,
		jaegerURL:         mainflux.Env(envJaegerURL, defJaegerURL),
		thingsGRPCTimeout: thingsGRPCTimeout,
		authGRPCTimeout:   authGRPCTimeout,
		esURL:             mainflux.Env(envESURL, defESURL),
		cacheURL:          mainflux.Env(envCacheURL, defCacheURL),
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

func subscribeToThingsES(ctx context.Context, svc rules.Service, cfg config, logger logger.Logger) error {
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

func connectToRedis(redisURL string, logger logger.Logger) *redis.Client {
	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		logger.Error(fmt.Sprintf("Failed to connect to redis: %s", err))
		os.Exit(1)
	}

	return redis.NewClient(opts)
}

func newService(dbTracer, cacheTracer opentracing.Tracer, db *sqlx.DB, cacheClient *redis.Client, tc domain.ThingsClient, nps rules.Publisher, eventPub mfevents.Publisher, logger logger.Logger) rules.Service {
	database := dbutil.NewDatabase(db)

	rulesRepo := postgres.NewRuleRepository(database)
	rulesRepo = tracing.RuleRepositoryMiddleware(dbTracer, rulesRepo)

	scriptCache := rediscache.NewScriptCache(cacheClient)
	scriptCache = tracing.ScriptCacheMiddleware(cacheTracer, scriptCache)

	idProvider := uuid.New()
	svc := rules.New(rulesRepo, scriptCache, tc, nps, idProvider, logger)
	svc = events.NewEventStoreMiddleware(svc, tc, eventPub)
	svc = api.LoggingMiddleware(svc, logger)
	svc = api.MetricsMiddleware(
		svc,
		kitprometheus.NewCounterFrom(stdprometheus.CounterOpts{
			Namespace: "rules",
			Subsystem: "api",
			Name:      "request_count",
			Help:      "Number of requests received.",
		}, []string{"method"}),
		kitprometheus.NewSummaryFrom(stdprometheus.SummaryOpts{
			Namespace: "rules",
			Subsystem: "api",
			Name:      "request_latency_microseconds",
			Help:      "Total duration of requests in microseconds.",
		}, []string{"method"}),
	)
	return svc
}
