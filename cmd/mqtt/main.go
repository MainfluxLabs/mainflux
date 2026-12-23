package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/MainfluxLabs/mainflux"
	authapi "github.com/MainfluxLabs/mainflux/auth/api/grpc"
	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/mqtt"
	mqttapi "github.com/MainfluxLabs/mainflux/mqtt/api"
	mqttapihttp "github.com/MainfluxLabs/mainflux/mqtt/api/http"
	"github.com/MainfluxLabs/mainflux/mqtt/postgres"
	mqttredis "github.com/MainfluxLabs/mainflux/mqtt/redis/cache"
	"github.com/MainfluxLabs/mainflux/mqtt/redis/events"
	"github.com/MainfluxLabs/mainflux/mqtt/tracing"
	"github.com/MainfluxLabs/mainflux/pkg/clients"
	clientsgrpc "github.com/MainfluxLabs/mainflux/pkg/clients/grpc"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	mfevents "github.com/MainfluxLabs/mainflux/pkg/events"
	"github.com/MainfluxLabs/mainflux/pkg/jaeger"
	mqttpub "github.com/MainfluxLabs/mainflux/pkg/messaging/mqtt"
	"github.com/MainfluxLabs/mainflux/pkg/messaging/nats"
	mp "github.com/MainfluxLabs/mainflux/pkg/mproxy/mqtt"
	"github.com/MainfluxLabs/mainflux/pkg/mproxy/session"
	ws "github.com/MainfluxLabs/mainflux/pkg/mproxy/websocket"
	"github.com/MainfluxLabs/mainflux/pkg/servers"
	servershttp "github.com/MainfluxLabs/mainflux/pkg/servers/http"
	"github.com/MainfluxLabs/mainflux/pkg/ulid"
	thingsapi "github.com/MainfluxLabs/mainflux/things/api/grpc"
	"github.com/cenkalti/backoff/v4"
	kitprometheus "github.com/go-kit/kit/metrics/prometheus"
	"github.com/go-redis/redis/v8"
	"github.com/jmoiron/sqlx"
	"github.com/opentracing/opentracing-go"
	stdprometheus "github.com/prometheus/client_golang/prometheus"
	"golang.org/x/sync/errgroup"
)

