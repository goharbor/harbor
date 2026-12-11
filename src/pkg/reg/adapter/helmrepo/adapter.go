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

// Package helmrepo implements a read-only replication adapter for classic
// Helm chart repositories (an index.yaml plus chart archives served over HTTP).
//
// Every chart version is exposed as an OCI artifact laid out exactly like
// `helm push` lays it out: the Chart.yaml metadata as the config blob, the
// chart archive as the only layer and the Helm OCI annotations on the manifest.
// The creation time annotation is taken from the "created" field of the index
// entry, so the generated manifest, and therefore its digest, is stable.
//
// The adapter can be used as the source of pull-based replication policies and
// as the upstream of proxy cache projects. Pushing is not supported.
package helmrepo

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/docker/distribution"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	commonhttp "github.com/goharbor/harbor/src/common/http"
	"github.com/goharbor/harbor/src/lib/config"
	"github.com/goharbor/harbor/src/lib/log"
	adp "github.com/goharbor/harbor/src/pkg/reg/adapter"
	"github.com/goharbor/harbor/src/pkg/reg/model"
)

var errReadOnly = errors.New("the helm chart repository is read-only, pushing and deleting are not supported")

func init() {
	if err := adp.RegisterFactory(model.RegistryTypeHelmRepo, new(factory)); err != nil {
		log.Errorf("failed to register factory for %s: %v", model.RegistryTypeHelmRepo, err)
		return
	}
	log.Infof("the factory for adapter %s registered", model.RegistryTypeHelmRepo)
}

type factory struct{}

// Create ...
func (f *factory) Create(r *model.Registry) (adp.Adapter, error) {
	return newAdapter(r), nil
}

// AdapterPattern ...
func (f *factory) AdapterPattern() *model.AdapterPattern {
	return nil
}

var (
	_ adp.Adapter          = (*adapter)(nil)
	_ adp.ArtifactRegistry = (*adapter)(nil)
)

type adapter struct {
	registry *model.Registry
	repo     *chartRepo
}

func newAdapter(registry *model.Registry) *adapter {
	transport := commonhttp.GetHTTPTransport(
		commonhttp.WithInsecure(registry.Insecure),
		commonhttp.WithCACert(registry.CACertificate),
	)
	var username, password string
	if registry.Credential != nil {
		username = registry.Credential.AccessKey
		password = registry.Credential.AccessSecret
	}
	return &adapter{
		registry: registry,
		repo: &chartRepo{
			baseURL:  strings.TrimSuffix(strings.TrimSuffix(registry.URL, "/"+indexFileName), "/"),
			username: username,
			password: password,
			client: &http.Client{
				Transport: transport,
				Timeout:   config.RegistryHTTPClientTimeout(),
			},
		},
	}
}

// Info ...
func (a *adapter) Info() (*model.RegistryInfo, error) {
	return &model.RegistryInfo{
		Type:                   model.RegistryTypeHelmRepo,
		SupportedResourceTypes: []string{model.ResourceTypeArtifact},
		SupportedResourceFilters: []*model.FilterStyle{
			{
				Type:  model.FilterTypeName,
				Style: model.FilterStyleTypeText,
			},
			{
				Type:  model.FilterTypeTag,
				Style: model.FilterStyleTypeText,
			},
		},
		SupportedTriggers: []string{
			model.TriggerTypeManual,
			model.TriggerTypeScheduled,
		},
	}, nil
}

// HealthCheck reports the repository healthy when its index.yaml can be fetched and parsed
func (a *adapter) HealthCheck() (string, error) {
	if _, err := a.repo.fetchIndex(); err != nil {
		log.Errorf("failed to fetch the index of helm chart repository %s: %v", a.registry.URL, err)
		return model.Unhealthy, nil
	}
	return model.Healthy, nil
}

// PrepareForPush isn't supported, the repository can only be used as a source
func (a *adapter) PrepareForPush([]*model.Resource) error {
	return errReadOnly
}

// PushManifest isn't supported
func (a *adapter) PushManifest(_, _, _ string, _ []byte) (string, error) {
	return "", errReadOnly
}

// DeleteManifest isn't supported
func (a *adapter) DeleteManifest(_, _ string) error {
	return errReadOnly
}

// PushBlob isn't supported
func (a *adapter) PushBlob(_, _ string, _ int64, _ io.Reader) error {
	return errReadOnly
}

// PushBlobChunk isn't supported
func (a *adapter) PushBlobChunk(_, _ string, _ int64, _ io.Reader, _, _ int64, _ string) (string, int64, error) {
	return "", -1, errReadOnly
}

// MountBlob isn't supported
func (a *adapter) MountBlob(_, _, _ string) error {
	return errReadOnly
}

// CanBeMount always returns false as blobs can't be mounted into the repository
func (a *adapter) CanBeMount(_ string) (bool, string, error) {
	return false, "", nil
}

// DeleteTag isn't supported
func (a *adapter) DeleteTag(_, _ string) error {
	return errReadOnly
}

// PullBlobChunk isn't supported, SupportedCopyByChunk is false in Info
func (a *adapter) PullBlobChunk(_, _ string, _, _, _ int64) (int64, io.ReadCloser, error) {
	return 0, nil, fmt.Errorf("pulling blob chunks from a helm chart repository isn't supported")
}

// ListReferrers returns an empty index, a helm chart repository has no referrers
func (a *adapter) ListReferrers(_, _, _ string) (*ocispec.Index, map[string][]string, error) {
	return &ocispec.Index{
		Versioned: ocispecVersioned,
		MediaType: ocispec.MediaTypeImageIndex,
		Manifests: []ocispec.Descriptor{},
	}, nil, nil
}

// manifestDescriptor returns the distribution descriptor of the chart manifest
func manifestDescriptor(c *chartArtifact) *distribution.Descriptor {
	return &distribution.Descriptor{
		MediaType: ocispec.MediaTypeImageManifest,
		Size:      int64(len(c.manifest)),
		Digest:    c.manifestDigest,
	}
}
