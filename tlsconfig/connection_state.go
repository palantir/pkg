// Copyright (c) 2026 Palantir Technologies. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package tlsconfig

import (
	"crypto/tls"
	"strings"
)

// KeyExchangeName returns the name of the key exchange mechanism negotiated for the connection, using the lowercased
// IANA TLS Supported Groups name (for example, "x25519mlkem768" or "secp256r1"). It returns "rsa" for TLS 1.2 RSA key
// exchange, "none" for resumed TLS 1.2 connections, which do not perform a key exchange, and "unknown" otherwise. The
// set of returned values is fixed, so it is suitable for use as a metric tag value.
func KeyExchangeName(state tls.ConnectionState) string {
	// crypto/tls reports the CurveID of the original handshake for resumed TLS 1.2 connections. Resumed TLS 1.3
	// connections perform a new key exchange, so their CurveID is reported.
	if state.DidResume && state.Version <= tls.VersionTLS12 {
		return "none"
	}
	switch state.CurveID {
	case tls.CurveP256:
		return "secp256r1"
	case tls.CurveP384:
		return "secp384r1"
	case tls.CurveP521:
		return "secp521r1"
	case tls.X25519:
		return "x25519"
	case tls.X25519MLKEM768:
		return "x25519mlkem768"
	case tls.SecP256r1MLKEM768:
		return "secp256r1mlkem768"
	case tls.SecP384r1MLKEM1024:
		return "secp384r1mlkem1024"
	case tls.MLKEM1024:
		return "mlkem1024"
	case 0:
		// RSA key exchange is the only key exchange for which crypto/tls does not report a CurveID. The prefix excludes
		// TLS_ECDHE_RSA_* cipher suites, which use ECDHE key exchange with RSA signatures.
		if state.Version != 0 && state.Version <= tls.VersionTLS12 && strings.HasPrefix(tls.CipherSuiteName(state.CipherSuite), "TLS_RSA_") {
			return "rsa"
		}
	}
	return "unknown"
}

// ProtocolName returns the name of the TLS protocol version negotiated for the connection, using the names returned
// by Java's SSLSession.getProtocol (for example, "TLSv1.3"). It returns "unknown" for other versions.
func ProtocolName(state tls.ConnectionState) string {
	switch state.Version {
	case tls.VersionTLS10:
		return "TLSv1"
	case tls.VersionTLS11:
		return "TLSv1.1"
	case tls.VersionTLS12:
		return "TLSv1.2"
	case tls.VersionTLS13:
		return "TLSv1.3"
	}
	return "unknown"
}
