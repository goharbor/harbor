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

package policy

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	testifymock "github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"

	"github.com/goharbor/harbor/src/controller/artifact"
	"github.com/goharbor/harbor/src/controller/scan"
	"github.com/goharbor/harbor/src/jobservice/job"
	"github.com/goharbor/harbor/src/lib/errors"
	"github.com/goharbor/harbor/src/lib/orm"
	"github.com/goharbor/harbor/src/lib/q"
	art "github.com/goharbor/harbor/src/pkg/artifact"
	labelmodel "github.com/goharbor/harbor/src/pkg/label/model"
	projectmodel "github.com/goharbor/harbor/src/pkg/project/models"
	repomodel "github.com/goharbor/harbor/src/pkg/repository/model"
	scanpolicy "github.com/goharbor/harbor/src/pkg/scan/policy"
	"github.com/goharbor/harbor/src/pkg/scan/policy/model"
	"github.com/goharbor/harbor/src/pkg/tag/model/tag"
	"github.com/goharbor/harbor/src/pkg/task"
	htesting "github.com/goharbor/harbor/src/testing"
	scantesting "github.com/goharbor/harbor/src/testing/controller/scan"
	policyctltesting "github.com/goharbor/harbor/src/testing/controller/scan/policy"
	"github.com/goharbor/harbor/src/testing/mock"
	labeltesting "github.com/goharbor/harbor/src/testing/pkg/label"
	projecttesting "github.com/goharbor/harbor/src/testing/pkg/project"
	repotesting "github.com/goharbor/harbor/src/testing/pkg/repository"
	policytesting "github.com/goharbor/harbor/src/testing/pkg/scan/policy"
	schedulertesting "github.com/goharbor/harbor/src/testing/pkg/scheduler"
	tagtesting "github.com/goharbor/harbor/src/testing/pkg/tag"
	tasktesting "github.com/goharbor/harbor/src/testing/pkg/task"
)

var (
	_ scanpolicy.Manager = &policytesting.Manager{}
	_ Controller         = &policyctltesting.Controller{}
)

const cron = "0 0 2 * * *"

// controllerTestSuite stores policies in the test database, so transactions and the
// policy row lock are real, and mocks the scheduler, the scan controller and the
// managers of the referenced resources.
type controllerTestSuite struct {
	htesting.Suite

	ctl        *controller
	scheduler  *schedulertesting.Scheduler
	scanCtl    *scantesting.Controller
	execMgr    *tasktesting.ExecutionManager
	taskMgr    *tasktesting.Manager
	projectMgr *projecttesting.Manager
	repoMgr    *repotesting.Manager
	labelMgr   *labeltesting.Manager
	tagMgr     *tagtesting.Manager
}

func TestControllerTestSuite(t *testing.T) {
	suite.Run(t, &controllerTestSuite{})
}

func (s *controllerTestSuite) SetupTest() {
	s.scheduler = &schedulertesting.Scheduler{}
	s.scanCtl = &scantesting.Controller{}
	s.execMgr = &tasktesting.ExecutionManager{}
	s.taskMgr = &tasktesting.Manager{}
	s.projectMgr = &projecttesting.Manager{}
	s.repoMgr = &repotesting.Manager{}
	s.labelMgr = &labeltesting.Manager{}
	s.tagMgr = &tagtesting.Manager{}
	s.ctl = &controller{
		mgr:        scanpolicy.NewManager(),
		scanCtl:    s.scanCtl,
		scheduler:  s.scheduler,
		execMgr:    s.execMgr,
		taskMgr:    s.taskMgr,
		projectMgr: s.projectMgr,
		repoMgr:    s.repoMgr,
		labelMgr:   s.labelMgr,
		tagMgr:     s.tagMgr,
	}
}

func (s *controllerTestSuite) TearDownTest() {
	s.ExecSQL(`DELETE FROM scan_policy`)
}

func (s *controllerTestSuite) newPolicy(name string, filters *model.Filters, trigger *model.Trigger) *model.Policy {
	if trigger == nil {
		trigger = &model.Trigger{Type: model.TriggerTypeScheduled, Cron: cron}
	}
	if filters == nil {
		filters = &model.Filters{}
	}
	return &model.Policy{Name: name, Enabled: true, Filters: filters, Trigger: trigger}
}