const (
	svcName      = "mqtt-adapter"
	stopWaitTime = 5 * time.Second

	defLogLevel              = "error"
	defMQTTPort              = "1883"
	defMQTTTargetHost        = "0.0.0.0"
	defMQTTTargetPort        = "1883"
	defForwarder             = "false"
	defForwarderTimeout      = "30s"
	defMQTTTargetHealthCheck = ""
	defHTTPPort              = "8080"
	defMetricsPort           = "9305"
	defWSTargetHost          = "localhost"
	defWSTargetPort          = "8080"
	defWSTargetPath          = "/mqtt"
	defWSPort                = "8285"
	defThingsGRPCURL         = "localhost:8183"
	defThingsGRPCTimeout     = "1s"
	defBrokerURL             = "nats://localhost:4222"
	defNATSJetStreamMaxAge   = "168h"
	defNATSJetStreamMaxBytes = "8589934592"
	defJaegerURL             = ""
	defClientTLS             = "false"
	defCACerts               = ""
	defAuthCacheURL          = "redis://localhost:6379/0"
	defESURL                 = "redis://localhost:6379/0"
	defDBHost                = "localhost"
	defAuthGRPCURL           = "localhost:8181"
	defDBPort                = "5432"
	defDBUser                = "mainflux"
	defDBPass                = "mainflux"
	defDB                    = "subscriptions"
	defDBSSLMode             = "disable"
	defDBSSLCert             = ""
	defDBSSLKey              = ""
	defDBSSLRootCert         = ""
	defServerKey             = ""
	defServerCert            = ""
	defAuthGRPCTimeout       = "1s"

	envLogLevel              = "MF_MQTT_ADAPTER_LOG_LEVEL"
	envMQTTPort              = "MF_MQTT_ADAPTER_MQTT_PORT"
	envMQTTTargetHost        = "MF_MQTT_ADAPTER_MQTT_TARGET_HOST"
	envMQTTTargetPort        = "MF_MQTT_ADAPTER_MQTT_TARGET_PORT"
	envMQTTTargetHealthCheck = "MF_MQTT_ADAPTER_MQTT_TARGET_HEALTH_CHECK"
	envForwarder             = "MF_MQTT_ADAPTER_FORWARDER"
	envForwarderTimeout      = "MF_MQTT_ADAPTER_FORWARDER_TIMEOUT"
	envHTTPPort              = "MF_MQTT_ADAPTER_HTTP_PORT"
	envMetricsPort           = "MF_MQTT_ADAPTER_METRICS_PORT"
	envWSTargetHost          = "MF_MQTT_ADAPTER_WS_TARGET_HOST"
	envWSTargetPort          = "MF_MQTT_ADAPTER_WS_TARGET_PORT"
	envWSTargetPath          = "MF_MQTT_ADAPTER_WS_TARGET_PATH"
	envWSPort                = "MF_MQTT_ADAPTER_WS_PORT"
	envThingsGRPCURL         = "MF_THINGS_GRPC_URL"
	envThingsGRPCTimeout     = "MF_THINGS_GRPC_TIMEOUT"
	envBrokerURL             = "MF_BROKER_URL"
	envNATSJetStreamMaxAge   = "MF_NATS_JETSTREAM_MAX_AGE"
	envNATSJetStreamMaxBytes = "MF_NATS_JETSTREAM_MAX_BYTES"
	envJaegerURL             = "MF_JAEGER_URL"
	envClientTLS             = "MF_MQTT_ADAPTER_CLIENT_TLS"
	envCACerts               = "MF_MQTT_ADAPTER_CA_CERTS"
	envAuthCacheURL          = "MF_AUTH_CACHE_URL"
	envESURL                 = "MF_MQTT_ADAPTER_ES_URL"
	envServerCert            = "MF_MQTT_ADAPTER_SERVER_CERT"
	envServerKey             = "MF_MQTT_ADAPTER_SERVER_KEY"
	envDBHost                = "MF_MQTT_ADAPTER_DB_HOST"
	envDBPort                = "MF_MQTT_ADAPTER_DB_PORT"
	envDBUser                = "MF_MQTT_ADAPTER_DB_USER"
	envDBPass                = "MF_MQTT_ADAPTER_DB_PASS"
	envDB                    = "MF_MQTT_ADAPTER_DB"
	envDBSSLMode             = "MF_MQTT_ADAPTER_DB_SSL_MODE"
	envDBSSLCert             = "MF_MQTT_ADAPTER_DB_SSL_CERT"
	envDBSSLKey              = "MF_MQTT_ADAPTER_DB_SSL_KEY"
	envDBSSLRootCert         = "MF_MQTT_ADAPTER_DB_SSL_ROOT_CERT"
	envAuthGRPCURL           = "MF_AUTH_GRPC_URL"
	envAuthGRPCTimeout       = "MF_AUTH_GRPC_TIMEOUT"
)

