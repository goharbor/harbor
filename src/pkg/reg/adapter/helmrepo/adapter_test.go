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

package helmrepo

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/opencontainers/go-digest"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/goharbor/harbor/src/lib/errors"
	adp "github.com/goharbor/harbor/src/pkg/reg/adapter"
	"github.com/goharbor/harbor/src/pkg/reg/model"
)

// The fixtures in testdata were produced by pushing the chart with the registry client of
// Helm v3.18.5 (PushOptCreationTime set to goldenCreated) into an in-memory OCI registry.
const (
	goldenChart   = "mychart"
	goldenVersion = "1.2.3+build.4"
	goldenTag     = "1.2.3_build.4"
	goldenCreated = "2024-05-06T07:08:09Z"
)

type fixture struct {
	archive  []byte
	manifest []byte
}

func loadFixture(t *testing.T) fixture {
	t.Helper()
	archive, err := os.ReadFile("testdata/" + goldenChart + "-" + goldenVersion + ".tgz")
	require.NoError(t, err)
	manifest, err := os.ReadFile("testdata/" + goldenChart + "-" + goldenVersion + ".manifest.json")
	require.NoError(t, err)
	return fixture{archive: archive, manifest: manifest}
}

// fakeRepo is a Helm chart repository served by httptest
type fakeRepo struct {
	t        *testing.T
	server   *httptest.Server
	username string
	password string

	mu       sync.Mutex
	index    string
	files    map[string][]byte
	authSeen map[string]string
}

func newFakeRepo(t *testing.T) *fakeRepo {
	r := &fakeRepo{t: t, files: map[string][]byte{}, authSeen: map[string]string{}}
	r.server = httptest.NewServer(http.HandlerFunc(r.serve))
	t.Cleanup(r.server.Close)
	return r
}

func (r *fakeRepo) serve(w http.ResponseWriter, req *http.Request) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.authSeen[req.URL.Path] = req.Header.Get("Authorization")
	if r.username != "" {
		if u, p, ok := req.BasicAuth(); !ok || u != r.username || p != r.password {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
	}
	if req.URL.Path == "/charts/index.yaml" && r.index != "" {
		_, _ = io.WriteString(w, r.index)
		return
	}
	if data, ok := r.files[req.URL.Path]; ok {
		_, _ = w.Write(data)
		return
	}
	w.WriteHeader(http.StatusNotFound)
}

func (r *fakeRepo) setIndex(index string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.index = index
}

func (r *fakeRepo) setFile(path string, data []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.files[path] = data
}

// auth returns the Authorization header of the last request of the path and whether the path was requested
func (r *fakeRepo) auth(path string) (string, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	header, ok := r.authSeen[path]
	return header, ok
}

func (r *fakeRepo) url() string {
	return r.server.URL + "/charts"
}

func (r *fakeRepo) adapter(t *testing.T) *adapter {
	reg := &model.Registry{Type: model.RegistryTypeHelmRepo, URL: r.url()}
	if r.username != "" {
		reg.Credential = &model.Credential{Type: model.CredentialTypeBasic, AccessKey: r.username, AccessSecret: r.password}
	}
	factory, err := adp.GetFactory(model.RegistryTypeHelmRepo)
	require.NoError(t, err)
	a, err := factory.Create(reg)
	require.NoError(t, err)
	return a.(*adapter)
}

// goldenRepo serves the fixture chart with a relative URL and the digest in the index
func goldenRepo(t *testing.T, f fixture) *fakeRepo {
	r := newFakeRepo(t)
	r.setIndex(fmt.Sprintf(`apiVersion: v1
entries:
  %s:
  - name: %s
    version: %s
    created: %s
    digest: %s
    urls:
    - %s-%s.tgz
generated: "2024-05-06T07:08:09Z"
`, goldenChart, goldenChart, goldenVersion, goldenCreated, digest.FromBytes(f.archive).Encoded(), goldenChart, goldenVersion))
	r.setFile("/charts/"+goldenChart+"-"+goldenVersion+".tgz", f.archive)
	return r
}

