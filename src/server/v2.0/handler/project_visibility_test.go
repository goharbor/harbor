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

package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-openapi/runtime"
	"github.com/go-openapi/swag"
	"github.com/stretchr/testify/require"

	"github.com/goharbor/harbor/src/common"
	usermodel "github.com/goharbor/harbor/src/common/models"
	"github.com/goharbor/harbor/src/common/security"
	"github.com/goharbor/harbor/src/controller/project"
	"github.com/goharbor/harbor/src/lib/config"
	configmetadata "github.com/goharbor/harbor/src/lib/config/metadata"
	"github.com/goharbor/harbor/src/server/v2.0/models"
	operation "github.com/goharbor/harbor/src/server/v2.0/restapi/operations/project"
	securitytesting "github.com/goharbor/harbor/src/testing/common/security"
	projecttesting "github.com/goharbor/harbor/src/testing/controller/project"
	usertesting "github.com/goharbor/harbor/src/testing/controller/user"
	configtesting "github.com/goharbor/harbor/src/testing/lib/config"
	"github.com/goharbor/harbor/src/testing/mock"
)

// TestCreateProjectVisibility verifies that the visibility property — the
// preferred API surface for the access level — is mapped to the underlying
// metadata.public value on project creation, and that an explicitly
// inconsistent combination of visibility and metadata.public is rejected
// before the project controller is ever called.
func TestCreateProjectVisibility(t *testing.T) {
	tests := []struct {
		name         string
		visibility   *string
		metadata     *models.ProjectMetadata
		wantStatus   int
		wantMetadata string
	}{
		{
			name:         "visibility internal maps to auth_only",
			visibility:   swag.String("internal"),
			wantStatus:   http.StatusCreated,
			wantMetadata: "auth_only",
		},
		{
			name:         "visibility public maps to true",
			visibility:   swag.String("public"),
			wantStatus:   http.StatusCreated,
			wantMetadata: "true",
		},
		{
			name:         "visibility private maps to false",
			visibility:   swag.String("private"),
			wantStatus:   http.StatusCreated,
			wantMetadata: "false",
		},
		{
			name:       "consistent visibility and metadata.public",
			visibility: swag.String("internal"),
			metadata:   &models.ProjectMetadata{Public: "auth_only"},
			wantStatus: http.StatusCreated, wantMetadata: "auth_only",
		},
		{
			name:       "inconsistent visibility and metadata.public",
			visibility: swag.String("public"),
			metadata:   &models.ProjectMetadata{Public: "false"},
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "invalid visibility value",
			visibility: swag.String("auth_only"),
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "invalid metadata.public value",
			metadata:   &models.ProjectMetadata{Public: "invalid"},
			wantStatus: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := configtesting.NewManager(t)
			cfg.On("Load", mock.Anything).Return(nil)
			cfg.On("Get", mock.Anything, common.ProjectCreationRestriction).Return(&configmetadata.ConfigureValue{
				Name: common.ProjectCreationRestriction, Value: common.ProCrtRestrEveryone,
			})
			cfg.On("Get", mock.Anything, common.QuotaPerProjectEnable).Return(&configmetadata.ConfigureValue{
				Name: common.QuotaPerProjectEnable, Value: "false",
			})
			originalConfig := config.DefaultCfgManager
			config.Register("create-project-visibility-test", cfg)
			config.DefaultCfgManager = "create-project-visibility-test"
			t.Cleanup(func() { config.DefaultCfgManager = originalConfig })

			projectCtl := projecttesting.NewController(t)
			userCtl := usertesting.NewController(t)

			sec := securitytesting.NewContext(t)
			sec.On("IsAuthenticated").Return(true)
			ctx := security.NewContext(context.Background(), sec)

			if tt.wantStatus == http.StatusCreated {
				sec.On("IsSolutionUser").Return(false)
				sec.On("GetUsername").Return("admin")
				userCtl.On("GetByName", mock.Anything, "admin").Return(&usermodel.User{UserID: 1}, nil).Once()
				projectCtl.On("Create", mock.Anything, mock.Anything).Return(int64(42), nil).Run(func(args mock.Arguments) {
					p := args.Get(1).(*project.Project)
					require.Equal(t, "visibility-project", p.Name)
					require.Equal(t, tt.wantMetadata, p.Metadata["public"])
				}).Once()
			}

			api := &projectAPI{projectCtl: projectCtl, userCtl: userCtl}
			res := api.CreateProject(ctx, operation.CreateProjectParams{
				HTTPRequest: httptest.NewRequest(http.MethodPost, "/api/v2.0/projects", nil),
				Project: &models.ProjectReq{
					ProjectName: "visibility-project",
					Visibility:  tt.visibility,
					Metadata:    tt.metadata,
				},
			})
			rw := httptest.NewRecorder()
			res.WriteResponse(rw, runtime.JSONProducer())
			require.Equal(t, tt.wantStatus, rw.Code, rw.Body.String())
			if tt.wantStatus != http.StatusCreated {
				projectCtl.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
			}
		})
	}
}
