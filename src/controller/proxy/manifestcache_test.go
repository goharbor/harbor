//  Copyright Project Harbor Authors
//
//  Licensed under the Apache License, Version 2.0 (the "License");
//  you may not use this file except in compliance with the License.
//  You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
//  Unless required by applicable law or agreed to in writing, software
//  distributed under the License is distributed on an "AS IS" BASIS,
//  WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
//  See the License for the specific language governing permissions and
//  limitations under the License.

package proxy

import (
	"context"
	"fmt"
	"testing"

	"github.com/docker/distribution"
	"github.com/docker/distribution/manifest/manifestlist"
	"github.com/docker/distribution/manifest/schema2"
	"github.com/opencontainers/go-digest"
	"github.com/stretchr/testify/suite"

	"github.com/goharbor/harbor/src/controller/artifact"
	"github.com/goharbor/harbor/src/lib"
	libCache "github.com/goharbor/harbor/src/lib/cache"
	cacheMemory "github.com/goharbor/harbor/src/lib/cache/memory"
	"github.com/goharbor/harbor/src/testing/mock"

	v1 "github.com/opencontainers/image-spec/specs-go/v1"
)

const ociManifest = `{ 
	"schemaVersion": 2,
	"mediaType": "application/vnd.oci.image.manifest.v1+json",
	"config": {
			"mediaType": "application/vnd.example.config.v1+json",
			"digest": "sha256:5891b5b522d5df086d0ff0b110fbd9d21bb4fc7163af34d08286a2e846f6be03",
			"size": 123
	},
	"layers": [
			{
				"mediaType": "application/vnd.example.data.v1.tar+gzip",
				"digest": "sha256:e258d248fda94c63753607f7c4494ee0fcbe92f1a76bfdac795c9d84101eb317",
				"size": 1234
			}
	],
	"annotations": {
			"com.example.key1": "value1"
	}
}`

type CacheTestSuite struct {
	suite.Suite
	mCache     *ManifestCache
	mListCache *ManifestListCache
	local      localInterfaceMock
	cache      libCache.Cache
}

func (suite *CacheTestSuite) SetupSuite() {
	maxManifestListWait = 1
	sleepIntervalSec = 0
}

func (suite *CacheTestSuite) SetupTest() {
	suite.local = localInterfaceMock{}
	var err error
	suite.cache, err = cacheMemory.New(libCache.Options{Codec: libCache.DefaultCodec()})
	suite.Require().NoError(err)
	suite.mListCache = &ManifestListCache{local: &suite.local, cache: suite.cache}
	suite.mCache = &ManifestCache{local: &suite.local}
}

func (suite *CacheTestSuite) TearDownSuite() {
	maxManifestListWait = 20
	sleepIntervalSec = 20
}

func dualArchManifestList() (*manifestlist.DeserializedManifestList, string, string) {
	amdDig := "sha256:1a9ec845ee94c202b2d5da74a24f0ed2058318bfa9879fa541efaecba272e86b"
	armDig := "sha256:92c7f9c92844bbbb5d0a101b22f7c2a7949e40f8ea90c8b3bc396879d95e899a"
	// FromDescriptors builds a canonical payload so Payload()/UnmarshalManifest work in tests.
	manList, err := manifestlist.FromDescriptors([]manifestlist.ManifestDescriptor{
		{
			Descriptor: distribution.Descriptor{
				Digest:    digest.Digest(amdDig),
				Size:      3253,
				MediaType: schema2.MediaTypeManifest,
			},
			Platform: manifestlist.PlatformSpec{
				Architecture: "amd64",
				OS:           "linux",
			},
		}, {
			Descriptor: distribution.Descriptor{
				Digest:    digest.Digest(armDig),
				Size:      3253,
				MediaType: schema2.MediaTypeManifest,
			},
			Platform: manifestlist.PlatformSpec{
				Architecture: "arm",
				OS:           "linux",
			},
		},
	})
	if err != nil {
		panic(err)
	}
	return manList, amdDig, armDig
}

func (suite *CacheTestSuite) TestUpdateManifestList() {
	ctx := context.Background()
	manList, amdDig, _ := dualArchManifestList()
	artInfo1 := lib.ArtifactInfo{
		Repository: "library/hello-world",
		Digest:     amdDig,
		Tag:        "",
	}
	ar := &artifact.Artifact{}
	suite.local.On("GetManifest", ctx, artInfo1).Return(ar, nil)
	suite.local.On("GetManifest", ctx, mock.Anything).Return(nil, nil)

	newMan, err := suite.mListCache.updateManifestList(ctx, "library/hello-world", manList)
	suite.Require().Nil(err)
	suite.Assert().Equal(len(newMan.References()), 1)
}

