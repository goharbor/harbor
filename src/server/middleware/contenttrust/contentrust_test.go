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

package contenttrust

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	v1 "github.com/opencontainers/image-spec/specs-go/v1"
	"github.com/stretchr/testify/suite"

	"github.com/goharbor/harbor/src/common/rbac"
	"github.com/goharbor/harbor/src/common/security"
	"github.com/goharbor/harbor/src/controller/artifact"
	"github.com/goharbor/harbor/src/controller/artifact/processor/image"
	"github.com/goharbor/harbor/src/controller/project"
	"github.com/goharbor/harbor/src/lib"
	"github.com/goharbor/harbor/src/pkg/accessory"
	accessorymodel "github.com/goharbor/harbor/src/pkg/accessory/model"
	basemodel "github.com/goharbor/harbor/src/pkg/accessory/model/base"
	proModels "github.com/goharbor/harbor/src/pkg/project/models"
	securitytesting "github.com/goharbor/harbor/src/testing/common/security"
	artifacttesting "github.com/goharbor/harbor/src/testing/controller/artifact"
	projecttesting "github.com/goharbor/harbor/src/testing/controller/project"
	"github.com/goharbor/harbor/src/testing/mock"
	accessorytesting "github.com/goharbor/harbor/src/testing/pkg/accessory"
)

type ContentTrustMiddlewareTestSuite struct {
	suite.Suite

	originalArtifactController artifact.Controller
	artifactController         *artifacttesting.Controller

	originalProjectController project.Controller
	projectController         *projecttesting.Controller

	originalAccessMgr accessory.Manager
	accessMgr         *accessorytesting.Manager

	artifact *artifact.Artifact
	project  *proModels.Project

	next http.Handler
}

func (suite *ContentTrustMiddlewareTestSuite) SetupTest() {
	suite.originalArtifactController = artifact.Ctl
	suite.artifactController = &artifacttesting.Controller{}
	artifact.Ctl = suite.artifactController

	suite.originalProjectController = project.Ctl
	suite.projectController = &projecttesting.Controller{}
	project.Ctl = suite.projectController

	suite.originalAccessMgr = accessory.Mgr
	suite.accessMgr = &accessorytesting.Manager{}
	accessory.Mgr = suite.accessMgr

	suite.artifact = &artifact.Artifact{}
	suite.artifact.Type = image.ArtifactTypeImage
	suite.artifact.ProjectID = 1
	suite.artifact.RepositoryName = "library/photon"
	suite.artifact.Digest = "digest"

	suite.project = &proModels.Project{
		ProjectID: suite.artifact.ProjectID,
		Name:      "library",
		Metadata: map[string]string{
			proModels.ProMetaEnableContentTrustCosign: "true",
		},
	}

	suite.next = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

}

func (suite *ContentTrustMiddlewareTestSuite) TearDownTest() {
	artifact.Ctl = suite.originalArtifactController
	project.Ctl = suite.originalProjectController
	accessory.Mgr = suite.originalAccessMgr
}

func (suite *ContentTrustMiddlewareTestSuite) makeRequest(setHeader ...bool) *http.Request {
	req := httptest.NewRequest("GET", "/v1/library/photon/manifests/2.0", nil)
	info := lib.ArtifactInfo{
		Repository: "library/photon",
		Reference:  "2.0",
		Tag:        "2.0",
		Digest:     "",
	}
	if len(setHeader) > 0 {
		if setHeader[0] {
			req.Header.Add("User-Agent", "cosign test")
		}
	}
	return req.WithContext(lib.WithArtifactInfo(req.Context(), info))
}

func (suite *ContentTrustMiddlewareTestSuite) TestGetArtifactFailed() {
	mock.OnAnything(suite.projectController, "GetByName").Return(suite.project, nil)
	mock.OnAnything(suite.artifactController, "GetByReference").Return(nil, fmt.Errorf("error"))

	req := suite.makeRequest()
	rr := httptest.NewRecorder()

	ContentTrust()(suite.next).ServeHTTP(rr, req)
	suite.Equal(rr.Code, http.StatusInternalServerError)
}

