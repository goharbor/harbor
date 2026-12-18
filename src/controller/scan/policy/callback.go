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
	"encoding/json"

	"github.com/goharbor/harbor/src/controller/event/operator"
	"github.com/goharbor/harbor/src/lib/errors"
	"github.com/goharbor/harbor/src/lib/log"
	"github.com/goharbor/harbor/src/pkg/scheduler"
	"github.com/goharbor/harbor/src/pkg/task"
)

// SchedulerCallback is the name of the scheduler callback that runs a scheduled scan policy.
const SchedulerCallback = "scanPolicy"

// TriggerParam is the parameter of the scheduler callback.
type TriggerParam struct {
	PolicyID int64  `json:"policy_id"`
	Operator string `json:"operator,omitempty"`
}

func init() {
	if err := scheduler.RegisterCallbackFunc(SchedulerCallback, callback); err != nil {
		log.Fatalf("failed to register the callback for the scan policy schedule, error %v", err)
	}
}

func callback(ctx context.Context, param string) error {
	return runScheduled(ctx, Ctl, param)
}

// runScheduled runs the policy of a schedule trigger. A trigger that must not start a run
// (the policy is gone, disabled, no longer scheduled, or already running) is skipped.
func runScheduled(ctx context.Context, ctl Controller, param string) error {
	p := &TriggerParam{}
	if err := json.Unmarshal([]byte(param), p); err != nil {
		return errors.Wrapf(err, "invalid scan policy trigger parameter %q", param)
	}
	if len(p.Operator) > 0 {
		ctx = context.WithValue(ctx, operator.ContextKey{}, p.Operator)
	}

	logger := log.G(ctx).WithField("scan_policy_id", p.PolicyID)
	policy, err := ctl.Get(ctx, p.PolicyID)
	if errors.IsNotFoundErr(err) {
		logger.Warning("skip the scheduled run, the scan policy is deleted")
		return nil
	}
	if err != nil {
		return err
	}
	if !policy.IsScheduled() {
		logger.Warning("skip the scheduled run, the scan policy is disabled or not scheduled")
		return nil
	}

	if _, err := ctl.Execute(ctx, p.PolicyID, task.ExecutionTriggerSchedule); err != nil {
		// already running, disabled since, or deleted since
		if errors.IsConflictErr(err) || errors.IsNotFoundErr(err) {
			logger.Infof("skip the scheduled run: %v", err)
			return nil
		}
		return err
	}
	return nil
}