func TestPullManifestIsIdenticalToHelmPush(t *testing.T) {
	f := loadFixture(t)
	a := goldenRepo(t, f).adapter(t)
	expectedDigest := digest.FromBytes(f.manifest).String()

	for _, reference := range []string{goldenTag, goldenVersion, expectedDigest} {
		t.Run(reference, func(t *testing.T) {
			manifest, dgst, err := a.PullManifest(goldenChart, reference)
			require.NoError(t, err)
			mediaType, payload, err := manifest.Payload()
			require.NoError(t, err)
			assert.Equal(t, ocispec.MediaTypeImageManifest, mediaType)
			assert.Equal(t, string(f.manifest), string(payload))
			assert.Equal(t, expectedDigest, dgst)

			exist, desc, err := a.ManifestExist(goldenChart, reference)
			require.NoError(t, err)
			assert.True(t, exist)
			assert.Equal(t, expectedDigest, desc.Digest.String())
			assert.Equal(t, int64(len(f.manifest)), desc.Size)
			assert.Equal(t, ocispec.MediaTypeImageManifest, desc.MediaType)
		})
	}
}

func TestPullBlob(t *testing.T) {
	f := loadFixture(t)
	a := goldenRepo(t, f).adapter(t)
	manifest, _, err := a.PullManifest(goldenChart, goldenTag)
	require.NoError(t, err)
	refs := manifest.References()
	require.Len(t, refs, 2)

	for _, ref := range refs {
		exist, err := a.BlobExist(goldenChart, ref.Digest.String())
		require.NoError(t, err)
		assert.True(t, exist)

		size, blob, err := a.PullBlob(goldenChart, ref.Digest.String())
		require.NoError(t, err)
		data, err := io.ReadAll(blob)
		require.NoError(t, err)
		require.NoError(t, blob.Close())
		assert.Equal(t, ref.Size, size)
		assert.Equal(t, ref.Digest, digest.FromBytes(data))
	}

	unknown := digest.FromString("unknown").String()
	exist, err := a.BlobExist(goldenChart, unknown)
	require.NoError(t, err)
	assert.False(t, exist)
	_, _, err = a.PullBlob(goldenChart, unknown)
	assert.True(t, errors.IsNotFoundErr(err))
}

func TestPullBlobWithoutCachedArtifact(t *testing.T) {
	f := loadFixture(t)
	repo := goldenRepo(t, f)
	a := repo.adapter(t)
	manifest, _, err := a.PullManifest(goldenChart, goldenTag)
	require.NoError(t, err)
	config := manifest.References()[0]
	require.Equal(t, configMediaType, config.MediaType)

	// another process, e.g. the jobservice, doesn't share the cache and has to rebuild the artifact
	cached := chartCache
	t.Cleanup(func() { chartCache = cached })
	chartCache = newTTLCache[*chartArtifact](chartCacheTTL, chartCacheSize)
	size, blob, err := a.PullBlob(goldenChart, config.Digest.String())
	require.NoError(t, err)
	data, err := io.ReadAll(blob)
	require.NoError(t, err)
	assert.Equal(t, config.Size, size)
	assert.Equal(t, config.Digest, digest.FromBytes(data))
}

func TestChangedArchiveIsRejected(t *testing.T) {
	f := loadFixture(t)
	repo := goldenRepo(t, f)
	a := repo.adapter(t)
	manifest, _, err := a.PullManifest(goldenChart, goldenTag)
	require.NoError(t, err)
	layer := manifest.References()[1]
	require.Equal(t, chartLayerMediaType, layer.MediaType)

	repo.setFile("/charts/"+goldenChart+"-"+goldenVersion+".tgz", append([]byte{}, f.archive[:len(f.archive)-1]...))
	_, _, err = a.PullBlob(goldenChart, layer.Digest.String())
	assert.ErrorContains(t, err, "doesn't match")
}

func TestIndexDigestMismatch(t *testing.T) {
	f := loadFixture(t)
	repo := newFakeRepo(t)
	repo.setIndex(fmt.Sprintf(`entries:
  %s:
  - name: %s
    version: %s
    digest: %s
    urls: [%s-%s.tgz]
`, goldenChart, goldenChart, goldenVersion, digest.FromString("other").Encoded(), goldenChart, goldenVersion))
	repo.setFile("/charts/"+goldenChart+"-"+goldenVersion+".tgz", f.archive)

	_, _, err := repo.adapter(t).PullManifest(goldenChart, goldenTag)
	assert.ErrorContains(t, err, "doesn't match the digest")
}