func (suite *ContentTrustMiddlewareTestSuite) TestGetProjectFailed() {
	mock.OnAnything(suite.artifactController, "GetByReference").Return(suite.artifact, nil)
	mock.OnAnything(suite.projectController, "GetByName").Return(nil, fmt.Errorf("err"))

	req := suite.makeRequest()
	rr := httptest.NewRecorder()

	ContentTrust()(suite.next).ServeHTTP(rr, req)
	suite.Equal(rr.Code, http.StatusInternalServerError)
}

func (suite *ContentTrustMiddlewareTestSuite) TestContentTrustDisabled() {
	mock.OnAnything(suite.artifactController, "GetByReference").Return(suite.artifact, nil)
	suite.project.Metadata[proModels.ProMetaEnableContentTrustCosign] = "false"
	mock.OnAnything(suite.projectController, "GetByName").Return(suite.project, nil)

	req := suite.makeRequest()
	rr := httptest.NewRecorder()

	ContentTrust()(suite.next).ServeHTTP(rr, req)
	suite.Equal(rr.Code, http.StatusOK)
}

func (suite *ContentTrustMiddlewareTestSuite) TestNoneArtifact() {
	req := httptest.NewRequest("GET", "/v1/library/photon/manifests/nonexist", nil)
	rr := httptest.NewRecorder()

	ContentTrust()(suite.next).ServeHTTP(rr, req)
	suite.Equal(rr.Code, http.StatusNotFound)
}

func (suite *ContentTrustMiddlewareTestSuite) TestAuthenticatedUserPulling() {
	mock.OnAnything(suite.artifactController, "GetByReference").Return(suite.artifact, nil)
	mock.OnAnything(suite.projectController, "GetByName").Return(suite.project, nil)
	mock.OnAnything(suite.accessMgr, "List").Return([]accessorymodel.Accessory{}, nil)
	securityCtx := &securitytesting.Context{}
	mock.OnAnything(securityCtx, "Name").Return("local")
	mock.OnAnything(securityCtx, "Can").Return(true, nil)
	mock.OnAnything(securityCtx, "IsAuthenticated").Return(true)

	req := suite.makeRequest()
	req = req.WithContext(security.NewContext(req.Context(), securityCtx))
	rr := httptest.NewRecorder()

	ContentTrust()(suite.next).ServeHTTP(rr, req)
	suite.Equal(rr.Code, http.StatusPreconditionFailed)
}

func (suite *ContentTrustMiddlewareTestSuite) TestScannerPulling() {
	mock.OnAnything(suite.artifactController, "GetByReference").Return(suite.artifact, nil)
	mock.OnAnything(suite.projectController, "GetByName").Return(suite.project, nil)
	mock.OnAnything(suite.accessMgr, "List").Return([]accessorymodel.Accessory{}, nil)
	securityCtx := &securitytesting.Context{}
	mock.OnAnything(securityCtx, "Name").Return("v2token")
	mock.OnAnything(securityCtx, "Can").Return(true, nil)
	mock.OnAnything(securityCtx, "IsAuthenticated").Return(true)

	req := suite.makeRequest()
	req = req.WithContext(security.NewContext(req.Context(), securityCtx))
	rr := httptest.NewRecorder()

	ContentTrust()(suite.next).ServeHTTP(rr, req)
	suite.Equal(rr.Code, http.StatusOK)
}

// A push-capable principal must NOT skip the content-trust policy by
// spoofing "User-Agent: cosign". With the exemption removed and the opt-in hatch off, the
// unsigned image is rejected regardless of the User-Agent.
func (suite *ContentTrustMiddlewareTestSuite) TestSpoofedCosignUserAgentBlocked() {
	suite.T().Setenv("CONTENT_TRUST_LEGACY_SIGNER_PULL_ENABLED", "false")
	mock.OnAnything(suite.artifactController, "GetByReference").Return(suite.artifact, nil)
	mock.OnAnything(suite.projectController, "GetByName").Return(suite.project, nil)
	mock.OnAnything(suite.accessMgr, "List").Return([]accessorymodel.Accessory{}, nil)
	securityCtx := &securitytesting.Context{}
	mock.OnAnything(securityCtx, "Name").Return("v2token")
	securityCtx.On("Can", mock.Anything, rbac.ActionScannerPull, mock.Anything).Return(false)
	securityCtx.On("Can", mock.Anything, rbac.ActionPush, mock.Anything).Return(true)
	mock.OnAnything(securityCtx, "IsAuthenticated").Return(true)

	req := suite.makeRequest(true)
	req = req.WithContext(security.NewContext(req.Context(), securityCtx))
	rr := httptest.NewRecorder()

	ContentTrust()(suite.next).ServeHTTP(rr, req)
	suite.Equal(http.StatusPreconditionFailed, rr.Code)
}

