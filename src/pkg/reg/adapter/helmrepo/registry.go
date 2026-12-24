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
	"bytes"
	"fmt"
	"io"
	"sort"

	"github.com/docker/distribution"
	_ "github.com/docker/distribution/manifest/ocischema" // register the OCI manifest unmarshal function
	"github.com/opencontainers/go-digest"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"github.com/goharbor/harbor/src/lib/errors"
	"github.com/goharbor/harbor/src/lib/log"
	"github.com/goharbor/harbor/src/pkg/reg/filter"
	"github.com/goharbor/harbor/src/pkg/reg/model"
)

// FetchArtifacts lists the charts of the index as repositories and their versions as tags
func (a *adapter) FetchArtifacts(filters []*model.Filter) ([]*model.Resource, error) {
	idx, err := a.repo.fetchIndex()
	if err != nil {
		return nil, err
	}
	repositories := make([]*model.Repository, 0, len(idx.Entries))
	for name := range idx.Entries {
		repositories = append(repositories, &model.Repository{Name: name})
	}
	sort.Slice(repositories, func(i, j int) bool { return repositories[i].Name < repositories[j].Name })
	repositories, err = filter.DoFilterRepositories(repositories, filters)
	if err != nil {
		return nil, err
	}

	var resources []*model.Resource
	for _, repository := range repositories {
		var artifacts []*model.Artifact
		for _, v := range idx.Entries[repository.Name] {
			artifacts = append(artifacts, &model.Artifact{
				Type: artifactTypeChart,
				Tags: []string{versionToTag(v.Version)},
			})
		}
		artifacts, err = filter.DoFilterArtifacts(artifacts, filters)
		if err != nil {
			return nil, err
		}
		if len(artifacts) == 0 {
			continue
		}
		resources = append(resources, &model.Resource{
			Type:     model.ResourceTypeArtifact,
			Registry: a.registry,
			Metadata: &model.ResourceMetadata{
				Repository: repository,
				Artifacts:  artifacts,
			},
		})
	}
	return resources, nil
}

// ListTags returns the versions of the chart converted to OCI tags
func (a *adapter) ListTags(repository string) ([]string, error) {
	versions, err := a.versions(repository)
	if err != nil {
		return nil, err
	}
	tags := make([]string, 0, len(versions))
	for _, v := range versions {
		tags = append(tags, versionToTag(v.Version))
	}
	return tags, nil
}

// ManifestExist checks whether the chart version referenced by the tag or manifest digest exists
func (a *adapter) ManifestExist(repository, reference string) (bool, *distribution.Descriptor, error) {
	art, err := a.resolve(repository, reference)
	if err != nil {
		if errors.IsNotFoundErr(err) {
			return false, nil, nil
		}
		return false, nil, err
	}
	return true, manifestDescriptor(art), nil
}

// PullManifest returns the generated manifest of the chart version
func (a *adapter) PullManifest(repository, reference string, _ ...string) (distribution.Manifest, string, error) {
	art, err := a.resolve(repository, reference)
	if err != nil {
		return nil, "", err
	}
	manifest, _, err := distribution.UnmarshalManifest(ocispec.MediaTypeImageManifest, art.manifest)
	if err != nil {
		return nil, "", err
	}
	return manifest, art.manifestDigest.String(), nil
}

// BlobExist checks whether the blob is the config or the archive of a version of the chart
func (a *adapter) BlobExist(repository, dgst string) (bool, error) {
	_, _, err := a.findBlob(repository, dgst)
	if err != nil {
		if errors.IsNotFoundErr(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// PullBlob returns the config or the archive of a version of the chart
func (a *adapter) PullBlob(repository, dgst string) (int64, io.ReadCloser, error) {
	art, isConfig, err := a.findBlob(repository, dgst)
	if err != nil {
		return 0, nil, err
	}
	if isConfig {
		return int64(len(art.config)), io.NopCloser(bytes.NewReader(art.config)), nil
	}
	archive, err := a.repo.download(art.archiveURL, maxArchiveSize)
	if err != nil {
		return 0, nil, err
	}
	if actual := digest.FromBytes(archive); actual != art.archiveDigest {
		return 0, nil, fmt.Errorf("the digest of the downloaded archive %s doesn't match %s, the chart was changed in the repository", actual, art.archiveDigest)
	}
	return int64(len(archive)), io.NopCloser(bytes.NewReader(archive)), nil
}

func (a *adapter) versions(repository string) ([]*chartVersion, error) {
	idx, err := a.repo.fetchIndex()
	if err != nil {
		return nil, err
	}
	versions, ok := idx.Entries[repository]
	if !ok {
		return nil, errors.NotFoundError(fmt.Errorf("chart %s not found in %s", repository, redact(a.repo.baseURL)))
	}
	return versions, nil
}

// resolve returns the artifact of the chart version referenced by the tag, the version or the manifest digest
func (a *adapter) resolve(repository, reference string) (*chartArtifact, error) {
	versions, err := a.versions(repository)
	if err != nil {
		return nil, err
	}
	dgst, err := digest.Parse(reference)
	if err != nil {
		idx, err := a.repo.fetchIndex()
		if err != nil {
			return nil, err
		}
		v := idx.lookup(repository, reference)
		if v == nil {
			return nil, errors.NotFoundError(fmt.Errorf("version %s of chart %s not found", reference, repository))
		}
		return a.repo.artifact(repository, v)
	}
	art := a.findArtifact(repository, versions, func(art *chartArtifact) bool {
		return art.manifestDigest == dgst
	})
	if art == nil {
		return nil, errors.NotFoundError(fmt.Errorf("manifest %s of chart %s not found", dgst, repository))
	}
	return art, nil
}

// findBlob returns the artifact holding the blob and whether the blob is its config
func (a *adapter) findBlob(repository, dgst string) (*chartArtifact, bool, error) {
	d, err := digest.Parse(dgst)
	if err != nil {
		return nil, false, errors.BadRequestError(fmt.Errorf("invalid digest %s: %w", dgst, err))
	}
	versions, err := a.versions(repository)
	if err != nil {
		return nil, false, err
	}
	// the index usually carries the digest of the archive, resolve it without downloading other versions
	for _, v := range versions {
		if v.archiveDigest() == d.Encoded() {
			art, err := a.repo.artifact(repository, v)
			if err != nil {
				return nil, false, err
			}
			return art, false, nil
		}
	}
	art := a.findArtifact(repository, versions, func(art *chartArtifact) bool {
		return art.configDigest == d || art.archiveDigest == d
	})
	if art == nil {
		return nil, false, errors.NotFoundError(fmt.Errorf("blob %s of chart %s not found", d, repository))
	}
	return art, art.configDigest == d, nil
}

// findArtifact returns the first artifact of the chart matching the predicate. The already
// generated artifacts are checked first, the remaining versions are downloaded one by one.
// Versions which can't be downloaded or loaded are skipped, so that one broken version
// doesn't hide the others.
func (a *adapter) findArtifact(repository string, versions []*chartVersion, match func(*chartArtifact) bool) *chartArtifact {
	var pending []*chartVersion
	for _, v := range versions {
		art, ok := a.repo.cachedArtifact(repository, v)
		if !ok {
			pending = append(pending, v)
			continue
		}
		if match(art) {
			return art
		}
	}
	for _, v := range pending {
		art, err := a.repo.artifact(repository, v)
		if err != nil {
			log.Warningf("skip version %s of chart %s: %v", v.Version, repository, err)
			continue
		}
		if match(art) {
			return art
		}
	}
	return nil
}
