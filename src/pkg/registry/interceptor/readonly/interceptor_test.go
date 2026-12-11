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

package readonly

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/goharbor/harbor/src/common"
	"github.com/goharbor/harbor/src/lib/cache"
	"github.com/goharbor/harbor/src/lib/cache/memory"
	"github.com/goharbor/harbor/src/lib/config"
	"github.com/goharbor/harbor/src/lib/orm"
	pkgconfig "github.com/goharbor/harbor/src/pkg/config"
	_ "github.com/goharbor/harbor/src/pkg/config/inmemory"
	"github.com/goharbor/harbor/src/pkg/config/store"
	ormtesting "github.com/goharbor/harbor/src/testing/lib/orm"
)

func TestIntercept(t *testing.T) {
	cache, _ := memory.New(cache.Options{
		Expiration: 1 * time.Nanosecond,
		Codec:      cache.DefaultCodec(),
	})
	interceptor := &interceptor{
		cache: cache,
	}

	// method: GET
	req, _ := http.NewRequest(http.MethodGet, "", nil)
	assert.Nil(t, interceptor.Intercept(req))

	config.DefaultCfgManager = common.InMemoryCfgManager

	// method: DELETE
	// read only enable: false
	req, _ = http.NewRequest(http.MethodDelete, "", nil)
	assert.Nil(t, interceptor.Intercept(req))

	// method: DELETE
	// read only enable: true
	req, _ = http.NewRequest(http.MethodDelete, "", nil)
	err := config.DefaultMgr().UpdateConfig(context.Background(), map[string]any{common.ReadOnly: true})
	require.Nil(t, err)
	time.Sleep(1 * time.Nanosecond) // make sure the cached key is expired
	assert.Equal(t, Err, interceptor.Intercept(req))
}

type ormCheckingConfigDriver struct {
	readOnly  bool
	loadCalls int
	loadedCtx context.Context
}

func (d *ormCheckingConfigDriver) Load(ctx context.Context) (map[string]any, error) {
	d.loadCalls++
	d.loadedCtx = ctx
	if _, err := orm.FromContext(ctx); err != nil {
		return nil, err
	}
	return map[string]any{common.ReadOnly: d.readOnly}, nil
}

func (*ormCheckingConfigDriver) Save(context.Context, map[string]any) error {
	return nil
}

func (*ormCheckingConfigDriver) Get(context.Context, string) (map[string]any, error) {
	return nil, errors.ErrUnsupported
}

func setupTestDBConfigManager(t *testing.T, readOnly bool) *ormCheckingConfigDriver {
	t.Helper()

	origDefault := config.DefaultCfgManager
	origDBMgr, err := config.GetManager(common.DBCfgManager)
	hadOrigDBMgr := err == nil && origDBMgr != nil

	driver := &ormCheckingConfigDriver{readOnly: readOnly}
	mgr := &pkgconfig.CfgManager{Store: store.NewConfigStore(driver)}
	mgr.LoadDefault()
	config.Register(common.DBCfgManager, mgr)
	config.DefaultCfgManager = common.DBCfgManager

	t.Cleanup(func() {
		config.DefaultCfgManager = origDefault
		if hadOrigDBMgr {
			config.Register(common.DBCfgManager, origDBMgr)
		}
	})
	return driver
}

func TestInterceptEnsuresORMContextOnDBConfigReload(t *testing.T) {
	driver := setupTestDBConfigManager(t, false)

	c, err := memory.New(cache.Options{
		Expiration: 5 * time.Second,
		Codec:      cache.DefaultCodec(),
	})
	require.NoError(t, err)

	cloneCalls := 0
	itcp := &interceptor{
		cache: c,
		cloneORM: func(ctx context.Context) context.Context {
			cloneCalls++
			return orm.NewContext(ctx, &ormtesting.FakeOrmer{})
		},
	}

	type ctxKey struct{}
	baseReq, err := http.NewRequestWithContext(context.WithValue(context.Background(), ctxKey{}, "marker"), http.MethodPost, "", nil)
	require.NoError(t, err)
	require.NoError(t, itcp.Intercept(baseReq))
	assert.Equal(t, 1, cloneCalls)
	assert.Equal(t, 1, driver.loadCalls)
	assert.Equal(t, "marker", driver.loadedCtx.Value(ctxKey{}))

	// Flip readonly in DB driver, expire cache entry, and verify Err is returned cleanly.
	driver.readOnly = true
	require.NoError(t, c.Delete(context.Background(), key))
	putReq, err := http.NewRequest(http.MethodPut, "", nil)
	require.NoError(t, err)
	assert.Equal(t, Err, itcp.Intercept(putReq))
	assert.Equal(t, 2, cloneCalls)
	assert.Equal(t, 2, driver.loadCalls)
}

func TestInterceptPreservesExistingORMContextAndSkipsNonDBManagers(t *testing.T) {
	t.Run("preserves existing ORM on request context", func(t *testing.T) {
		driver := setupTestDBConfigManager(t, false)
		c, err := memory.New(cache.Options{
			Expiration: 5 * time.Second,
			Codec:      cache.DefaultCodec(),
		})
		require.NoError(t, err)

		cloneCalled := false
		itcp := &interceptor{
			cache: c,
			cloneORM: func(ctx context.Context) context.Context {
				cloneCalled = true
				return ctx
			},
		}

		existingORM := &ormtesting.FakeOrmer{}
		req, err := http.NewRequestWithContext(orm.NewContext(context.Background(), existingORM), http.MethodPost, "", nil)
		require.NoError(t, err)

		require.NoError(t, itcp.Intercept(req))
		assert.False(t, cloneCalled)
		assert.Equal(t, 1, driver.loadCalls)
		gotORM, err := orm.FromContext(driver.loadedCtx)
		require.NoError(t, err)
		assert.Same(t, existingORM, gotORM)
	})

	t.Run("does not clone ORM when DefaultCfgManager is not DBCfgManager", func(t *testing.T) {
		origDefault := config.DefaultCfgManager
		t.Cleanup(func() { config.DefaultCfgManager = origDefault })

		config.DefaultCfgManager = common.RestCfgManager

		c, err := memory.New(cache.Options{
			Expiration: 5 * time.Second,
			Codec:      cache.DefaultCodec(),
		})
		require.NoError(t, err)

		cloneCalled := false
		itcp := &interceptor{
			cache: c,
			cloneORM: func(ctx context.Context) context.Context {
				cloneCalled = true
				return ctx
			},
		}

		ctx := itcp.ensureORMContext(context.Background())
		assert.False(t, cloneCalled)
		_, err = orm.FromContext(ctx)
		assert.Error(t, err)
	})

	t.Run("NewInterceptor initializes cloneORM and bypasses safe methods", func(t *testing.T) {
		driver := setupTestDBConfigManager(t, true)
		raw := NewInterceptor()
		impl, ok := raw.(*interceptor)
		require.True(t, ok)
		assert.NotNil(t, impl.cloneORM)

		getReq, err := http.NewRequest(http.MethodGet, "", nil)
		require.NoError(t, err)
		require.NoError(t, raw.Intercept(getReq))
		assert.Equal(t, 0, driver.loadCalls)
	})
}
