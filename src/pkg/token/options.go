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

package token // nolint:revive

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"

	"github.com/docker/libtrust"
	"github.com/golang-jwt/jwt/v5"

	"github.com/goharbor/harbor/src/lib/config"
	"github.com/goharbor/harbor/src/lib/log"
)

const (
	defaultIssuer       = "harbor-token-defaultIssuer"
	defaultSignedMethod = "RS256"
)

// Options ...
type Options struct {
	SignMethod jwt.SigningMethod
	PublicKey  []byte
	PrivateKey []byte
	Issuer     string
}

// GetKey ...
func (o *Options) GetKey() (any, error) {
	switch o.SignMethod.(type) {
	case *jwt.SigningMethodRSA, *jwt.SigningMethodRSAPSS:
		return getKey(o.PrivateKey, o.PublicKey, jwt.ParseRSAPrivateKeyFromPEM, jwt.ParseRSAPublicKeyFromPEM)
	case *jwt.SigningMethodECDSA:
		return getKey(o.PrivateKey, o.PublicKey, jwt.ParseECPrivateKeyFromPEM, jwt.ParseECPublicKeyFromPEM)
	default:
		return nil, fmt.Errorf("unsupported sign method, %s", o.SignMethod)
	}
}

func getKey[Priv interface{ Public() crypto.PublicKey }, Pub interface{ Equal(crypto.PublicKey) bool }](
	privPEM, pubPEM []byte, parsePriv func([]byte) (Priv, error), parsePub func([]byte) (Pub, error)) (any, error) {
	if len(privPEM) == 0 {
		if len(pubPEM) == 0 {
			return nil, errors.New("no key is provided")
		}
		return parsePub(pubPEM)
	}
	privateKey, err := parsePriv(privPEM)
	if err != nil {
		return nil, err
	}
	if len(pubPEM) > 0 {
		publicKey, err := parsePub(pubPEM)
		if err != nil {
			return nil, err
		}
		if !publicKey.Equal(privateKey.Public()) {
			return nil, errors.New("the public key and private key do not match")
		}
	}
	return privateKey, nil
}

// KeyID returns the libtrust key ID of the signing key, which the registry uses to find its trusted key.
func (o *Options) KeyID() (string, error) {
	key, err := o.GetKey()
	if err != nil {
		return "", err
	}
	var pub crypto.PublicKey = key
	if signer, ok := key.(crypto.Signer); ok {
		pub = signer.Public()
	}
	k, err := libtrust.FromCryptoPublicKey(pub)
	if err != nil {
		return "", err
	}
	return k.KeyID(), nil
}

// DefaultTokenOptions ...
func DefaultTokenOptions() *Options {
	opt, err := NewOptionsForKey(defaultIssuer, config.TokenPrivateKeyPath())
	if err != nil {
		log.Errorf("failed to create default token options: %v", err)
	}
	return opt
}

// NewOptionsForKey creates Options with the sign method chosen from the private key:
// RS256 for RSA, and ES256, ES384 or ES512 for ECDSA P-256, P-384 or P-521.
func NewOptionsForKey(iss, keyPath string) (*Options, error) {
	pk, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, err
	}
	sm, err := signMethodForKey(pk)
	if err != nil {
		return nil, err
	}
	return &Options{
		PrivateKey: pk,
		SignMethod: sm,
		Issuer:     iss,
	}, nil
}

func signMethodForKey(keyPEM []byte) (jwt.SigningMethod, error) {
	block, _ := pem.Decode(keyPEM)
	if block == nil {
		return nil, errors.New("private key is not PEM encoded")
	}
	var key any
	var err error
	switch block.Type {
	case "RSA PRIVATE KEY":
		key, err = x509.ParsePKCS1PrivateKey(block.Bytes)
	case "EC PRIVATE KEY":
		key, err = x509.ParseECPrivateKey(block.Bytes)
	default:
		key, err = x509.ParsePKCS8PrivateKey(block.Bytes)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to parse private key: %w", err)
	}
	switch k := key.(type) {
	case *rsa.PrivateKey:
		return jwt.GetSigningMethod(defaultSignedMethod), nil
	case *ecdsa.PrivateKey:
		switch k.Curve {
		case elliptic.P256():
			return jwt.SigningMethodES256, nil
		case elliptic.P384():
			return jwt.SigningMethodES384, nil
		case elliptic.P521():
			return jwt.SigningMethodES512, nil
		}
		return nil, fmt.Errorf("unsupported ECDSA curve %s", k.Curve.Params().Name)
	default:
		return nil, fmt.Errorf("unsupported private key type %T", key)
	}
}

// NewOptions create Options based on input parms
func NewOptions(sm, iss, keyPath string) (*Options, error) {
	signMethod := jwt.GetSigningMethod(sm)
	if signMethod == nil {
		return nil, fmt.Errorf("unknown sign method: %s", sm)
	}
	switch signMethod.(type) {
	case *jwt.SigningMethodRSA, *jwt.SigningMethodRSAPSS, *jwt.SigningMethodECDSA:
	default:
		return nil, fmt.Errorf("sign method %q is not allowed: only RSA and ECDSA methods are supported", sm)
	}
	pk, err := os.ReadFile(keyPath)
	if err != nil {
		log.Errorf("failed to read private key %v", err)
		return nil, err
	}
	return &Options{
		PrivateKey: pk,
		SignMethod: signMethod,
		Issuer:     iss,
	}, nil
}
