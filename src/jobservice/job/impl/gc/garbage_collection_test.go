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

package gc

import (
	"bytes"
	"context"
	"fmt"
	"testing"

	"github.com/docker/distribution/manifest/schema2"
	"github.com/opencontainers/go-digest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"

	commom_regctl "github.com/goharbor/harbor/src/common/registryctl"
	"github.com/goharbor/harbor/src/controller/artifact"
	"github.com/goharbor/harbor/src/controller/project"
	"github.com/goharbor/harbor/src/jobservice/job"
	"github.com/goharbor/harbor/src/jobservice/tests"
	"github.com/goharbor/harbor/src/lib/errors"
	"github.com/goharbor/harbor/src/lib/log"
	pkgart "github.com/goharbor/harbor/src/pkg/artifact"
	"github.com/goharbor/harbor/src/pkg/artifactrash/model"
	pkg_blob "github.com/goharbor/harbor/src/pkg/blob/models"
	proModels "github.com/goharbor/harbor/src/pkg/project/models"
	"github.com/goharbor/harbor/src/pkg/registry"
	"github.com/goharbor/harbor/src/pkg/registry/interceptor/readonly"
	htesting "github.com/goharbor/harbor/src/testing"
	artifacttesting "github.com/goharbor/harbor/src/testing/controller/artifact"
	projecttesting "github.com/goharbor/harbor/src/testing/controller/project"
	mockjobservice "github.com/goharbor/harbor/src/testing/jobservice"
	"github.com/goharbor/harbor/src/testing/mock"
	trashtesting "github.com/goharbor/harbor/src/testing/pkg/artifactrash"
	"github.com/goharbor/harbor/src/testing/pkg/blob"
	registrytesting "github.com/goharbor/harbor/src/testing/pkg/registry"
	"github.com/goharbor/harbor/src/testing/registryctl"
)

type gcTestSuite struct {
	htesting.Suite
	artifactCtl       *artifacttesting.Controller
	artrashMgr        *trashtesting.Manager
	registryCtlClient *registryctl.Client
	projectCtl        *projecttesting.Controller
	blobMgr           *blob.Manager

	originalProjectCtl project.Controller

	regCtlInit func()
}

func (suite *gcTestSuite) SetupTest() {
	suite.artifactCtl = &artifacttesting.Controller{}
	suite.artrashMgr = &trashtesting.Manager{}
	suite.registryCtlClient = &registryctl.Client{}
	suite.blobMgr = &blob.Manager{}
	suite.projectCtl = &projecttesting.Controller{}

	suite.originalProjectCtl = project.Ctl
	project.Ctl = suite.projectCtl

	regCtlInit = func() { commom_regctl.RegistryCtlClient = suite.registryCtlClient }
}

func (suite *gcTestSuite) TearDownTest() {
	project.Ctl = suite.originalProjectCtl
}

func (suite *gcTestSuite) TestMaxFails() {
	gc := &GarbageCollector{}
	suite.Equal(uint(1), gc.MaxFails())
}

func (suite *gcTestSuite) TestShouldRetry() {
	gc := &GarbageCollector{}
	suite.False(gc.ShouldRetry())
}

func (suite *gcTestSuite) TestValidate() {
	gc := &GarbageCollector{}
	suite.Nil(gc.Validate(nil))
}

func (suite *gcTestSuite) TestDeletedArt() {
	ctx := &mockjobservice.MockJobContext{}
	logger := &mockjobservice.MockJobLogger{}
	ctx.On("GetLogger").Return(logger)

	suite.artifactCtl.On("List").Return([]*artifact.Artifact{
		{
			Artifact: pkgart.Artifact{
				ID:           1,
				RepositoryID: 1,
			},
		},
	}, nil)
	suite.artifactCtl.On("Delete").Return(nil)
	mock.OnAnything(suite.artrashMgr, "Filter").Return([]model.ArtifactTrash{
		{
			ID:                1,
			Digest:            suite.DigestString(),
			ManifestMediaType: schema2.MediaTypeManifest,
		},
	}, nil)

	gc := &GarbageCollector{
		artCtl:     suite.artifactCtl,
		artrashMgr: suite.artrashMgr,
	}

	arts, err := gc.deletedArt(ctx)
	suite.Nil(err)
	suite.Equal(1, len(arts))
}

