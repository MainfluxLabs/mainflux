// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package forwarder

import (
	"crypto/tls"
	"crypto/x509"
	"os"
	"time"

	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/segmentio/kafka-go"
	"github.com/segmentio/kafka-go/sasl"
	"github.com/segmentio/kafka-go/sasl/plain"
	"github.com/segmentio/kafka-go/sasl/scram"
)

const (
	SASLNone        = "none"
	SASLPlain       = "plain"
	SASLScramSHA256 = "scram-sha-256"
	SASLScramSHA512 = "scram-sha-512"

	flushTimeout = time.Millisecond
)

var (
	ErrInvalidSASLMechanism = errors.New("invalid SASL mechanism")
	ErrInvalidCACerts       = errors.New("failed to load CA certificates")
)

type Config struct {
	Brokers       []string
	Topic         string
	BatchSize     int
	WriteTimeout  time.Duration
	DialTimeout   time.Duration
	SASLMechanism string
	Username      string
	Password      string
	ClientTLS     bool
	CACerts       string
	TLSSkipVerify bool
}

var mechanisms = map[string]func(username, password string) (sasl.Mechanism, error){
	SASLNone: func(string, string) (sasl.Mechanism, error) {
		return nil, nil
	},
	SASLPlain: func(username, password string) (sasl.Mechanism, error) {
		return plain.Mechanism{Username: username, Password: password}, nil
	},
	SASLScramSHA256: func(username, password string) (sasl.Mechanism, error) {
		return scram.Mechanism(scram.SHA256, username, password)
	},
	SASLScramSHA512: func(username, password string) (sasl.Mechanism, error) {
		return scram.Mechanism(scram.SHA512, username, password)
	},
}

func NewWriter(cfg Config) (*kafka.Writer, error) {
	newMechanism, ok := mechanisms[cfg.SASLMechanism]
	if !ok {
		return nil, ErrInvalidSASLMechanism
	}

	mechanism, err := newMechanism(cfg.Username, cfg.Password)
	if err != nil {
		return nil, errors.Wrap(ErrInvalidSASLMechanism, err)
	}

	tlsConfig, err := newTLSConfig(cfg)
	if err != nil {
		return nil, err
	}

	return &kafka.Writer{
		Addr:         kafka.TCP(cfg.Brokers...),
		Topic:        cfg.Topic,
		Balancer:     &kafka.Hash{},
		BatchSize:    cfg.BatchSize,
		BatchTimeout: flushTimeout,
		WriteTimeout: cfg.WriteTimeout,
		MaxAttempts:  1,
		RequiredAcks: kafka.RequireAll,
		Transport: &kafka.Transport{
			DialTimeout: cfg.DialTimeout,
			SASL:        mechanism,
			TLS:         tlsConfig,
		},
	}, nil
}

func newTLSConfig(cfg Config) (*tls.Config, error) {
	if !cfg.ClientTLS {
		return nil, nil
	}

	tlsConfig := &tls.Config{InsecureSkipVerify: cfg.TLSSkipVerify}
	if cfg.CACerts == "" {
		return tlsConfig, nil
	}

	pem, err := os.ReadFile(cfg.CACerts)
	if err != nil {
		return nil, errors.Wrap(ErrInvalidCACerts, err)
	}

	tlsConfig.RootCAs = x509.NewCertPool()
	if !tlsConfig.RootCAs.AppendCertsFromPEM(pem) {
		return nil, ErrInvalidCACerts
	}

	return tlsConfig, nil
}
