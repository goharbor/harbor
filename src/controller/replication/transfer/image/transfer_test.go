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

package image

import (
	"bytes"
	"io"
	"net/http"
	"testing"

	"github.com/docker/distribution"
	"github.com/docker/distribution/manifest/schema2"
	"github.com/opencontainers/go-digest"
	v1 "github.com/opencontainers/image-spec/specs-go/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	trans "github.com/goharbor/harbor/src/controller/replication/transfer"
	"github.com/goharbor/harbor/src/lib/errors"
	"github.com/goharbor/harbor/src/lib/log"
	"github.com/goharbor/harbor/src/pkg/reg/model"
)

type fakeRegistry struct{}

func (f *fakeRegistry) FetchArtifacts([]*model.Filter) ([]*model.Resource, error) {
	return nil, nil
}

func (f *fakeRegistry) ManifestExist(repository, reference string) (bool, *distribution.Descriptor, error) {
	if repository == "destination" && reference == "b1" {
		return true, &distribution.Descriptor{Digest: digest.Digest("sha256:c6b2b2c507a0944348e0303114d8d93aaaa081732b86451d9bce1f432a537bc7")}, nil
	}
	return false, &distribution.Descriptor{Digest: digest.Digest("sha256:c6b2b2c507a0944348e0303114d8d93aaaa081732b86451d9bce1f432a537bc7")}, nil
}
func (f *fakeRegistry) PullManifest(repository, reference string, accepttedMediaTypes ...string) (distribution.Manifest, string, error) {
	manifest := `{
		"schemaVersion": 2,
		"mediaType": "application/vnd.docker.distribution.manifest.v2+json",
		"config": {
			"mediaType": "application/vnd.docker.container.image.v1+json",
			"size": 7023,
			"digest": "sha256:b5b2b2c507a0944348e0303114d8d93aaaa081732b86451d9bce1f432a537bc7"
		},
		"layers": [
			{
				"mediaType": "application/vnd.docker.image.rootfs.diff.tar.gzip",
				"size": 32654,
				"digest": "sha256:e692418e4cbaf90ca69d05a66403747baa33ee08806650b51fab815ad7fc331f"
			},
			{
				"mediaType": "application/vnd.docker.image.rootfs.diff.tar.gzip",
				"size": 16724,
				"digest": "sha256:3c3a4604a545cdc127456d94e421cd355bca5b528f4a9c1905b15da2eb4a4c6b"
			},
			{
				"mediaType": "application/vnd.docker.image.rootfs.diff.tar.gzip",
				"size": 73109,
				"digest": "sha256:ec4b8955958665577945c89419d1af06b5f7636b4ac3da7f12184802ad867736"
			}
		]
	}`
	mediaType := schema2.MediaTypeManifest
	payload := []byte(manifest)
	mani, _, err := distribution.UnmarshalManifest(mediaType, payload)
	if err != nil {
		return nil, "", err
	}
	return mani, "sha256:c6b2b2c507a0944348e0303114d8d93aaaa081732b86451d9bce1f432a537bc7", nil
}
func (f *fakeRegistry) PushManifest(repository, reference, mediaType string, payload []byte) (string, error) {
	return "", nil
}
func (f *fakeRegistry) DeleteManifest(repository, reference string) error {
	return nil
}
func (f *fakeRegistry) BlobExist(repository, digest string) (bool, error) {
	return false, nil
}
func (f *fakeRegistry) PullBlob(repository, digest string) (size int64, blob io.ReadCloser, err error) {
	r := io.NopCloser(bytes.NewReader([]byte{'a'}))
	return 1, r, nil
}
func (f *fakeRegistry) PullBlobChunk(repository, digest string, blobSize, start, end int64) (size int64, blob io.ReadCloser, err error) {
	r := io.NopCloser(bytes.NewReader([]byte{'a'}))
	return 1, r, nil
}
func (f *fakeRegistry) PushBlob(repository, digest string, size int64, blob io.Reader) error {
	return nil
}
func (f *fakeRegistry) PushBlobChunk(repository, digest string, blobSize int64, chunk io.Reader, start, end int64, location string) (nextUploadLocation string, endRange int64, err error) {
	return "", -1, nil
}
func (f *fakeRegistry) DeleteTag(repository, tag string) error {
	return nil
}
func (f *fakeRegistry) CanBeMount(digest string) (bool, string, error) {
	return false, "", nil
}
func (f *fakeRegistry) MountBlob(srcRepository, digest, dstRepository string) error {
	return nil
}
func (f *fakeRegistry) ListTags(repository string) (tags []string, err error) {
	return nil, nil
}
func (f *fakeRegistry) ListReferrers(repository, digest string, rawQuery string) (*v1.Index, map[string][]string, error) {
	return nil, nil, nil
}

