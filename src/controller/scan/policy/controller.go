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
	"github.com/goharbor/harbor/src/lib/orm"
	"github.com/goharbor/harbor/src/lib/q"
	"github.com/goharbor/harbor/src/pkg"
	"github.com/goharbor/harbor/src/pkg/label"
	"github.com/goharbor/harbor/src/pkg/project"
	"github.com/goharbor/harbor/src/pkg/repository"
	scanpolicy "github.com/goharbor/harbor/src/pkg/scan/policy"
	"github.com/goharbor/harbor/src/pkg/scan/policy/model"
	"github.com/goharbor/harbor/src/pkg/scheduler"
	"github.com/goharbor/harbor/src/pkg/tag"
	"github.com/goharbor/harbor/src/pkg/task"
)

// MaxPolicies is the maximum number of scan policies in a Harbor instance.
const MaxPolicies = 100

// Ctl is the default scan policy controller.
var Ctl = NewController()

// Controller manages scan policies, their schedules and their executions.
type Controller interface {
	// Create validates and stores the policy, and schedules it when it has a scheduled trigger.
	Create(ctx context.Context, policy *model.Policy) (int64, error)
	// Get returns the policy with the ID.
	Get(ctx context.Context, id int64) (*model.Policy, error)
	// Count returns the number of policies matching the query.
	Count(ctx context.Context, query *q.Query) (int64, error)
	// List returns the policies matching the query.
	List(ctx context.Context, query *q.Query) ([]*model.Policy, error)
	// Update validates and stores the whole policy, and reschedules it when its schedule changed.
	Update(ctx context.Context, policy *model.Policy) error
	// Delete unschedules and deletes the policy. A running execution makes it fail with a
	// conflict, unless force is set, which stops the execution first.
	Delete(ctx context.Context, id int64, force bool) error

	// Execute starts a run of the policy and returns its execution ID. It fails with a
	// precondition error when the policy is disabled, and with a conflict while another run
	// of the policy is in progress.
	Execute(ctx context.Context, id int64, trigger string) (int64, error)
	// CountExecutions returns the number of executions of the policy matching the query.
	CountExecutions(ctx context.Context, policyID int64, query *q.Query) (int64, error)
	// ListExecutions returns the executions of the policy matching the query.
	ListExecutions(ctx context.Context, policyID int64, query *q.Query) ([]*task.Execution, error)
	// GetExecution returns the execution, or a not found error when it is not an execution of the policy.
	GetExecution(ctx context.Context, policyID, executionID int64) (*task.Execution, error)
	// StopExecution stops the execution of the policy.
	StopExecution(ctx context.Context, policyID, executionID int64) error
}

// NewController creates a scan policy controller.
func NewController() Controller {
	return &controller{
		mgr:        scanpolicy.Mgr,
		scanCtl:    scan.DefaultController,
		scheduler:  scheduler.Sched,
		execMgr:    task.ExecMgr,
		taskMgr:    task.Mgr,
		projectMgr: pkg.ProjectMgr,
		repoMgr:    pkg.RepositoryMgr,
		labelMgr:   label.Mgr,
		tagMgr:     tag.Mgr,
	}
}

type controller struct {
	mgr        scanpolicy.Manager
	scanCtl    scan.Controller
	scheduler  scheduler.Scheduler
	execMgr    task.ExecutionManager
	taskMgr    task.Manager
	projectMgr project.Manager
	repoMgr    repository.Manager
	labelMgr   label.Manager
	tagMgr     tag.Manager
}

func (c *controller) Create(ctx context.Context, policy *model.Policy) (int64, error) {
	if policy == nil {
		return 0, errors.BadRequestError(nil).WithMessage("empty scan policy")
	}
	if err := policy.Validate(); err != nil {
		return 0, err
	}
	if len(policy.Creator) == 0 {
		policy.Creator = operator.FromContext(ctx)
	}

	var id int64
	err := orm.WithTransaction(func(ctx context.Context) error {
		count, err := c.mgr.Count(ctx, nil)
		if err != nil {
			return err
		}
		if count >= MaxPolicies {
			return errors.BadRequestError(nil).WithMessagef("the maximum number of scan policies (%d) is reached", MaxPolicies)
		}

		if id, err = c.mgr.Create(ctx, policy); err != nil {
			return err
		}
		policy.ID = id
		// a failed schedule rolls back the created policy
		return c.schedule(ctx, policy)
	})(ctx)
	if err != nil {
		return 0, err
	}
	return id, nil
}