// The legacy bootstrap restores the pull-before-first-signature exemption for content-trust,
// so operators and signing clients can create initial signatures without breaking workflows.
func (suite *ContentTrustMiddlewareTestSuite) TestLegacySignerPullOptIn() {
	suite.T().Setenv("CONTENT_TRUST_LEGACY_SIGNER_PULL_ENABLED", "true")
	mock.OnAnything(suite.artifactController, "GetByReference").Return(suite.artifact, nil)
	mock.OnAnything(suite.projectController, "GetByName").Return(suite.project, nil)
	mock.OnAnything(suite.accessMgr, "List").Return([]accessorymodel.Accessory{}, nil)
	securityCtx := &securitytesting.Context{}
	mock.OnAnything(securityCtx, "Name").Return("v2token")
	securityCtx.On("Can", mock.Anything, rbac.ActionScannerPull, mock.Anything).Return(false)
	securityCtx.On("Can", mock.Anything, rbac.ActionPush, mock.Anything).Return(true)
	mock.OnAnything(securityCtx, "IsAuthenticated").Return(true)

	req := suite.makeRequest(true)
	req = req.WithContext(security.NewContext(req.Context(), securityCtx))
	rr := httptest.NewRecorder()

	ContentTrust()(suite.next).ServeHTTP(rr, req)
	suite.Equal(http.StatusOK, rr.Code)
}

func (suite *ContentTrustMiddlewareTestSuite) serveLegacySignerPull(userAgent string, canPush bool) int {
	mock.OnAnything(suite.artifactController, "GetByReference").Return(suite.artifact, nil)
	mock.OnAnything(suite.projectController, "GetByName").Return(suite.project, nil)
	mock.OnAnything(suite.accessMgr, "List").Return([]accessorymodel.Accessory{}, nil)
	securityCtx := &securitytesting.Context{}
	mock.OnAnything(securityCtx, "Name").Return("v2token")
	securityCtx.On("Can", mock.Anything, rbac.ActionScannerPull, mock.Anything).Return(false)
	securityCtx.On("Can", mock.Anything, rbac.ActionPush, mock.Anything).Return(canPush)
	mock.OnAnything(securityCtx, "IsAuthenticated").Return(true)

	req := suite.makeRequest()
	req.Header.Set("User-Agent", userAgent)
	req = req.WithContext(security.NewContext(req.Context(), securityCtx))
	rr := httptest.NewRecorder()

	ContentTrust()(suite.next).ServeHTTP(rr, req)
	return rr.Code
}

func (suite *ContentTrustMiddlewareTestSuite) TestLegacySignerPullAllowedWhenUnset() {
	suite.T().Setenv("CONTENT_TRUST_LEGACY_SIGNER_PULL_ENABLED", "")
	os.Unsetenv("CONTENT_TRUST_LEGACY_SIGNER_PULL_ENABLED")
	suite.Equal(http.StatusOK, suite.serveLegacySignerPull("cosign/2.4.0", true))
}

func (suite *ContentTrustMiddlewareTestSuite) TestLegacySignerPullDisabledWhenFalse() {
	suite.T().Setenv("CONTENT_TRUST_LEGACY_SIGNER_PULL_ENABLED", "false")
	suite.Equal(http.StatusPreconditionFailed, suite.serveLegacySignerPull("cosign/2.4.0", true))

	suite.T().Setenv("CONTENT_TRUST_LEGACY_SIGNER_PULL_ENABLED", "0")
	suite.Equal(http.StatusPreconditionFailed, suite.serveLegacySignerPull("cosign/2.4.0", true))
}

