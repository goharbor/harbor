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

package scan

import (
	"context"
	"fmt"
	"sync"

	ar "github.com/goharbor/harbor/src/controller/artifact"
)

type collectCacheKey struct{}

type collectedArtifacts struct {
	artifacts []*ar.Artifact
	scannable bool
}

// CollectCache memoizes, for the lifetime of a single request, the artifacts to scan which are
// collected by walking the references of an artifact. Assembling the scan overviews of an artifact
// list otherwise walks every image index once per requested report mime type, querying each child.
type CollectCache struct {
	mu    sync.Mutex
	items map[string]*collectedArtifacts
}

// NewCollectCache returns an empty CollectCache
func NewCollectCache() *CollectCache {
	return &CollectCache{items: map[string]*collectedArtifacts{}}
}

// NewContextWithCollectCache returns a context in which the scan controller reuses the cached collection results
func NewContextWithCollectCache(ctx context.Context, c *CollectCache) context.Context {
	if c == nil {
		return ctx
	}
	return context.WithValue(ctx, collectCacheKey{}, c)
}

func collectCacheFromContext(ctx context.Context) *CollectCache {
	c, _ := ctx.Value(collectCacheKey{}).(*CollectCache)
	return c
}

func collectCacheKeyOf(registrationUUID string, artifactID int64) string {
	return fmt.Sprintf("%s:%d", registrationUUID, artifactID)
}

func (c *CollectCache) get(key string) (*collectedArtifacts, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.items[key]
	return v, ok
}

func (c *CollectCache) set(key string, v *collectedArtifacts) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.items[key] = v
}
