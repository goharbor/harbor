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
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/docker/distribution"
	"github.com/docker/distribution/manifest/schema2"
	"github.com/opencontainers/go-digest"
	"github.com/opencontainers/image-spec/specs-go"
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

// referrersRegistry is a content addressed fake serving both sides of a transfer: tags resolve
// to digests, the digests in indexes are served as image indexes of the given manifests, and
// whatever is pushed or listed in existing is present on the destination
type referrersRegistry struct {
	fakeRegistry
	tags      map[string]string
	indexes   map[string][]string
	referrers map[string][]v1.Descriptor
	existing  map[string]bool
	// manifests the destination rejects
	rejected map[string]bool
	// the source omits the optional Docker-Content-Digest header
	noDigestHeader bool
	// replaces the referrers API, e.g. to simulate a misbehaving source
	listReferrers func(call int, rawQuery string) (*v1.Index, map[string][]string, error)

	pushed []string
	// digests whose referrers were listed, once per listing whatever the number of pages
	listed []string
	calls  int
}

func (r *referrersRegistry) resolve(reference string) string {
	if dgst, ok := r.tags[reference]; ok {
		return dgst
	}
	return reference
}

func (r *referrersRegistry) ManifestExist(_, reference string) (bool, *distribution.Descriptor, error) {
	if !r.existing[reference] {
		return false, nil, nil
	}
	return true, &distribution.Descriptor{Digest: digest.Digest(r.resolve(reference))}, nil
}

func (r *referrersRegistry) PullManifest(repository, reference string, mediaTypes ...string) (distribution.Manifest, string, error) {
	dgst := r.resolve(reference)
	mani, _, err := r.fakeRegistry.PullManifest(repository, reference, mediaTypes...)
	if children, ok := r.indexes[dgst]; ok {
		mani, err = r.indexOf(children)
	}
	if r.noDigestHeader {
		dgst = ""
	}
	return mani, dgst, err
}

func (r *referrersRegistry) PushManifest(_, reference, _ string, _ []byte) (string, error) {
	if r.rejected[reference] {
		return "", errors.New(nil).WithMessage("rejected")
	}
	r.pushed = append(r.pushed, reference)
	if r.existing == nil {
		r.existing = map[string]bool{}
	}
	r.existing[reference] = true
	return reference, nil
}

func (r *referrersRegistry) ListReferrers(_, dgst string, rawQuery string) (*v1.Index, map[string][]string, error) {
	r.calls++
	if rawQuery == "" {
		r.listed = append(r.listed, dgst)
	}
	if r.listReferrers != nil {
		return r.listReferrers(r.calls, rawQuery)
	}
	// one referrer per page, the next link comes in its own Link field after another one
	page, _ := strconv.Atoi(strings.TrimPrefix(rawQuery, "page="))
	descriptors := r.referrers[dgst]
	header := map[string][]string{"Content-Type": {v1.MediaTypeImageIndex}}
	if page+1 < len(descriptors) {
		header["Link"] = []string{`</v2/source/referrers/x>; rel="first"`,
			fmt.Sprintf(`</v2/source/referrers/x?page=%d>; rel="next"`, page+1)}
	}
	if page >= len(descriptors) {
		return &v1.Index{}, header, nil
	}
	return &v1.Index{Manifests: descriptors[page : page+1]}, header, nil
}

func (r *referrersRegistry) indexOf(children []string) (distribution.Manifest, error) {
	index := v1.Index{Versioned: specs.Versioned{SchemaVersion: 2}, MediaType: v1.MediaTypeImageIndex}
	for _, child := range children {
		mediaType := v1.MediaTypeImageManifest
		if _, ok := r.indexes[child]; ok {
			mediaType = v1.MediaTypeImageIndex
		}
		index.Manifests = append(index.Manifests,
			v1.Descriptor{MediaType: mediaType, Digest: digest.Digest(child), Size: 1})
	}
	payload, err := json.Marshal(index)
	if err != nil {
		return nil, err
	}
	mani, _, err := distribution.UnmarshalManifest(v1.MediaTypeImageIndex, payload)
	return mani, err
}

func referrer(dgst string) v1.Descriptor {
	return v1.Descriptor{MediaType: v1.MediaTypeImageManifest, Digest: digest.Digest(dgst)}
}

func digestOf(name string) string {
	return digest.FromString(name).String()
}

func copyTags(reg *referrersRegistry, tags ...string) error {
	tr := &transfer{logger: log.DefaultLogger(), isStopped: func() bool { return false }, src: reg, dst: reg}
	return tr.copy(&repository{repository: "source", tags: tags},
		&repository{repository: "destination", tags: tags}, true, trans.NewOptions())
}

