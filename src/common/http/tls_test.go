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

package http

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewServerTLSConfig(t *testing.T) {
	cfg := NewServerTLSConfig()
	assert.Nil(t, cfg.CurvePreferences)
	assert.Equal(t, uint16(tls.VersionTLS13), cfg.MinVersion)
}

func TestNewServerTLSConfigHandshake(t *testing.T) {
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	srv.TLS = NewServerTLSConfig()
	srv.StartTLS()
	defer srv.Close()
	addr := srv.Listener.Addr().String()

	dial := func(cfg *tls.Config) (tls.ConnectionState, error) {
		cfg.InsecureSkipVerify = true
		conn, err := tls.Dial("tcp", addr, cfg)
		if err != nil {
			return tls.ConnectionState{}, err
		}
		defer conn.Close()
		return conn.ConnectionState(), nil
	}

	cases := []struct {
		name   string
		groups []tls.CurveID
		want   tls.CurveID
	}{
		{"default", nil, tls.X25519MLKEM768},
		{"X25519MLKEM768", []tls.CurveID{tls.X25519MLKEM768}, tls.X25519MLKEM768},
		{"X25519", []tls.CurveID{tls.X25519}, tls.X25519},
		{"P-256", []tls.CurveID{tls.CurveP256}, tls.CurveP256},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			st, err := dial(&tls.Config{CurvePreferences: c.groups})
			require.NoError(t, err)
			assert.Equal(t, uint16(tls.VersionTLS13), st.Version)
			assert.Equal(t, c.want, st.CurveID)
		})
	}

	t.Run("TLS 1.2 rejected", func(t *testing.T) {
		_, err := dial(&tls.Config{MaxVersion: tls.VersionTLS12})
		assert.Error(t, err)
	})
}