func (suite *ContentTrustMiddlewareTestSuite) TestLegacySignerPullDisabledWhenMalformed() {
	suite.T().Setenv("CONTENT_TRUST_LEGACY_SIGNER_PULL_ENABLED", "flase")
	suite.Equal(http.StatusPreconditionFailed, suite.serveLegacySignerPull("cosign/2.4.0", true))
}

func (suite *ContentTrustMiddlewareTestSuite) TestLegacySignerPullOptInNotation() {
	suite.T().Setenv("CONTENT_TRUST_LEGACY_SIGNER_PULL_ENABLED", "true")
	suite.Equal(http.StatusOK, suite.serveLegacySignerPull("notation/1.2.0", true))
}

func (suite *ContentTrustMiddlewareTestSuite) TestLegacySignerPullOptInRequiresSignerUserAgent() {
	suite.T().Setenv("CONTENT_TRUST_LEGACY_SIGNER_PULL_ENABLED", "true")
	suite.Equal(http.StatusPreconditionFailed, suite.serveLegacySignerPull("docker/24.0", true))
}

func (suite *ContentTrustMiddlewareTestSuite) TestLegacySignerPullOptInRequiresPush() {
	suite.T().Setenv("CONTENT_TRUST_LEGACY_SIGNER_PULL_ENABLED", "true")
	suite.Equal(http.StatusPreconditionFailed, suite.serveLegacySignerPull("cosign/2.4.0", false))
}

// pull a public project a un-signed image when policy checker is enabled.
func (suite *ContentTrustMiddlewareTestSuite) TestUnAuthenticatedUserPulling() {
	mock.OnAnything(suite.artifactController, "GetByReference").Return(suite.artifact, nil)
	mock.OnAnything(suite.projectController, "GetByName").Return(suite.project, nil)
	mock.OnAnything(suite.accessMgr, "List").Return([]accessorymodel.Accessory{}, nil)
	securityCtx := &securitytesting.Context{}
	mock.OnAnything(securityCtx, "Name").Return("local")
	mock.OnAnything(securityCtx, "Can").Return(true, nil)
	mock.OnAnything(securityCtx, "IsAuthenticated").Return(false)

	req := suite.makeRequest()
	rr := httptest.NewRecorder()

	ContentTrust()(suite.next).ServeHTTP(rr, req)
	suite.Equal(rr.Code, http.StatusPreconditionFailed)
}

// pull cosign signature when policy checker is enabled.
func (suite *ContentTrustMiddlewareTestSuite) TestCosignSignaturePulling() {
	suite.artifact.Type = accessorymodel.TypeCosignSignature
	mock.OnAnything(suite.artifactController, "GetByReference").Return(suite.artifact, nil)
	mock.OnAnything(suite.projectController, "GetByName").Return(suite.project, nil)
	acc := &basemodel.Default{
		Data: accessorymodel.AccessoryData{
			ID:                1,
			ArtifactID:        2,
			SubArtifactDigest: suite.artifact.Digest,
			Type:              accessorymodel.TypeCosignSignature,
		},
	}
	mock.OnAnything(suite.accessMgr, "List").Return([]accessorymodel.Accessory{
		acc,
	}, nil)

	req := suite.makeRequest()
	rr := httptest.NewRecorder()

	ContentTrust()(suite.next).ServeHTTP(rr, req)
	suite.Equal(rr.Code, http.StatusOK)
}

