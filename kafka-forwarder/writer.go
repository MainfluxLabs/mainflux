// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package forwarder

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	stderrors "errors"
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

	flushTimeout    = time.Millisecond
	maxAttempts     = 3
	writeBackoffMin = 100 * time.Millisecond
	writeBackoffMax = time.Second
)

var (
	ErrInvalidSASLMechanism = errors.New("invalid SASL mechanism")
	ErrInvalidCACerts       = errors.New("failed to load CA certificates")
)

type Config struct {
	Brokers                []string
	BatchSize              int
	WriteTimeout           time.Duration
	DialTimeout            time.Duration
	TopicPartitions        int
	TopicReplicationFactor int
	SASLMechanism          string
	Username               string
	Password               string
	ClientTLS              bool
	CACerts                string
	TLSSkipVerify          bool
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
	transport, err := newTransport(cfg)
	if err != nil {
		return nil, err
	}

	return &kafka.Writer{
		Addr:            kafka.TCP(cfg.Brokers...),
		Balancer:        &kafka.Hash{},
		BatchSize:       cfg.BatchSize,
		BatchTimeout:    flushTimeout,
		WriteTimeout:    cfg.WriteTimeout,
		MaxAttempts:     maxAttempts,
		WriteBackoffMin: writeBackoffMin,
		WriteBackoffMax: writeBackoffMax,
		RequiredAcks:    kafka.RequireAll,
		Transport:       transport,
	}, nil
}

func MaxWriteTime(cfg Config) time.Duration {
	return (maxAttempts + 1) * (cfg.WriteTimeout + writeBackoffMax)
}

type topicCreator struct {
	client            *kafka.Client
	partitions        int
	replicationFactor int
}

func NewTopicCreator(cfg Config) (TopicCreator, error) {
	transport, err := newTransport(cfg)
	if err != nil {
		return nil, err
	}

	return topicCreator{
		client: &kafka.Client{
			Addr:      kafka.TCP(cfg.Brokers...),
			Timeout:   cfg.WriteTimeout,
			Transport: transport,
		},
		partitions:        cfg.TopicPartitions,
		replicationFactor: cfg.TopicReplicationFactor,
	}, nil
}

func (tc topicCreator) CreateTopics(ctx context.Context, topics ...string) error {
	configs := make([]kafka.TopicConfig, len(topics))
	for i, topic := range topics {
		configs[i] = kafka.TopicConfig{
			Topic:             topic,
			NumPartitions:     tc.partitions,
			ReplicationFactor: tc.replicationFactor,
		}
	}

	res, err := tc.client.CreateTopics(ctx, &kafka.CreateTopicsRequest{Topics: configs})
	if err != nil {
		return err
	}

	for _, err := range res.Errors {
		if err != nil && !stderrors.Is(err, kafka.TopicAlreadyExists) {
			return err
		}
	}

	return nil
}

func newTransport(cfg Config) (*kafka.Transport, error) {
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

	return &kafka.Transport{
		DialTimeout: cfg.DialTimeout,
		SASL:        mechanism,
		TLS:         tlsConfig,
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