func TestCopyReferrers(t *testing.T) {
	var (
		subject   = digestOf("subject")
		signature = digestOf("signature")
		sbom      = digestOf("sbom")
		// a signature of the SBOM, only reachable by recursing
		sbomSignature = digestOf("sbom-signature")
	)

	t.Run("the whole graph of an up to date artifact, over several pages", func(t *testing.T) {
		reg := &referrersRegistry{
			tags:     map[string]string{"v1": subject},
			existing: map[string]bool{"v1": true},
			referrers: map[string][]v1.Descriptor{
				subject: {referrer(signature), referrer(sbom)},
				sbom:    {referrer(sbomSignature)},
			},
		}
		err := copyTags(reg, "v1")
		require.NoError(t, err)

		assert.ElementsMatch(t, []string{signature, sbom, sbomSignature}, reg.pushed)
		// each artifact's referrers are listed once
		assert.ElementsMatch(t, []string{subject, signature, sbom, sbomSignature}, reg.listed)
	})

	t.Run("without the optional Docker-Content-Digest header", func(t *testing.T) {
		mani, _, err := (&fakeRegistry{}).PullManifest("", "")
		require.NoError(t, err)
		_, payload, err := mani.Payload()
		require.NoError(t, err)
		reg := &referrersRegistry{
			noDigestHeader: true,
			referrers:      map[string][]v1.Descriptor{digest.FromBytes(payload).String(): {referrer(signature)}},
		}
		err = copyTags(reg, "v1")
		require.NoError(t, err)

		assert.Contains(t, reg.pushed, signature)
	})

	// v1 is an index of amd64 and of a nested index of arm64, replicated before
	var (
		index  = digestOf("index")
		nested = digestOf("nested-index")
		amd64  = digestOf("amd64")
		arm64  = digestOf("arm64")
	)
	replicatedIndex := func() *referrersRegistry {
		return &referrersRegistry{
			tags:      map[string]string{"v1": index},
			indexes:   map[string][]string{index: {amd64, nested}, nested: {arm64}},
			existing:  map[string]bool{"v1": true, nested: true, amd64: true, arm64: true},
			referrers: map[string][]v1.Descriptor{amd64: {referrer(signature)}, arm64: {referrer(sbom)}},
		}
	}

	t.Run("attached to the manifests of an index replicated before", func(t *testing.T) {
		reg := replicatedIndex()
		err := copyTags(reg, "v1")
		require.NoError(t, err)

		assert.ElementsMatch(t, []string{signature, sbom}, reg.pushed)
	})

	t.Run("a referrer that can't be copied fails the job", func(t *testing.T) {
		reg := replicatedIndex()
		reg.rejected = map[string]bool{sbom: true}
		err := copyTags(reg, "v1")

		assert.Error(t, err)
	})
}

func TestCopyReferrersDepth(t *testing.T) {
	// a chain of referrers that are indexes: subject <- index 1 [manifest 1] <- index 2 [manifest 2] ...
	reg := &referrersRegistry{
		tags:      map[string]string{"v1": digestOf("subject")},
		indexes:   map[string][]string{},
		referrers: map[string][]v1.Descriptor{},
	}
	subject := digestOf("subject")
	for i := 1; i <= maxReferrersDepth+1; i++ {
		index, manifest := digestOf(fmt.Sprintf("index-%d", i)), digestOf(fmt.Sprintf("manifest-%d", i))
		reg.referrers[subject] = []v1.Descriptor{{MediaType: v1.MediaTypeImageIndex, Digest: digest.Digest(index)}}
		reg.indexes[index] = []string{manifest}
		subject = manifest
	}
	beyondCap := digestOf(fmt.Sprintf("index-%d", maxReferrersDepth+1))

	t.Run("the chain is followed up to the cap, the manifests of an index don't extend it", func(t *testing.T) {
		err := copyTags(reg, "v1")
		require.NoError(t, err)

		assert.Contains(t, reg.pushed, digestOf(fmt.Sprintf("index-%d", maxReferrersDepth)))
		assert.NotContains(t, reg.pushed, beyondCap)
	})

	t.Run("it continues from an artifact of the chain that is replicated itself", func(t *testing.T) {
		err := copyTags(reg, "v1", digestOf(fmt.Sprintf("manifest-%d", maxReferrersDepth-1)))
		require.NoError(t, err)

		assert.Contains(t, reg.pushed, beyondCap)
	})
}