// create stores a scheduled policy, expecting it to be scheduled.
func (s *controllerTestSuite) create(name string, filters *model.Filters) int64 {
	s.scheduler.On("Schedule", mock.Anything, job.ScanPolicyVendorType, mock.Anything, "", cron, SchedulerCallback,
		mock.Anything, mock.Anything).Return(int64(1), nil).Once()
	id, err := s.ctl.Create(s.Context(), s.newPolicy(name, filters, nil))
	s.Require().NoError(err)
	return id
}

func (s *controllerTestSuite) TestCreateSchedulesPolicy() {
	id := s.create("create-scheduled", nil)

	s.scheduler.AssertCalled(s.T(), "Schedule", mock.Anything, job.ScanPolicyVendorType, id, "", cron, SchedulerCallback,
		&TriggerParam{PolicyID: id}, mock.Anything)
	got, err := s.ctl.Get(s.Context(), id)
	s.Require().NoError(err)
	s.Equal(cron, got.Trigger.Cron)
}

func (s *controllerTestSuite) TestCreateManualIsNotScheduled() {
	_, err := s.ctl.Create(s.Context(), s.newPolicy("create-manual", nil, &model.Trigger{Type: model.TriggerTypeManual}))
	s.Require().NoError(err)
	s.scheduler.AssertNotCalled(s.T(), "Schedule")
}

func (s *controllerTestSuite) TestCreateRollsBackWhenScheduleFails() {
	s.scheduler.On("Schedule", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
		mock.Anything, mock.Anything).Return(int64(0), errors.New("jobservice is down")).Once()

	_, err := s.ctl.Create(s.Context(), s.newPolicy("create-rollback", nil, nil))
	s.Error(err)

	count, err := scanpolicy.Mgr.Count(s.Context(), q.New(q.KeyWords{"Name": "create-rollback"}))
	s.Require().NoError(err)
	s.Zero(count, "the policy must not be stored")
}

func (s *controllerTestSuite) TestCreateRejectsInvalidPolicy() {
	_, err := s.ctl.Create(s.Context(), s.newPolicy("", nil, nil))
	s.True(errors.IsErr(err, errors.BadRequestCode))
}

func (s *controllerTestSuite) TestCreateEnforcesPolicyLimit() {
	for i := range MaxPolicies {
		_, err := scanpolicy.Mgr.Create(s.Context(), s.newPolicy(fmt.Sprintf("limit-%d", i), nil, &model.Trigger{Type: model.TriggerTypeManual}))
		s.Require().NoError(err)
	}
	_, err := s.ctl.Create(s.Context(), s.newPolicy("limit-over", nil, &model.Trigger{Type: model.TriggerTypeManual}))
	s.True(errors.IsErr(err, errors.BadRequestCode))
}

func (s *controllerTestSuite) TestUpdateReschedulesOnCronChange() {
	id := s.create("update-cron", nil)
	policy, err := s.ctl.Get(s.Context(), id)
	s.Require().NoError(err)

	policy.Trigger.Cron = "0 0 3 * * *"
	s.scheduler.On("UnScheduleByVendor", mock.Anything, job.ScanPolicyVendorType, id).Return(nil).Once()
	s.scheduler.On("Schedule", mock.Anything, job.ScanPolicyVendorType, id, "", "0 0 3 * * *", SchedulerCallback,
		mock.Anything, mock.Anything).Return(int64(2), nil).Once()
	s.Require().NoError(s.ctl.Update(s.Context(), policy))

	s.scheduler.AssertExpectations(s.T())
}

