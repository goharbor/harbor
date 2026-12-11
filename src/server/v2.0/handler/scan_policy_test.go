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
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	testifymock "github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"

	"github.com/goharbor/harbor/src/common/rbac"
	"github.com/goharbor/harbor/src/lib/errors"
	"github.com/goharbor/harbor/src/pkg/permission/types"
	"github.com/goharbor/harbor/src/pkg/scan/dao/scanner"
	"github.com/goharbor/harbor/src/pkg/scan/policy/model"
	"github.com/goharbor/harbor/src/pkg/task"
	"github.com/goharbor/harbor/src/server/v2.0/models"
	"github.com/goharbor/harbor/src/server/v2.0/restapi"
	policytesting "github.com/goharbor/harbor/src/testing/controller/scan/policy"
	scannertesting "github.com/goharbor/harbor/src/testing/controller/scanner"
	"github.com/goharbor/harbor/src/testing/mock"
	htesting "github.com/goharbor/harbor/src/testing/server/v2.0/handler"
)

type ScanPolicyTestSuite struct {
	htesting.Suite

	policyCtl  *policytesting.Controller
	scannerCtl *scannertesting.Controller
}

func TestScanPolicyTestSuite(t *testing.T) {
	suite.Run(t, &ScanPolicyTestSuite{})
}

func (s *ScanPolicyTestSuite) SetupSuite() {
	s.policyCtl = &policytesting.Controller{}
	s.scannerCtl = &scannertesting.Controller{}
	s.Config = &restapi.Config{
		ScanPolicyAPI: &scanPolicyAPI{
			policyCtl:  s.policyCtl,
			scannerCtl: s.scannerCtl,
		},
	}
	s.Suite.SetupSuite()
}

func (s *ScanPolicyTestSuite) SetupTest() {
	s.policyCtl.Mock = testifymock.Mock{}
	s.scannerCtl.Mock = testifymock.Mock{}
	s.Security.Mock = testifymock.Mock{}
}

// asAdmin lets the requests pass the access checks on the scan-policy resource.
func (s *ScanPolicyTestSuite) asAdmin() {
	s.Security.On("IsAuthenticated").Return(true)
	s.Security.On("GetUsername").Return("admin")
	s.Security.On("Can", mock.Anything, mock.Anything, scanPolicyResource()).Return(true)
}

func (s *ScanPolicyTestSuite) withDefaultScanner(configured bool) {
	var registrations []*scanner.Registration
	if configured {
		registrations = []*scanner.Registration{{ID: 1}}
	}
	mock.OnAnything(s.scannerCtl, "ListRegistrations").Return(registrations, nil)
}

func scanPolicyResource() any {
	return testifymock.MatchedBy(func(resource types.Resource) bool {
		return strings.HasSuffix(resource.String(), "/"+rbac.ResourceScanPolicy.String())
	})
}

func (s *ScanPolicyTestSuite) do(method, url string, body any) *http.Response {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		s.Require().NoError(err)
		reader = bytes.NewBuffer(data)
	}
	res, err := s.DoReq(method, url, reader)
	s.Require().NoError(err)
	return res
}

func scheduledPolicy() *models.ScanPolicy {
	return &models.ScanPolicy{
		Name:    "prod-weekly",
		Enabled: true,
		Filters: &models.ScanPolicyFilters{ProjectIds: []int64{3}, Tag: "release-*"},
		Trigger: &models.ScanPolicyTrigger{Type: model.TriggerTypeScheduled, Cron: "0 0 2 * * 0"},
	}
}

var scanPolicyRequests = []struct {
	method string
	url    string
	body   any
}{
	{http.MethodGet, "/system/scanPolicies", nil},
	{http.MethodPost, "/system/scanPolicies", scheduledPolicy()},
	{http.MethodGet, "/system/scanPolicies/1", nil},
	{http.MethodPut, "/system/scanPolicies/1", scheduledPolicy()},
	{http.MethodDelete, "/system/scanPolicies/1", nil},
	{http.MethodPost, "/system/scanPolicies/1/executions", nil},
	{http.MethodGet, "/system/scanPolicies/1/executions", nil},
	{http.MethodGet, "/system/scanPolicies/1/executions/2", nil},
	{http.MethodPatch, "/system/scanPolicies/1/executions/2", &models.Execution{Status: "Stopped"}},
}

