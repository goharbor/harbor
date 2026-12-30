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

package proxy

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"hash/maphash"
	"sync"
	"time"

	"github.com/docker/distribution"
	"github.com/docker/distribution/manifest/manifestlist"
	"github.com/docker/distribution/manifest/schema2"
	"github.com/opencontainers/go-digest"
	v1 "github.com/opencontainers/image-spec/specs-go/v1"

	"github.com/goharbor/harbor/src/lib"
	libCache "github.com/goharbor/harbor/src/lib/cache"
	redisCache "github.com/goharbor/harbor/src/lib/cache/redis"
	"github.com/goharbor/harbor/src/lib/log"
)

const defaultHandler = "default"

const pendingManifestList = "pendingmanifestlist:"

type pendingManifestListState struct {
	Repository  string
	Digest      string
	Tag         string
	ContentType string
	Payload     []byte
}

// NewCacheHandlerRegistry ...
func NewCacheHandlerRegistry(local localInterface) map[string]ManifestCacheHandler {
	manListHandler := &ManifestListCache{
		local: local,
		cache: libCache.Default(),
	}
	manHandler := &ManifestCache{local: local, manifestListCache: manListHandler}
	registry := map[string]ManifestCacheHandler{
		manifestlist.MediaTypeManifestList: manListHandler,
		v1.MediaTypeImageIndex:             manListHandler,
		schema2.MediaTypeManifest:          manHandler,
		defaultHandler:                     manHandler,
	}
	return registry
}

// ManifestCacheHandler define how to cache manifest content
type ManifestCacheHandler interface {
	// CacheContent - cache the content of the manifest
	CacheContent(ctx context.Context, remoteRepo string, man distribution.Manifest, art lib.ArtifactInfo, r RemoteInterface, contentType string)
}

// ManifestListCache handle Manifest list type and index type
type ManifestListCache struct {
	cache libCache.Cache
	local localInterface
}

// CacheContent ...
func (m *ManifestListCache) CacheContent(ctx context.Context, _ string, man distribution.Manifest, art lib.ArtifactInfo, _ RemoteInterface, contentType string) {
	_, payload, err := man.Payload()
	if err != nil {
		log.Errorf("failed to get payload, error %v", err)
		return
	}
	if len(getReference(art)) == 0 {
		log.Errorf("failed to get reference, reference is empty, skip to cache manifest list")
		return
	}
	// cache key should contain digest if digest exist
	if len(art.Digest) == 0 {
		art.Digest = string(digest.FromBytes(payload))
	}
	key := manifestListKey(art.Repository, art)
	log.Debugf("cache manifest list with key=cache:%v", key)
	if err := m.cache.Save(ctx, manifestListContentTypeKey(art.Repository, art), contentType, manifestListCacheInterval); err != nil {
		log.Errorf("failed to cache content type, error %v", err)
	}
	if err := m.cache.Save(ctx, key, payload, manifestListCacheInterval); err != nil {
		log.Errorf("failed to cache payload, error %v", err)
	}
	if err := m.push(ctx, art, man, contentType); err != nil {
		log.Errorf("error when push manifest list to local :%v", err)
	}
}

func trimmedKey(repo, parent string) string {
	return TrimmedManifestlist + repo + ":" + parent
}

func pendingManifestListKey(repo, child, parent, tag string) string {
	return pendingManifestList + repo + ":" + child + ":" + parent + ":" + tag
}

func currentParentKey(art lib.ArtifactInfo) string {
	return "manifestlistcurrent:" + art.Repository + ":" + art.Tag
}

// Serialize dependency snapshots and publication across Core replicas.
// The memory backend only needs process-local exclusion.
var publicationLocks [256]sync.Mutex
var publicationSeed = maphash.MakeSeed()