func (s *controllerTestSuite) TestUpdateRollsBackStoredPolicyWhenRescheduleFails() {
	id := s.create("update-rollback", nil)
	policy, err := s.ctl.Get(s.Context(), id)
	s.Require().NoError(err)

	policy.Trigger.Cron = "0 0 3 * * *"
	s.scheduler.On("UnScheduleByVendor", mock.Anything, job.ScanPolicyVendorType, id).Return(nil).Once()
	s.scheduler.On("Schedule", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
		mock.Anything, mock.Anything).Return(int64(0), errors.New("jobservice is down")).Once()
	s.Error(s.ctl.Update(s.Context(), policy))

	stored, err := s.ctl.Get(s.Context(), id)
	s.Require().NoError(err)
	s.Equal(cron, stored.Trigger.Cron, "the policy update must be rolled back")
}

func (s *controllerTestSuite) TestUpdateWithoutScheduleChangeKeepsSchedule() {
	id := s.create("update-description", nil)
	policy, err := s.ctl.Get(s.Context(), id)
	s.Require().NoError(err)

	policy.Description = "changed"
	s.Require().NoError(s.ctl.Update(s.Context(), policy))
	s.scheduler.AssertNotCalled(s.T(), "UnScheduleByVendor", mock.Anything, mock.Anything, mock.Anything)
}

func (s *controllerTestSuite) TestUpdateDisableUnschedules() {
	id := s.create("update-disable", nil)
	policy, err := s.ctl.Get(s.Context(), id)
	s.Require().NoError(err)

	policy.Enabled = false
	s.scheduler.On("UnScheduleByVendor", mock.Anything, job.ScanPolicyVendorType, id).Return(nil).Once()
	s.Require().NoError(s.ctl.Update(s.Context(), policy))
	s.scheduler.AssertNumberOfCalls(s.T(), "Schedule", 1)
}

func (s *controllerTestSuite) TestUpdateOfAutoDisabledPolicyRemovesKeptSchedule() {
	id := s.create("update-auto-disabled", nil)
	policy, err := s.ctl.Get(s.Context(), id)
	s.Require().NoError(err)
	// the state a scheduled run that failed closed leaves: disabled, with the schedule kept
	policy.Enabled = false
	s.Require().NoError(scanpolicy.Mgr.Update(s.Context(), policy, "Enabled"))

	policy.Description = "still disabled"
	s.scheduler.On("UnScheduleByVendor", mock.Anything, job.ScanPolicyVendorType, id).Return(nil).Once()
	s.Require().NoError(s.ctl.Update(s.Context(), policy))
	s.scheduler.AssertExpectations(s.T())
	s.scheduler.AssertNumberOfCalls(s.T(), "Schedule", 1)
}

func (s *controllerTestSuite) TestUpdateOfManualPolicyDoesNotUnschedule() {
	policy := s.newPolicy("update-manual", nil, &model.Trigger{Type: model.TriggerTypeManual})
	id, err := s.ctl.Create(s.Context(), policy)
	s.Require().NoError(err)

	policy.ID = id
	policy.Enabled = false
	s.Require().NoError(s.ctl.Update(s.Context(), policy))
	s.scheduler.AssertNotCalled(s.T(), "UnScheduleByVendor", mock.Anything, mock.Anything, mock.Anything)
}

func (s *controllerTestSuite) TestDeleteConflictsWithRunningExecution() {
	id := s.create("delete-running", nil)
	running := &task.Execution{ID: 7, Status: job.RunningStatus.String(), StartTime: time.Now()}
	s.execMgr.On("List", mock.Anything, mock.Anything).Return([]*task.Execution{running}, nil)
	s.scanCtl.On("IsSubmitting", mock.Anything, int64(7)).Return(true)

	err := s.ctl.Delete(s.Context(), id, false)
	s.True(errors.IsConflictErr(err))

	s.scanCtl.On("StopScanAll", mock.Anything, int64(7), false).Return(nil).Once()
	s.scheduler.On("UnScheduleByVendor", mock.Anything, job.ScanPolicyVendorType, id).Return(nil).Once()
	s.Require().NoError(s.ctl.Delete(s.Context(), id, true))

	_, err = s.ctl.Get(s.Context(), id)
	s.True(errors.IsNotFoundErr(err))
	s.scanCtl.AssertExpectations(s.T())
}