func (suite *gcTestSuite) TestRemoveUntaggedBlobs() {
	ctx := &mockjobservice.MockJobContext{}
	logger := &mockjobservice.MockJobLogger{}
	ctx.On("GetLogger").Return(logger)
	ctx.On("OPCommand").Return(job.NilCommand, false)

	mock.OnAnything(suite.projectCtl, "List").Return([]*proModels.Project{
		{
			ProjectID: 1234,
			Name:      "test GC",
		},
	}, nil)

	mock.OnAnything(suite.blobMgr, "List").Return([]*pkg_blob.Blob{
		{
			ID:     1234,
			Digest: "sha256:1234",
			Size:   1234,
		},
	}, nil)

	mock.OnAnything(suite.blobMgr, "CleanupAssociationsForProject").Return(nil)

	gc := &GarbageCollector{
		blobMgr: suite.blobMgr,
	}

	suite.NotPanics(func() {
		gc.markOrSweepUntaggedBlobs(ctx)
	})
}

func (suite *gcTestSuite) TestInit() {
	ctx := &mockjobservice.MockJobContext{}
	logger := &mockjobservice.MockJobLogger{}
	mock.OnAnything(ctx, "Get").Return("core url", true)
	ctx.On("GetLogger").Return(logger)

	gc := &GarbageCollector{
		registryCtlClient: suite.registryCtlClient,
	}
	params := map[string]any{
		"delete_untagged": true,
		"delete_tag":      true,
		"redis_url_reg":   "redis url",
		"time_window":     1,
		"workers":         float64(3),
	}

	mock.OnAnything(gc.registryCtlClient, "Health").Return(nil)
	suite.Nil(gc.init(ctx, params))
	suite.True(gc.deleteUntagged)
	suite.True(gc.deleteTag)
	suite.Equal(3, gc.workers)

	params = map[string]any{
		"delete_untagged": "unsupported",
		"delete_tag":      "unsupported",
		"redis_url_reg":   "redis url",
	}
	suite.Nil(gc.init(ctx, params))
	suite.True(gc.deleteUntagged)
	suite.True(gc.deleteTag)

	params = map[string]any{
		"delete_untagged": false,
		"delete_tag":      false,
		"redis_url_reg":   "redis url",
	}
	suite.Nil(gc.init(ctx, params))
	suite.False(gc.deleteUntagged)
	suite.False(gc.deleteTag)

	params = map[string]any{
		"redis_url_reg": "redis url",
	}
	suite.Nil(gc.init(ctx, params))
	suite.True(gc.deleteUntagged)
	suite.True(gc.deleteTag)
}

func (suite *gcTestSuite) TestStop() {
	ctx := &mockjobservice.MockJobContext{}
	logger := &mockjobservice.MockJobLogger{}
	mock.OnAnything(ctx, "Get").Return("core url", true)
	ctx.On("GetLogger").Return(logger)
	ctx.On("OPCommand").Return(job.StopCommand, true)

	mock.OnAnything(suite.artifactCtl, "List").Return([]*artifact.Artifact{
		{
			Artifact: pkgart.Artifact{
				ID:           1,
				RepositoryID: 1,
			},
		},
	}, nil)

	gc := &GarbageCollector{
		registryCtlClient: suite.registryCtlClient,
		artCtl:            suite.artifactCtl,
		deleteUntagged:    true,
		deleteTag:         true,
	}

	suite.Equal(errGcStop, gc.mark(ctx))
}

