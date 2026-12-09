// Copyright (c) 2026 Palantir Technologies. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package tlsconfig

import (
	"crypto/tls"
)

// PQKeyExchangeGroups returns the key exchange groups that are PQ. Includes both hybrid schemes and pure PQ schemes.
// The content of this list is hard-coded and should be reviewed/updated as necessary.
func PQKeyExchangeGroups() []tls.CurveID {
	return []tls.CurveID{
		tls.X25519MLKEM768,
		tls.SecP256r1MLKEM768,
		tls.SecP384r1MLKEM1024,
		tls.MLKEM1024,
	}
}

// ClassicalKeyExchangeGroups returns the key exchange groups that are classical. Does not include any hybrid schemes
// or PQ schemes. The content of this list is hard-coded and should be reviewed/updated as necessary.
func ClassicalKeyExchangeGroups() []tls.CurveID {
	return []tls.CurveID{
		tls.X25519,
		tls.CurveP256,
		tls.CurveP384,
		tls.CurveP521,
	}
}
