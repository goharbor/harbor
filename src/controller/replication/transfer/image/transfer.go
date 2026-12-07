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

package image // nolint:revive

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/docker/distribution"
	"github.com/docker/distribution/manifest/manifestlist"
	"github.com/docker/distribution/manifest/schema1"
	"github.com/docker/distribution/manifest/schema2"
	"github.com/opencontainers/go-digest"
	v1 "github.com/opencontainers/image-spec/specs-go/v1"

	common_http "github.com/goharbor/harbor/src/common/http"
	trans "github.com/goharbor/harbor/src/controller/replication/transfer"
	"github.com/goharbor/harbor/src/lib"
	liberrors "github.com/goharbor/harbor/src/lib/errors"
	"github.com/goharbor/harbor/src/lib/log"
	"github.com/goharbor/harbor/src/pkg/reg/adapter"
	"github.com/goharbor/harbor/src/pkg/reg/model"
)

const (
	maxReferrersDepth = 5
	maxReferrersPages = 100
)

var (
	blobRetryCnt, chunkRetryCnt int
	replicationChunkSize        int64
	errStopped                  = errors.New("stopped")
	// default chunk size is 10MB
	defaultChunkSize = 10 * 1024 * 1024
)

func init() {
	blobRetryCnt, _ = strconv.Atoi(os.Getenv("COPY_BLOB_RETRY_COUNT"))
	if blobRetryCnt <= 0 {
		blobRetryCnt = 5
	}

	chunkRetryCnt, _ = strconv.Atoi(os.Getenv("COPY_CHUNK_RETRY_COUNT"))
	if chunkRetryCnt <= 0 {
		chunkRetryCnt = 5
	}

	replicationChunkSize, _ = strconv.ParseInt(os.Getenv("REPLICATION_CHUNK_SIZE"), 10, 64)
	if replicationChunkSize <= 0 {
		replicationChunkSize = int64(defaultChunkSize)
	}

	if err := trans.RegisterFactory(model.ResourceTypeImage, factory); err != nil {
		log.Errorf("failed to register transfer factory: %v", err)
	}
	if err := trans.RegisterFactory(model.ResourceTypeArtifact, factory); err != nil {
		log.Errorf("failed to register transfer factory: %v", err)
	}
}

type repository struct {
	repository string
	tags       []string
}

func factory(logger trans.Logger, stopFunc trans.StopFunc) (trans.Transfer, error) {
	return &transfer{
		logger:    logger,
		isStopped: stopFunc,
	}, nil
}

type transfer struct {
	logger    trans.Logger
	isStopped trans.StopFunc
	src       adapter.ArtifactRegistry
	dst       adapter.ArtifactRegistry
	// depth at which the referrers of each digest were resolved, guards against cycles
	referrersVisited     map[string]int
	referrersUnsupported bool
	referrersSupported   bool
}

func (t *transfer) Transfer(src *model.Resource, dst *model.Resource, opts *trans.Options) error {
	// initialize
	if err := t.initialize(src, dst); err != nil {
		return err
	}

	// delete the artifacts/tags on the destination registry
	if dst.Deleted {
		// delete tag
		if dst.IsDeleteTag {
			return t.deleteTag(dst)
		}
		// delete artifact
		return t.delete(t.convert(dst))
	}

	// copy the repository from source registry to the destination
	return t.copy(t.convert(src), t.convert(dst), dst.Override, opts)
}

func (t *transfer) convert(resource *model.Resource) *repository {
	repository := &repository{
		repository: resource.Metadata.Repository.Name,
	}
	for _, artifact := range resource.Metadata.Artifacts {
		if len(artifact.Tags) > 0 {
			repository.tags = append(repository.tags, artifact.Tags...)
			continue
		}
		// no tags
		if len(artifact.Digest) > 0 {
			repository.tags = append(repository.tags, artifact.Digest)
		}
	}
	if len(repository.tags) > 0 {
		return repository
	}
	// fallback to vtags
	repository.tags = resource.Metadata.Vtags
	return repository
}

func (t *transfer) initialize(src *model.Resource, dst *model.Resource) error {
	// create client for source registry
	srcReg, err := createRegistry(src.Registry)
	if err != nil {
		t.logger.Errorf("failed to create client for source registry: %v", err)
		return err
	}
	t.src = srcReg
	t.logger.Infof("client for source registry [type: %s, URL: %s, insecure: %v] created",
		src.Registry.Type, src.Registry.URL, src.Registry.Insecure)

	// create client for destination registry
	dstReg, err := createRegistry(dst.Registry)
	if err != nil {
		t.logger.Errorf("failed to create client for destination registry: %v", err)
		return err
	}
	t.dst = dstReg
	t.logger.Infof("client for destination registry [type: %s, URL: %s, insecure: %v] created",
		dst.Registry.Type, dst.Registry.URL, dst.Registry.Insecure)

	return nil
}

