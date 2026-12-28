package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/MainfluxLabs/mainflux"
	"github.com/MainfluxLabs/mainflux/auth"
	api "github.com/MainfluxLabs/mainflux/auth/api"
	httpapi "github.com/MainfluxLabs/mainflux/auth/api/http"
	"github.com/MainfluxLabs/mainflux/auth/emailer"
	"github.com/MainfluxLabs/mainflux/auth/jwt"
	"github.com/MainfluxLabs/mainflux/auth/postgres"
	authprometheus "github.com/MainfluxLabs/mainflux/auth/prometheus"
	rediscache "github.com/MainfluxLabs/mainflux/auth/redis"
	"github.com/MainfluxLabs/mainflux/auth/tracing"
	"github.com/MainfluxLabs/mainflux/logger"
	"github.com/MainfluxLabs/mainflux/pkg/clients"
	clientsgrpc "github.com/MainfluxLabs/mainflux/pkg/clients/grpc"
	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/email"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	mfevents "github.com/MainfluxLabs/mainflux/pkg/events"
	"github.com/MainfluxLabs/mainflux/pkg/jaeger"
	"github.com/MainfluxLabs/mainflux/pkg/servers"
	serversgrpc "github.com/MainfluxLabs/mainflux/pkg/servers/grpc"
	servershttp "github.com/MainfluxLabs/mainflux/pkg/servers/http"
	"github.com/MainfluxLabs/mainflux/pkg/uuid"
	thingsapi "github.com/MainfluxLabs/mainflux/things/api/grpc"
	usersapi "github.com/MainfluxLabs/mainflux/users/api/grpc"
	kitprometheus "github.com/go-kit/kit/metrics/prometheus"
	"github.com/jmoiron/sqlx"
	"github.com/opentracing/opentracing-go"
	stdprometheus "github.com/prometheus/client_golang/prometheus"
	"golang.org/x/sync/errgroup"
)

const (
	stopWaitTime = 5 * time.Second
	svcName      = "auth"

	minSecretLength        = 32
	minSecretDistinctChars = 5

	defLogLevel           = "error"
	defDBHost             = "localhost"
	defDBPort             = "5432"
	defDBUser             = "mainflux"
	defDBPass             = "mainflux"
	defDB                 = "auth"
	defDBSSLMode          = "disable"
	defDBSSLCert          = ""
	defDBSSLKey           = ""
	defDBSSLRootCert      = ""
	defHTTPPort           = "8180"
	defMetricsPort        = "9301"
	defGRPCPort           = "8181"
	defSecret             = ""
	defServerCert         = ""
	defServerKey          = ""
	defJaegerURL          = ""
	defLoginTokenDuration = "10h"
	defMaxSessionDuration = "168h"
	defInviteDuration     = "168h"
	defGRPCTimeout        = "1s"
	defThingsGRPCURL      = "localhost:8183"
	defThingsCACerts      = ""
	defThingsClientTLS    = "false"
	defUsersCACerts       = ""
	defUsersClientTLS     = "false"
	defUsersGRPCURL       = "localhost:8184"
	defESURL              = "redis://localhost:6379/0"
	defESStreamMaxLen     = "100000"
	defESBufferSize       = "10000"
	defPrometheusURL      = "http://localhost:9090"
	defPrometheusTimeout  = "30s"
	defPrometheusUser     = ""
	defPrometheusPass     = ""

	defEmailHost         = "localhost"
	defEmailPort         = "25"
	defEmailUsername     = "root"
	defEmailPassword     = ""
	defEmailFromAddress  = ""
	defEmailFromName     = ""
	defEmailTemplatesDir = "."

	defHost = "http://localhost"

	envLogLevel           = "MF_AUTH_LOG_LEVEL"
	envDBHost             = "MF_AUTH_DB_HOST"
	envDBPort             = "MF_AUTH_DB_PORT"
	envDBUser             = "MF_AUTH_DB_USER"
	envDBPass             = "MF_AUTH_DB_PASS"
	envDB                 = "MF_AUTH_DB"
	envDBSSLMode          = "MF_AUTH_DB_SSL_MODE"
	envDBSSLCert          = "MF_AUTH_DB_SSL_CERT"
	envDBSSLKey           = "MF_AUTH_DB_SSL_KEY"
	envDBSSLRootCert      = "MF_AUTH_DB_SSL_ROOT_CERT"
	envHTTPPort           = "MF_AUTH_HTTP_PORT"
	envMetricsPort        = "MF_AUTH_METRICS_PORT"
	envGRPCPort           = "MF_AUTH_GRPC_PORT"
	envGRPCTimeout        = "MF_AUTH_GRPC_TIMEOUT"
	envSecret             = "MF_AUTH_SECRET"
	envServerCert         = "MF_AUTH_SERVER_CERT"
	envServerKey          = "MF_AUTH_SERVER_KEY"
	envJaegerURL          = "MF_JAEGER_URL"
	envLoginTokenDuration = "MF_AUTH_LOGIN_TOKEN_DURATION"
	envMaxSessionDuration = "MF_AUTH_MAX_SESSION_DURATION"
	envInviteDuration     = "MF_INVITE_DURATION"
	envThingsGRPCURL      = "MF_THINGS_GRPC_URL"
	envThingsCACerts      = "MF_THINGS_CA_CERTS"
	envThingsClientTLS    = "MF_THINGS_CLIENT_TLS"
	envUsersGRPCURL       = "MF_USERS_GRPC_URL"
	envUsersCACerts       = "MF_USERS_CA_CERTS"
	envUsersClientTLS     = "MF_USERS_CLIENT_TLS"
	envESURL              = "MF_AUTH_ES_URL"
	envESStreamMaxLen     = "MF_AUTH_ES_STREAM_MAXLEN"
	envESBufferSize       = "MF_AUTH_ES_BUFFER_SIZE"
	envPrometheusURL      = "MF_AUTH_PROMETHEUS_URL"
	envPrometheusTimeout  = "MF_AUTH_PROMETHEUS_TIMEOUT"
	envPrometheusUser     = "MF_AUTH_PROMETHEUS_USER"
	envPrometheusPass     = "MF_AUTH_PROMETHEUS_PASS"

	envEmailHost         = "MF_EMAIL_HOST"
	envEmailPort         = "MF_EMAIL_PORT"
	envEmailUsername     = "MF_EMAIL_USERNAME"
	envEmailPassword     = "MF_EMAIL_PASSWORD"
	envEmailFromAddress  = "MF_EMAIL_FROM_ADDRESS"
	envEmailFromName     = "MF_EMAIL_FROM_NAME"
	envEmailTemplatesDir = "MF_EMAIL_TEMPLATES_DIR"

	envHost = "MF_HOST"
)

