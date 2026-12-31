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
	"time"

	"github.com/goharbor/harbor/src/controller/event/operator"
	"github.com/goharbor/harbor/src/controller/scan"
	"github.com/goharbor/harbor/src/jobservice/job"
	"github.com/goharbor/harbor/src/lib/errors"
	"github.com/goharbor/harbor/src/lib/log"
	"github.com/goharbor/harbor/src/lib/orm"
	"github.com/goharbor/harbor/src/lib/q"
	"github.com/goharbor/harbor/src/pkg/scan/policy/model"
	"github.com/goharbor/harbor/src/pkg/task"
)

const (
	extraPolicyName = "policy_name"
	extraOperator   = "operator"
)

func (c *controller) Execute(ctx context.Context, id int64, trigger string) (int64, error) {
	var executionID int64
	err := orm.WithTransaction(func(ctx context.Context) error {
		// lock the policy row, so concurrent runs of the policy (cron and run now) are serialized
		if err := c.mgr.Lock(ctx, id); err != nil {
			return err
		}
		policy, err := c.mgr.Get(ctx, id)
		if err != nil {
			return err
		}
		// checked again under the lock: the policy may have been disabled since the schedule fired
		if trigger == task.ExecutionTriggerSchedule && !policy.IsScheduled() {
			return errors.ConflictError(nil).WithMessagef("scan policy %d is not scheduled", id)
		}
		if !policy.Enabled {
			return errors.New(nil).WithCode(errors.PreconditionCode).WithMessagef("scan policy %d is disabled", id)
		}

		running, err := c.runningExecution(ctx, id)
		if err != nil {
			return err
		}
		if running != nil {
			return errors.ConflictError(nil).WithMessagef("scan policy %d is already running in execution %d", id, running.ID)
		}

		executionID, err = c.start(ctx, policy, trigger)
		return err
	})(ctx)
	if err != nil {
		return 0, err
	}
	return executionID, nil
}

// start resolves the filters of the policy and starts its execution.
func (c *controller) start(ctx context.Context, policy *model.Policy, trigger string) (int64, error) {
	extra := map[string]any{extraPolicyName: policy.Name}
	if op := operator.FromContext(ctx); len(op) > 0 {
		extra[extraOperator] = op
	}

	sel, err := c.resolve(ctx, policy.Filters, time.Now())
	if err != nil {
		var refErr *referenceError
		if !errors.As(err, &refErr) {
			return 0, err
		}
		extra[scan.SummaryAttr] = scan.Summary{MissingRefs: refErr.missing}
		return c.failClosed(ctx, policy, trigger, extra, refErr)
	}
	summary := scan.Summary{}
	if !sel.missing.empty() {
		summary.MissingRefs = sel.missing
	}

	if sel.matchesNothing {
		// the run ends here, so its summary is final
		extra[scan.SummaryAttr] = summary
		executionID, err := c.execMgr.Create(ctx, job.ScanPolicyVendorType, policy.ID, trigger, extra)
		if err != nil {
			return 0, err
		}
		return executionID, c.execMgr.MarkDone(ctx, executionID, "no artifact matches the policy filters")
	}

	// the scan controller records the counts once the scans are submitted, and keeps the
	// missing references recorded here
	if summary.MissingRefs != nil {
		extra[scan.SummaryAttr] = summary
	}
	return c.scanCtl.ScanArtifacts(ctx, job.ScanPolicyVendorType, policy.ID, trigger, sel.query, sel.match, extra)
}

