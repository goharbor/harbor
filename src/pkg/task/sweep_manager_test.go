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

package task

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/suite"

	"github.com/goharbor/harbor/src/jobservice/job"
	"github.com/goharbor/harbor/src/lib/errors"
	"github.com/goharbor/harbor/src/pkg/task/dao"
	htesting "github.com/goharbor/harbor/src/testing"
	"github.com/goharbor/harbor/src/testing/mock"
)

type sweepManagerTestSuite struct {
	htesting.Suite
	execDao *mockExecutionDAO
	mgr     *sweepManager
}

func TestSweepManager(t *testing.T) {
	suite.Run(t, &sweepManagerTestSuite{})
}

func (suite *sweepManagerTestSuite) SetupSuite() {
	suite.Suite.SetupSuite()
	suite.execDao = &mockExecutionDAO{}
	suite.mgr = &sweepManager{execDAO: suite.execDao}
}

func (suite *sweepManagerTestSuite) TestGetCandidateMaxStartTime() {
	// test error case
	suite.execDao.On("List", mock.Anything, mock.Anything).Return(nil, errors.New("failed to list executions")).Once()
	startTime, err := suite.mgr.getCandidateMaxStartTime(context.TODO(), "WEBHOOK", 1, 10)
	suite.Error(err, "should got error")
	suite.Nil(startTime)
	// test normal case
	now := time.Now()
	execs := []*dao.Execution{{ID: 1, StartTime: now}}
	suite.execDao.On("List", mock.Anything, mock.Anything).Return(execs, nil)
	startTime, err = suite.mgr.getCandidateMaxStartTime(context.TODO(), "WEBHOOK", 1, 10)
	suite.NoError(err, "should not got error")
	suite.Equal(now.String(), startTime.String())
}

func (suite *sweepManagerTestSuite) Test_sweepManager_FixDanglingStateExecution() {
	err := suite.mgr.FixDanglingStateExecution(suite.Context())
	suite.NoError(err, "should not got error")
}

func (suite *sweepManagerTestSuite) TestCleanKeepsScanPolicyTasksOwningReports() {
	ctx := suite.Context()
	execDAO := dao.NewExecutionDAO()
	taskDAO := dao.NewTaskDAO()

	liveReport := uuid.NewString()
	suite.ExecSQL(`INSERT INTO scan_report (uuid, digest, registration_uuid, mime_type) VALUES (?, ?, ?, ?)`,
		liveReport, suite.DigestString(), uuid.NewString(), "application/vnd.security.vulnerability.report; version=1.1")
	defer suite.ExecSQL(`DELETE FROM scan_report WHERE uuid = ?`, liveReport)

	createExec := func(vendorType string) int64 {
		id, err := execDAO.Create(ctx, &dao.Execution{VendorType: vendorType, VendorID: 1, Status: job.SuccessStatus.String(),
			Trigger: "MANUAL", ExtraAttrs: "{}", StartTime: time.Now()})
		suite.Require().NoError(err)
		return id
	}
	createTask := func(execID int64, reportUUID string) int64 {
		id, err := taskDAO.Create(ctx, &dao.Task{VendorType: job.ImageScanJobVendorType, ExecutionID: execID,
			Status: job.SuccessStatus.String(), StatusCode: finalStatusCode,
			ExtraAttrs: fmt.Sprintf(`{"report_uuids":[%q]}`, reportUUID), StartTime: time.Now()})
		suite.Require().NoError(err)
		return id
	}
	taskExists := func(id int64) bool {
		_, err := taskDAO.Get(ctx, id)
		return err == nil
	}
	execExists := func(id int64) bool {
		_, err := execDAO.Get(ctx, id)
		return err == nil
	}

	policyExec := createExec(job.ScanPolicyVendorType)
	ownerTask := createTask(policyExec, liveReport)
	staleTask := createTask(policyExec, uuid.NewString())
	scanAllExec := createExec(job.ScanAllVendorType)
	scanAllTask := createTask(scanAllExec, liveReport)
	defer suite.ExecSQL(`DELETE FROM task WHERE execution_id IN (?, ?)`, policyExec, scanAllExec)
	defer suite.ExecSQL(`DELETE FROM execution WHERE id IN (?, ?)`, policyExec, scanAllExec)

	suite.Require().NoError(suite.mgr.Clean(ctx, []int64{policyExec, scanAllExec}))

	suite.True(taskExists(ownerTask), "the policy task owning a live report is kept")
	suite.True(execExists(policyExec), "the execution of a kept task is kept")
	suite.False(taskExists(staleTask), "the policy task without a live report is deleted")
	suite.False(taskExists(scanAllTask), "other vendor types are swept as before")
	suite.False(execExists(scanAllExec))

	// once the report is replaced, the task and its execution are swept
	suite.ExecSQL(`DELETE FROM scan_report WHERE uuid = ?`, liveReport)
	suite.Require().NoError(suite.mgr.Clean(ctx, []int64{policyExec}))
	suite.False(taskExists(ownerTask))
	suite.False(execExists(policyExec))
}