func TestFactory(t *testing.T) {
	tr, err := factory(nil, nil)
	require.Nil(t, err)
	_, ok := tr.(trans.Transfer)
	assert.True(t, ok)
}

func TestShouldStop(t *testing.T) {
	// should stop
	stopFunc := func() bool { return true }
	tr := &transfer{
		logger:    log.DefaultLogger(),
		isStopped: stopFunc,
	}
	assert.True(t, tr.shouldStop())

	// should not stop
	stopFunc = func() bool { return false }
	tr = &transfer{
		isStopped: stopFunc,
	}
	assert.False(t, tr.shouldStop())
}

func TestCopy(t *testing.T) {
	stopFunc := func() bool { return false }
	tr := &transfer{
		logger:    log.DefaultLogger(),
		isStopped: stopFunc,
		src:       &fakeRegistry{},
		dst:       &fakeRegistry{},
	}

	src := &repository{
		repository: "source",
		tags:       []string{"a1", "a2"},
	}
	dst := &repository{
		repository: "destination",
		tags:       []string{"b1", "b2"},
	}
	err := tr.copy(src, dst, true, trans.NewOptions())
	require.Nil(t, err)
}

func TestCopyByChunk(t *testing.T) {
	stopFunc := func() bool { return false }
	tr := &transfer{
		logger:    log.DefaultLogger(),
		isStopped: stopFunc,
		src:       &fakeRegistry{},
		dst:       &fakeRegistry{},
	}

	src := &repository{
		repository: "source",
		tags:       []string{"a1", "a2"},
	}
	dst := &repository{
		repository: "destination",
		tags:       []string{"b1", "b2"},
	}
	err := tr.copy(src, dst, true, trans.NewOptions(trans.WithCopyByChunk(true)))
	require.Nil(t, err)
}

const (
	subjectDigest  = "sha256:c6b2b2c507a0944348e0303114d8d93aaaa081732b86451d9bce1f432a537bc7"
	referrerDigest = "sha256:a1b2b2c507a0944348e0303114d8d93aaaa081732b86451d9bce1f432a537bc7"
	sbomDigest     = "sha256:b2b2b2c507a0944348e0303114d8d93aaaa081732b86451d9bce1f432a537bc7"
	// refers to referrerDigest, e.g. a signature of an SBOM
	nestedReferrerDigest = "sha256:d4b2b2c507a0944348e0303114d8d93aaaa081732b86451d9bce1f432a537bc7"
)

type referrersRegistry struct {
	fakeRegistry
	referrers map[string][]v1.Descriptor
	pushed    []string
	listed    []string
}

func (r *referrersRegistry) ManifestExist(_, reference string) (bool, *distribution.Descriptor, error) {
	// the subject already exists on the destination, the referrers don't
	if reference == subjectDigest || reference == "a1" {
		return true, &distribution.Descriptor{Digest: digest.Digest(subjectDigest)}, nil
	}
	return false, nil, nil
}

func (r *referrersRegistry) PullManifest(repository, reference string, mediaTypes ...string) (distribution.Manifest, string, error) {
	mani, _, err := r.fakeRegistry.PullManifest(repository, reference, mediaTypes...)
	if err != nil {
		return nil, "", err
	}
	// resolve the tag to the digest of the subject
	if _, err := digest.Parse(reference); err != nil {
		return mani, subjectDigest, nil
	}
	return mani, reference, nil
}

func (r *referrersRegistry) PushManifest(_, reference, _ string, _ []byte) (string, error) {
	r.pushed = append(r.pushed, reference)
	return reference, nil
}

func (r *referrersRegistry) ListReferrers(_, dgst string, rawQuery string) (*v1.Index, map[string][]string, error) {
	r.listed = append(r.listed, dgst)
	header := map[string][]string{"Content-Type": {v1.MediaTypeImageIndex}}
	descriptors := r.referrers[dgst]
	// serve one descriptor per page to exercise the pagination
	if len(descriptors) > 1 && rawQuery == "" {
		header["Link"] = []string{`</v2/source/referrers/` + dgst + `?last=1&n=1>; rel="next"`}
		return &v1.Index{Manifests: descriptors[:1]}, header, nil
	}
	if rawQuery != "" {
		return &v1.Index{Manifests: descriptors[1:]}, header, nil
	}
	return &v1.Index{Manifests: descriptors}, header, nil
}