func (s *ScanPolicyTestSuite) TestAuthenticationRequired() {
	for _, req := range scanPolicyRequests {
		s.Security.On("IsAuthenticated").Return(false).Once()
		res := s.do(req.method, req.url, req.body)
		s.Equal(http.StatusUnauthorized, res.StatusCode, "%s %s", req.method, req.url)
	}
}

// TestScanPolicyPermissionRequired checks that every endpoint asks for the scan-policy
// resource, so the scan-all permissions of robot accounts grant nothing here.
func (s *ScanPolicyTestSuite) TestScanPolicyPermissionRequired() {
	s.Security.On("IsAuthenticated").Return(true)
	s.Security.On("GetUsername").Return("robot$scanner")
	s.Security.On("Can", mock.Anything, mock.Anything, scanPolicyResource()).Return(false)
	for _, req := range scanPolicyRequests {
		res := s.do(req.method, req.url, req.body)
		s.Equal(http.StatusForbidden, res.StatusCode, "%s %s", req.method, req.url)
	}
	s.policyCtl.AssertNotCalled(s.T(), "Create", mock.Anything, mock.Anything)
	s.policyCtl.AssertNotCalled(s.T(), "Execute", mock.Anything, mock.Anything, mock.Anything)
}

func (s *ScanPolicyTestSuite) TestCreate() {
	s.asAdmin()

	// a scheduled policy needs a default scanner
	mock.OnAnything(s.scannerCtl, "ListRegistrations").Return(nil, nil).Once()
	res := s.do(http.MethodPost, "/system/scanPolicies", scheduledPolicy())
	s.Equal(http.StatusPreconditionFailed, res.StatusCode)
	s.policyCtl.AssertNotCalled(s.T(), "Create", mock.Anything, mock.Anything)

	s.withDefaultScanner(true)
	s.policyCtl.On("Create", mock.Anything, testifymock.MatchedBy(func(p *model.Policy) bool {
		return p.Name == "prod-weekly" && p.Filters.Tag == "release-*" && p.Filters.ProjectIDs[0] == 3 &&
			p.Trigger.Cron == "0 0 2 * * 0"
	})).Return(int64(5), nil).Once()
	res = s.do(http.MethodPost, "/system/scanPolicies", scheduledPolicy())
	s.Equal(http.StatusCreated, res.StatusCode)
	s.True(strings.HasSuffix(res.Header.Get("Location"), "/api/v2.0/system/scanPolicies/5"), res.Header.Get("Location"))

	s.policyCtl.On("Create", mock.Anything, mock.Anything).Return(int64(0), errors.ConflictError(nil)).Once()
	res = s.do(http.MethodPost, "/system/scanPolicies", scheduledPolicy())
	s.Equal(http.StatusConflict, res.StatusCode)
}

func (s *ScanPolicyTestSuite) TestCreateManualPolicyWithoutScanner() {
	s.asAdmin()
	policy := scheduledPolicy()
	policy.Trigger = &models.ScanPolicyTrigger{Type: model.TriggerTypeManual}
	s.policyCtl.On("Create", mock.Anything, mock.Anything).Return(int64(6), nil).Once()

	res := s.do(http.MethodPost, "/system/scanPolicies", policy)
	s.Equal(http.StatusCreated, res.StatusCode)
	s.scannerCtl.AssertNotCalled(s.T(), "ListRegistrations", mock.Anything, mock.Anything)
}