func (suite *gcTestSuite) TestRun() {
	ctx := &mockjobservice.MockJobContext{}
	logger := &mockjobservice.MockJobLogger{}
	ctx.On("GetLogger").Return(logger)
	ctx.On("OPCommand").Return(job.NilCommand, true)
	mock.OnAnything(ctx, "Get").Return("core url", true)
	mock.OnAnything(ctx, "Checkin").Return(nil)

	suite.artifactCtl.On("List").Return([]*artifact.Artifact{
		{
			Artifact: pkgart.Artifact{
				ID:           1,
				RepositoryID: 1,
			},
		},
	}, nil)
	suite.artifactCtl.On("Delete").Return(nil)
	mock.OnAnything(suite.artrashMgr, "Filter").Return([]model.ArtifactTrash{}, nil)

	mock.OnAnything(suite.projectCtl, "List").Return([]*proModels.Project{
		{
			ProjectID: 12345,
			Name:      "test GC",
		},
	}, nil)

	mock.OnAnything(suite.blobMgr, "List").Return([]*pkg_blob.Blob{
		{
			ID:     12345,
			Digest: "sha256:12345",
			Size:   12345,
		},
	}, nil)

	mock.OnAnything(suite.blobMgr, "CleanupAssociationsForProject").Return(nil)

	mock.OnAnything(suite.blobMgr, "UselessBlobs").Return([]*pkg_blob.Blob{
		{
			ID:          1,
			Digest:      suite.DigestString(),
			ContentType: schema2.MediaTypeManifest,
		},
		{
			ID:          2,
			Digest:      suite.DigestString(),
			ContentType: schema2.MediaTypeLayer,
		},
		{
			ID:          3,
			Digest:      suite.DigestString(),
			ContentType: schema2.MediaTypeManifest,
		},
	}, nil)

	mock.OnAnything(suite.blobMgr, "UpdateBlobStatus").Return(int64(1), nil)

	mock.OnAnything(suite.blobMgr, "Delete").Return(nil)

	mock.OnAnything(suite.registryCtlClient, "Health").Return(nil)

	gc := &GarbageCollector{
		artCtl:            suite.artifactCtl,
		artrashMgr:        suite.artrashMgr,
		blobMgr:           suite.blobMgr,
		registryCtlClient: suite.registryCtlClient,
	}
	params := map[string]any{
		"delete_untagged": false,
		"redis_url_reg":   tests.GetRedisURL(),
		"time_window":     1,
		"workers":         3,
	}

	mock.OnAnything(gc.registryCtlClient, "DeleteBlob").Return(nil)
	suite.Nil(gc.Run(ctx, params))
}

func (suite *gcTestSuite) TestMark() {
	ctx := &mockjobservice.MockJobContext{}
	logger := &mockjobservice.MockJobLogger{}
	ctx.On("GetLogger").Return(logger)
	ctx.On("OPCommand").Return(job.NilCommand, false)

	suite.artifactCtl.On("List").Return([]*artifact.Artifact{
		{
			Artifact: pkgart.Artifact{
				ID:           1,
				RepositoryID: 1,
			},
		},
	}, nil)
	suite.artifactCtl.On("Delete").Return(nil)
	mock.OnAnything(suite.artrashMgr, "Filter").Return([]model.ArtifactTrash{
		{
			ID:                1,
			Digest:            suite.DigestString(),
			ManifestMediaType: schema2.MediaTypeManifest,
		},
	}, nil)

	mock.OnAnything(suite.projectCtl, "List").Return([]*proModels.Project{
		{
			ProjectID: 1234,
			Name:      "test GC",
		},
	}, nil)

	mock.OnAnything(suite.blobMgr, "List").Return([]*pkg_blob.Blob{
		{
			ID:     1234,
			Digest: suite.DigestString(),
			Size:   1234,
		},
	}, nil)

	mock.OnAnything(suite.blobMgr, "CleanupAssociationsForProject").Return(nil)

	mock.OnAnything(suite.blobMgr, "UselessBlobs").Return([]*pkg_blob.Blob{
		{
			ID:          1,
			Digest:      suite.DigestString(),
			ContentType: schema2.MediaTypeManifest,
		},
		{
			ID:          2,
			Digest:      suite.DigestString(),
			ContentType: schema2.MediaTypeLayer,
		},
		{
			ID:          3,
			Digest:      suite.DigestString(),
			ContentType: schema2.MediaTypeManifest,
		},
	}, nil)

	mock.OnAnything(suite.blobMgr, "UpdateBlobStatus").Return(int64(1), nil)

	gc := &GarbageCollector{
		artCtl:     suite.artifactCtl,
		artrashMgr: suite.artrashMgr,
		blobMgr:    suite.blobMgr,
	}

	suite.Nil(gc.mark(ctx))
}