type config struct {
	port              string
	httpConfig        servers.Config
	metricsConfig     servers.Config
	authConfig        clients.Config
	thingsConfig      clients.Config
	targetHost        string
	targetPort        string
	forwarder         string
	timeout           time.Duration
	targetHealthCheck string
	wsPort            string
	wsTargetHost      string
	wsTargetPort      string
	wsTargetPath      string
	jaegerURL         string
	logLevel          string
	thingsGRPCTimeout time.Duration
	brokerURL         string
	jetStreamConfig   nats.StreamConfig
	authCacheURL      string
	authGRPCTimeout   time.Duration
	dbConfig          postgres.Config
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

	db := connectToDB(cfg.dbConfig, logger)
	defer db.Close()

	if cfg.targetHealthCheck != "" {
		notify := func(e error, next time.Duration) {
			logger.Info(fmt.Sprintf("Broker not ready: %s, next try in %s", e.Error(), next))
		}

		err := backoff.RetryNotify(healthcheck(cfg), backoff.NewExponentialBackOff(), notify)
		if err != nil {
			logger.Info(fmt.Sprintf("MQTT healthcheck limit exceeded, exiting. %s ", err.Error()))
			os.Exit(1)
		}
	}

	tConn := clientsgrpc.Connect(cfg.thingsConfig, logger)
	defer tConn.Close()

	nps, err := nats.NewPubSub(cfg.brokerURL, "mqtt", cfg.jetStreamConfig, logger)
	if err != nil {
		logger.Error(fmt.Sprintf("Failed to connect to message broker: %s", err))
		os.Exit(1)
	}
	defer nps.Close()

	mpub, err := mqttpub.NewPublisher(fmt.Sprintf("%s:%s", cfg.targetHost, cfg.targetPort), cfg.timeout)
	if err != nil {
		logger.Error(fmt.Sprintf("Failed to create MQTT publisher: %s", err))
		os.Exit(1)
	}

	if cfg.forwarder == "true" {
		subjects := []string{
			nats.SubjectThingCommands, nats.SubjectThingCommandsWithSubtopic,
			nats.SubjectGroupCommands, nats.SubjectGroupCommandsWithSubtopic,
			nats.SubjectOTAUpdates,
		}
		fwd := mqtt.NewForwarder(subjects, logger)
		if err := fwd.Forward(svcName, nps, mpub); err != nil {
			logger.Error(fmt.Sprintf("Failed to forward message broker messages: %s", err))
			os.Exit(1)
		}
	}

	ac := connectToRedis(cfg.authCacheURL, logger)
	defer ac.Close()

	dbTracer, dbCloser := jaeger.Init("mqtt_db", cfg.jaegerURL, logger)
	defer dbCloser.Close()

	cacheTracer, cacheCloser := jaeger.Init("mqtt_cache", cfg.jaegerURL, logger)
	defer cacheCloser.Close()

	thingsTracer, thingsCloser := jaeger.Init("mqtt_things", cfg.jaegerURL, logger)
	defer thingsCloser.Close()

	mqttTracer, closer := jaeger.Init(svcName, cfg.jaegerURL, logger)
	defer closer.Close()

	authTracer, authCloser := jaeger.Init("mqtt_auth", cfg.jaegerURL, logger)
	defer authCloser.Close()

	aConn := clientsgrpc.Connect(cfg.authConfig, logger)
	defer aConn.Close()

	usersAuth := authapi.NewClient(aConn, authTracer, cfg.authGRPCTimeout)
	tc := thingsapi.NewClient(tConn, thingsTracer, cfg.thingsGRPCTimeout)

	cc := mqttredis.NewConnectionCache(ac)
	cc = tracing.ConnectionCacheMiddleware(cacheTracer, cc)

	svc := newService(usersAuth, tc, db, cc, dbTracer, logger)

	// Event handler for MQTT hooks
	h := mqtt.NewHandler(nps, tc, svc, cc, logger)

	g.Go(func() error {
		return subscribeToThingsES(ctx, svc, cfg, logger)
	})

	logger.Info(fmt.Sprintf("Starting MQTT proxy on port %s", cfg.port))
	g.Go(func() error {
		return proxyMQTT(ctx, cfg, logger, h)
	})

	logger.Info(fmt.Sprintf("Starting MQTT over WS  proxy on port %s", cfg.httpConfig.Port))
	g.Go(func() error {
		return proxyWS(ctx, cfg, logger, h)
	})

	g.Go(func() error {
		return servershttp.Start(ctx, mqttapihttp.MakeHandler(mqttTracer, svc, usersAuth, logger), cfg.httpConfig, logger)
	})

	g.Go(func() error {
		return servershttp.StartMetrics(ctx, cfg.metricsConfig, logger)
	})

	g.Go(func() error {
		if sig := errors.SignalHandler(ctx); sig != nil {
			cancel()
			logger.Info(fmt.Sprintf("mProxy shutdown by signal: %s", sig))
		}
		return nil
	})

	if err := g.Wait(); err != nil {
		logger.Error(fmt.Sprintf("mProxy terminated: %s", err))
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

	mqttTimeout, err := time.ParseDuration(mainflux.Env(envForwarderTimeout, defForwarderTimeout))
	if err != nil {
		log.Fatalf("Invalid %s value: %s", envForwarderTimeout, err.Error())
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

	jetStreamMaxAge, err := time.ParseDuration(mainflux.Env(envNATSJetStreamMaxAge, defNATSJetStreamMaxAge))
	if err != nil {
		log.Fatalf("Invalid %s value: %s", envNATSJetStreamMaxAge, err.Error())
	}

	jetStreamMaxBytes, err := strconv.ParseInt(mainflux.Env(envNATSJetStreamMaxBytes, defNATSJetStreamMaxBytes), 10, 64)
	if err != nil {
		log.Fatalf("Invalid %s value: %s", envNATSJetStreamMaxBytes, err.Error())
	}

	return config{
		port:              mainflux.Env(envMQTTPort, defMQTTPort),
		httpConfig:        httpConfig,
		metricsConfig:     metricsConfig,
		authConfig:        authConfig,
		thingsConfig:      thingsConfig,
		targetHost:        mainflux.Env(envMQTTTargetHost, defMQTTTargetHost),
		targetPort:        mainflux.Env(envMQTTTargetPort, defMQTTTargetPort),
		forwarder:         mainflux.Env(envForwarder, defForwarder),
		timeout:           mqttTimeout,
		targetHealthCheck: mainflux.Env(envMQTTTargetHealthCheck, defMQTTTargetHealthCheck),
		wsPort:            mainflux.Env(envWSPort, defWSPort),
		wsTargetHost:      mainflux.Env(envWSTargetHost, defWSTargetHost),
		wsTargetPort:      mainflux.Env(envWSTargetPort, defWSTargetPort),
		wsTargetPath:      mainflux.Env(envWSTargetPath, defWSTargetPath),
		jaegerURL:         mainflux.Env(envJaegerURL, defJaegerURL),
		thingsGRPCTimeout: thingsGRPCTimeout,
		brokerURL:         mainflux.Env(envBrokerURL, defBrokerURL),
		jetStreamConfig:   nats.StreamConfig{MaxAge: jetStreamMaxAge, MaxBytes: jetStreamMaxBytes},
		logLevel:          mainflux.Env(envLogLevel, defLogLevel),
		authCacheURL:      mainflux.Env(envAuthCacheURL, defAuthCacheURL),
		esURL:             mainflux.Env(envESURL, defESURL),
		authGRPCTimeout:   authGRPCTimeout,
		dbConfig:          dbConfig,
	}
}

func connectToRedis(redisURL string, logger logger.Logger) *redis.Client {
	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		logger.Error(fmt.Sprintf("Failed to connect to redis: %s", err))
		os.Exit(1)
	}

	return redis.NewClient(opts)
}

func subscribeToThingsES(ctx context.Context, svc mqtt.Service, cfg config, logger logger.Logger) error {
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

func proxyMQTT(ctx context.Context, cfg config, logger logger.Logger, handler session.Handler) error {
	address := fmt.Sprintf(":%s", cfg.port)
	target := fmt.Sprintf("%s:%s", cfg.targetHost, cfg.targetPort)
	mp := mp.New(address, target, handler, logger)

	errCh := make(chan error)
	go func() {
		errCh <- mp.Listen()
	}()

	select {
	case <-ctx.Done():
		logger.Info(fmt.Sprintf("proxy MQTT shutdown at %s", target))
		return nil
	case err := <-errCh:
		return err
	}

}

func proxyWS(ctx context.Context, cfg config, logger logger.Logger, handler session.Handler) error {
	target := fmt.Sprintf("%s:%s", cfg.wsTargetHost, cfg.wsTargetPort)
	wp := ws.New(target, cfg.wsTargetPath, "ws", handler, logger)
	http.Handle("/mqtt", wp.Handler())

	errCh := make(chan error)

	go func() {
		errCh <- wp.Listen(cfg.wsPort)
	}()

	select {
	case <-ctx.Done():
		logger.Info(fmt.Sprintf("proxy MQTT WS shutdown at %s", target))
		return nil
	case err := <-errCh:
		return err
	}
}

func healthcheck(cfg config) func() error {
	return func() error {
		res, err := http.Get(cfg.targetHealthCheck)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		if err != nil {
			return err
		}
		if res.StatusCode != http.StatusOK {
			return errors.New(string(body))
		}
		return nil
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

func newService(ac domain.AuthClient, tc domain.ThingsClient, db *sqlx.DB, cache mqttredis.ConnectionCache, dbTracer opentracing.Tracer, logger logger.Logger) mqtt.Service {
	idp := ulid.New()
	subscriptions := postgres.NewRepository(db)
	subscriptions = tracing.SubscriptionRepositoryMiddleware(dbTracer, subscriptions)

	svc := mqtt.NewMqttService(ac, tc, subscriptions, cache, idp)
	svc = mqttapi.LoggingMiddleware(svc, logger)
	svc = mqttapi.MetricsMiddleware(
		svc,
		kitprometheus.NewCounterFrom(stdprometheus.CounterOpts{
			Namespace: "mqtt_adapter",
			Subsystem: "api",
			Name:      "request_count",
			Help:      "Number of requests received.",
		}, []string{"method"}),
		kitprometheus.NewSummaryFrom(stdprometheus.SummaryOpts{
			Namespace: "mqtt_adapter",
			Subsystem: "api",
			Name:      "request_latency_microseconds",
			Help:      "Total duration of requests in microseconds.",
		}, []string{"method"}),
	)

	return svc
}