func (m *ManifestListCache) lockPublication(ctx context.Context, repo string) (func(), error) {
	c, ok := m.cache.(*redisCache.Cache)
	if !ok {
		lock := &publicationLocks[maphash.String(publicationSeed, repo)%uint64(len(publicationLocks))]
		lock.Lock()
		return lock.Unlock, nil
	}
	key := "harbor:proxy:publish:" + repo
	token := rand.Text()
	const lease = 2 * time.Minute
	wait, cancel := context.WithTimeout(ctx, lease)
	defer cancel()
	for {
		acquired, err := c.Client.SetNX(wait, key, token, lease).Result()
		if err != nil {
			return nil, err
		}
		if acquired {
			return func() {
				release, stop := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
				defer stop()
				const unlock = `if redis.call("get",KEYS[1]) == ARGV[1] then return redis.call("del",KEYS[1]) end return 0`
				if err := c.Client.Eval(release, unlock, []string{key}, token).Err(); err != nil {
					log.Warningf("failed to release proxy publication lock for %s: %v", repo, err)
				}
			}, nil
		}
		select {
		case <-wait.Done():
			return nil, wait.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func (m *ManifestListCache) registerPendingManifestList(ctx context.Context, art lib.ArtifactInfo, man distribution.Manifest, contentType string) {
	if m.cache == nil || len(art.Digest) == 0 {
		return
	}
	_, payload, err := man.Payload()
	if err != nil {
		log.Errorf("failed to get payload for pending manifest list, error %v", err)
		return
	}
	state := pendingManifestListState{
		Repository:  art.Repository,
		Digest:      art.Digest,
		Tag:         art.Tag,
		ContentType: contentType,
		Payload:     payload,
	}
	for _, ref := range man.References() {
		key := pendingManifestListKey(art.Repository, string(ref.Digest), art.Digest, art.Tag)
		if err := m.cache.Save(ctx, key, state, manifestListCacheInterval); err != nil {
			log.Errorf("failed to save pending manifest list, key %v, error %v", key, err)
		}
	}
}

func (m *ManifestListCache) deletePendingManifestList(ctx context.Context, art lib.ArtifactInfo, man distribution.Manifest) {
	if m.cache == nil || len(art.Digest) == 0 {
		return
	}
	for _, ref := range man.References() {
		key := pendingManifestListKey(art.Repository, string(ref.Digest), art.Digest, art.Tag)
		if err := m.cache.Delete(ctx, key); err != nil {
			log.Warningf("failed to delete pending manifest list, key %v, error %v", key, err)
		}
	}
}

func (m *ManifestListCache) reconcilePendingManifestLists(ctx context.Context, repo string, childDigest string) {
	if m.cache == nil || len(childDigest) == 0 {
		return
	}
	iter, err := m.cache.Scan(ctx, pendingManifestList+repo+":"+childDigest+":")
	if err != nil {
		log.Errorf("failed to scan pending manifest list for repo %v digest %v, error %v", repo, childDigest, err)
		return
	}
	for iter.Next(ctx) {
		key := iter.Val()
		var state pendingManifestListState
		if err := m.cache.Fetch(ctx, key, &state); err != nil {
			if !errors.Is(err, libCache.ErrNotFound) {
				log.Errorf("failed to fetch pending manifest list, key %v, error %v", key, err)
			}
			continue
		}
		man, _, err := distribution.UnmarshalManifest(state.ContentType, state.Payload)
		if err != nil {
			log.Errorf("failed to unmarshal pending manifest list, key %v, error %v", key, err)
			continue
		}
		art := lib.ArtifactInfo{Repository: state.Repository, Digest: state.Digest, Tag: state.Tag}
		if err := m.publish(ctx, art, man, state.ContentType, false); err != nil {
			log.Errorf("failed to reconcile pending manifest list, key %v, error %v", key, err)
		}
	}
}

func (m *ManifestListCache) updateManifestList(ctx context.Context, repo string, manifest distribution.Manifest) (distribution.Manifest, error) {
	switch v := manifest.(type) {
	case *manifestlist.DeserializedManifestList:
		existMans := make([]manifestlist.ManifestDescriptor, 0)
		for _, ma := range v.Manifests {
			art := lib.ArtifactInfo{Repository: repo, Digest: string(ma.Digest)}
			a, err := m.local.GetManifest(ctx, art)
			if err != nil {
				return nil, err
			}
			if a != nil {
				existMans = append(existMans, ma)
			}
		}
		return manifestlist.FromDescriptors(existMans)
	}
	return nil, fmt.Errorf("current manifest list type is unknown, manifest type[%T], content [%+v]", manifest, manifest)
}

func (m *ManifestListCache) push(ctx context.Context, art lib.ArtifactInfo, man distribution.Manifest, contentType string) error {
	if art.Tag != "" {
		unlock, err := m.lockPublication(ctx, art.Repository)
		if err != nil {
			return err
		}
		err = m.cache.Save(ctx, currentParentKey(art), art.Digest, manifestListCacheInterval)
		unlock()
		if err != nil {
			return err
		}
	}
	// Only the initial pull waits. Never sleep while holding the publication lock.
	for i := 0; i < maxManifestListWait; i++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(sleepIntervalSec) * time.Second):
		}
		if i+1 == maxManifestListWait {
			break
		}
		ready, err := m.updateManifestList(ctx, art.Repository, man)
		if err != nil {
			return err
		}
		if len(ready.References()) == len(man.References()) {
			break
		}
	}
	return m.publish(ctx, art, man, contentType, true)
}