func (suite *gcTestSuite) TestSweep() {
	ctx := &mockjobservice.MockJobContext{}
	logger := &mockjobservice.MockJobLogger{}
	ctx.On("GetLogger").Return(logger)
	ctx.On("OPCommand").Return(job.NilCommand, false)
	mock.OnAnything(ctx, "Checkin").Return(nil)

	mock.OnAnything(suite.blobMgr, "UpdateBlobStatus").Return(int64(1), nil)
	mock.OnAnything(suite.blobMgr, "Delete").Return(nil)

	gc := &GarbageCollector{
		artCtl:            suite.artifactCtl,
		artrashMgr:        suite.artrashMgr,
		blobMgr:           suite.blobMgr,
		registryCtlClient: suite.registryCtlClient,
		deleteSet: []*pkg_blob.Blob{
			{
				ID:          1,
				Digest:      suite.DigestString(),
				ContentType: schema2.MediaTypeLayer,
			},
		},
		workers: 3,
	}

	mock.OnAnything(gc.registryCtlClient, "DeleteBlob").Return(nil)
	suite.Nil(gc.sweep(ctx))
}

func TestSweepStopsOnWrappedReadOnlyError(t *testing.T) {
	for _, operation := range []string{"blob", "manifest", "tag"} {
		t.Run(operation, func(t *testing.T) {
			ctx := &mockjobservice.MockJobContext{}
			ctx.On("GetLogger").Return(&mockjobservice.MockJobLogger{})
			ctx.On("OPCommand").Return(job.NilCommand, false)
			blobs := &blob.Manager{}
			mock.OnAnything(blobs, "UpdateBlobStatus").Return(int64(1), nil).Twice()
			client := &registryctl.Client{}
			candidate := &pkg_blob.Blob{ID: 1, Digest: digest.FromString("candidate").String(), ContentType: schema2.MediaTypeLayer}
			gc := &GarbageCollector{
				blobMgr:           blobs,
				registryCtlClient: client,
				deleteSet:         []*pkg_blob.Blob{candidate},
				workers:           1,
			}
			const repo = "project/repository"
			wrapped := fmt.Errorf("registry response: %w", readonly.Err)
			if operation != "blob" {
				candidate.ContentType = schema2.MediaTypeManifest
				gc.trashedArts = map[string][]model.ArtifactTrash{
					candidate.Digest: {{RepositoryName: repo, Digest: candidate.Digest}},
				}
			}
			switch operation {
			case "blob":
				client.On("DeleteBlob", candidate.Digest).Return(wrapped).Once()
			case "manifest":
				client.On("DeleteManifest", repo, candidate.Digest).Return(wrapped).Once()
			case "tag":
				gc.deleteTag = true
				oldClient := registry.Cli
				defer func() { registry.Cli = oldClient }()
				api := &registrytesting.Client{}
				registry.Cli = api
				api.On("ManifestExist", repo, candidate.Digest).Return(true, nil, nil).Once()
				api.On("DeleteManifest", repo, candidate.Digest).Return(wrapped).Once()
				defer api.AssertExpectations(t)
			}
			assert.ErrorIs(t, gc.sweep(ctx), readonly.Err)
			assert.Equal(t, pkg_blob.StatusDeleteFailed, candidate.Status)
			blobs.AssertExpectations(t)
			client.AssertExpectations(t)
		})
	}
}