func TestCopyReferrers(t *testing.T) {
	reg := &referrersRegistry{
		referrers: map[string][]v1.Descriptor{
			subjectDigest: {
				{Digest: digest.Digest(referrerDigest), ArtifactType: "application/vnd.dev.sigstore.bundle.v0.3+json"},
				{Digest: digest.Digest(sbomDigest), ArtifactType: "application/spdx+json"},
			},
			referrerDigest: {
				{Digest: digest.Digest(nestedReferrerDigest), ArtifactType: "application/vnd.dev.sigstore.bundle.v0.3+json"},
			},
		},
	}
	tr := &transfer{
		logger:    log.DefaultLogger(),
		isStopped: func() bool { return false },
		src:       reg,
		dst:       reg,
	}

	err := tr.copy(&repository{repository: "source", tags: []string{"a1"}},
		&repository{repository: "destination", tags: []string{"a1"}}, true, trans.NewOptions())
	require.Nil(t, err)

	// the subject is up to date, its referrers span two pages
	assert.Equal(t, []string{referrerDigest, nestedReferrerDigest, sbomDigest}, reg.pushed)
	assert.Equal(t, []string{subjectDigest, subjectDigest, referrerDigest, nestedReferrerDigest, sbomDigest}, reg.listed)
}

func TestCopyReferrersInvalidDigest(t *testing.T) {
	reg := &referrersRegistry{
		referrers: map[string][]v1.Descriptor{
			subjectDigest: {
				{Digest: digest.Digest("latest")},
				{Digest: digest.Digest("../../library/other/manifests/latest")},
				{Digest: digest.Digest("sha256:../../x")},
				{Digest: digest.Digest(referrerDigest)},
			},
		},
	}
	tr := &transfer{
		logger:    log.DefaultLogger(),
		isStopped: func() bool { return false },
		src:       reg,
		dst:       reg,
	}

	err := tr.copy(&repository{repository: "source", tags: []string{"a1"}},
		&repository{repository: "destination", tags: []string{"a1"}}, false, trans.NewOptions())
	require.Nil(t, err)

	assert.Equal(t, []string{referrerDigest}, reg.pushed)
}

func TestCopyReferrersNotSupported(t *testing.T) {
	reg := &notFoundReferrersRegistry{}
	tr := &transfer{
		logger:    log.DefaultLogger(),
		isStopped: func() bool { return false },
		src:       reg,
		dst:       reg,
	}

	err := tr.copy(&repository{repository: "source", tags: []string{"a1", "a2"}},
		&repository{repository: "destination", tags: []string{"b1", "b2"}}, true, trans.NewOptions())
	require.Nil(t, err)
	assert.True(t, tr.referrersUnsupported)
	// not asked again for the second artifact
	assert.Equal(t, 1, reg.calls)
}

type notFoundReferrersRegistry struct {
	fakeRegistry
	calls int
}

func (r *notFoundReferrersRegistry) ListReferrers(_, _ string, _ string) (*v1.Index, map[string][]string, error) {
	r.calls++
	return nil, nil, errors.New(nil).WithCode(errors.NotFoundCode).WithMessage("referrers not found")
}

func TestCopyReferrersUnexpectedContentType(t *testing.T) {
	reg := &htmlReferrersRegistry{}
	tr := &transfer{
		logger:    log.DefaultLogger(),
		isStopped: func() bool { return false },
		src:       reg,
		dst:       reg,
	}

	err := tr.copy(&repository{repository: "source", tags: []string{"a1", "a2"}},
		&repository{repository: "destination", tags: []string{"b1", "b2"}}, true, trans.NewOptions())
	require.Nil(t, err)
	assert.True(t, tr.referrersUnsupported)
	assert.Equal(t, 1, reg.calls)
}

type htmlReferrersRegistry struct {
	fakeRegistry
	calls int
}

func (r *htmlReferrersRegistry) ListReferrers(_, _ string, _ string) (*v1.Index, map[string][]string, error) {
	r.calls++
	return &v1.Index{}, map[string][]string{"Content-Type": {"text/html"}}, nil
}

func TestNextPageRawQuery(t *testing.T) {
	assert.Equal(t, "", nextPageRawQuery(nil))
	assert.Equal(t, "", nextPageRawQuery(http.Header{"Link": {`</v2/a/referrers/sha256:x>; rel="prev"`}}))
	assert.Equal(t, "last=b&n=10",
		nextPageRawQuery(http.Header{"Link": {`</v2/a/referrers/sha256:x?last=b&n=10>; rel="next"`}}))
	assert.Equal(t, "last=b", nextPageRawQuery(http.Header{"Link": {`<https://user:pw@evil.example/x?last=b>; rel="next"`}}))
}

func TestDelete(t *testing.T) {
	stopFunc := func() bool { return false }
	tr := &transfer{
		logger:    log.DefaultLogger(),
		isStopped: stopFunc,
		dst:       &fakeRegistry{},
	}

	repo := &repository{
		repository: "destination",
		tags:       []string{"b1", "b2"},
	}
	err := tr.delete(repo)
	require.Nil(t, err)
}