func (s *controllerTestSuite) TestUnscheduleRejectsZeroID() {
	s.Error(s.ctl.unschedule(s.Context(), 0))
	s.scheduler.AssertNotCalled(s.T(), "UnScheduleByVendor", mock.Anything, mock.Anything, mock.Anything)
}

func (s *controllerTestSuite) TestExecuteConflictsWhileRunning() {
	id := s.create("execute-running", nil)
	running := &task.Execution{ID: 7, Status: job.RunningStatus.String(), StartTime: time.Now()}
	s.execMgr.On("List", mock.Anything, mock.Anything).Return([]*task.Execution{running}, nil)
	s.scanCtl.On("IsSubmitting", mock.Anything, int64(7)).Return(false)
	s.taskMgr.On("Count", mock.Anything, mock.Anything).Return(int64(3), nil)

	_, err := s.ctl.Execute(s.Context(), id, task.ExecutionTriggerManual)
	s.True(errors.IsConflictErr(err))
}

func (s *controllerTestSuite) TestExecuteConflictsWhileSubmitting() {
	id := s.create("execute-submitting", nil)
	// the first submitted jobs already finished, so the status refreshed from them is final
	done := &task.Execution{ID: 7, Status: job.SuccessStatus.String(), StartTime: time.Now()}
	s.execMgr.On("List", mock.Anything, mock.Anything).Return([]*task.Execution{done}, nil).Once()
	s.scanCtl.On("IsSubmitting", mock.Anything, int64(7)).Return(true)

	_, err := s.ctl.Execute(s.Context(), id, task.ExecutionTriggerManual)
	s.True(errors.IsConflictErr(err))
}

func (s *controllerTestSuite) TestExecuteSerializesRuns() {
	id := s.create("execute-serialized", nil)
	var started atomic.Bool
	s.execMgr.On("List", mock.Anything, mock.Anything).Return(func(context.Context, *q.Query) ([]*task.Execution, error) {
		if started.Load() {
			return []*task.Execution{{ID: 8, Status: job.RunningStatus.String()}}, nil
		}
		return nil, nil
	})
	s.scanCtl.On("IsSubmitting", mock.Anything, int64(8)).Return(true)
	// the first run holds the policy lock while it starts
	s.scanCtl.On("ScanArtifacts", mock.Anything, job.ScanPolicyVendorType, id, task.ExecutionTriggerManual,
		mock.Anything, mock.Anything, mock.Anything).Run(func(mock.Arguments) {
		time.Sleep(200 * time.Millisecond)
		started.Store(true)
	}).Return(int64(8), nil).Once()

	errs := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := s.ctl.Execute(orm.Context(), id, task.ExecutionTriggerManual)
			errs <- err
		}()
	}
	first, second := <-errs, <-errs
	s.True((first == nil) != (second == nil), "exactly one run starts: %v, %v", first, second)
	if first != nil {
		s.True(errors.IsConflictErr(first))
	} else {
		s.True(errors.IsConflictErr(second))
	}
}

func (s *controllerTestSuite) TestExecuteSkipsDisabledScheduledRun() {
	id := s.create("execute-disabled", nil)
	policy, err := s.ctl.Get(s.Context(), id)
	s.Require().NoError(err)
	policy.Enabled = false
	s.Require().NoError(scanpolicy.Mgr.Update(s.Context(), policy, "Enabled"))

	_, err = s.ctl.Execute(s.Context(), id, task.ExecutionTriggerSchedule)
	s.True(errors.IsConflictErr(err), "a schedule fired before the policy was disabled does not run")
}