func (suite *gcTestSuite) TestSweepBlobNotFound() {
	ctx := &mockjobservice.MockJobContext{}
	logger := &mockjobservice.MockJobLogger{}
	ctx.On("GetLogger").Return(logger)
	ctx.On("OPCommand").Return(job.NilCommand, false)
	ctx.On("Checkin", `{"freed_space":0,"purged_blobs":1,"purged_manifests":0}`).Return(nil)

	mock.OnAnything(suite.blobMgr, "UpdateBlobStatus").Return(int64(1), nil)
	mock.OnAnything(suite.blobMgr, "Delete").Return(nil)

	gc := &GarbageCollector{
		artCtl:            suite.artifactCtl,
		artrashMgr:        suite.artrashMgr,
		blobMgr:           suite.blobMgr,
		registryCtlClient: suite.registryCtlClient,
		deleteSet: []*pkg_blob.Blob{
			{
				ID:          1,
				Digest:      suite.DigestString(),
				ContentType: schema2.MediaTypeLayer,
				Size:        1234,
			},
		},
		workers: 3,
	}

	// the blob is missing from the storage: the GC must still succeed, but must not count its size as freed
	mock.OnAnything(gc.registryCtlClient, "DeleteBlob").Return(errors.NotFoundError(nil))
	suite.Nil(gc.sweep(ctx))
	ctx.AssertCalled(suite.T(), "Checkin", `{"freed_space":0,"purged_blobs":1,"purged_manifests":0}`)
}

func (suite *gcTestSuite) TestSaveRes() {
	ctx := &mockjobservice.MockJobContext{}
	logger := &mockjobservice.MockJobLogger{}
	ctx.On("GetLogger").Return(logger)
	mock.OnAnything(ctx, "Checkin").Return(nil)
	suite.Nil(saveGCRes(ctx, 123456, 100, 100))
}

func (suite *gcTestSuite) TestFormatSize() {
	tests := []struct {
		name     string
		size     int64
		expected string
	}{
		{name: "zero bytes", size: 0, expected: "0 B"},
		{name: "500 bytes", size: 500, expected: "500 B"},
		{name: "1 KiB", size: 1024, expected: "1.00 KiB"},
		{name: "1.5 KiB", size: 1536, expected: "1.50 KiB"},
		{name: "1 MiB", size: 1048576, expected: "1.00 MiB"},
		{name: "2.5 MiB", size: 2621440, expected: "2.50 MiB"},
		{name: "1 GiB", size: 1073741824, expected: "1.00 GiB"},
		{name: "3.5 GiB", size: 3758096384, expected: "3.50 GiB"},
		{name: "1 TiB", size: 1099511627776, expected: "1.00 TiB"},
		{name: "2 TiB", size: 2199023255552, expected: "2.00 TiB"},
		// truncation: 1615981465 / 1024^3 = 1.5049... → should be "1.50 GiB", not "1.51 GiB"
		{name: "truncation GiB", size: 1615981465, expected: "1.50 GiB"},
		// truncation: 1579520 / 1024^2 = 1.50625 → should be "1.50 MiB", not "1.51 MiB"
		{name: "truncation MiB", size: 1579520, expected: "1.50 MiB"},
	}

	for _, tc := range tests {
		suite.Equal(tc.expected, formatSize(tc.size), tc.name)
	}
}

func TestCleanCacheDoesNotLeakRedisPassword(t *testing.T) {
	var logBuf bytes.Buffer
	const password = "super-secret-redis-password"
	redisURL := "redis://user:" + password + "@localhost:6379/0\x7f"

	gc := &GarbageCollector{
		logger:   log.New(&logBuf, log.NewTextFormatter(), log.DebugLevel),
		redisURL: redisURL,
	}

	err := gc.cleanCache(context.TODO())
	assert.Error(t, err)
	assert.ErrorContains(t, err, "failed to parse the redis url")
	assert.NotContains(t, err.Error(), password)
	assert.NotContains(t, err.Error(), redisURL)
	assert.NotContains(t, logBuf.String(), password)
	assert.NotContains(t, logBuf.String(), redisURL)
}

func TestGCTestSuite(t *testing.T) {
	t.Setenv("UTTEST", "true")
	suite.Run(t, &gcTestSuite{})
}
