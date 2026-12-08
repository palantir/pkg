// Copyright (c) 2026 Palantir Technologies. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package tlsconfig_test

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/palantir/pkg/tlsconfig"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestKeyExchangeGroups(t *testing.T) {
	for _, tc := range []struct {
		name     string
		groups   func() []tls.CurveID
		expected []tls.CurveID
	}{
		{
			name:   "PQ",
			groups: tlsconfig.PQKeyExchangeGroups,
			expected: []tls.CurveID{
				tls.X25519MLKEM768,
				tls.SecP256r1MLKEM768,
				tls.SecP384r1MLKEM1024,
				tls.MLKEM1024,
			},
		},
		{
			name:   "classical",
			groups: tlsconfig.ClassicalKeyExchangeGroups,
			expected: []tls.CurveID{
				tls.X25519,
				tls.CurveP256,
				tls.CurveP384,
				tls.CurveP521,
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			groups := tc.groups()
			assert.Equal(t, tc.expected, groups)

			groups[0] = tls.CurveP521
			assert.Equal(t, tc.expected, tc.groups())
		})
	}
}

func TestKeyExchangeGroupsClient(t *testing.T) {
	groups := append(tlsconfig.PQKeyExchangeGroups(), tlsconfig.ClassicalKeyExchangeGroups()...)
	for _, tc := range []struct {
		name    string
		version uint16
		curve   tls.CurveID
	}{
		{name: "MLKEM1024", version: tls.VersionTLS13, curve: tls.MLKEM1024},
		{name: "X25519MLKEM768", version: tls.VersionTLS13, curve: tls.X25519MLKEM768},
		{name: "SecP384r1MLKEM1024", version: tls.VersionTLS13, curve: tls.SecP384r1MLKEM1024},
		{name: "X25519 TLS 1.3", version: tls.VersionTLS13, curve: tls.X25519},
		{name: "P-256 TLS 1.2", version: tls.VersionTLS12, curve: tls.CurveP256},
	} {
		t.Run(tc.name, func(t *testing.T) {
			serverCfg, err := tlsconfig.NewServerConfig(
				tlsconfig.TLSCertFromFiles(serverCertFile, serverKeyFile),
				tlsconfig.ServerKeyExchangeGroups(tc.curve),
			)
			require.NoError(t, err)
			serverCfg.MinVersion = tc.version
			serverCfg.MaxVersion = tc.version
			clientCfg, err := tlsconfig.NewClientConfig(
				tlsconfig.ClientRootCAs(tlsconfig.CertPoolFromCAFiles(caCertFile)),
				tlsconfig.ClientKeyExchangeGroups(groups...),
			)
			require.NoError(t, err)

			state := handshake(t, serverCfg, clientCfg)
			assert.Equal(t, tc.version, state.Version)
			assert.Equal(t, tc.curve, state.CurveID)
		})
	}
}

func TestKeyExchangeGroupsServer(t *testing.T) {
	groups := append(tlsconfig.PQKeyExchangeGroups(), tlsconfig.ClassicalKeyExchangeGroups()...)
	serverCfg, err := tlsconfig.NewServerConfig(
		tlsconfig.TLSCertFromFiles(serverCertFile, serverKeyFile),
		tlsconfig.ServerKeyExchangeGroups(groups...),
	)
	require.NoError(t, err)
	for _, tc := range []struct {
		name  string
		curve tls.CurveID
	}{
		{name: "MLKEM1024", curve: tls.MLKEM1024},
		{name: "X25519MLKEM768", curve: tls.X25519MLKEM768},
		{name: "X25519", curve: tls.X25519},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clientCfg, err := tlsconfig.NewClientConfig(
				tlsconfig.ClientRootCAs(tlsconfig.CertPoolFromCAFiles(caCertFile)),
				tlsconfig.ClientKeyExchangeGroups(tc.curve),
			)
			require.NoError(t, err)

			assert.Equal(t, tc.curve, handshake(t, serverCfg.Clone(), clientCfg).CurveID)
		})
	}
}

func handshake(t *testing.T, serverCfg, clientCfg *tls.Config) tls.ConnectionState {
	server := httptest.NewUnstartedServer(http.NotFoundHandler())
	server.TLS = serverCfg
	server.StartTLS()
	t.Cleanup(server.Close)

	conn, err := tls.Dial("tcp", server.Listener.Addr().String(), clientCfg)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = conn.Close()
	})
	return conn.ConnectionState()
}