func createRegistry(reg *model.Registry) (adapter.ArtifactRegistry, error) {
	factory, err := adapter.GetFactory(reg.Type)
	if err != nil {
		return nil, err
	}
	ad, err := factory.Create(reg)
	if err != nil {
		return nil, err
	}
	registry, ok := ad.(adapter.ArtifactRegistry)
	if !ok {
		return nil, errors.New("the adapter doesn't implement the \"ArtifactRegistry\" interface")
	}
	return registry, nil
}

func (t *transfer) shouldStop() bool {
	isStopped := t.isStopped()
	if isStopped {
		t.logger.Info("the job is stopped")
	}
	return isStopped
}

func (t *transfer) copy(src *repository, dst *repository, override bool, opts *trans.Options) error {
	srcRepo := src.repository
	dstRepo := dst.repository
	t.logger.Infof("copying %s:[%s](source registry) to %s:[%s](destination registry)...",
		srcRepo, strings.Join(src.tags, ","), dstRepo, strings.Join(dst.tags, ","))
	if opts.Speed > 0 {
		t.logger.Infof("limit network speed at %d kb/s", opts.Speed)
	}
	t.referrersVisited = map[string]int{}

	var err error
	for i := range src.tags {
		if e := t.copyArtifact(srcRepo, src.tags[i], dstRepo, dst.tags[i], override, opts, 0); e != nil {
			if e == errStopped {
				return nil
			}
			t.logger.Errorf(e.Error())
			err = e
		}
	}
	if err != nil {
		err = errors.New("got error during the whole transfer period, mark the job failure")
		t.logger.Error(err)
		return err
	}

	t.logger.Infof("copy %s:[%s](source registry) to %s:[%s](destination registry) completed",
		srcRepo, strings.Join(src.tags, ","), dstRepo, strings.Join(dst.tags, ","))
	return nil
}

func (t *transfer) copyArtifact(srcRepo, srcRef, dstRepo, dstRef string, override bool, opts *trans.Options, depth int) error {
	t.logger.Infof("copying %s:%s(source registry) to %s:%s(destination registry)...",
		srcRepo, srcRef, dstRepo, dstRef)
	// pull the manifest from the source registry
	manifest, digest, err := t.pullManifest(srcRepo, srcRef)
	if err != nil {
		return err
	}
	subject := manifestDigest(manifest, digest)

	// check the existence of the artifact on the destination registry
	exist, digest2, err := t.exist(dstRepo, dstRef)
	if err != nil {
		return err
	}
	if exist {
		// the same artifact already exists
		if digest == digest2 {
			t.logger.Infof("the artifact %s:%s already exists on the destination registry, skip",
				dstRepo, dstRef)
			// referrers may have been attached since the last replication
			return t.copyExistingReferrers(manifest, srcRepo, dstRepo, subject, opts, depth)
		}
		// the same name artifact exists, but not allowed to override
		if !override {
			t.logger.Warningf("the same name artifact %s:%s exists on the destination registry, but the \"override\" is set to false, skip",
				dstRepo, dstRef)
			return nil
		}
		// the same name artifact exists, but allowed to override
		t.logger.Warningf("the same name artifact %s:%s exists on the destination registry and the \"override\" is set to true, continue...",
			dstRepo, dstRef)
	}

	// copy contents between the source and destination registries
	for _, content := range manifest.References() {
		if err = t.copyContent(content, srcRepo, dstRepo, opts, depth); err != nil {
			return err
		}
	}

	// push the manifest to the destination registry
	if err := t.pushManifest(manifest, dstRepo, dstRef); err != nil {
		return err
	}

	t.logger.Infof("copy %s:%s(source registry) to %s:%s(destination registry) completed",
		srcRepo, srcRef, dstRepo, dstRef)

	// after the subject is pushed, so the destination can link the referrers to it
	return t.copyReferrers(srcRepo, dstRepo, subject, opts, depth)
}

