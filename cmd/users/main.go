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
	"github.com/MainfluxLabs/mainflux/users"
	"github.com/MainfluxLabs/mainflux/users/api"
	httpapi "github.com/MainfluxLabs/mainflux/users/api/http"
	"github.com/MainfluxLabs/mainflux/users/argon2"
	"github.com/MainfluxLabs/mainflux/users/bcrypt"
	"github.com/MainfluxLabs/mainflux/users/emailer"
	"github.com/MainfluxLabs/mainflux/users/postgres"
	rediscache "github.com/MainfluxLabs/mainflux/users/redis"
	"github.com/MainfluxLabs/mainflux/users/tracing"
	"github.com/coreos/go-oidc/v3/oidc"
	kitprometheus "github.com/go-kit/kit/metrics/prometheus"
	"github.com/jmoiron/sqlx"
	opentracing "github.com/opentracing/opentracing-go"
	stdprometheus "github.com/prometheus/client_golang/prometheus"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/github"
	"golang.org/x/oauth2/google"
	"golang.org/x/sync/errgroup"
)

const (
	stopWaitTime = 5 * time.Second
	svcName      = "users"

	defLogLevel      = "error"
	defDBHost        = "localhost"
	defDBPort        = "5432"
	defDBUser        = "mainflux"
	defDBPass        = "mainflux"
	defDB            = "users"
	defDBSSLMode     = "disable"
	defDBSSLCert     = ""
	defDBSSLKey      = ""
	defDBSSLRootCert = ""
	defHTTPPort      = "8180"
	defMetricsPort   = "9302"
	defServerCert    = ""
	defServerKey     = ""
	defJaegerURL     = ""

	defEmailHost             = "localhost"
	defEmailPort             = "25"
	defEmailUsername         = "root"
	defEmailPassword         = ""
	defEmailFromAddress      = ""
	defEmailFromName         = ""
	defEmailTemplatesDir     = "."
	defPlatformOwnerEmail    = ""
	defPlatformOwnerPassword = ""
	defPassMinLength         = "15"

	defLoginMaxAttempts    = "5"
	defLoginAttemptsWindow = "15m"

	defHost = "http://localhost"

	defInviteDuration = "168h"

	defAuthClientTLS   = "false"
	defAuthCACerts     = ""
	defAuthGRPCURL     = "localhost:8181"
	defAuthGRPCTimeout = "1s"
	defGRPCPort        = "8184"

	defESURL          = "redis://localhost:6379/0"
	defESStreamMaxLen = "100000"
	defESBufferSize   = "10000"

	defSelfRegisterEnabled      = "true" // By default, everybody can create a user. Otherwise, only admin can create a user.
	defRequireEmailVerification = "false"

	defClientID         = ""
	defClientSecret     = ""
	defRedirectURL      = ""
	defUserInfo         = ""
	defRedirectLoginURL = ""
	defOIDCIssuerURL    = ""

	envLogLevel      = "MF_USERS_LOG_LEVEL"
	envDBHost        = "MF_USERS_DB_HOST"
	envDBPort        = "MF_USERS_DB_PORT"
	envDBUser        = "MF_USERS_DB_USER"
	envDBPass        = "MF_USERS_DB_PASS"
	envDB            = "MF_USERS_DB"
	envDBSSLMode     = "MF_USERS_DB_SSL_MODE"
	envDBSSLCert     = "MF_USERS_DB_SSL_CERT"
	envDBSSLKey      = "MF_USERS_DB_SSL_KEY"
	envDBSSLRootCert = "MF_USERS_DB_SSL_ROOT_CERT"
	envHTTPPort      = "MF_USERS_HTTP_PORT"
	envMetricsPort   = "MF_USERS_METRICS_PORT"
	envServerCert    = "MF_USERS_SERVER_CERT"
	envServerKey     = "MF_USERS_SERVER_KEY"
	envJaegerURL     = "MF_JAEGER_URL"

	envPlatformOwnerEmail    = "MF_USERS_PLATFORM_OWNER_EMAIL"
	envPlatformOwnerPassword = "MF_USERS_PLATFORM_OWNER_PASSWORD"
	envPassMinLength         = "MF_USERS_PASS_MIN_LENGTH"

	envLoginMaxAttempts    = "MF_USERS_LOGIN_MAX_ATTEMPTS"
	envLoginAttemptsWindow = "MF_USERS_LOGIN_ATTEMPTS_WINDOW"

	envEmailHost         = "MF_EMAIL_HOST"
	envEmailPort         = "MF_EMAIL_PORT"
	envEmailUsername     = "MF_EMAIL_USERNAME"
	envEmailPassword     = "MF_EMAIL_PASSWORD"
	envEmailFromAddress  = "MF_EMAIL_FROM_ADDRESS"
	envEmailFromName     = "MF_EMAIL_FROM_NAME"
	envEmailTemplatesDir = "MF_EMAIL_TEMPLATES_DIR"

	envHost = "MF_HOST"

	envAuthClientTLS   = "MF_AUTH_CLIENT_TLS"
	envAuthCACerts     = "MF_AUTH_CA_CERTS"
	envAuthGRPCURL     = "MF_AUTH_GRPC_URL"
	envAuthGRPCTimeout = "MF_AUTH_GRPC_TIMEOUT"
	envGRPCPort        = "MF_USERS_GRPC_PORT"

	envESURL          = "MF_USERS_ES_URL"
	envESStreamMaxLen = "MF_USERS_ES_STREAM_MAXLEN"
	envESBufferSize   = "MF_USERS_ES_BUFFER_SIZE"

	envSelfRegisterEnabled      = "MF_USERS_SELF_REGISTER_ENABLED"
	envRequireEmailVerification = "MF_REQUIRE_EMAIL_VERIFICATION"

	envInviteDuration = "MF_INVITE_DURATION"

	envGoogleClientID     = "MF_GOOGLE_CLIENT_ID"
	envGoogleClientSecret = "MF_GOOGLE_CLIENT_SECRET"
	envGoogleRedirectURL  = "MF_GOOGLE_REDIRECT_URL"
	envGoogleUserInfo     = "MF_GOOGLE_USER_INFO"

	envGitHubClientID     = "MF_GITHUB_CLIENT_ID"
	envGitHubClientSecret = "MF_GITHUB_CLIENT_SECRET"
	envGitHubRedirectURL  = "MF_GITHUB_REDIRECT_URL"
	envGitHubUserInfo     = "MF_GITHUB_USER_INFO"
	envGitHubUserEmails   = "MF_GITHUB_USER_EMAILS"

	envOIDCIssuerURL    = "MF_OIDC_ISSUER_URL"
	envOIDCClientID     = "MF_OIDC_CLIENT_ID"
	envOIDCClientSecret = "MF_OIDC_CLIENT_SECRET"
	envOIDCRedirectURL  = "MF_OIDC_REDIRECT_URL"

	envRedirectLoginURL = "MF_REDIRECT_LOGIN_URL"
)

