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

package util

import (
	"errors"
	"net/http/httptest"
	"testing"

	distribution "github.com/docker/distribution"
	"github.com/docker/distribution/manifest/ocischema"
	"github.com/docker/distribution/manifest/schema2"
	v1 "github.com/opencontainers/image-spec/specs-go/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/goharbor/harbor/src/common/rbac"
	"github.com/goharbor/harbor/src/common/security"
	"github.com/goharbor/harbor/src/pkg/accessory"
	"github.com/goharbor/harbor/src/pkg/accessory/model"
	"github.com/goharbor/harbor/src/pkg/accessory/model/base"
	"github.com/goharbor/harbor/src/pkg/artifact"
	"github.com/goharbor/harbor/src/pkg/registry"
	securitytesting "github.com/goharbor/harbor/src/testing/common/security"
	accessorytesting "github.com/goharbor/harbor/src/testing/pkg/accessory"
	registrytesting "github.com/goharbor/harbor/src/testing/pkg/registry"
)

func TestSkipPolicyChecking(t *testing.T) {
	oldMgr := accessory.Mgr
	mgr := accessorytesting.NewManager(t)
	accessory.Mgr = mgr
	t.Cleanup(func() { accessory.Mgr = oldMgr })

	// These artifacts require normal policy checks without an accessory lookup.
	for _, art := range []*artifact.Artifact{
		{MediaType: schema2.MediaTypeImageConfig, ManifestMediaType: schema2.MediaTypeManifest},
		{Type: "IMAGE"},
		{MediaType: v1.MediaTypeImageConfig},
		{MediaType: schema2.MediaTypeImageConfig, ManifestMediaType: v1.MediaTypeImageManifest},
		{ManifestMediaType: v1.MediaTypeImageIndex},
		{MediaType: "application/vnd.wasm.config.v1+json"},
	} {
		skip, err := SkipPolicyChecking(httptest.NewRequest("GET", "/", nil), 1, art)
		require.NoError(t, err)
		assert.False(t, skip)
	}

	sig := &artifact.Artifact{ID: 1}
	cosign := &base.Default{Data: model.AccessoryData{Type: model.TypeCosignSignature}}
	mgr.On("List", mock.Anything, mock.Anything).Return([]model.Accessory{cosign}, nil).Once()
	skip, err := SkipPolicyChecking(httptest.NewRequest("GET", "/", nil), 1, sig)
	require.NoError(t, err)
	assert.True(t, skip)

	mgr.On("List", mock.Anything, mock.Anything).Return(nil, errors.New("lookup failed")).Once()
	skip, err = SkipPolicyChecking(httptest.NewRequest("GET", "/", nil), 1, sig)
	require.Error(t, err)
	assert.False(t, skip)

	secCtx := &securitytesting.Context{}
	secCtx.On("Name").Return("v2token")
	secCtx.On("Can", mock.Anything, rbac.ActionScannerPull, mock.Anything).Return(true)
	req := httptest.NewRequest("GET", "/", nil)
	req = req.WithContext(security.NewContext(req.Context(), secCtx))
	skip, err = SkipPolicyChecking(req, 1, &artifact.Artifact{Type: "IMAGE"})
	require.NoError(t, err)
	assert.True(t, skip)
}

func TestSkipPolicyCheckingLegacyCosign(t *testing.T) {
	oldMgr, oldClient := accessory.Mgr, registry.Cli
	mgr := accessorytesting.NewManager(t)
	client := &registrytesting.Client{}
	accessory.Mgr, registry.Cli = mgr, client
	t.Cleanup(func() {
		accessory.Mgr, registry.Cli = oldMgr, oldClient
		client.AssertExpectations(t)
	})

	art := &artifact.Artifact{
		ID: 1, Type: "IMAGE", MediaType: v1.MediaTypeImageConfig,
		ManifestMediaType: v1.MediaTypeImageManifest, RepositoryName: "project/image", Digest: "sha256:abc",
	}
	for _, tc := range []struct {
		name   string
		layers []distribution.Descriptor
		skip   bool
	}{
		{"signature", []distribution.Descriptor{{MediaType: model.MediaTypeCosignSignatureLayer}}, true},
		{"mixed layers", []distribution.Descriptor{{MediaType: model.MediaTypeCosignSignatureLayer}, {MediaType: v1.MediaTypeImageLayerGzip}}, false},
		{"empty manifest", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mgr.On("List", mock.Anything, mock.Anything).Return([]model.Accessory{&base.Default{
				Data: model.AccessoryData{Type: model.TypeCosignSignature},
			}}, nil).Once()
			client.On("PullManifest", art.RepositoryName, art.Digest, v1.MediaTypeImageManifest).
				Return(&ocischema.DeserializedManifest{Manifest: ocischema.Manifest{
					Config: distribution.Descriptor{MediaType: v1.MediaTypeImageConfig},
					Layers: tc.layers,
				}}, art.Digest, nil).Once()

			skip, err := SkipPolicyChecking(httptest.NewRequest("GET", "/", nil), 1, art)
			require.NoError(t, err)
			assert.Equal(t, tc.skip, skip)
		})
	}
}