func (s *ScanPolicyTestSuite) TestUpdate() {
	s.asAdmin()
	scheduled := func(id int64, enabled bool) *model.Policy {
		return &model.Policy{ID: id, Name: "prod-weekly", Enabled: enabled, Filters: &model.Filters{},
			Trigger: &model.Trigger{Type: model.TriggerTypeScheduled, Cron: "0 0 2 * * 0"}}
	}
	s.policyCtl.On("Get", mock.Anything, int64(1)).Return(scheduled(1, true), nil)
	s.policyCtl.On("Get", mock.Anything, int64(2)).Return(scheduled(2, false), nil)
	s.policyCtl.On("Get", mock.Anything, int64(3)).Return(nil, errors.NotFoundError(nil))
	s.policyCtl.On("Get", mock.Anything, int64(4)).Return(&model.Policy{ID: 4, Name: "on-demand", Enabled: true,
		Filters: &model.Filters{}, Trigger: &model.Trigger{Type: model.TriggerTypeManual}}, nil)
	mock.OnAnything(s.scannerCtl, "ListRegistrations").Return(nil, nil)

	// editing or disabling a scheduled policy works without a scanner
	edited := scheduledPolicy()
	edited.Description = "changed"
	s.policyCtl.On("Update", mock.Anything, testifymock.MatchedBy(func(p *model.Policy) bool {
		return p.ID == 1 && p.Description == "changed"
	})).Return(nil).Once()
	res := s.do(http.MethodPut, "/system/scanPolicies/1", edited)
	s.Equal(http.StatusOK, res.StatusCode)

	disabled := scheduledPolicy()
	disabled.Enabled = false
	s.policyCtl.On("Update", mock.Anything, testifymock.MatchedBy(func(p *model.Policy) bool {
		return p.ID == 1 && !p.Enabled
	})).Return(nil).Once()
	res = s.do(http.MethodPut, "/system/scanPolicies/1", disabled)
	s.Equal(http.StatusOK, res.StatusCode)

	recron := scheduledPolicy()
	recron.Trigger.Cron = "0 0 3 * * 0"
	s.policyCtl.On("Update", mock.Anything, testifymock.MatchedBy(func(p *model.Policy) bool {
		return p.ID == 1 && p.Trigger.Cron == "0 0 3 * * 0"
	})).Return(nil).Once()
	res = s.do(http.MethodPut, "/system/scanPolicies/1", recron)
	s.Equal(http.StatusOK, res.StatusCode)
	s.scannerCtl.AssertNotCalled(s.T(), "ListRegistrations", mock.Anything, mock.Anything)

	// turning the schedule on needs a default scanner: enabling a scheduled policy, or
	// giving an enabled manual policy a scheduled trigger
	res = s.do(http.MethodPut, "/system/scanPolicies/2", scheduledPolicy())
	s.Equal(http.StatusPreconditionFailed, res.StatusCode)
	res = s.do(http.MethodPut, "/system/scanPolicies/4", scheduledPolicy())
	s.Equal(http.StatusPreconditionFailed, res.StatusCode)
	s.policyCtl.AssertNumberOfCalls(s.T(), "Update", 3)

	res = s.do(http.MethodPut, "/system/scanPolicies/3", scheduledPolicy())
	s.Equal(http.StatusNotFound, res.StatusCode)

	s.policyCtl.On("Update", mock.Anything, mock.Anything).Return(errors.BadRequestError(nil)).Once()
	res = s.do(http.MethodPut, "/system/scanPolicies/1", scheduledPolicy())
	s.Equal(http.StatusBadRequest, res.StatusCode)
}

func (s *ScanPolicyTestSuite) TestGetAndList() {
	s.asAdmin()
	stored := &model.Policy{
		ID: 1, Name: "all", Enabled: false, Filters: &model.Filters{},
		Trigger: &model.Trigger{Type: model.TriggerTypeManual},
	}
	s.policyCtl.On("Get", mock.Anything, int64(1)).Return(stored, nil)
	s.policyCtl.On("Get", mock.Anything, int64(2)).Return(nil, errors.NotFoundError(nil))
	s.policyCtl.On("Count", mock.Anything, mock.Anything).Return(int64(1), nil)
	s.policyCtl.On("List", mock.Anything, mock.Anything).Return([]*model.Policy{stored}, nil)

	var policy map[string]any
	res, err := s.GetJSON("/system/scanPolicies/1", &policy)
	s.Require().NoError(err)
	s.Equal(http.StatusOK, res.StatusCode)
	s.Equal(false, policy["enabled"], "a disabled policy reports enabled=false")
	filters := policy["filters"].(map[string]any)
	s.Equal([]any{}, filters["project_ids"])

	res = s.do(http.MethodGet, "/system/scanPolicies/2", nil)
	s.Equal(http.StatusNotFound, res.StatusCode)

	var policies []*models.ScanPolicy
	res, err = s.GetJSON("/system/scanPolicies?page=1&page_size=10&q=name%3D~all", &policies)
	s.Require().NoError(err)
	s.Equal(http.StatusOK, res.StatusCode)
	s.Equal("1", res.Header.Get("X-Total-Count"))
	s.Len(policies, 1)
}

