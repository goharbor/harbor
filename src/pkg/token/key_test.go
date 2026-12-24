// Copyright Project Harbor Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//    http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package token

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"

	registrytoken "github.com/docker/distribution/registry/auth/token"
	"github.com/docker/libtrust"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type keyCase struct {
	name string
	key  crypto.Signer
	pem  func(t *testing.T, k crypto.Signer) []byte
	alg  string
}

func pkcs1PEM(t *testing.T, k crypto.Signer) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k.(*rsa.PrivateKey))})
}

func sec1PEM(t *testing.T, k crypto.Signer) []byte {
	der, err := x509.MarshalECPrivateKey(k.(*ecdsa.PrivateKey))
	require.NoError(t, err)
	return pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der})
}

func pkcs8PEM(t *testing.T, k crypto.Signer) []byte {
	der, err := x509.MarshalPKCS8PrivateKey(k)
	require.NoError(t, err)
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
}

func mustRSA(t *testing.T, bits int) crypto.Signer {
	k, err := rsa.GenerateKey(rand.Reader, bits)
	require.NoError(t, err)
	return k
}

func mustEC(t *testing.T, c elliptic.Curve) crypto.Signer {
	k, err := ecdsa.GenerateKey(c, rand.Reader)
	require.NoError(t, err)
	return k
}

func writeKey(t *testing.T, keyPEM []byte) string {
	p := filepath.Join(t.TempDir(), "private_key.pem")
	require.NoError(t, os.WriteFile(p, keyPEM, 0o600))
	return p
}

func selfSignedCert(t *testing.T, k crypto.Signer) *x509.Certificate {
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "harbor-token-issuer"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, k.Public(), k)
	require.NoError(t, err)
	cert, err := x509.ParseCertificate(der)
	require.NoError(t, err)
	return cert
}

// registryVerify checks the token the way the registry does: kid lookup in keys built from its root cert bundle.
func registryVerify(t *testing.T, raw string, cert *x509.Certificate, issuer, audience string) error {
	pub, err := libtrust.FromCryptoPublicKey(cert.PublicKey)
	require.NoError(t, err)
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	tok, err := registrytoken.NewToken(raw)
	if err != nil {
		return err
	}
	return tok.Verify(registrytoken.VerifyOptions{
		TrustedIssuers:    []string{issuer},
		AcceptedAudiences: []string{audience},
		Roots:             roots,
		TrustedKeys:       map[string]libtrust.PublicKey{pub.KeyID(): pub},
	})
}

func TestNewOptionsForKey(t *testing.T) {
	cases := []keyCase{
		{"RSA PKCS#1", mustRSA(t, 2048), pkcs1PEM, "RS256"},
		{"RSA-4096 PKCS#8", mustRSA(t, 4096), pkcs8PEM, "RS256"},
		{"P-256 SEC1", mustEC(t, elliptic.P256()), sec1PEM, "ES256"},
		{"P-384 SEC1", mustEC(t, elliptic.P384()), sec1PEM, "ES384"},
		{"P-384 PKCS#8", mustEC(t, elliptic.P384()), pkcs8PEM, "ES384"},
		{"P-521 SEC1", mustEC(t, elliptic.P521()), sec1PEM, "ES512"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			const issuer, audience = "harbor-token-issuer", "harbor-registry"
			opt, err := NewOptionsForKey(issuer, writeKey(t, c.pem(t, c.key)))
			require.NoError(t, err)
			assert.Equal(t, c.alg, opt.SignMethod.Alg())

			now := time.Now()
			claims := &jwt.RegisteredClaims{
				Issuer:    issuer,
				Subject:   "tester",
				Audience:  jwt.ClaimStrings{audience},
				ExpiresAt: jwt.NewNumericDate(now.Add(time.Minute)),
				NotBefore: jwt.NewNumericDate(now),
				IssuedAt:  jwt.NewNumericDate(now),
			}
			tok, err := New(opt, claims)
			require.NoError(t, err)
			kid, err := opt.KeyID()
			require.NoError(t, err)
			tok.Header["kid"] = kid
			raw, err := tok.Raw()
			require.NoError(t, err)

			_, err = Parse(opt, raw, &jwt.RegisteredClaims{})
			assert.NoError(t, err, "core parses its own token")
			assert.NoError(t, registryVerify(t, raw, selfSignedCert(t, c.key), issuer, audience), "registry accepts the token")
			assert.Error(t, registryVerify(t, raw, selfSignedCert(t, mustEC(t, elliptic.P384())), issuer, audience), "registry rejects a token from another key")
		})
	}
}

func TestNewOptionsForKeyUnsupported(t *testing.T) {
	_, edKey, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	for name, keyPEM := range map[string][]byte{
		"Ed25519": pkcs8PEM(t, edKey),
		"P-224":   sec1PEM(t, mustEC(t, elliptic.P224())),
		"not PEM": []byte("not a key"),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := NewOptionsForKey("issuer", writeKey(t, keyPEM))
			assert.Error(t, err)
		})
	}
}

func TestGetKeyMismatch(t *testing.T) {
	for name, keys := range map[string][2]crypto.Signer{
		"RSA":   {mustRSA(t, 2048), mustRSA(t, 2048)},
		"ECDSA": {mustEC(t, elliptic.P384()), mustEC(t, elliptic.P384())},
	} {
		t.Run(name, func(t *testing.T) {
			priv := pkcs8PEM(t, keys[0])
			opt, err := NewOptionsForKey("issuer", writeKey(t, priv))
			require.NoError(t, err)
			pubDER, err := x509.MarshalPKIXPublicKey(keys[1].Public())
			require.NoError(t, err)
			opt.PublicKey = pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER})
			_, err = opt.GetKey()
			assert.Error(t, err)

			pubDER, err = x509.MarshalPKIXPublicKey(keys[0].Public())
			require.NoError(t, err)
			opt.PublicKey = pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER})
			_, err = opt.GetKey()
			assert.NoError(t, err)
		})
	}
}

func TestNewOptionsSignMethods(t *testing.T) {
	p := writeKey(t, sec1PEM(t, mustEC(t, elliptic.P384())))
	_, err := NewOptions("ES384", "issuer", p)
	assert.NoError(t, err)
	_, err = NewOptions("HS256", "issuer", p)
	assert.Error(t, err)
}