func TestArchiveOfOtherChartIsRejected(t *testing.T) {
	f := loadFixture(t)
	repo := newFakeRepo(t)
	repo.setIndex(`entries:
  other:
  - name: other
    version: 1.0.0
    urls: [other-1.0.0.tgz]
`)
	repo.setFile("/charts/other-1.0.0.tgz", f.archive)

	_, _, err := repo.adapter(t).PullManifest("other", "1.0.0")
	assert.ErrorContains(t, err, "the archive contains chart mychart:1.2.3+build.4")
}

func TestMissingCreatedUsesEpoch(t *testing.T) {
	f := loadFixture(t)
	repo := newFakeRepo(t)
	repo.setIndex(fmt.Sprintf(`entries:
  %s:
  - name: %s
    version: %s
    urls: [%s-%s.tgz]
`, goldenChart, goldenChart, goldenVersion, goldenChart, goldenVersion))
	repo.setFile("/charts/"+goldenChart+"-"+goldenVersion+".tgz", f.archive)

	manifest, _, err := repo.adapter(t).PullManifest(goldenChart, goldenTag)
	require.NoError(t, err)
	_, payload, err := manifest.Payload()
	require.NoError(t, err)
	assert.Contains(t, string(payload), `"org.opencontainers.image.created":"1970-01-01T00:00:00Z"`)
}

func TestFetchArtifactsAndListTags(t *testing.T) {
	repo := newFakeRepo(t)
	repo.setIndex(`entries:
  alpha:
  - {name: alpha, version: 2.0.0, urls: [alpha-2.0.0.tgz]}
  - {name: alpha, version: 1.0.0+meta, urls: [alpha-1.0.0.tgz]}
  - {name: alpha, version: 1.0.0+meta, urls: [duplicate.tgz]}
  - {name: alpha, version: 0.9.0, urls: []}
  beta:
  - {name: beta, version: 0.1.0, urls: [beta-0.1.0.tgz]}
`)
	a := repo.adapter(t)

	tags, err := a.ListTags("alpha")
	require.NoError(t, err)
	assert.Equal(t, []string{"2.0.0", "1.0.0_meta"}, tags)

	_, err = a.ListTags("missing")
	assert.True(t, errors.IsNotFoundErr(err))

	resources, err := a.FetchArtifacts(nil)
	require.NoError(t, err)
	require.Len(t, resources, 2)
	assert.Equal(t, "alpha", resources[0].Metadata.Repository.Name)
	assert.Equal(t, "beta", resources[1].Metadata.Repository.Name)
	assert.Equal(t, model.ResourceTypeArtifact, resources[0].Type)
	assert.Equal(t, artifactTypeChart, resources[0].Metadata.Artifacts[0].Type)

	resources, err = a.FetchArtifacts([]*model.Filter{
		{Type: model.FilterTypeName, Value: "alpha"},
		{Type: model.FilterTypeTag, Value: "1.*"},
	})
	require.NoError(t, err)
	require.Len(t, resources, 1)
	require.Len(t, resources[0].Metadata.Artifacts, 1)
	assert.Equal(t, []string{"1.0.0_meta"}, resources[0].Metadata.Artifacts[0].Tags)

	// the image resource filter excludes charts
	resources, err = a.FetchArtifacts([]*model.Filter{{Type: model.FilterTypeResource, Value: model.ResourceTypeImage}})
	require.NoError(t, err)
	assert.Empty(t, resources)
}

func TestManifestExistNotFound(t *testing.T) {
	f := loadFixture(t)
	a := goldenRepo(t, f).adapter(t)

	for _, tc := range []struct{ repository, reference string }{
		{"missing", "1.0.0"},
		{goldenChart, "9.9.9"},
		{goldenChart, digest.FromString("unknown").String()},
	} {
		exist, desc, err := a.ManifestExist(tc.repository, tc.reference)
		require.NoError(t, err)
		assert.False(t, exist)
		assert.Nil(t, desc)

		_, _, err = a.PullManifest(tc.repository, tc.reference)
		assert.True(t, errors.IsNotFoundErr(err), "%s:%s: %v", tc.repository, tc.reference, err)
	}
}

