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
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-openapi/runtime"
	"github.com/stretchr/testify/assert"
	testifymock "github.com/stretchr/testify/mock"

	"github.com/goharbor/harbor/src/common/rbac"
	rbacProject "github.com/goharbor/harbor/src/common/rbac/project"
	"github.com/goharbor/harbor/src/controller/robot"
	"github.com/goharbor/harbor/src/pkg/permission/types"
	robotModels "github.com/goharbor/harbor/src/pkg/robot/model"
	"github.com/goharbor/harbor/src/server/v2.0/models"
	operation "github.com/goharbor/harbor/src/server/v2.0/restapi/operations/robot"
	securitytesting "github.com/goharbor/harbor/src/testing/common/security"
	robotMock "github.com/goharbor/harbor/src/testing/controller/robot"
)

func TestUpdateRobotWithoutPermissions(t *testing.T) {
	access := []*types.Policy{{Resource: rbac.ResourceRepository, Action: rbac.ActionPull}}
	tests := []struct {
		name     string
		stored   []*robot.Permission
		duration int64
		allowed  bool
		code     int
	}{
		{"robot has none", nil, -1, true, http.StatusOK},
		{"robot has some", []*robot.Permission{{Kind: "project", Namespace: "library", Access: access}}, -1, true, http.StatusBadRequest},
		{"changed duration", nil, 30, true, http.StatusBadRequest},
		{"caller may not update robots", nil, -1, false, http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sc := &securitytesting.Context{}
			sc.On("IsAuthenticated").Return(true)
			sc.On("GetUsername").Return("caller")
			sc.On("Can", testifymock.Anything, rbac.ActionUpdate,
				rbacProject.NewNamespace(1).Resource(rbac.ResourceRobot)).Return(tt.allowed)
			r := &robot.Robot{
				Robot: robotModels.Robot{ID: 7, Name: "robot", ProjectID: 1, Duration: -1},
				Level: robot.LEVELPROJECT, Editable: true, Permissions: tt.stored,
			}
			rc := &robotMock.Controller{}
			rc.On("Get", testifymock.Anything, int64(7), testifymock.Anything).Return(r, nil)
			// The stored rows stay untouched: they may belong to a deleted project.
			rc.On("Update", testifymock.Anything, r, &robot.Option{WithPermission: false}).Return(nil)

			rec := httptest.NewRecorder()
			(&robotAPI{robotCtl: rc}).UpdateRobot(newCtxWithSecurity(sc), operation.UpdateRobotParams{
				RobotID: 7,
				Robot:   &models.Robot{Name: "robot", Level: "project", Duration: &tt.duration, Disable: true},
			}).WriteResponse(rec, runtime.JSONProducer())

			assert.Equal(t, tt.code, rec.Code, rec.Body.String())
			if tt.code == http.StatusOK {
				assert.True(t, r.Disabled)
				rc.AssertNumberOfCalls(t, "Update", 1)
			} else {
				rc.AssertNotCalled(t, "Update", testifymock.Anything, testifymock.Anything, testifymock.Anything)
			}
		})
	}
}