type config struct {
	logLevel           string
	dbConfig           postgres.Config
	httpConfig         servers.Config
	metricsConfig      servers.Config
	grpcConfig         servers.Config
	thingsConfig       clients.Config
	usersConfig        clients.Config
	emailConfig        email.Config
	secret             string
	jaegerURL          string
	loginDuration      time.Duration
	maxSessionDuration time.Duration
	inviteDuration     time.Duration
	timeout            time.Duration
	host               string
	esURL              string
	esStreamMaxLen     int64
	esBufferSize       int
	prometheusURL      string
	prometheusTimeout  time.Duration
	prometheusUser     string
	prometheusPass     string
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

	authHttpTracer, authHttpCloser := jaeger.Init("auth_http", cfg.jaegerURL, logger)
	defer authHttpCloser.Close()

	authGrpcTracer, authGrpcCloser := jaeger.Init("auth_grpc", cfg.jaegerURL, logger)
	defer authGrpcCloser.Close()

	dbTracer, dbCloser := jaeger.Init("auth_db", cfg.jaegerURL, logger)
	defer dbCloser.Close()

	pub, err := mfevents.NewPublisher(mfevents.PublisherConfig{
		URL:                  cfg.esURL,
		Stream:               mfevents.AuthStream,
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
		if err := pub.Close(); err != nil {
			logger.Error(fmt.Sprintf("Failed to close event publisher: %s", err))
		}
	}()

	usrConn := clientsgrpc.Connect(cfg.usersConfig, logger)
	defer usrConn.Close()

	usersTracer, usersCloser := jaeger.Init("auth_users", cfg.jaegerURL, logger)
	defer usersCloser.Close()

	uc := usersapi.NewClient(usrConn, usersTracer, cfg.timeout)

	thConn := clientsgrpc.Connect(cfg.thingsConfig, logger)
	defer thConn.Close()

	thingsTracer, thingsCloser := jaeger.Init("auth_things", cfg.jaegerURL, logger)
	defer thingsCloser.Close()

	tc := thingsapi.NewClient(thConn, thingsTracer, cfg.timeout)

	svc := newService(db, tc, uc, dbTracer, logger, cfg, pub)

	g.Go(func() error {
		return servershttp.Start(ctx, httpapi.MakeHandler(svc, svc, authHttpTracer, logger), cfg.httpConfig, logger)
	})

	g.Go(func() error {
		return servershttp.StartMetrics(ctx, cfg.metricsConfig, logger)
	})
	g.Go(func() error {
		return serversgrpc.Start(ctx, authGrpcTracer, svc, cfg.grpcConfig, logger)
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

	grpcConfig := servers.Config{
		ServerName:   svcName,
		ServerCert:   mainflux.Env(envServerCert, defServerCert),
		ServerKey:    mainflux.Env(envServerKey, defServerKey),
		Port:         mainflux.Env(envGRPCPort, defGRPCPort),
		StopWaitTime: stopWaitTime,
	}

	usersClientTLS, err := strconv.ParseBool(mainflux.Env(envUsersClientTLS, defUsersClientTLS))
	if err != nil {
		log.Fatalf("Invalid value passed for %s\n", envUsersClientTLS)
	}

	thingsClientTLS, err := strconv.ParseBool(mainflux.Env(envThingsClientTLS, defThingsClientTLS))
	if err != nil {
		log.Fatalf("Invalid value passed for %s\n", envThingsClientTLS)
	}

	thingsConfig := clients.Config{
		ClientTLS:  thingsClientTLS,
		CaCerts:    mainflux.Env(envThingsCACerts, defThingsCACerts),
		URL:        mainflux.Env(envThingsGRPCURL, defThingsGRPCURL),
		ClientName: clients.Things,
	}

	usersConfig := clients.Config{
		ClientTLS:  usersClientTLS,
		CaCerts:    mainflux.Env(envUsersCACerts, defUsersCACerts),
		URL:        mainflux.Env(envUsersGRPCURL, defUsersGRPCURL),
		ClientName: clients.Users,
	}

	emailConfig := email.Config{
		FromAddress:  mainflux.Env(envEmailFromAddress, defEmailFromAddress),
		FromName:     mainflux.Env(envEmailFromName, defEmailFromName),
		Host:         mainflux.Env(envEmailHost, defEmailHost),
		Port:         mainflux.Env(envEmailPort, defEmailPort),
		Username:     mainflux.Env(envEmailUsername, defEmailUsername),
		Password:     mainflux.Env(envEmailPassword, defEmailPassword),
		TemplatesDir: mainflux.Env(envEmailTemplatesDir, defEmailTemplatesDir),
	}

	secret := mainflux.Env(envSecret, defSecret)
	if err := validateSecret(secret); err != nil {
		log.Fatalf("Invalid %s value: %s", envSecret, err.Error())
	}

	loginDuration, err := time.ParseDuration(mainflux.Env(envLoginTokenDuration, defLoginTokenDuration))
	if err != nil {
		log.Fatal(err)
	}

	timeout, err := time.ParseDuration(mainflux.Env(envGRPCTimeout, defGRPCTimeout))
	if err != nil {
		log.Fatalf("Invalid %s value: %s", envGRPCTimeout, err.Error())
	}

	maxSessionDuration, err := time.ParseDuration(mainflux.Env(envMaxSessionDuration, defMaxSessionDuration))
	if err != nil {
		log.Fatalf("Invalid %s value: %s", envMaxSessionDuration, err.Error())
	}

	inviteDuration, err := time.ParseDuration(mainflux.Env(envInviteDuration, defInviteDuration))
	if err != nil {
		log.Fatal(err)
	}

	esStreamMaxLen, err := strconv.ParseInt(mainflux.Env(envESStreamMaxLen, defESStreamMaxLen), 10, 64)
	if err != nil {
		log.Fatalf("Invalid %s value: %s", envESStreamMaxLen, err.Error())
	}

	esBufferSize, err := strconv.Atoi(mainflux.Env(envESBufferSize, defESBufferSize))
	if err != nil {
		log.Fatalf("Invalid %s value: %s", envESBufferSize, err.Error())
	}

	prometheusTimeout, err := time.ParseDuration(mainflux.Env(envPrometheusTimeout, defPrometheusTimeout))
	if err != nil {
		log.Fatalf("Invalid %s value: %s", envPrometheusTimeout, err.Error())
	}

	return config{
		logLevel:           mainflux.Env(envLogLevel, defLogLevel),
		dbConfig:           dbConfig,
		httpConfig:         httpConfig,
		metricsConfig:      metricsConfig,
		grpcConfig:         grpcConfig,
		thingsConfig:       thingsConfig,
		usersConfig:        usersConfig,
		emailConfig:        emailConfig,
		secret:             secret,
		jaegerURL:          mainflux.Env(envJaegerURL, defJaegerURL),
		loginDuration:      loginDuration,
		maxSessionDuration: maxSessionDuration,
		inviteDuration:     inviteDuration,
		timeout:            timeout,
		host:               mainflux.Env(envHost, defHost),
		esURL:              mainflux.Env(envESURL, defESURL),
		esStreamMaxLen:     esStreamMaxLen,
		esBufferSize:       esBufferSize,
		prometheusURL:      mainflux.Env(envPrometheusURL, defPrometheusURL),
		prometheusTimeout:  prometheusTimeout,
		prometheusUser:     mainflux.Env(envPrometheusUser, defPrometheusUser),
		prometheusPass:     mainflux.Env(envPrometheusPass, defPrometheusPass),
	}

}

func validateSecret(secret string) error {
	if utf8.RuneCountInString(secret) < minSecretLength {
		return fmt.Errorf("secret must be at least %d characters long", minSecretLength)
	}

	distinctChars := make(map[rune]struct{})
	for _, char := range secret {
		distinctChars[char] = struct{}{}
	}

	if len(distinctChars) < minSecretDistinctChars {
		return fmt.Errorf(
			"secret must contain at least %d distinct characters",
			minSecretDistinctChars,
		)
	}

	return nil
}

func connectToDB(dbConfig postgres.Config, logger logger.Logger) *sqlx.DB {
	db, err := postgres.Connect(dbConfig)
	if err != nil {
		logger.Error(fmt.Sprintf("Failed to connect to postgres: %s", err))
		os.Exit(1)
	}

	return db
}

func newService(db *sqlx.DB, tc domain.ThingsClient, uc domain.UsersClient, tracer opentracing.Tracer, logger logger.Logger, cfg config, pub mfevents.Publisher) auth.Service {
	orgsRepo := postgres.NewOrgRepo(db)
	orgsRepo = tracing.OrgRepositoryMiddleware(tracer, orgsRepo)

	database := dbutil.NewDatabase(db)
	keysRepo := tracing.New(postgres.New(database), tracer)
	sessionsRepo := postgres.NewSessionRepository(database)
	sessionsRepo = tracing.SessionsRepositoryMiddleware(tracer, sessionsRepo)

	rolesRepo := postgres.NewRolesRepo(db)
	rolesRepo = tracing.RolesRepositoryMiddleware(tracer, rolesRepo)

	membsRepo := postgres.NewOrgMembershipsRepo(db)
	membsRepo = tracing.OrgMembershipsRepositoryMiddleware(tracer, membsRepo)

	invitesRepo := postgres.NewOrgInvitesRepo(db)
	invitesRepo = tracing.InvitesRepositoryMiddleware(tracer, invitesRepo)

	idProvider := uuid.New()
	t := jwt.New(cfg.secret)

	authEmailer, err := emailer.New(cfg.host, &cfg.emailConfig)
	if err != nil {
		logger.Error(fmt.Sprintf("Failed to configure e-mailing util: %s", err.Error()))
	}

	authEmailer = emailer.LoggingMiddleware(authEmailer, logger)
	authEmailer = emailer.MetricsMiddleware(
		authEmailer,
		kitprometheus.NewCounterFrom(stdprometheus.CounterOpts{
			Namespace: "auth",
			Subsystem: "email",
			Name:      "request_count",
			Help:      "Number of requests received.",
		}, []string{"method"}),
		kitprometheus.NewSummaryFrom(stdprometheus.SummaryOpts{
			Namespace: "auth",
			Subsystem: "email",
			Name:      "request_latency_microseconds",
			Help:      "Total duration of requests in microseconds.",
		}, []string{"method"}),
	)

	metricsReader := authprometheus.NewReader(cfg.prometheusURL, cfg.prometheusUser, cfg.prometheusPass, &http.Client{Timeout: cfg.prometheusTimeout})

	svc := auth.New(orgsRepo, tc, uc, keysRepo, sessionsRepo, rolesRepo, membsRepo, invitesRepo, authEmailer, metricsReader, idProvider, t, cfg.loginDuration, cfg.maxSessionDuration, cfg.inviteDuration)
	svc = rediscache.NewEventStoreMiddleware(svc, pub)
	svc = api.LoggingMiddleware(svc, logger)
	svc = api.MetricsMiddleware(
		svc,
		kitprometheus.NewCounterFrom(stdprometheus.CounterOpts{
			Namespace: "auth",
			Subsystem: "api",
			Name:      "request_count",
			Help:      "Number of requests received.",
		}, []string{"method"}),
		kitprometheus.NewSummaryFrom(stdprometheus.SummaryOpts{
			Namespace: "auth",
			Subsystem: "api",
			Name:      "request_latency_microseconds",
			Help:      "Total duration of requests in microseconds.",
		}, []string{"method"}),
	)

	return svc
}