func TestCredentialsAreOnlySentToTheRepositoryHost(t *testing.T) {
	f := loadFixture(t)
	other := newFakeRepo(t)
	other.setFile("/elsewhere/beta-0.1.0.tgz", f.archive)

	repo := newFakeRepo(t)
	repo.username, repo.password = "user", "secret"
	repo.setIndex(fmt.Sprintf(`entries:
  %s:
  - {name: %s, version: %s, urls: [%s-%s.tgz]}
  beta:
  - {name: beta, version: 0.1.0, urls: [%s/elsewhere/beta-0.1.0.tgz]}
`, goldenChart, goldenChart, goldenVersion, goldenChart, goldenVersion, other.server.URL))
	repo.setFile("/charts/"+goldenChart+"-"+goldenVersion+".tgz", f.archive)
	a := repo.adapter(t)

	_, _, err := a.PullManifest(goldenChart, goldenTag)
	require.NoError(t, err)
	header, requested := repo.auth("/charts/" + goldenChart + "-" + goldenVersion + ".tgz")
	require.True(t, requested)
	assert.NotEmpty(t, header)

	// the archive holds another chart, so it is rejected after the download
	_, _, err = a.PullManifest("beta", "0.1.0")
	require.Error(t, err)
	header, requested = other.auth("/elsewhere/beta-0.1.0.tgz")
	require.True(t, requested)
	assert.Empty(t, header)
}

func TestHealthCheck(t *testing.T) {
	f := loadFixture(t)
	status, err := goldenRepo(t, f).adapter(t).HealthCheck()
	require.NoError(t, err)
	assert.Equal(t, model.Healthy, status)

	status, err = newFakeRepo(t).adapter(t).HealthCheck()
	require.NoError(t, err)
	assert.Equal(t, model.Unhealthy, status)
}

func TestRegistryURLMayPointToIndex(t *testing.T) {
	a := newAdapter(&model.Registry{URL: "https://example.com/charts/index.yaml"})
	assert.Equal(t, "https://example.com/charts", a.repo.baseURL)
	a = newAdapter(&model.Registry{URL: "https://example.com/charts/"})
	assert.Equal(t, "https://example.com/charts", a.repo.baseURL)
}

func TestPushIsNotSupported(t *testing.T) {
	a := newAdapter(&model.Registry{URL: "https://example.com"})
	assert.ErrorIs(t, a.PrepareForPush(nil), errReadOnly)
	_, err := a.PushManifest("chart", "1.0.0", ocispec.MediaTypeImageManifest, nil)
	assert.ErrorIs(t, err, errReadOnly)
	assert.ErrorIs(t, a.PushBlob("chart", "sha256:x", 0, nil), errReadOnly)
	assert.ErrorIs(t, a.DeleteManifest("chart", "1.0.0"), errReadOnly)
	assert.ErrorIs(t, a.DeleteTag("chart", "1.0.0"), errReadOnly)
}

func TestResolveReferenceURL(t *testing.T) {
	for _, tc := range []struct{ base, ref, expected string }{
		{"https://example.com/charts", "a-1.0.0.tgz", "https://example.com/charts/a-1.0.0.tgz"},
		{"https://example.com/charts", "../other/a-1.0.0.tgz", "https://example.com/other/a-1.0.0.tgz"},
		{"https://example.com/charts", "/root/a-1.0.0.tgz", "https://example.com/root/a-1.0.0.tgz"},
		{"https://example.com/charts?token=x", "a-1.0.0.tgz", "https://example.com/charts/a-1.0.0.tgz?token=x"},
		{"https://example.com/charts", "https://cdn.example.com/a-1.0.0.tgz", "https://cdn.example.com/a-1.0.0.tgz"},
	} {
		actual, err := resolveReferenceURL(tc.base, tc.ref)
		require.NoError(t, err)
		assert.Equal(t, tc.expected, actual)
	}
}

func TestTTLCache(t *testing.T) {
	now := time.Unix(1000, 0)
	c := newTTLCache[int](time.Minute, 2)
	c.now = func() time.Time { return now }

	c.set("a", 1)
	now = now.Add(time.Second)
	c.set("b", 2)
	v, ok := c.get("a")
	require.True(t, ok)
	assert.Equal(t, 1, v)

	// full: the entry closest to expiration is evicted
	c.set("c", 3)
	_, ok = c.get("a")
	assert.False(t, ok)
	_, ok = c.get("b")
	assert.True(t, ok)

	now = now.Add(time.Minute)
	_, ok = c.get("c")
	assert.False(t, ok)
}
