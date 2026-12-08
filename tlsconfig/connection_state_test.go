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

func TestKeyExchangeName(t *testing.T) {
	for _, tc := range []struct {
		name     string
		state    tls.ConnectionState
		expected string
	}{
		{name: "P-256", state: tls.ConnectionState{Version: tls.VersionTLS13, CurveID: tls.CurveP256}, expected: "secp256r1"},
		{name: "P-384", state: tls.ConnectionState{Version: tls.VersionTLS13, CurveID: tls.CurveP384}, expected: "secp384r1"},
		{name: "P-521", state: tls.ConnectionState{Version: tls.VersionTLS13, CurveID: tls.CurveP521}, expected: "secp521r1"},
		{name: "X25519", state: tls.ConnectionState{Version: tls.VersionTLS13, CurveID: tls.X25519}, expected: "x25519"},
		{name: "X25519MLKEM768", state: tls.ConnectionState{Version: tls.VersionTLS13, CurveID: tls.X25519MLKEM768}, expected: "x25519mlkem768"},
		{name: "SecP256r1MLKEM768", state: tls.ConnectionState{Version: tls.VersionTLS13, CurveID: tls.SecP256r1MLKEM768}, expected: "secp256r1mlkem768"},
		{name: "SecP384r1MLKEM1024", state: tls.ConnectionState{Version: tls.VersionTLS13, CurveID: tls.SecP384r1MLKEM1024}, expected: "secp384r1mlkem1024"},
		{name: "MLKEM1024", state: tls.ConnectionState{Version: tls.VersionTLS13, CurveID: tls.MLKEM1024}, expected: "mlkem1024"},
		{name: "unrecognized CurveID", state: tls.ConnectionState{Version: tls.VersionTLS13, CurveID: 1234}, expected: "unknown"},
		{name: "resumed TLS 1.3", state: tls.ConnectionState{Version: tls.VersionTLS13, DidResume: true, CurveID: tls.X25519MLKEM768}, expected: "x25519mlkem768"},
		{name: "resumed TLS 1.2", state: tls.ConnectionState{Version: tls.VersionTLS12, DidResume: true, CurveID: tls.X25519}, expected: "none"},
		{name: "TLS 1.2 RSA key exchange", state: tls.ConnectionState{Version: tls.VersionTLS12, CipherSuite: tls.TLS_RSA_WITH_AES_128_GCM_SHA256}, expected: "rsa"},
		{name: "TLS 1.2 ECDHE suite without CurveID", state: tls.ConnectionState{Version: tls.VersionTLS12, CipherSuite: tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256}, expected: "unknown"},
		{name: "no negotiated state", expected: "unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, tlsconfig.KeyExchangeName(tc.state))
		})
	}
}

func TestProtocolName(t *testing.T) {
	for version, expected := range map[uint16]string{
		tls.VersionTLS10: "TLSv1",
		tls.VersionTLS11: "TLSv1.1",
		tls.VersionTLS12: "TLSv1.2",
		tls.VersionTLS13: "TLSv1.3",
		0:                "unknown",
	} {
		assert.Equal(t, expected, tlsconfig.ProtocolName(tls.ConnectionState{Version: version}))
	}
}

// TestKeyExchangeNameHandshake verifies the names reported for handshakes performed by crypto/tls, including resumed
// connections, for which crypto/tls reports the CurveID of the original handshake in TLS 1.2.
func TestKeyExchangeNameHandshake(t *testing.T) {
	for _, tc := range []struct {
		name            string
		version         uint16
		curve           tls.CurveID
		expected        string
		expectedResumed string
	}{
		{name: "TLS 1.3 X25519MLKEM768", version: tls.VersionTLS13, curve: tls.X25519MLKEM768, expected: "x25519mlkem768", expectedResumed: "x25519mlkem768"},
		{name: "TLS 1.3 MLKEM1024", version: tls.VersionTLS13, curve: tls.MLKEM1024, expected: "mlkem1024", expectedResumed: "mlkem1024"},
		{name: "TLS 1.2 P-256", version: tls.VersionTLS12, curve: tls.CurveP256, expected: "secp256r1", expectedResumed: "none"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			serverCfg, err := tlsconfig.NewServerConfig(tlsconfig.TLSCertFromFiles(serverCertFile, serverKeyFile))
			require.NoError(t, err)
			serverCfg.MaxVersion = tc.version
			serverCfg.CurvePreferences = []tls.CurveID{tc.curve}
			server := httptest.NewUnstartedServer(http.NotFoundHandler())
			server.TLS = serverCfg
			server.StartTLS()
			defer server.Close()

			clientCfg, err := tlsconfig.NewClientConfig(tlsconfig.ClientRootCAs(tlsconfig.CertPoolFromCAFiles(caCertFile)))
			require.NoError(t, err)
			clientCfg.CurvePreferences = []tls.CurveID{tc.curve}
			clientCfg.ClientSessionCache = tls.NewLRUClientSessionCache(1)

			first := handshakeState(t, server.Listener.Addr().String(), clientCfg)
			require.False(t, first.DidResume)
			assert.Equal(t, tc.expected, tlsconfig.KeyExchangeName(first))

			resumed := handshakeState(t, server.Listener.Addr().String(), clientCfg)
			require.True(t, resumed.DidResume)
			assert.Equal(t, tc.expectedResumed, tlsconfig.KeyExchangeName(resumed))
		})
	}
}

func handshakeState(t *testing.T, addr string, cfg *tls.Config) tls.ConnectionState {
	conn, err := tls.Dial("tcp", addr, cfg)
	require.NoError(t, err)
	defer func() {
		_ = conn.Close()
	}()
	// TLS 1.3 session tickets are sent after the handshake, so a request is made to receive them before the
	// connection is closed.
	_, err = conn.Write([]byte("GET / HTTP/1.0\r\n\r\n"))
	require.NoError(t, err)
	_, err = conn.Read(make([]byte, 1))
	require.NoError(t, err)
	return conn.ConnectionState()
}