// notation signature checking when policy checker is enabled.
func (suite *ContentTrustMiddlewareTestSuite) TestNotationSignaturePulling() {
	suite.artifact.Type = accessorymodel.TypeNotationSignature
	mock.OnAnything(suite.artifactController, "GetByReference").Return(suite.artifact, nil)
	mock.OnAnything(suite.projectController, "GetByName").Return(suite.project, nil)
	acc := &basemodel.Default{
		Data: accessorymodel.AccessoryData{
			ID:                1,
			ArtifactID:        2,
			SubArtifactDigest: suite.artifact.Digest,
			Type:              accessorymodel.TypeNotationSignature,
		},
	}
	suite.project.Metadata[proModels.ProMetaEnableContentTrust] = "true"
	suite.project.Metadata[proModels.ProMetaEnableContentTrustCosign] = "false"
	mock.OnAnything(suite.accessMgr, "List").Return([]accessorymodel.Accessory{
		acc,
	}, nil)

	req := suite.makeRequest()
	rr := httptest.NewRecorder()

	ContentTrust()(suite.next).ServeHTTP(rr, req)
	suite.Equal(rr.Code, http.StatusOK)
}

func (suite *ContentTrustMiddlewareTestSuite) TestImageWithSignatureAccessoryRecord() {
	mock.OnAnything(suite.artifactController, "GetByReference").Return(suite.artifact, nil)
	mock.OnAnything(suite.projectController, "GetByName").Return(suite.project, nil)
	mock.OnAnything(suite.accessMgr, "List").Return([]accessorymodel.Accessory{&basemodel.Default{
		Data: accessorymodel.AccessoryData{ArtifactID: suite.artifact.ID, Type: accessorymodel.TypeCosignSignature},
	}}, nil)

	rr := httptest.NewRecorder()
	ContentTrust()(suite.next).ServeHTTP(rr, suite.makeRequest())
	suite.Equal(http.StatusPreconditionFailed, rr.Code)
}

// Legacy cosign signatures may use an OCI image config and are treated as images.
func (suite *ContentTrustMiddlewareTestSuite) TestLegacyCosignSignatureWithImageConfig() {
	suite.artifact.Type = accessorymodel.TypeCosignSignature
	suite.artifact.MediaType = v1.MediaTypeImageConfig
	mock.OnAnything(suite.artifactController, "GetByReference").Return(suite.artifact, nil)
	mock.OnAnything(suite.projectController, "GetByName").Return(suite.project, nil)
	mock.OnAnything(suite.accessMgr, "List").Return([]accessorymodel.Accessory{&basemodel.Default{
		Data: accessorymodel.AccessoryData{ArtifactID: suite.artifact.ID, Type: accessorymodel.TypeCosignSignature},
	}}, nil)

	rr := httptest.NewRecorder()
	ContentTrust()(suite.next).ServeHTTP(rr, suite.makeRequest())
	suite.Equal(http.StatusPreconditionFailed, rr.Code)
}

// notation & cosign signature when both policy checker are enabled.
func (suite *ContentTrustMiddlewareTestSuite) TestBothSignaturePulling() {
	mock.OnAnything(suite.artifactController, "GetByReference").Return(suite.artifact, nil)
	mock.OnAnything(suite.projectController, "GetByName").Return(suite.project, nil)
	acc1 := &basemodel.Default{
		Data: accessorymodel.AccessoryData{
			ID:                1,
			ArtifactID:        2,
			SubArtifactDigest: suite.artifact.Digest,
			Type:              accessorymodel.TypeNotationSignature,
		},
	}
	acc2 := &basemodel.Default{
		Data: accessorymodel.AccessoryData{
			ID:                1,
			ArtifactID:        3,
			SubArtifactDigest: suite.artifact.Digest,
			Type:              accessorymodel.TypeCosignSignature,
		},
	}
	suite.project.Metadata[proModels.ProMetaEnableContentTrust] = "true"
	suite.project.Metadata[proModels.ProMetaEnableContentTrustCosign] = "true"
	suite.artifact.Accessories = []accessorymodel.Accessory{acc1, acc2}
	mock.OnAnything(suite.accessMgr, "List").Return([]accessorymodel.Accessory{
		acc1, acc2,
	}, nil)

	req := suite.makeRequest()
	rr := httptest.NewRecorder()

	ContentTrust()(suite.next).ServeHTTP(rr, req)
	suite.Equal(rr.Code, http.StatusOK)
}

func TestCosignMiddlewareTestSuite(t *testing.T) {
	suite.Run(t, &ContentTrustMiddlewareTestSuite{})
}