func (suite *CacheTestSuite) TestPushManifestListPartial() {
	defer suite.local.AssertExpectations(suite.T())
	ctx := context.Background()
	manList, amdDig, _ := dualArchManifestList()
	repo := "library/hello-world"
	_, payload, err := manList.Payload()
	suite.Require().NoError(err)
	originDigest := string(digest.FromBytes(payload))

	trimmed, err := manifestlist.FromDescriptors([]manifestlist.ManifestDescriptor{manList.Manifests[0]})
	suite.Require().NoError(err)
	_, trimmedPayload, err := trimmed.Payload()
	suite.Require().NoError(err)
	trimmedDig := string(digest.FromBytes(trimmedPayload))

	art := lib.ArtifactInfo{Repository: repo, Digest: originDigest, Tag: "latest"}
	suite.local.On("GetManifest", ctx, lib.ArtifactInfo{Repository: repo, Digest: amdDig}).Return(&artifact.Artifact{}, nil)
	suite.local.On("GetManifest", ctx, mock.Anything).Return(nil, nil)
	suite.local.On("PushManifest", repo, trimmedDig, mock.Anything).Once().Return(nil)
	suite.local.On("PushManifest", repo, "latest", mock.Anything).Once().Return(nil)
	suite.local.On("UpdatePullTime", ctx, mock.Anything).Return(nil)

	err = suite.mListCache.push(ctx, art, manList)
	suite.Require().Nil(err)

	var mapped string
	err = suite.cache.Fetch(ctx, TrimmedManifestlist+originDigest, &mapped)
	suite.Require().NoError(err)
	suite.Equal(trimmedDig, mapped)
}

func (suite *CacheTestSuite) TestPushManifestListComplete() {
	defer suite.local.AssertExpectations(suite.T())
	ctx := context.Background()
	manList, amdDig, armDig := dualArchManifestList()
	repo := "library/hello-world"
	_, payload, err := manList.Payload()
	suite.Require().NoError(err)
	originDigest := string(digest.FromBytes(payload))
	art := lib.ArtifactInfo{Repository: repo, Digest: originDigest, Tag: "latest"}

	suite.local.On("GetManifest", ctx, lib.ArtifactInfo{Repository: repo, Digest: amdDig}).Return(&artifact.Artifact{}, nil)
	suite.local.On("GetManifest", ctx, lib.ArtifactInfo{Repository: repo, Digest: armDig}).Return(&artifact.Artifact{}, nil)
	suite.local.On("PushManifest", repo, originDigest, manList).Once().Return(nil)
	suite.local.On("PushManifest", repo, "latest", manList).Once().Return(nil)
	suite.local.On("UpdatePullTime", ctx, mock.Anything).Return(nil)

	// Ensure a stale trimmed mapping is cleared once the original is stored.
	suite.Require().NoError(suite.cache.Save(ctx, TrimmedManifestlist+originDigest, "sha256:deadbeef"))

	err = suite.mListCache.push(ctx, art, manList)
	suite.Require().Nil(err)

	var mapped string
	err = suite.cache.Fetch(ctx, TrimmedManifestlist+originDigest, &mapped)
	suite.ErrorIs(err, libCache.ErrNotFound)
}

func (suite *CacheTestSuite) TestEnsureOriginalIfComplete_PushesWhenReady() {
	defer suite.local.AssertExpectations(suite.T())
	ctx := context.Background()
	manList, amdDig, armDig := dualArchManifestList()
	repo := "library/hello-world"
	_, payload, err := manList.Payload()
	suite.Require().NoError(err)
	originDigest := string(digest.FromBytes(payload))
	art := lib.ArtifactInfo{Repository: repo, Digest: originDigest, Tag: "latest"}

	suite.local.On("GetManifest", ctx, lib.ArtifactInfo{Repository: repo, Digest: amdDig}).Return(&artifact.Artifact{}, nil)
	suite.local.On("GetManifest", ctx, lib.ArtifactInfo{Repository: repo, Digest: armDig}).Return(&artifact.Artifact{}, nil)
	suite.local.On("PushManifest", repo, originDigest, manList).Once().Return(nil)
	suite.local.On("PushManifest", repo, "latest", manList).Once().Return(nil)
	suite.local.On("UpdatePullTime", ctx, mock.Anything).Return(nil)

	pushed, err := suite.mListCache.EnsureOriginalIfComplete(ctx, art, manList)
	suite.Require().NoError(err)
	suite.True(pushed)
}

func (suite *CacheTestSuite) TestEnsureOriginalIfComplete_SkipsWhenIncomplete() {
	defer suite.local.AssertExpectations(suite.T())
	ctx := context.Background()
	manList, amdDig, _ := dualArchManifestList()
	repo := "library/hello-world"
	_, payload, err := manList.Payload()
	suite.Require().NoError(err)
	originDigest := string(digest.FromBytes(payload))
	art := lib.ArtifactInfo{Repository: repo, Digest: originDigest, Tag: "latest"}

	suite.local.On("GetManifest", ctx, lib.ArtifactInfo{Repository: repo, Digest: amdDig}).Return(&artifact.Artifact{}, nil)
	suite.local.On("GetManifest", ctx, mock.Anything).Return(nil, nil)

	pushed, err := suite.mListCache.EnsureOriginalIfComplete(ctx, art, manList)
	suite.Require().NoError(err)
	suite.False(pushed)
}