type config struct {
	logLevel              string
	dbConfig              postgres.Config
	httpConfig            servers.Config
	metricsConfig         servers.Config
	grpcConfig            servers.Config
	emailConf             email.Config
	authConfig            clients.Config
	jaegerURL             string
	authGRPCTimeout       time.Duration
	platformOwnerEmail    string
	platformOwnerPassword string
	passMinLength         int
	loginRateLimit        users.LoginRateLimitConfig
	host                  string
	selfRegisterEnabled   bool
	emailVerifyEnabled    bool
	inviteDuration        time.Duration
	googleOauthConfig     oauth2.Config
	githubOauthConfig     oauth2.Config
	oidcConfig            users.OIDCConfig
	urls                  users.ConfigURLs
	esURL                 string
	esStreamMaxLen        int64
	esBufferSize          int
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

	usersHttpTracer, usersHttpCloser := jaeger.Init("users_http", cfg.jaegerURL, logger)
	defer usersHttpCloser.Close()

	usersGrpcTracer, usersGrpcCloser := jaeger.Init("users_grpc", cfg.jaegerURL, logger)
	defer usersGrpcCloser.Close()

	authTracer, closer := jaeger.Init("users_auth", cfg.jaegerURL, logger)
	defer closer.Close()

	authConn := clientsgrpc.Connect(cfg.authConfig, logger)
	defer authConn.Close()

	auth := authapi.NewClient(authConn, authTracer, cfg.authGRPCTimeout)

	dbTracer, dbCloser := jaeger.Init("users_db", cfg.jaegerURL, logger)
	defer dbCloser.Close()

	pub, err := mfevents.NewPublisher(mfevents.PublisherConfig{
		URL:                  cfg.esURL,
		Stream:               mfevents.UsersStream,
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

	svc := newService(db, dbTracer, auth, cfg, pub, logger)

	g.Go(func() error {
		return servershttp.Start(ctx, httpapi.MakeHandler(svc, auth, usersHttpTracer, logger), cfg.httpConfig, logger)
	})

	g.Go(func() error {
		return servershttp.StartMetrics(ctx, cfg.metricsConfig, logger)
	})

	g.Go(func() error {
		if sig := errors.SignalHandler(ctx); sig != nil {
			cancel()
			logger.Info(fmt.Sprintf("Users service shutdown by signal: %s", sig))
		}
		return nil
	})

	g.Go(func() error {
		return serversgrpc.Start(ctx, usersGrpcTracer, svc, cfg.grpcConfig, logger)
	})

	if err := g.Wait(); err != nil {
		logger.Error(fmt.Sprintf("Users service terminated: %s", err))
	}
}

func loadConfig() config {
	authGRPCTimeout, err := time.ParseDuration(mainflux.Env(envAuthGRPCTimeout, defAuthGRPCTimeout))
	if err != nil {
		log.Fatalf("Invalid %s value: %s", envAuthGRPCTimeout, err.Error())
	}

	tls, err := strconv.ParseBool(mainflux.Env(envAuthClientTLS, defAuthClientTLS))
	if err != nil {
		log.Fatalf("Invalid value passed for %s\n", envAuthClientTLS)
	}

	passMinLength, err := strconv.Atoi(mainflux.Env(envPassMinLength, defPassMinLength))
	if err != nil || passMinLength < users.MinPasswordLength || passMinLength > users.MaxPasswordLength {
		log.Fatalf("Invalid %s value: must be an integer between %d and %d", envPassMinLength, users.MinPasswordLength, users.MaxPasswordLength)
	}

	loginMaxAttempts, err := strconv.Atoi(mainflux.Env(envLoginMaxAttempts, defLoginMaxAttempts))
	if err != nil || loginMaxAttempts < 1 {
		log.Fatalf("Invalid %s value: must be a positive integer", envLoginMaxAttempts)
	}

	loginAttemptsWindow, err := time.ParseDuration(mainflux.Env(envLoginAttemptsWindow, defLoginAttemptsWindow))
	if err != nil || loginAttemptsWindow <= 0 {
		log.Fatalf("Invalid %s value: must be a positive duration", envLoginAttemptsWindow)
	}

	selfRegisterEnabled, err := strconv.ParseBool(mainflux.Env(envSelfRegisterEnabled, defSelfRegisterEnabled))
	if err != nil {
		log.Fatalf("Invalid %s value: %s", envSelfRegisterEnabled, err.Error())
	}

	emailVerifyEnabled, err := strconv.ParseBool(mainflux.Env(envRequireEmailVerification, defRequireEmailVerification))
	if err != nil {
		log.Fatalf("Invalid %s value: %s", envRequireEmailVerification, err.Error())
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
		ServerKey:    mainflux.Env(envServerKey, defServerKey),
		ServerCert:   mainflux.Env(envServerCert, defServerCert),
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
		ServerKey:    mainflux.Env(envServerKey, defServerKey),
		ServerCert:   mainflux.Env(envServerCert, defServerCert),
		Port:         mainflux.Env(envGRPCPort, defGRPCPort),
		StopWaitTime: stopWaitTime,
	}

	emailConf := email.Config{
		FromAddress:  mainflux.Env(envEmailFromAddress, defEmailFromAddress),
		FromName:     mainflux.Env(envEmailFromName, defEmailFromName),
		Host:         mainflux.Env(envEmailHost, defEmailHost),
		Port:         mainflux.Env(envEmailPort, defEmailPort),
		Username:     mainflux.Env(envEmailUsername, defEmailUsername),
		Password:     mainflux.Env(envEmailPassword, defEmailPassword),
		TemplatesDir: mainflux.Env(envEmailTemplatesDir, defEmailTemplatesDir),
	}

	authConfig := clients.Config{
		ClientTLS:  tls,
		CaCerts:    mainflux.Env(envAuthCACerts, defAuthCACerts),
		URL:        mainflux.Env(envAuthGRPCURL, defAuthGRPCURL),
		ClientName: clients.Auth,
	}

	googleOauthConfig := oauth2.Config{
		ClientID:     mainflux.Env(envGoogleClientID, defClientID),
		ClientSecret: mainflux.Env(envGoogleClientSecret, defClientSecret),
		RedirectURL:  fmt.Sprintf("%s%s", mainflux.Env(envHost, defHost), mainflux.Env(envGoogleRedirectURL, defRedirectURL)),
		Scopes:       []string{"email"},
		Endpoint:     google.Endpoint,
	}

	githubOauthConfig := oauth2.Config{
		ClientID:     mainflux.Env(envGitHubClientID, defClientID),
		ClientSecret: mainflux.Env(envGitHubClientSecret, defClientSecret),
		RedirectURL:  fmt.Sprintf("%s%s", mainflux.Env(envHost, defHost), mainflux.Env(envGitHubRedirectURL, defRedirectURL)),
		Scopes:       []string{"user:email"},
		Endpoint:     github.Endpoint,
	}

	oidcConfig := users.OIDCConfig{
		IssuerURL: mainflux.Env(envOIDCIssuerURL, defOIDCIssuerURL),
		OAuth: oauth2.Config{
			ClientID:     mainflux.Env(envOIDCClientID, defClientID),
			ClientSecret: mainflux.Env(envOIDCClientSecret, defClientSecret),
			RedirectURL:  fmt.Sprintf("%s%s", mainflux.Env(envHost, defHost), mainflux.Env(envOIDCRedirectURL, defRedirectURL)),
			Scopes:       []string{oidc.ScopeOpenID, "email", "profile"},
		},
	}

	urls := users.ConfigURLs{
		GoogleUserInfoURL:   mainflux.Env(envGoogleUserInfo, defUserInfo),
		GitHubUserInfoURL:   mainflux.Env(envGitHubUserInfo, defUserInfo),
		GitHubUserEmailsURL: mainflux.Env(envGitHubUserEmails, defUserInfo),
		RedirectLoginURL:    fmt.Sprintf("%s%s", mainflux.Env(envHost, defHost), mainflux.Env(envRedirectLoginURL, defRedirectLoginURL)),
	}

	inviteDuration, err := time.ParseDuration(mainflux.Env(envInviteDuration, defInviteDuration))
	if err != nil {
		log.Fatal(err)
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
		logLevel:              mainflux.Env(envLogLevel, defLogLevel),
		dbConfig:              dbConfig,
		httpConfig:            httpConfig,
		metricsConfig:         metricsConfig,
		grpcConfig:            grpcConfig,
		emailConf:             emailConf,
		authConfig:            authConfig,
		jaegerURL:             mainflux.Env(envJaegerURL, defJaegerURL),
		authGRPCTimeout:       authGRPCTimeout,
		platformOwnerEmail:    mainflux.Env(envPlatformOwnerEmail, defPlatformOwnerEmail),
		platformOwnerPassword: mainflux.Env(envPlatformOwnerPassword, defPlatformOwnerPassword),
		host:                  mainflux.Env(envHost, defHost),
		passMinLength:         passMinLength,
		loginRateLimit: users.LoginRateLimitConfig{
			MaxAttempts: loginMaxAttempts,
			Window:      loginAttemptsWindow,
		},
		selfRegisterEnabled: selfRegisterEnabled,
		emailVerifyEnabled:  emailVerifyEnabled,
		inviteDuration:      inviteDuration,
		googleOauthConfig:   googleOauthConfig,
		githubOauthConfig:   githubOauthConfig,
		oidcConfig:          oidcConfig,
		urls:                urls,
		esURL:               mainflux.Env(envESURL, defESURL),
		esStreamMaxLen:      esStreamMaxLen,
		esBufferSize:        esBufferSize,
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

func newService(db *sqlx.DB, tracer opentracing.Tracer, ac domain.AuthClient, c config, pub mfevents.Publisher, logger logger.Logger) users.Service {
	database := dbutil.NewDatabase(db)
	hasher := argon2.New()
	// Only verifies bcrypt hashes from earlier versions, replaced on login; remove once none remain.
	legacyHasher := bcrypt.New()
	userRepo := tracing.UserRepositoryMiddleware(postgres.NewUserRepo(database), tracer)
	verificationRepo := tracing.VerificationRepositoryMiddleware(postgres.NewEmailVerificationRepo(database), tracer)
	platformInvitesRepo := tracing.PlatformInvitesRepositoryMiddleware(postgres.NewPlatformInvitesRepo(database), tracer)
	identityRepo := tracing.IdentityRepositoryMiddleware(postgres.NewIdentityRepo(database), tracer)

	svcEmailer, err := emailer.New(c.host, &c.emailConf)
	if err != nil {
		logger.Error(fmt.Sprintf("Failed to configure e-mailing util: %s", err.Error()))
	}

	svcEmailer = emailer.LoggingMiddleware(svcEmailer, logger)
	svcEmailer = emailer.MetricsMiddleware(
		svcEmailer,
		kitprometheus.NewCounterFrom(stdprometheus.CounterOpts{
			Namespace: "users",
			Subsystem: "email",
			Name:      "request_count",
			Help:      "Number of requests received.",
		}, []string{"method"}),
		kitprometheus.NewSummaryFrom(stdprometheus.SummaryOpts{
			Namespace: "users",
			Subsystem: "email",
			Name:      "request_latency_microseconds",
			Help:      "Total duration of requests in microseconds.",
		}, []string{"method"}),
	)

	idProvider := uuid.New()

	usersCfg := users.Config{
		InviteDuration:      c.inviteDuration,
		EmailVerifyEnabled:  c.emailVerifyEnabled,
		SelfRegisterEnabled: c.selfRegisterEnabled,
		GoogleOAuth:         c.googleOauthConfig,
		GitHubOAuth:         c.githubOauthConfig,
		OIDC:                c.oidcConfig,
		URLs:                c.urls,
		PassMinLength:       c.passMinLength,
		LoginRateLimit:      c.loginRateLimit,
	}

	svc := users.New(userRepo, verificationRepo, platformInvitesRepo, identityRepo, hasher, legacyHasher, ac, svcEmailer, idProvider, logger, usersCfg)
	svc = rediscache.NewEventStoreMiddleware(svc, ac, pub, usersCfg.EmailVerifyEnabled)
	svc = api.LoggingMiddleware(svc, logger)
	svc = api.MetricsMiddleware(
		svc,
		kitprometheus.NewCounterFrom(stdprometheus.CounterOpts{
			Namespace: "users",
			Subsystem: "api",
			Name:      "request_count",
			Help:      "Number of requests received.",
		}, []string{"method"}),
		kitprometheus.NewSummaryFrom(stdprometheus.SummaryOpts{
			Namespace: "users",
			Subsystem: "api",
			Name:      "request_latency_microseconds",
			Help:      "Total duration of requests in microseconds.",
		}, []string{"method"}),
	)
	if err := createPlatformOwner(svc, c); err != nil {
		logger.Error("failed to create platform owner: " + err.Error())
		os.Exit(1)
	}

	return svc
}

func createPlatformOwner(svc users.Service, c config) error {
	user := users.User{
		Email:    c.platformOwnerEmail,
		Password: c.platformOwnerPassword,
	}

	if err := svc.RegisterPlatformOwner(context.Background(), user); err != nil {
		return err
	}

	return nil
}