// copyExistingReferrers copies the referrers of an artifact already on the destination, and
// those of its manifests if it is an index
func (t *transfer) copyExistingReferrers(manifest distribution.Manifest, srcRepo, dstRepo, subject string, opts *trans.Options, depth int) error {
	if err := t.copyReferrers(srcRepo, dstRepo, subject, opts, depth); err != nil || t.referrersUnsupported {
		return err
	}
	for _, child := range manifest.References() {
		ref := child.Digest.String()
		var err error
		switch child.MediaType {
		case v1.MediaTypeImageIndex, manifestlist.MediaTypeManifestList:
			// a nested index has to be pulled to reach its manifests
			err = t.copyArtifact(srcRepo, ref, dstRepo, ref, true, opts, depth)
		case v1.MediaTypeImageManifest, schema2.MediaTypeManifest:
			err = t.copyReferrers(srcRepo, dstRepo, ref, opts, depth)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// manifestDigest returns the digest of a pulled manifest. The Docker-Content-Digest header it
// is read from is optional, so it is computed from the payload when missing
func manifestDigest(manifest distribution.Manifest, fromHeader string) string {
	if len(fromHeader) > 0 {
		return fromHeader
	}
	// none of the manifest types that can be pulled fails to return its payload
	_, payload, _ := manifest.Payload()
	return digest.FromBytes(payload).String()
}

// copyReferrers copies the artifacts whose "subject" is "dgst", e.g. cosign v3 signatures and
// SBOMs. They are tagless and can only be discovered through the referrers API:
// https://github.com/opencontainers/distribution-spec/blob/v1.1.1/spec.md#listing-referrers
func (t *transfer) copyReferrers(srcRepo, dstRepo, dgst string, opts *trans.Options, depth int) error {
	if t.referrersUnsupported {
		return nil
	}
	if depth >= maxReferrersDepth {
		t.logger.Warningf("reached the max referrers depth %d at %s@%s, stop resolving", maxReferrersDepth, srcRepo, dgst)
		return nil
	}
	// resolving again from a deeper level can't reach anything new
	if visited, ok := t.referrersVisited[dgst]; ok && visited <= depth {
		return nil
	}
	t.referrersVisited[dgst] = depth

	referrers, err := t.listReferrers(srcRepo, dgst)
	if err != nil {
		if t.referrersErrorIsFatal(err) {
			return fmt.Errorf("failed to list the referrers of %s@%s: %w", srcRepo, dgst, err)
		}
		t.logger.Warningf("failed to list the referrers of %s@%s, they won't be replicated: %v", srcRepo, dgst, err)
		return nil
	}

	for _, referrer := range referrers {
		// the digest comes from the source and is pushed as reference to the destination,
		// a tag or a path there would overwrite tags or escape the repository
		parsed, err := digest.Parse(string(referrer.Digest))
		if err != nil {
			t.logger.Warningf("skip the referrer %q of %s@%s, it has an invalid digest: %v", referrer.Digest, srcRepo, dgst, err)
			continue
		}
		ref := parsed.String()
		t.logger.Infof("copying the referrer %s(artifactType: %s) of %s@%s ...", ref, referrer.ArtifactType, srcRepo, dgst)
		// pushed by digest, so overriding can't replace a different artifact
		if err := t.copyArtifact(srcRepo, ref, dstRepo, ref, true, opts, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func (t *transfer) listReferrers(repository, dgst string) ([]v1.Descriptor, error) {
	var (
		descriptors []v1.Descriptor
		rawQuery    string
	)
	for range maxReferrersPages {
		index, respHeader, err := t.src.ListReferrers(repository, dgst, rawQuery)
		if err != nil {
			// the subject was just pulled, so a 404 means the API isn't served, and a body that
			// isn't JSON comes from something that isn't a registry, e.g. a reverse proxy
			if liberrors.IsNotFoundErr(err) || isUndecodable(err) {
				t.referrersUnsupported = true
				return nil, err
			}
			return nil, err
		}
		header := http.Header(respHeader)
		// any other JSON body decodes into an empty index
		mediaType, _, _ := strings.Cut(header.Get("Content-Type"), ";")
		if strings.TrimSpace(mediaType) != v1.MediaTypeImageIndex {
			t.referrersUnsupported = true
			return nil, fmt.Errorf("unexpected content type %q", header.Get("Content-Type"))
		}
		t.referrersSupported = true
		descriptors = append(descriptors, index.Manifests...)

		rawQuery = nextPageRawQuery(header)
		if len(rawQuery) == 0 {
			return descriptors, nil
		}
	}
	t.logger.Warningf("the referrers of %s@%s span more than %d pages, the remaining ones are ignored",
		repository, dgst, maxReferrersPages)
	return descriptors, nil
}

// referrersErrorIsFatal reports whether failing to list referrers has to fail the job, so that
// it is retried rather than silently leaving the referrers behind
func (t *transfer) referrersErrorIsFatal(err error) bool {
	if t.referrersUnsupported {
		return false
	}
	// once the source has served the API, a failure is real
	if t.referrersSupported || liberrors.IsErr(err, liberrors.RateLimitCode) {
		return true
	}
	// another status may be a registry rejecting the API with another code than the 404 the
	// spec mandates, which a retry wouldn't change. Errors without a status, e.g. network
	// errors, are worth retrying
	var statusErr *liberrors.Error
	return !errors.As(err, &statusErr)
}

func isUndecodable(err error) bool {
	// a connection closed while reading the body is a network error, not a bad body
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return false
	}
	var syntaxErr *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	return errors.As(err, &syntaxErr) || errors.As(err, &typeErr) || errors.Is(err, io.EOF)
}

// nextPageRawQuery keeps only the query of the "next" link, so the link can't redirect
// the request to another origin
func nextPageRawQuery(header http.Header) string {
	// a response can carry several Link fields, e.g. one for rel="prev" and one for rel="next"
	link := strings.Join(header.Values("Link"), ",")
	if len(link) == 0 {
		return ""
	}
	for _, lk := range lib.ParseLinks(link) {
		if lk.Rel != "next" {
			continue
		}
		u, err := url.Parse(lk.URL)
		if err != nil {
			log.Warningf("failed to parse the next page link %q: %v", lk.URL, err)
			return ""
		}
		return u.RawQuery
	}
	return ""
}

// copy the content from source registry to destination according to its media type
func (t *transfer) copyContent(content distribution.Descriptor, srcRepo, dstRepo string, opts *trans.Options, depth int) error {
	digest := content.Digest.String()
	switch content.MediaType {
	// when the media type of pulled manifest is index,
	// the contents it contains are a few manifests/indexes
	case v1.MediaTypeImageIndex, manifestlist.MediaTypeManifestList,
		v1.MediaTypeImageManifest, schema2.MediaTypeManifest,
		schema1.MediaTypeSignedManifest, schema1.MediaTypeManifest:
		// as using digest as the reference, so set the override to true directly. The depth is
		// kept, a manifest of an index isn't a referrer hop
		return t.copyArtifact(srcRepo, digest, dstRepo, digest, true, opts, depth)
	// handle foreign layer
	case schema2.MediaTypeForeignLayer:
		t.logger.Infof("the layer %s is a foreign layer, skip", digest)
		return nil
	// copy layer or artifact config
	// the media type of the layer or config can be "application/octet-stream",
	// schema1.MediaTypeManifestLayer, schema2.MediaTypeLayer, schema2.MediaTypeImageConfig
	default:
		if opts.CopyByChunk {
			// copy by chunk
			return t.copyChunkWithRetry(srcRepo, dstRepo, digest, content.Size, opts.Speed)
		}
		// copy by blob
		return t.copyBlobWithRetry(srcRepo, dstRepo, digest, content.Size, opts.Speed)
	}
}

func (t *transfer) copyBlobWithRetry(srcRepo, dstRepo, digest string, sizeFromDescriptor int64, speed int32) error {
	var err error
	for i, backoff := 1, 2*time.Second; i <= blobRetryCnt; i, backoff = i+1, backoff*2 {
		t.logger.Infof("copying the blob %s(the %dth running)...", digest, i)
		if err = t.copyBlob(srcRepo, dstRepo, digest, sizeFromDescriptor, speed); err == nil {
			t.logger.Infof("copy the blob %s completed", digest)
			return nil
		}
		if i == blobRetryCnt || err == errStopped {
			break
		}
		t.logger.Infof("will retry %v later", backoff)
		time.Sleep(backoff)
	}
	return err
}

func (t *transfer) copyChunkWithRetry(srcRepo, dstRepo, digest string, sizeFromDescriptor int64, speed int32) error {
	var (
		err      error
		location string

		start int64 = -1
		end   int64 = -1
	)

	for i, backoff := 1, 2*time.Second; i <= chunkRetryCnt; i, backoff = i+1, backoff*2 {
		t.logger.Infof("copying the blob %s by chunk(chunkSize: %d)(the %dth running)...", digest, replicationChunkSize, i)
		if err = t.copyBlobByChunk(srcRepo, dstRepo, digest, sizeFromDescriptor, &start, &end, &location, speed); err == nil {
			t.logger.Infof("copy the blob %s by chunk completed", digest)
			return nil
		}
		if i == chunkRetryCnt || err == errStopped {
			break
		}
		t.logger.Infof("will retry %v later", backoff)
		time.Sleep(backoff)
	}

	return err
}

// tryMountBlob try to check existence and mount, return true if mounted.
func (t *transfer) tryMountBlob(_, dstRepo, digest string) (bool, error) {
	if t.shouldStop() {
		return false, errStopped
	}
	exist, err := t.dst.BlobExist(dstRepo, digest)
	if err != nil {
		t.logger.Errorf("failed to check the existence of blob %s on the destination registry: %v", digest, err)
		return false, err
	}
	if exist {
		t.logger.Infof("the blob %s already exists on the destination registry, skip", digest)
		// we think the blob is mounted if it is existed.
		return true, nil
	}

	mount, repository, err := t.dst.CanBeMount(digest)
	if err != nil {
		t.logger.Errorf("failed to check whether the blob %s can be mounted on the destination registry: %v", digest, err)
		return false, err
	}
	if mount {
		if err = t.dst.MountBlob(repository, digest, dstRepo); err != nil {
			t.logger.Errorf("failed to mount the blob %s on the destination registry: %v", digest, err)
			return false, err
		}
		t.logger.Infof("the blob %s mounted from the repository %s on the destination registry directly", digest, repository)
		return true, nil
	}

	return false, nil
}

// copy the layer or artifact config from the source registry to destination
// the size parameter is taken from manifests.
func (t *transfer) copyBlob(srcRepo, dstRepo, digest string, sizeFromDescriptor int64, speed int32) error {
	mounted, err := t.tryMountBlob(srcRepo, dstRepo, digest)
	if err != nil {
		return err
	}
	// return earlier if it is mounted
	if mounted {
		return nil
	}

	return t.copyBlobByMonolithic(srcRepo, dstRepo, digest, sizeFromDescriptor, speed)
}

func (t *transfer) copyBlobByMonolithic(srcRepo, dstRepo, digest string, sizeFromDescriptor int64, speed int32) error {
	size, data, err := t.src.PullBlob(srcRepo, digest)
	if err != nil {
		t.logger.Errorf("failed to pulling the blob %s: %v", digest, err)
		return err
	}
	if speed > 0 {
		data = lib.NewReader(data, speed)
	}
	defer data.Close()
	// get size 0 from PullBlob, use size from distribution.Descriptor instead.
	if size == 0 {
		size = sizeFromDescriptor
		t.logger.Debugf("the blob size from remote registry is 0, use size %d from manifests instead", size)
	}

	t.logger.Debugf("the blob size is %d bytes", size)

	if err = t.dst.PushBlob(dstRepo, digest, size, data); err != nil {
		t.logger.Errorf("failed to pushing the blob %s, size %d: %v", digest, size, err)
		return err
	}

	return nil
}

// copyBlobByChunk copy blob by chunk with specified start and end range.
// The <range> refers to the byte range of the chunk, and MUST be inclusive on both ends. The first chunk's range MUST begin with 0.
func (t *transfer) copyBlobByChunk(srcRepo, dstRepo, digest string, sizeFromDescriptor int64, start, end *int64, location *string, speed int32) error {
	mounted, err := t.tryMountBlob(srcRepo, dstRepo, digest)
	if err != nil {
		return err
	}
	// return earlier if it is mounted.
	if mounted {
		return nil
	}

	// fallback to copy by monolithic if the blob size is equal or less than chunk size.
	if sizeFromDescriptor <= replicationChunkSize {
		return t.copyBlobByMonolithic(srcRepo, dstRepo, digest, sizeFromDescriptor, speed)
	}

	// end range should equal (blobSize - 1)
	endRange := sizeFromDescriptor - 1
	for {
		// update the start and end for upload
		*start = *end + 1
		// since both ends are closed intervals, it is necessary to subtract one byte
		*end = min(*start+replicationChunkSize-1, endRange)

		t.logger.Infof("copying the blob chunk: %d-%d/%d", *start, *end, sizeFromDescriptor)
		_, data, err := t.src.PullBlobChunk(srcRepo, digest, sizeFromDescriptor, *start, *end)
		if err != nil {
			t.logger.Errorf("failed to pulling the blob chunk: %d-%d/%d, error: %v", *start, *end, sizeFromDescriptor, err)
			return err
		}

		if speed > 0 {
			data = lib.NewReader(data, speed)
		}
		// failureEnd will only be used for adjusting content range when issue happened during push the chunk.
		var failureEnd int64
		*location, failureEnd, err = t.dst.PushBlobChunk(dstRepo, digest, sizeFromDescriptor, data, *start, *end, *location)
		if err != nil {
			t.logger.Errorf("failed to pushing the blob chunk: %d-%d/%d, error: %v", *start, *end, sizeFromDescriptor, err)
			data.Close()
			*end = failureEnd
			return err
		}

		data.Close()

		t.logger.Infof("copy the blob chunk: %d-%d/%d completed", *start, *end, sizeFromDescriptor)
		// if the end equals (blobSize-1), that means it is last chunk, return if this is the last chunk
		if *end == endRange {
			break
		}
	}

	return nil
}

func (t *transfer) pullManifest(repository, reference string) (
	distribution.Manifest, string, error) {
	if t.shouldStop() {
		return nil, "", errStopped
	}
	t.logger.Infof("pulling the manifest of artifact %s:%s ...", repository, reference)
	manifest, digest, err := t.src.PullManifest(repository, reference)
	if err != nil {
		t.logger.Errorf("failed to pull the manifest of artifact %s:%s: %v", repository, reference, err)
		return nil, "", err
	}
	t.logger.Infof("the manifest of artifact %s:%s pulled", repository, reference)

	return manifest, digest, nil
}

func (t *transfer) exist(repository, tag string) (bool, string, error) {
	exist, desc, err := t.dst.ManifestExist(repository, tag)
	if err != nil {
		t.logger.Errorf("failed to check the existence of the manifest of artifact %s:%s on the destination registry: %v",
			repository, tag, err)
		return false, "", err
	}
	var dig string
	if desc != nil {
		dig = string(desc.Digest)
	}
	return exist, dig, nil
}

func (t *transfer) pushManifest(manifest distribution.Manifest, repository, tag string) error {
	if t.shouldStop() {
		return errStopped
	}
	t.logger.Infof("pushing the manifest of artifact %s:%s ...", repository, tag)
	mediaType, payload, err := manifest.Payload()
	if err != nil {
		t.logger.Errorf("failed to push manifest of artifact %s:%s: %v",
			repository, tag, err)
		return err
	}
	if _, err := t.dst.PushManifest(repository, tag, mediaType, payload); err != nil {
		t.logger.Errorf("failed to push manifest of artifact %s:%s: %v",
			repository, tag, err)
		return err
	}
	t.logger.Infof("the manifest of artifact %s:%s pushed",
		repository, tag)
	return nil
}

func (t *transfer) delete(repo *repository) error {
	if t.shouldStop() {
		return nil
	}

	repository := repo.repository
	for _, tag := range repo.tags {
		exist, _, err := t.dst.ManifestExist(repository, tag)
		if err != nil {
			t.logger.Errorf("failed to check the existence of the manifest of artifact %s:%s on the destination registry: %v",
				repository, tag, err)
			return err
		}
		if !exist {
			t.logger.Infof("the artifact %s:%s doesn't exist on the destination registry, skip",
				repository, tag)
			continue
		}
		if err := t.dst.DeleteManifest(repository, tag); err != nil {
			t.logger.Errorf("failed to delete the manifest of artifact %s:%s on the destination registry: %v",
				repository, tag, err)
			return err
		}
		t.logger.Infof("the manifest of artifact %s:%s is deleted", repository, tag)
	}
	return nil
}

func (t *transfer) deleteTag(res *model.Resource) error {
	if t.shouldStop() {
		return nil
	}
	repository := res.Metadata.Repository.Name
	for _, art := range res.Metadata.Artifacts {
		for _, tag := range art.Tags {
			if err := t.dst.DeleteTag(repository, tag); err != nil {
				if e, ok := err.(*common_http.Error); ok && e.Code == http.StatusNotFound {
					t.logger.Infof("the tag %s:%s doesn't exist on the destination registry, skip", repository, tag)
					continue
				}
				t.logger.Errorf("failed to delete the tag %s:%s on the destination registry: %v",
					repository, tag, err)
				return err
			}
			t.logger.Infof("the tag %s:%s is deleted", repository, tag)
		}
	}
	return nil
}