func (s *ScanPolicyTestSuite) TestDelete() {
	s.asAdmin()
	s.policyCtl.On("Delete", mock.Anything, int64(1), false).Return(errors.ConflictError(nil)).Once()
	res := s.do(http.MethodDelete, "/system/scanPolicies/1", nil)
	s.Equal(http.StatusConflict, res.StatusCode)

	s.policyCtl.On("Delete", mock.Anything, int64(1), true).Return(nil).Once()
	res = s.do(http.MethodDelete, "/system/scanPolicies/1?force=true", nil)
	s.Equal(http.StatusOK, res.StatusCode)
	s.scannerCtl.AssertNotCalled(s.T(), "ListRegistrations", mock.Anything, mock.Anything)
}

func (s *ScanPolicyTestSuite) TestExecute() {
	s.asAdmin()

	mock.OnAnything(s.scannerCtl, "ListRegistrations").Return(nil, nil).Once()
	res := s.do(http.MethodPost, "/system/scanPolicies/1/executions", nil)
	s.Equal(http.StatusPreconditionFailed, res.StatusCode)

	s.withDefaultScanner(true)
	s.policyCtl.On("Execute", mock.Anything, int64(1), task.ExecutionTriggerManual).Return(int64(0), errors.ConflictError(nil)).Once()
	res = s.do(http.MethodPost, "/system/scanPolicies/1/executions", nil)
	s.Equal(http.StatusConflict, res.StatusCode)

	s.policyCtl.On("Execute", mock.Anything, int64(1), task.ExecutionTriggerManual).Return(int64(9), nil).Once()
	res = s.do(http.MethodPost, "/system/scanPolicies/1/executions", nil)
	s.Equal(http.StatusCreated, res.StatusCode)
	s.True(strings.HasSuffix(res.Header.Get("Location"), "/system/scanPolicies/1/executions/9"), res.Header.Get("Location"))
}

func (s *ScanPolicyTestSuite) TestExecutions() {
	s.asAdmin()
	execution := &task.Execution{ID: 2, VendorType: "SCAN_POLICY", VendorID: 1, Status: "Running"}
	s.policyCtl.On("GetExecution", mock.Anything, int64(1), int64(2)).Return(execution, nil)
	// an execution of another policy or vendor is not found
	s.policyCtl.On("GetExecution", mock.Anything, int64(1), int64(3)).Return(nil, errors.NotFoundError(nil))
	s.policyCtl.On("Get", mock.Anything, int64(1)).Return(&model.Policy{ID: 1}, nil)
	s.policyCtl.On("Get", mock.Anything, int64(4)).Return(nil, errors.NotFoundError(nil))
	s.policyCtl.On("CountExecutions", mock.Anything, int64(1), mock.Anything).Return(int64(1), nil)
	s.policyCtl.On("ListExecutions", mock.Anything, int64(1), mock.Anything).Return([]*task.Execution{execution}, nil)

	var got models.Execution
	res, err := s.GetJSON("/system/scanPolicies/1/executions/2", &got)
	s.Require().NoError(err)
	s.Equal(http.StatusOK, res.StatusCode)
	s.Equal(int64(2), got.ID)

	res = s.do(http.MethodGet, "/system/scanPolicies/1/executions/3", nil)
	s.Equal(http.StatusNotFound, res.StatusCode)

	var executions []*models.Execution
	res, err = s.GetJSON("/system/scanPolicies/1/executions", &executions)
	s.Require().NoError(err)
	s.Equal(http.StatusOK, res.StatusCode)
	s.Len(executions, 1)

	res = s.do(http.MethodGet, "/system/scanPolicies/4/executions", nil)
	s.Equal(http.StatusNotFound, res.StatusCode)
}

func (s *ScanPolicyTestSuite) TestStopExecution() {
	s.asAdmin()

	res := s.do(http.MethodPatch, "/system/scanPolicies/1/executions/2", &models.Execution{Status: "Running"})
	s.Equal(http.StatusBadRequest, res.StatusCode)

	s.policyCtl.On("StopExecution", mock.Anything, int64(1), int64(3)).Return(errors.NotFoundError(nil)).Once()
	res = s.do(http.MethodPatch, "/system/scanPolicies/1/executions/3", &models.Execution{Status: "Stopped"})
	s.Equal(http.StatusNotFound, res.StatusCode)

	s.policyCtl.On("StopExecution", mock.Anything, int64(1), int64(2)).Return(nil).Once()
	res = s.do(http.MethodPatch, "/system/scanPolicies/1/executions/2", &models.Execution{Status: "Stopped"})
	s.Equal(http.StatusOK, res.StatusCode)
}
