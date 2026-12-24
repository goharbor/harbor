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

package audit

import (
	"context"
	"net"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/goharbor/harbor/src/lib/log"
)

func TestLoggerManagerRetriesFailedEndpoint(t *testing.T) {
	var mgr LoggerManager
	const invalid = "missing-port"
	mgr.Init(context.Background(), invalid)
	first := mgr.remoteLogger
	require.NotNil(t, first)
	require.Empty(t, mgr.endpoint)
	require.NotSame(t, first, mgr.loggerFor(invalid))
	require.Empty(t, mgr.endpoint)
}

func TestLoggerManagerReusesActiveEndpoint(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()

	var mgr LoggerManager
	endpoint := listener.Addr().String()
	const callers = 8
	results := make(chan *log.Logger, callers)
	for i := 0; i < callers; i++ {
		go func() { results <- mgr.loggerFor(endpoint) }()
	}
	first := <-results
	require.NotNil(t, first)
	for i := 1; i < callers; i++ {
		require.Same(t, first, <-results)
	}
	require.Equal(t, endpoint, mgr.endpoint)
	fallback := mgr.loggerFor("")
	require.NotSame(t, first, fallback)
	require.Same(t, fallback, mgr.loggerFor(""))
}