// failClosed records an Error execution for a run whose referenced projects or labels are
// gone in a way that would widen its selection, and disables the policy.
//
// A scheduled run keeps its schedule: unscheduling stops the periodic job and waits for it,
// which must not happen inside the schedule's own trigger. The disabled policy skips the
// later triggers, and its next update or deletion replaces or removes the schedule.
func (c *controller) failClosed(ctx context.Context, policy *model.Policy, trigger string, extra map[string]any, cause error) (int64, error) {
	executionID, err := c.execMgr.Create(ctx, job.ScanPolicyVendorType, policy.ID, trigger, extra)
	if err != nil {
		return 0, err
	}
	if err := c.execMgr.MarkError(ctx, executionID, cause.Error()+", the policy is disabled"); err != nil {
		return 0, err
	}

	log.G(ctx).Warningf("scan policy %d is disabled: %v", policy.ID, cause)
	policy.Enabled = false
	policy.UpdateTime = time.Now()
	if err := c.mgr.Update(ctx, policy, "Enabled", "UpdateTime"); err != nil {
		return 0, err
	}
	if trigger != task.ExecutionTriggerSchedule {
		if err := c.unschedule(ctx, policy.ID); err != nil {
			return 0, err
		}
	}
	return executionID, nil
}

// runningExecution returns the execution of the policy that is in progress, if any.
//
// An execution is in progress while its scan jobs are still being submitted, whatever its
// status, or while it is Running with submitted tasks. A Running execution without tasks
// that is no longer submitting was interrupted, for example by a core restart.
func (c *controller) runningExecution(ctx context.Context, policyID int64) (*task.Execution, error) {
	keywords := q.KeyWords{"VendorType": job.ScanPolicyVendorType, "VendorID": policyID}
	newest := []*q.Sort{q.NewSort("StartTime", true)}
	// the latest execution may still be submitting with a final status refreshed from its first tasks
	latest, err := c.execMgr.List(ctx, &q.Query{Keywords: keywords, Sorts: newest, PageNumber: 1, PageSize: 1})
	if err != nil {
		return nil, err
	}
	for _, execution := range latest {
		if c.scanCtl.IsSubmitting(ctx, execution.ID) {
			return execution, nil
		}
	}

	runningKeywords := q.KeyWords{"Status": job.RunningStatus.String()}
	for k, v := range keywords {
		runningKeywords[k] = v
	}
	running, err := c.execMgr.List(ctx, &q.Query{Keywords: runningKeywords, Sorts: newest})
	if err != nil {
		return nil, err
	}
	for _, execution := range running {
		if c.scanCtl.IsSubmitting(ctx, execution.ID) {
			return execution, nil
		}
		count, err := c.taskMgr.Count(ctx, q.New(q.KeyWords{"ExecutionID": execution.ID}))
		if err != nil {
			return nil, err
		}
		if count > 0 {
			return execution, nil
		}
	}
	return nil, nil
}

func (c *controller) CountExecutions(ctx context.Context, policyID int64, query *q.Query) (int64, error) {
	return c.execMgr.Count(ctx, policyExecutions(policyID, query))
}

func (c *controller) ListExecutions(ctx context.Context, policyID int64, query *q.Query) ([]*task.Execution, error) {
	return c.execMgr.List(ctx, policyExecutions(policyID, query))
}

func (c *controller) GetExecution(ctx context.Context, policyID, executionID int64) (*task.Execution, error) {
	execution, err := c.execMgr.Get(ctx, executionID)
	if err != nil {
		return nil, err
	}
	// an execution of another vendor or another policy is reported as missing
	if execution.VendorType != job.ScanPolicyVendorType || execution.VendorID != policyID {
		return nil, errors.NotFoundError(nil).WithMessagef("execution %d of scan policy %d not found", executionID, policyID)
	}
	return execution, nil
}

func (c *controller) StopExecution(ctx context.Context, policyID, executionID int64) error {
	if _, err := c.GetExecution(ctx, policyID, executionID); err != nil {
		return err
	}
	return c.scanCtl.StopScanAll(ctx, executionID, false)
}

// policyExecutions scopes the query to the executions of the policy.
func policyExecutions(policyID int64, query *q.Query) *q.Query {
	query = q.MustClone(query)
	query.Keywords["VendorType"] = job.ScanPolicyVendorType
	query.Keywords["VendorID"] = policyID
	return query
}