func TestCopyReferrersInvalidDigest(t *testing.T) {
	signature := digestOf("signature")
	reg := &referrersRegistry{
		tags:     map[string]string{"v1": digestOf("subject")},
		existing: map[string]bool{"v1": true},
		referrers: map[string][]v1.Descriptor{digestOf("subject"): {
			referrer("latest"),
			referrer("../../library/other/manifests/latest"),
			referrer("sha256:../../x"),
			referrer(signature),
		}},
	}
	err := copyTags(reg, "v1")
	require.NoError(t, err)

	// a tag or a path would overwrite tags or escape the repository on the destination
	assert.Equal(t, []string{signature}, reg.pushed)
}

// Failures to list referrers fail the job when a retry can fix them, so that referrers aren't
// silently left behind. A source that doesn't serve the referrers API is asked once per job
// and replicates as before.
func TestCopyReferrersFromMisbehavingSource(t *testing.T) {
	index := func(header map[string][]string) (*v1.Index, map[string][]string, error) {
		return &v1.Index{}, header, nil
	}
	withNext := map[string][]string{"Content-Type": {v1.MediaTypeImageIndex},
		"Link": {`</v2/source/referrers/x?page=2>; rel="next"`}}
	status := func(code string) error { return errors.New(nil).WithCode(code).WithMessage("http status code") }

	cases := []struct {
		name      string
		list      func(call int, rawQuery string) (*v1.Index, map[string][]string, error)
		wantErr   bool
		wantCalls int
	}{
		{
			name: "no referrers API",
			list: func(int, string) (*v1.Index, map[string][]string, error) {
				return nil, nil, status(errors.NotFoundCode)
			},
			wantCalls: 1,
		},
		{
			name: "a body that isn't an image index",
			list: func(int, string) (*v1.Index, map[string][]string, error) {
				return index(map[string][]string{"Content-Type": {"application/json"}})
			},
			wantCalls: 1,
		},
		{
			name: "a body that isn't JSON",
			list: func(int, string) (*v1.Index, map[string][]string, error) {
				return nil, nil, &json.SyntaxError{}
			},
			wantCalls: 1,
		},
		{
			name: "another status before the API answered",
			list: func(int, string) (*v1.Index, map[string][]string, error) {
				return nil, nil, status(errors.GeneralCode)
			},
		},
		{
			name: "rate limited",
			list: func(int, string) (*v1.Index, map[string][]string, error) {
				return nil, nil, status(errors.RateLimitCode)
			},
			wantErr: true,
		},
		{
			name: "network error",
			list: func(int, string) (*v1.Index, map[string][]string, error) {
				return nil, nil, &url.Error{Op: "Get", URL: "https://source", Err: io.EOF}
			},
			wantErr: true,
		},
		{
			name: "a failure after the API answered",
			list: func(call int, _ string) (*v1.Index, map[string][]string, error) {
				if call == 1 {
					return index(withNext)
				}
				return nil, nil, status(errors.GeneralCode)
			},
			wantErr: true,
		},
		{
			name: "pagination that never ends",
			list: func(int, string) (*v1.Index, map[string][]string, error) {
				return index(withNext)
			},
			wantCalls: 2 * maxReferrersPages,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// distinct digests, so a second listing isn't just prevented by the cycle guard
			reg := &referrersRegistry{
				tags:          map[string]string{"v1": digestOf("v1"), "v2": digestOf("v2")},
				listReferrers: c.list,
			}
			err := copyTags(reg, "v1", "v2")

			if c.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
			if c.wantCalls > 0 {
				assert.Equal(t, c.wantCalls, reg.calls)
			}
		})
	}
}

func TestNextPageRawQuery(t *testing.T) {
	assert.Equal(t, "", nextPageRawQuery(nil))
	assert.Equal(t, "", nextPageRawQuery(http.Header{"Link": {`</v2/a/referrers/sha256:x>; rel="prev"`}}))
	assert.Equal(t, "last=b&n=10",
		nextPageRawQuery(http.Header{"Link": {`</v2/a/referrers/sha256:x?last=b&n=10>; rel="next"`}}))
	assert.Equal(t, "last=b", nextPageRawQuery(http.Header{"Link": {
		`</v2/a/referrers/sha256:x>; rel="prev"`, `</v2/a/referrers/sha256:x?last=b>; rel="next"`}}),
		"the next link can come in its own Link field")
	assert.Equal(t, "last=b", nextPageRawQuery(http.Header{"Link": {`<https://user:pw@evil.example/x?last=b>; rel="next"`}}),
		"only the query is kept, so a link to another origin can't redirect the request")
	assert.Equal(t, "", nextPageRawQuery(http.Header{"Link": {`<%zz>; rel="next"`}}), "a malformed link ends the paging")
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
