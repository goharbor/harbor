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

package scan

import (
	"context"
	"encoding/json"

	"github.com/goharbor/harbor/src/common/secret"
	"github.com/goharbor/harbor/src/controller/artifact"
	"github.com/goharbor/harbor/src/controller/event/metadata"
	"github.com/goharbor/harbor/src/controller/event/operator"
	"github.com/goharbor/harbor/src/controller/robot"
	"github.com/goharbor/harbor/src/jobservice/job"
	"github.com/goharbor/harbor/src/lib/log"
	"github.com/goharbor/harbor/src/pkg/notification"
	v1 "github.com/goharbor/harbor/src/pkg/scan/rest/v1"
	"github.com/goharbor/harbor/src/pkg/scheduler"
	"github.com/goharbor/harbor/src/pkg/task"
)

const (
	// ScanAllCallback the scheduler callback name of the scan all
	ScanAllCallback = "scanAll"
)

var (
	artifactCtl = artifact.Ctl
	robotCtl    = robot.Ctl
	scanCtl     = DefaultController
	taskMgr     = task.Mgr
	execMgr     = task.ExecMgr
)

func init() {
	if err := scheduler.RegisterCallbackFunc(ScanAllCallback, scanAllCallback); err != nil {
		log.Fatalf("failed to register the callback for the scan all schedule, error %v", err)
	}

	// NOTE: the vendor type of execution for the scan job trigger by the scan all is VendorTypeScanAll
	if err := task.RegisterTaskStatusChangePostFunc(job.ScanAllVendorType, scanTaskStatusChange); err != nil {
		log.Fatalf("failed to register the task status change post for the scan all job, error %v", err)
	}

	// NOTE: the vendor type of execution for the scan job trigger by a scan policy is ScanPolicyVendorType
	if err := task.RegisterTaskStatusChangePostFunc(job.ScanPolicyVendorType, scanTaskStatusChange); err != nil {
		log.Fatalf("failed to register the task status change post for the scan policy job, error %v", err)
	}

	for _, vendorType := range []string{job.ScanAllVendorType, job.ScanPolicyVendorType} {
		if err := task.RegisterExecutionStatusChangePostFunc(vendorType, keepRunError); err != nil {
			log.Fatalf("failed to register the execution status change post for %s, error %v", vendorType, err)
		}
	}

	if err := task.RegisterTaskStatusChangePostFunc(job.ImageScanJobVendorType, scanTaskStatusChange); err != nil {
		log.Fatalf("failed to register the task status change post for the scan job, error %v", err)
	}
	if err := task.RegisterTaskStatusChangePostFunc(job.SBOMJobVendorType, scanTaskStatusChange); err != nil {
		log.Fatalf("failed to register the task status change post for the scan job, error %v", err)
	}
}

func scanAllCallback(ctx context.Context, param string) error {
	if param != "" {
		params := make(map[string]any)
		if err := json.Unmarshal([]byte(param), &params); err != nil {
			return err
		}

		if op, ok := params["operator"].(string); ok {
			ctx = context.WithValue(ctx, operator.ContextKey{}, op)
		}
	}

	_, err := scanCtl.ScanAll(ctx, task.ExecutionTriggerSchedule, true)
	return err
}

func scanTaskStatusChange(ctx context.Context, taskID int64, status string) (err error) {
	logger := log.G(ctx).WithFields(log.Fields{"task_id": taskID, "status": status})

	js := job.Status(status)

	if js.Final() {
		t, err := taskMgr.Get(ctx, taskID)
		if err != nil {
			return err
		}

		exec, err := execMgr.Get(ctx, t.ExecutionID)
		if err != nil {
			return err
		}

		robotID := getRobotID(t.ExtraAttrs)
		if robotID > 0 {
			if err := robotCtl.Delete(ctx, robotID, &robot.Option{Operator: secret.JobserviceUser}); err != nil {
				// Should not block the main flow, just logged
				logger.WithFields(log.Fields{"robot_id": robotID, "error": err}).Error("delete robot account failed")
			} else {
				logger.WithField("robot_id", robotID).Debug("Robot account for the scan task is removed")
			}
		}

		artifactID := getArtifactID(t.ExtraAttrs)
		if artifactID > 0 {
			art, err := artifactCtl.Get(ctx, artifactID, nil)
			if err != nil {
				logger.WithFields(log.Fields{"artifact_id": artifactID, "error": err}).Errorf("failed to get artifact")
			} else {
				e := &metadata.ScanImageMetaData{
					Artifact: &v1.Artifact{
						NamespaceID: art.ProjectID,
						Repository:  art.RepositoryName,
						Digest:      art.Digest,
						Tag:         getArtifactTag(t.ExtraAttrs),
						MimeType:    art.ManifestMediaType,
					},
					Status: status,
				}

				if operator, ok := exec.ExtraAttrs["operator"].(string); ok {
					e.Operator = operator
				}

				// extract ScanType if exist in ExtraAttrs
				if c, ok := exec.ExtraAttrs["enabled_capabilities"].(map[string]any); ok {
					if Type, ok := c["type"].(string); ok {
						e.ScanType = Type
					}
				}
				// fire event
				notification.AddEvent(ctx, e)
			}
		}
	}

	return nil
}

// keepRunError keeps a run that ended early in the Error status. Its status is refreshed
// from its tasks, which would report the partial run as a success once they all succeed.
func keepRunError(ctx context.Context, executionID int64, status string) error {
	if status != job.SuccessStatus.String() {
		return nil
	}
	execution, err := execMgr.Get(ctx, executionID)
	if err != nil {
		return err
	}
	summary, err := SummaryOf(execution)
	if err != nil {
		return err
	}
	if len(summary.Error) == 0 {
		return nil
	}
	return execMgr.MarkError(ctx, executionID, endedEarlyMessage(summary.TotalCount, summary.SubmitCount, summary.Error))
}