func (c *controller) Get(ctx context.Context, id int64) (*model.Policy, error) {
	return c.mgr.Get(ctx, id)
}

func (c *controller) Count(ctx context.Context, query *q.Query) (int64, error) {
	return c.mgr.Count(ctx, query)
}

func (c *controller) List(ctx context.Context, query *q.Query) ([]*model.Policy, error) {
	return c.mgr.List(ctx, query)
}

func (c *controller) Update(ctx context.Context, policy *model.Policy) error {
	if policy == nil {
		return errors.BadRequestError(nil).WithMessage("empty scan policy")
	}
	if err := policy.Validate(); err != nil {
		return err
	}

	return orm.WithTransaction(func(ctx context.Context) error {
		// serialized with runs and deletions of the policy
		if err := c.mgr.Lock(ctx, policy.ID); err != nil {
			return err
		}
		current, err := c.mgr.Get(ctx, policy.ID)
		if err != nil {
			return err
		}
		// the creator and creation time are kept from the stored policy
		policy.Creator = current.Creator
		policy.CreationTime = current.CreationTime
		policy.UpdateTime = time.Now()
		if err := c.mgr.Update(ctx, policy, "Name", "Description", "Enabled", "FiltersStr", "TriggerStr", "UpdateTime"); err != nil {
			return err
		}

		if !scheduleChanged(current, policy) {
			return nil
		}
		// a failed reschedule rolls back the stored policy and schedule, but not the stop of the
		// periodic job done by the unschedule, as in the other scheduled Harbor resources
		if err := c.unschedule(ctx, policy.ID); err != nil {
			return err
		}
		return c.schedule(ctx, policy)
	})(ctx)
}

func (c *controller) Delete(ctx context.Context, id int64, force bool) error {
	return orm.WithTransaction(func(ctx context.Context) error {
		// serialized with runs of the policy, so a run cannot start unseen during the deletion
		if err := c.mgr.Lock(ctx, id); err != nil {
			return err
		}

		running, err := c.runningExecution(ctx, id)
		if err != nil {
			return err
		}
		if running != nil {
			if !force {
				return errors.ConflictError(nil).WithMessagef("scan policy %d has a running execution %d, stop it first or force the deletion", id, running.ID)
			}
			if err := c.scanCtl.StopScanAll(ctx, running.ID, false); err != nil {
				return err
			}
		}

		if err := c.unschedule(ctx, id); err != nil {
			return err
		}
		// the executions are kept, as their tasks may own the current scan reports of artifacts;
		// the execution sweeper removes all of them but the latest one
		return c.mgr.Delete(ctx, id)
	})(ctx)
}

// scheduleChanged reports whether the stored schedule of the policy must be replaced.
func scheduleChanged(current, updated *model.Policy) bool {
	if updated.IsScheduled() {
		return !current.IsScheduled() || current.Trigger.Cron != updated.Trigger.Cron
	}
	// a stored scheduled trigger may still hold a schedule even when the policy is disabled:
	// a scheduled run that fails closed disables the policy but keeps the schedule, see failClosed
	return current.Trigger != nil && current.Trigger.Type == model.TriggerTypeScheduled
}

// schedule creates the schedule of the policy when it is enabled with a scheduled trigger.
func (c *controller) schedule(ctx context.Context, policy *model.Policy) error {
	if !policy.IsScheduled() {
		return nil
	}
	params := &TriggerParam{PolicyID: policy.ID, Operator: operator.FromContext(ctx)}
	_, err := c.scheduler.Schedule(ctx, job.ScanPolicyVendorType, policy.ID, "", policy.Trigger.Cron, SchedulerCallback, params, nil)
	return err
}

// unschedule removes the schedule of the policy, if any.
func (c *controller) unschedule(ctx context.Context, id int64) error {
	// UnScheduleByVendor treats ID 0 as "every policy", so never pass it
	if id <= 0 {
		return errors.Errorf("invalid scan policy ID %d", id)
	}
	return c.scheduler.UnScheduleByVendor(ctx, job.ScanPolicyVendorType, id)
}