func (m *ManifestListCache) publish(ctx context.Context, art lib.ArtifactInfo, man distribution.Manifest, contentType string, initial bool) error {
	repo := art.Repository
	unlock, err := m.lockPublication(ctx, repo)
	if err != nil {
		return err
	}
	defer unlock()
	if art.Tag != "" {
		var current string
		if err := m.cache.Fetch(ctx, currentParentKey(art), &current); err != nil {
			return err
		}
		if current != art.Digest {
			m.deletePendingManifestList(ctx, art, man)
			return nil
		}
	}
	// Register before the snapshot. A concurrent child either appears in
	// this read or observes its pending key and queues behind us.
	if initial {
		m.registerPendingManifestList(ctx, art, man, contentType)
	}
	newMan, err := m.updateManifestList(ctx, repo, man)
	if err != nil {
		return err
	}
	if len(newMan.References()) == 0 {
		return nil
	}
	_, pl, err := newMan.Payload()
	if err != nil {
		log.Errorf("failed to get payload, error %v", err)
		return err
	}
	log.Debugf("The manifest list payload: %v", string(pl))
	newDig := digest.FromBytes(pl)
	err = m.local.PushManifest(repo, string(newDig), newMan)
	if err != nil {
		log.Errorf("failed to push manifest list, error: %v", err)
		return err
	}
	if len(art.Tag) > 0 {
		err = m.local.PushManifest(repo, art.Tag, newMan)
		if err != nil {
			log.Errorf("failed to push manifest list tag, error: %v", err)
			return err
		}
	}
	// Other tags may still reference older digests. Leave reclamation to GC.
	if err := m.cache.Save(ctx, trimmedKey(repo, art.Digest), string(newDig)); err != nil {
		return err
	}
	if len(newMan.References()) == len(man.References()) {
		m.deletePendingManifestList(ctx, art, man)
	}
	log.Debug("update artifact pull time to avoid it is removed by GC before the manifest list is pushed to local")
	artForPullTime := lib.ArtifactInfo{Repository: repo, Digest: string(newDig), Tag: art.Tag}
	if err := m.local.UpdatePullTime(ctx, artForPullTime); err != nil {
		log.Errorf("failed to update pull time for artifact %v:%v, error: %v", artForPullTime.Repository, getReference(artForPullTime), err)
	}
	return nil
}

// ManifestCache default Manifest handler
type ManifestCache struct {
	local             localInterface
	manifestListCache *ManifestListCache
}

// CacheContent ...
func (m *ManifestCache) CacheContent(ctx context.Context, remoteRepo string, man distribution.Manifest, art lib.ArtifactInfo, r RemoteInterface, _ string) {
	var waitBlobs []distribution.Descriptor
	for n := range maxManifestWait {
		time.Sleep(time.Duration(sleepIntervalSec) * time.Second)
		waitBlobs = m.local.CheckDependencies(ctx, art.Repository, man)
		if len(waitBlobs) == 0 {
			break
		}
		log.Debugf("Current n=%v artifact: %v:%v", n, art.Repository, art.Tag)
	}
	if len(waitBlobs) > 0 {
		// docker client will skip to pull layers exist in local
		// these blobs are not exist in the proxy server
		// it will cause the manifest dependency check always fail
		// need to push these blobs before push manifest to avoid failure
		log.Debug("Waiting blobs not empty, push it to local repo directly")
		for _, desc := range waitBlobs {
			err := m.putBlobToLocal(remoteRepo, art.Repository, desc, r)
			if err != nil {
				log.Errorf("Failed to push blob to local repo, error: %v", err)
				return
			}
		}
	}

	digestAvailable, err := m.push(ctx, art, man)
	if err != nil {
		log.Errorf("error occurred on manifest push to local: %v", err)
		if !digestAvailable {
			return
		}
	}
	if m.manifestListCache != nil && len(art.Digest) > 0 {
		m.manifestListCache.reconcilePendingManifestLists(ctx, art.Repository, art.Digest)
	}
}

func (m *ManifestCache) push(ctx context.Context, art lib.ArtifactInfo, man distribution.Manifest) (bool, error) {
	errs := []error{}
	digestAvailable := false
	if len(art.Digest) > 0 {
		err := m.local.PushManifest(art.Repository, art.Digest, man)
		if err != nil {
			log.Errorf("failed to push manifest referencing digest, tag: %v, digest: %v, error %v", art.Tag, art.Digest, err)
			errs = append(errs, err)
		} else {
			digestAvailable = true
		}
	}
	if len(art.Tag) > 0 {
		err := m.pushTag(ctx, art, man)
		if err != nil {
			log.Errorf("failed to push manifest referencing tag, tag: %v, digest: %v, error %v", art.Tag, art.Digest, err)
			errs = append(errs, err)
		}
	}
	return digestAvailable, errors.Join(errs...)
}

func (m *ManifestCache) putBlobToLocal(remoteRepo string, localRepo string, desc distribution.Descriptor, r RemoteInterface) error {
	log.Debugf("Put blob to local registry!, sourceRepo:%v, localRepo:%v, digest: %v", remoteRepo, localRepo, desc.Digest)
	_, bReader, err := r.BlobReader(remoteRepo, string(desc.Digest))
	if err != nil {
		log.Errorf("failed to create blob reader, error %v", err)
		return err
	}
	defer bReader.Close()
	err = m.local.PushBlob(localRepo, desc, bReader)
	return err
}

// A tag may move from an index to a single-platform manifest. Invalidate
// pending index replays while publishing that tag under the same lock.
func (m *ManifestCache) pushTag(ctx context.Context, art lib.ArtifactInfo, man distribution.Manifest) error {
	lists := m.manifestListCache
	if lists != nil && lists.cache != nil {
		unlock, err := lists.lockPublication(ctx, art.Repository)
		if err != nil {
			return err
		}
		defer unlock()
		if err := lists.cache.Save(ctx, currentParentKey(art), art.Digest, manifestListCacheInterval); err != nil {
			return err
		}
	}
	return m.local.PushManifest(art.Repository, art.Tag, man)
}