func (s *controllerTestSuite) TestExecuteRejectsDisabledPolicy() {
	id := s.create("execute-disabled-manual", nil)
	policy, err := s.ctl.Get(s.Context(), id)
	s.Require().NoError(err)
	policy.Enabled = false
	s.Require().NoError(scanpolicy.Mgr.Update(s.Context(), policy, "Enabled"))

	_, err = s.ctl.Execute(s.Context(), id, task.ExecutionTriggerManual)
	s.True(errors.IsErr(err, errors.PreconditionCode), "a disabled policy cannot be run now")
	s.execMgr.AssertNotCalled(s.T(), "Create", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	s.scanCtl.AssertNotCalled(s.T(), "ScanArtifacts", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func (s *controllerTestSuite) TestExecuteIgnoresInterruptedRun() {
	id := s.create("execute-interrupted", nil)
	interrupted := &task.Execution{ID: 7, Status: job.RunningStatus.String(), StartTime: time.Now().Add(-time.Hour)}
	s.execMgr.On("List", mock.Anything, mock.Anything).Return([]*task.Execution{interrupted}, nil)
	s.scanCtl.On("IsSubmitting", mock.Anything, int64(7)).Return(false)
	s.taskMgr.On("Count", mock.Anything, mock.Anything).Return(int64(0), nil)
	s.scanCtl.On("ScanArtifacts", mock.Anything, job.ScanPolicyVendorType, id, task.ExecutionTriggerManual,
		mock.Anything, mock.Anything, mock.Anything).Return(int64(8), nil).Once()

	executionID, err := s.ctl.Execute(s.Context(), id, task.ExecutionTriggerManual)
	s.Require().NoError(err)
	s.Equal(int64(8), executionID)
}

func (s *controllerTestSuite) TestExecuteScansRemainingProjects() {
	id := s.create("execute-partial", &model.Filters{ProjectIDs: []int64{1, 2}})
	s.execMgr.On("List", mock.Anything, mock.Anything).Return(nil, nil)
	s.projectMgr.On("Get", mock.Anything, int64(1)).Return(&projectmodel.Project{ProjectID: 1}, nil)
	s.projectMgr.On("Get", mock.Anything, int64(2)).Return(nil, errors.NotFoundError(nil))

	var query *q.Query
	var extra map[string]any
	s.scanCtl.On("ScanArtifacts", mock.Anything, job.ScanPolicyVendorType, id, task.ExecutionTriggerManual,
		mock.Anything, mock.Anything, mock.Anything).Return(int64(8), nil).Run(func(args mock.Arguments) {
		query = args.Get(4).(*q.Query)
		extra = args.Get(6).(map[string]any)
	}).Once()

	_, err := s.ctl.Execute(s.Context(), id, task.ExecutionTriggerManual)
	s.Require().NoError(err)
	s.Equal(scan.Summary{MissingRefs: missingRefs{ProjectIDs: []int64{2}}}, extra[scan.SummaryAttr])
	projects := query.Keywords["ProjectID"].(*q.OrList)
	s.Equal([]any{int64(1)}, projects.Values, "deleted projects are dropped, never widened")
}

func (s *controllerTestSuite) TestExecuteFailsClosedWhenAllProjectsAreDeleted() {
	id := s.create("execute-no-project", &model.Filters{ProjectIDs: []int64{2}})
	s.execMgr.On("List", mock.Anything, mock.Anything).Return(nil, nil)
	s.projectMgr.On("Get", mock.Anything, int64(2)).Return(&projectmodel.Project{ProjectID: 2, Deleted: true}, nil)
	s.assertFailsClosed(id, task.ExecutionTriggerManual)
}

func (s *controllerTestSuite) TestExecuteFailsClosedWhenALabelIsDeleted() {
	id := s.create("execute-no-label", &model.Filters{LabelIDs: []int64{3, 4}})
	s.execMgr.On("List", mock.Anything, mock.Anything).Return(nil, nil)
	s.labelMgr.On("Get", mock.Anything, int64(3)).Return(&labelmodel.Label{ID: 3}, nil)
	s.labelMgr.On("Get", mock.Anything, int64(4)).Return(nil, errors.NotFoundError(nil))
	s.assertFailsClosed(id, task.ExecutionTriggerSchedule)
}

// assertFailsClosed runs the policy and checks that it is disabled without a scan. Only a run
// outside the schedule trigger removes the schedule, see failClosed.
func (s *controllerTestSuite) assertFailsClosed(id int64, trigger string) {
	// the summary of the run lists the deleted references
	withMissingRefs := testifymock.MatchedBy(func(extra map[string]any) bool {
		summary, ok := extra[scan.SummaryAttr].(scan.Summary)
		return ok && summary.MissingRefs != nil
	})
	s.execMgr.On("Create", mock.Anything, job.ScanPolicyVendorType, id, trigger, withMissingRefs).Return(int64(9), nil).Once()
	s.execMgr.On("MarkError", mock.Anything, int64(9), mock.Anything).Return(nil).Once()
	if trigger != task.ExecutionTriggerSchedule {
		s.scheduler.On("UnScheduleByVendor", mock.Anything, job.ScanPolicyVendorType, id).Return(nil).Once()
	}

	executionID, err := s.ctl.Execute(s.Context(), id, trigger)
	s.Require().NoError(err)
	s.Equal(int64(9), executionID)

	s.scanCtl.AssertNotCalled(s.T(), "ScanArtifacts", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	policy, err := s.ctl.Get(s.Context(), id)
	s.Require().NoError(err)
	s.False(policy.Enabled, "the policy is disabled")
	s.execMgr.AssertExpectations(s.T())
	s.scheduler.AssertExpectations(s.T())
	if trigger == task.ExecutionTriggerSchedule {
		s.scheduler.AssertNotCalled(s.T(), "UnScheduleByVendor", mock.Anything, mock.Anything, mock.Anything)
	}
}

func (s *controllerTestSuite) TestExecuteWithNoMatchingRepository() {
	id := s.create("execute-no-repo", &model.Filters{Repository: "team-a/**"})
	s.execMgr.On("List", mock.Anything, mock.Anything).Return(nil, nil)
	s.repoMgr.On("List", mock.Anything, mock.Anything).Return([]*repomodel.RepoRecord{{RepositoryID: 1, Name: "library/team-b/app"}}, nil)
	withSummary := testifymock.MatchedBy(func(extra map[string]any) bool {
		_, ok := extra[scan.SummaryAttr].(scan.Summary)
		return ok
	})
	s.execMgr.On("Create", mock.Anything, job.ScanPolicyVendorType, id, task.ExecutionTriggerManual, withSummary).Return(int64(9), nil).Once()
	s.execMgr.On("MarkDone", mock.Anything, int64(9), mock.Anything).Return(nil).Once()

	_, err := s.ctl.Execute(s.Context(), id, task.ExecutionTriggerManual)
	s.Require().NoError(err)
	s.scanCtl.AssertNotCalled(s.T(), "ScanArtifacts", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func (s *controllerTestSuite) TestResolvePushesMatchingRepositoriesDown() {
	s.repoMgr.On("List", mock.Anything, mock.Anything).Return([]*repomodel.RepoRecord{
		{RepositoryID: 1, Name: "library/team-a/app"},
		{RepositoryID: 2, Name: "library/team-b/app"},
	}, nil)

	sel, err := s.ctl.resolve(s.Context(), &model.Filters{Repository: "team-a/**"}, time.Now())
	s.Require().NoError(err)
	s.Equal([]any{int64(1)}, sel.query.Keywords["RepositoryID"].(*q.OrList).Values)
	s.Nil(sel.match)
}

func (s *controllerTestSuite) TestResolveKeepsPatternWhenEveryRepositoryMatches() {
	s.repoMgr.On("List", mock.Anything, mock.Anything).Return([]*repomodel.RepoRecord{
		{RepositoryID: 1, Name: "library/team-a/app"},
	}, nil)

	sel, err := s.ctl.resolve(s.Context(), &model.Filters{Repository: "team-a/**"}, time.Now())
	s.Require().NoError(err)
	s.NotContains(sel.query.Keywords, "RepositoryID")
	s.Require().NotNil(sel.match, "a repository created during the run is still matched against the pattern")

	ok, err := sel.match(s.Context(), &artifact.Artifact{Artifact: art.Artifact{ID: 2, RepositoryName: "library/team-b/app"}})
	s.NoError(err)
	s.False(ok)
}

func (s *controllerTestSuite) TestMatcherTags() {
	match := s.ctl.matcher("", "release-*")
	s.Require().NotNil(match)
	artifactWithID := func(id int64) *artifact.Artifact {
		return &artifact.Artifact{Artifact: art.Artifact{ID: id, RepositoryName: "library/app"}}
	}

	s.tagMgr.On("List", mock.Anything, q.New(q.KeyWords{"ArtifactID": int64(1)})).Return([]*tag.Tag{{Name: "release-1"}}, nil)
	s.tagMgr.On("List", mock.Anything, q.New(q.KeyWords{"ArtifactID": int64(2)})).Return(nil, nil)
	s.tagMgr.On("List", mock.Anything, q.New(q.KeyWords{"ArtifactID": int64(3)})).Return(nil, errors.New("db error"))

	ok, err := match(s.Context(), artifactWithID(1))
	s.NoError(err)
	s.True(ok)

	ok, err = match(s.Context(), artifactWithID(2))
	s.NoError(err)
	s.False(ok, "untagged artifacts never match a tag pattern")

	_, err = match(s.Context(), artifactWithID(3))
	s.Error(err, "a tag error ends the run instead of skipping the artifact")
}

func (s *controllerTestSuite) TestGetExecutionChecksOwnership() {
	s.execMgr.On("Get", mock.Anything, int64(5)).Return(&task.Execution{ID: 5, VendorType: job.ScanPolicyVendorType, VendorID: 1}, nil)
	s.execMgr.On("Get", mock.Anything, int64(6)).Return(&task.Execution{ID: 6, VendorType: job.ScanAllVendorType, VendorID: 1}, nil)

	_, err := s.ctl.GetExecution(s.Context(), 1, 5)
	s.NoError(err)

	_, err = s.ctl.GetExecution(s.Context(), 2, 5)
	s.True(errors.IsNotFoundErr(err), "an execution of another policy is not found")

	_, err = s.ctl.GetExecution(s.Context(), 1, 6)
	s.True(errors.IsNotFoundErr(err), "an execution of another vendor is not found")

	s.True(errors.IsNotFoundErr(s.ctl.StopExecution(s.Context(), 2, 5)))
	s.scanCtl.AssertNotCalled(s.T(), "StopScanAll", mock.Anything, mock.Anything, mock.Anything)
}

// fakeController runs scheduled triggers without a database.
type fakeController struct {
	Controller
	policy  *model.Policy
	getErr  error
	execErr error
	runs    int
}

func (f *fakeController) Get(context.Context, int64) (*model.Policy, error) {
	return f.policy, f.getErr
}

func (f *fakeController) Execute(context.Context, int64, string) (int64, error) {
	f.runs++
	return 1, f.execErr
}

func TestRunScheduled(t *testing.T) {
	scheduled := &model.Policy{ID: 1, Enabled: true, Trigger: &model.Trigger{Type: model.TriggerTypeScheduled, Cron: cron}}
	cases := []struct {
		name    string
		ctl     *fakeController
		wantErr bool
		runs    int
	}{
		{name: "runs a scheduled policy", ctl: &fakeController{policy: scheduled}, runs: 1},
		{name: "skips a deleted policy", ctl: &fakeController{getErr: errors.NotFoundError(nil)}},
		{name: "skips a disabled policy", ctl: &fakeController{policy: &model.Policy{ID: 1, Trigger: scheduled.Trigger}}},
		{name: "skips a manual policy", ctl: &fakeController{policy: &model.Policy{ID: 1, Enabled: true, Trigger: &model.Trigger{Type: model.TriggerTypeManual}}}},
		{name: "skips a running policy", ctl: &fakeController{policy: scheduled, execErr: errors.ConflictError(nil)}, runs: 1},
		{name: "skips a policy deleted before the run", ctl: &fakeController{policy: scheduled, execErr: errors.NotFoundError(nil)}, runs: 1},
		{name: "reports other errors", ctl: &fakeController{policy: scheduled, execErr: errors.New("db error")}, wantErr: true, runs: 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := runScheduled(context.Background(), c.ctl, `{"policy_id":1,"operator":"admin"}`)
			if (err != nil) != c.wantErr {
				t.Fatalf("got error %v, want error %v", err, c.wantErr)
			}
			if c.ctl.runs != c.runs {
				t.Fatalf("got %d runs, want %d", c.ctl.runs, c.runs)
			}
		})
	}
}