func (suite *CacheTestSuite) TestPushManifestListSkipsTrimmedWhenOriginalExists() {
	defer suite.local.AssertExpectations(suite.T())
	ctx := context.Background()
	manList, amdDig, _ := dualArchManifestList()
	repo := "library/hello-world"
	_, payload, err := manList.Payload()
	suite.Require().NoError(err)
	originDigest := string(digest.FromBytes(payload))
	art := lib.ArtifactInfo{Repository: repo, Digest: originDigest, Tag: "latest"}

	// Only amd64 child is present, so updateManifestList returns a partial set,
	// but the original index artifact is already stored locally.
	suite.local.On("GetManifest", ctx, lib.ArtifactInfo{Repository: repo, Digest: amdDig}).Return(&artifact.Artifact{}, nil)
	suite.local.On("GetManifest", ctx, lib.ArtifactInfo{Repository: repo, Digest: originDigest}).Return(&artifact.Artifact{}, nil)
	suite.local.On("GetManifest", ctx, mock.Anything).Return(nil, nil)
	suite.local.On("PushManifest", repo, "latest", manList).Once().Return(nil)

	err = suite.mListCache.push(ctx, art, manList)
	suite.Require().Nil(err)
}

func (suite *CacheTestSuite) TestManifestCache_CacheContent() {
	defer suite.local.AssertExpectations(suite.T())

	manifest := ociManifest
	man, desc, err := distribution.UnmarshalManifest(v1.MediaTypeImageManifest, []byte(manifest))
	suite.Require().NoError(err)

	ctx := context.Background()
	repo := "library/hello-world"

	artInfo := lib.ArtifactInfo{
		Repository: repo,
		Digest:     string(desc.Digest),
		Tag:        "latest",
	}

	suite.local.On("CheckDependencies", ctx, artInfo.Repository, man).Once().Return([]distribution.Descriptor{})
	suite.local.On("PushManifest", artInfo.Repository, artInfo.Digest, man).Once().Return(nil)
	suite.local.On("PushManifest", artInfo.Repository, artInfo.Tag, man).Once().Return(nil)

	suite.mCache.CacheContent(ctx, repo, man, artInfo, nil, "")
}

func (suite *CacheTestSuite) TestManifestCache_push_succeeds() {
	defer suite.local.AssertExpectations(suite.T())

	manifest := ociManifest
	man, desc, err := distribution.UnmarshalManifest(v1.MediaTypeImageManifest, []byte(manifest))
	suite.Require().NoError(err)

	repo := "library/hello-world"

	artInfo := lib.ArtifactInfo{
		Repository: repo,
		Digest:     string(desc.Digest),
		Tag:        "latest",
	}

	suite.local.On("PushManifest", artInfo.Repository, artInfo.Digest, man).Once().Return(nil)
	suite.local.On("PushManifest", artInfo.Repository, artInfo.Tag, man).Once().Return(nil)

	err = suite.mCache.push(artInfo, man)
	suite.Assert().NoError(err)
}

func (suite *CacheTestSuite) TestManifestCache_push_fails() {
	defer suite.local.AssertExpectations(suite.T())

	manifest := ociManifest
	man, desc, err := distribution.UnmarshalManifest(v1.MediaTypeImageManifest, []byte(manifest))
	suite.Require().NoError(err)

	repo := "library/hello-world"

	artInfo := lib.ArtifactInfo{
		Repository: repo,
		Digest:     string(desc.Digest),
		Tag:        "latest",
	}

	digestErr := fmt.Errorf("error during manifest push referencing digest")
	tagErr := fmt.Errorf("error during manifest push referencing tag")
	suite.local.On("PushManifest", artInfo.Repository, artInfo.Digest, man).Once().Return(digestErr)
	suite.local.On("PushManifest", artInfo.Repository, artInfo.Tag, man).Once().Return(tagErr)

	err = suite.mCache.push(artInfo, man)
	suite.Assert().Error(err)
	wrappedErr, isWrappedErr := err.(interface{ Unwrap() []error })
	suite.Assert().True(isWrappedErr)
	errs := wrappedErr.Unwrap()
	suite.Assert().Len(errs, 2)
	suite.Assert().Contains(errs, digestErr)
	suite.Assert().Contains(errs, tagErr)
}

func TestCacheTestSuite(t *testing.T) {
	suite.Run(t, &CacheTestSuite{})
}
