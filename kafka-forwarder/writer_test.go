// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package forwarder_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"

	forwarder "github.com/MainfluxLabs/mainflux/kafka-forwarder"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/segmentio/kafka-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	brokerAddr = "localhost:9092"
	username   = "mainflux"
	password   = "secret"
)

func TestNewWriter(t *testing.T) {
	dir := t.TempDir()
	validCA := writeCA(t, dir)
	invalidCA := filepath.Join(dir, "invalid.pem")
	require.Nil(t, os.WriteFile(invalidCA, []byte("invalid"), 0o600))

	cases := []struct {
		desc      string
		mechanism string
		clientTLS bool
		caCerts   string
		saslName  string
		tls       bool
		rootCAs   bool
		err       error
	}{
		{
			desc:      "create writer without SASL and TLS",
			mechanism: forwarder.SASLNone,
			err:       nil,
		},
		{
			desc:      "create writer with plain SASL",
			mechanism: forwarder.SASLPlain,
			saslName:  "PLAIN",
			err:       nil,
		},
		{
			desc:      "create writer with SCRAM-SHA-256 SASL",
			mechanism: forwarder.SASLScramSHA256,
			saslName:  "SCRAM-SHA-256",
			err:       nil,
		},
		{
			desc:      "create writer with SCRAM-SHA-512 SASL",
			mechanism: forwarder.SASLScramSHA512,
			saslName:  "SCRAM-SHA-512",
			err:       nil,
		},
		{
			desc:      "create writer with invalid SASL mechanism",
			mechanism: "gssapi",
			err:       forwarder.ErrInvalidSASLMechanism,
		},
		{
			desc:      "create writer with empty SASL mechanism",
			mechanism: "",
			err:       forwarder.ErrInvalidSASLMechanism,
		},
		{
			desc:      "create writer with TLS and system CAs",
			mechanism: forwarder.SASLNone,
			clientTLS: true,
			tls:       true,
			err:       nil,
		},
		{
			desc:      "create writer with TLS and CA file",
			mechanism: forwarder.SASLNone,
			clientTLS: true,
			caCerts:   validCA,
			tls:       true,
			rootCAs:   true,
			err:       nil,
		},
		{
			desc:      "create writer with CA file and TLS disabled",
			mechanism: forwarder.SASLNone,
			caCerts:   validCA,
			err:       nil,
		},
		{
			desc:      "create writer with missing CA file",
			mechanism: forwarder.SASLNone,
			clientTLS: true,
			caCerts:   filepath.Join(dir, "missing.pem"),
			err:       forwarder.ErrInvalidCACerts,
		},
		{
			desc:      "create writer with invalid CA file",
			mechanism: forwarder.SASLNone,
			clientTLS: true,
			caCerts:   invalidCA,
			err:       forwarder.ErrInvalidCACerts,
		},
	}

	for _, tc := range cases {
		cfg := forwarder.Config{
			Brokers:       []string{brokerAddr},
			BatchSize:     100,
			WriteTimeout:  time.Second,
			DialTimeout:   time.Second,
			SASLMechanism: tc.mechanism,
			Username:      username,
			Password:      password,
			ClientTLS:     tc.clientTLS,
			CACerts:       tc.caCerts,
		}

		writer, err := forwarder.NewWriter(cfg)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err))
		if err != nil {
			continue
		}

		transport, ok := writer.Transport.(*kafka.Transport)
		require.True(t, ok, fmt.Sprintf("%s: unexpected transport %T", tc.desc, writer.Transport))
		assert.Empty(t, writer.Topic, fmt.Sprintf("%s: unexpected topic", tc.desc))
		assert.Equal(t, kafka.RequireAll, writer.RequiredAcks, fmt.Sprintf("%s: unexpected required acks", tc.desc))
		assert.IsType(t, &kafka.Hash{}, writer.Balancer, fmt.Sprintf("%s: unexpected balancer", tc.desc))
		assert.Equal(t, tc.saslName, saslName(transport), fmt.Sprintf("%s: unexpected SASL mechanism", tc.desc))
		assert.Equal(t, tc.tls, transport.TLS != nil, fmt.Sprintf("%s: unexpected TLS config", tc.desc))
		assert.Equal(t, tc.rootCAs, transport.TLS != nil && transport.TLS.RootCAs != nil, fmt.Sprintf("%s: unexpected root CAs", tc.desc))
	}
}

func TestMaxWriteTime(t *testing.T) {
	cases := []struct {
		desc         string
		writeTimeout time.Duration
		maxWriteTime time.Duration
	}{
		{
			desc:         "max write time with default write timeout",
			writeTimeout: 10 * time.Second,
			maxWriteTime: 44 * time.Second,
		},
		{
			desc:         "max write time with short write timeout",
			writeTimeout: time.Second,
			maxWriteTime: 8 * time.Second,
		},
	}

	for _, tc := range cases {
		maxWriteTime := forwarder.MaxWriteTime(forwarder.Config{WriteTimeout: tc.writeTimeout})
		assert.Equal(t, tc.maxWriteTime, maxWriteTime, fmt.Sprintf("%s: expected %s got %s", tc.desc, tc.maxWriteTime, maxWriteTime))
	}
}

func TestNewTopicCreator(t *testing.T) {
	dir := t.TempDir()
	validCA := writeCA(t, dir)

	cases := []struct {
		desc      string
		mechanism string
		clientTLS bool
		caCerts   string
		err       error
	}{
		{
			desc:      "create topic creator without SASL and TLS",
			mechanism: forwarder.SASLNone,
			err:       nil,
		},
		{
			desc:      "create topic creator with SASL SCRAM-SHA-512 and TLS",
			mechanism: forwarder.SASLScramSHA512,
			clientTLS: true,
			caCerts:   validCA,
			err:       nil,
		},
		{
			desc:      "create topic creator with invalid SASL mechanism",
			mechanism: "kerberos",
			err:       forwarder.ErrInvalidSASLMechanism,
		},
		{
			desc:      "create topic creator with missing CA file",
			mechanism: forwarder.SASLNone,
			clientTLS: true,
			caCerts:   filepath.Join(dir, "missing.pem"),
			err:       forwarder.ErrInvalidCACerts,
		},
	}

	for _, tc := range cases {
		cfg := forwarder.Config{
			Brokers:       []string{brokerAddr},
			SASLMechanism: tc.mechanism,
			Username:      username,
			Password:      password,
			ClientTLS:     tc.clientTLS,
			CACerts:       tc.caCerts,
		}

		_, err := forwarder.NewTopicCreator(cfg)
		assert.True(t, errors.Contains(err, tc.err), fmt.Sprintf("%s: expected %s got %s\n", tc.desc, tc.err, err))
	}
}

func saslName(transport *kafka.Transport) string {
	if transport.SASL == nil {
		return ""
	}

	return transport.SASL.Name()
}

func writeCA(t *testing.T, dir string) string {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "Mainflux Test CA"},
		NotBefore:             time.Now(),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	path := filepath.Join(dir, "ca.pem")
	err = os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600)
	require.Nil(t, err, fmt.Sprintf("unexpected error: %s", err))

	return path
}
