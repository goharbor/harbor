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
	"fmt"
	"strings"

	"github.com/go-openapi/runtime/middleware"
	"github.com/go-openapi/strfmt"

	"github.com/goharbor/harbor/src/common/rbac"
	"github.com/goharbor/harbor/src/controller/scan/policy"
	"github.com/goharbor/harbor/src/controller/scanner"
	"github.com/goharbor/harbor/src/jobservice/job"
	"github.com/goharbor/harbor/src/lib/errors"
	"github.com/goharbor/harbor/src/pkg/scan/policy/model"
	"github.com/goharbor/harbor/src/pkg/task"
	"github.com/goharbor/harbor/src/server/v2.0/models"
	operation "github.com/goharbor/harbor/src/server/v2.0/restapi/operations/scan_policy"
)

func newScanPolicyAPI() *scanPolicyAPI {
	return &scanPolicyAPI{
		policyCtl:  policy.Ctl,
		scannerCtl: scanner.DefaultController,
	}
}

type scanPolicyAPI struct {
	BaseAPI
	policyCtl  policy.Controller
	scannerCtl scanner.Controller
}

func (s *scanPolicyAPI) Prepare(_ context.Context, _ string, _ any) middleware.Responder {
	return nil
}

func (s *scanPolicyAPI) ListScanPolicies(ctx context.Context, params operation.ListScanPoliciesParams) middleware.Responder {
	if err := s.RequireSystemAccess(ctx, rbac.ActionList, rbac.ResourceScanPolicy); err != nil {
		return s.SendError(ctx, err)
	}
	query, err := s.BuildQuery(ctx, params.Q, params.Sort, params.Page, params.PageSize)
	if err != nil {
		return s.SendError(ctx, err)
	}
	total, err := s.policyCtl.Count(ctx, query)
	if err != nil {
		return s.SendError(ctx, err)
	}
	policies, err := s.policyCtl.List(ctx, query)
	if err != nil {
		return s.SendError(ctx, err)
	}

	payload := make([]*models.ScanPolicy, 0, len(policies))
	for _, p := range policies {
		payload = append(payload, toScanPolicyPayload(p))
	}
	return operation.NewListScanPoliciesOK().WithPayload(payload).WithXTotalCount(total).
		WithLink(s.Links(ctx, params.HTTPRequest.URL, total, query.PageNumber, query.PageSize).String())
}

func (s *scanPolicyAPI) CreateScanPolicy(ctx context.Context, params operation.CreateScanPolicyParams) middleware.Responder {
	if err := s.RequireSystemAccess(ctx, rbac.ActionCreate, rbac.ResourceScanPolicy); err != nil {
		return s.SendError(ctx, err)
	}
	p := toScanPolicy(params.Policy)
	if err := s.requireScannerToSchedule(ctx, p); err != nil {
		return s.SendError(ctx, err)
	}
	id, err := s.policyCtl.Create(ctx, p)
	if err != nil {
		return s.SendError(ctx, err)
	}
	location := fmt.Sprintf("%s/%d", strings.TrimSuffix(params.HTTPRequest.URL.Path, "/"), id)
	return operation.NewCreateScanPolicyCreated().WithLocation(location)
}

func (s *scanPolicyAPI) GetScanPolicy(ctx context.Context, params operation.GetScanPolicyParams) middleware.Responder {
	if err := s.RequireSystemAccess(ctx, rbac.ActionRead, rbac.ResourceScanPolicy); err != nil {
		return s.SendError(ctx, err)
	}
	p, err := s.policyCtl.Get(ctx, params.ScanPolicyID)
	if err != nil {
		return s.SendError(ctx, err)
	}
	return operation.NewGetScanPolicyOK().WithPayload(toScanPolicyPayload(p))
}

func (s *scanPolicyAPI) UpdateScanPolicy(ctx context.Context, params operation.UpdateScanPolicyParams) middleware.Responder {
	if err := s.RequireSystemAccess(ctx, rbac.ActionUpdate, rbac.ResourceScanPolicy); err != nil {
		return s.SendError(ctx, err)
	}
	p := toScanPolicy(params.Policy)
	p.ID = params.ScanPolicyID
	current, err := s.policyCtl.Get(ctx, p.ID)
	if err != nil {
		return s.SendError(ctx, err)
	}
	// only an update that turns the schedule on starts scans, other edits work without a scanner
	if !current.IsScheduled() {
		if err := s.requireScannerToSchedule(ctx, p); err != nil {
			return s.SendError(ctx, err)
		}
	}
	if err := s.policyCtl.Update(ctx, p); err != nil {
		return s.SendError(ctx, err)
	}
	return operation.NewUpdateScanPolicyOK()
}

func (s *scanPolicyAPI) DeleteScanPolicy(ctx context.Context, params operation.DeleteScanPolicyParams) middleware.Responder {
	if err := s.RequireSystemAccess(ctx, rbac.ActionDelete, rbac.ResourceScanPolicy); err != nil {
		return s.SendError(ctx, err)
	}
	force := params.Force != nil && *params.Force
	if err := s.policyCtl.Delete(ctx, params.ScanPolicyID, force); err != nil {
		return s.SendError(ctx, err)
	}
	return operation.NewDeleteScanPolicyOK()
}

func (s *scanPolicyAPI) ExecuteScanPolicy(ctx context.Context, params operation.ExecuteScanPolicyParams) middleware.Responder {
	if err := s.RequireSystemAccess(ctx, rbac.ActionCreate, rbac.ResourceScanPolicy); err != nil {
		return s.SendError(ctx, err)
	}
	if err := requireDefaultScanner(ctx, s.scannerCtl); err != nil {
		return s.SendError(ctx, err)
	}
	executionID, err := s.policyCtl.Execute(ctx, params.ScanPolicyID, task.ExecutionTriggerManual)
	if err != nil {
		return s.SendError(ctx, err)
	}
	location := fmt.Sprintf("%s/%d", strings.TrimSuffix(params.HTTPRequest.URL.Path, "/"), executionID)
	return operation.NewExecuteScanPolicyCreated().WithLocation(location)
}

func (s *scanPolicyAPI) ListScanPolicyExecutions(ctx context.Context, params operation.ListScanPolicyExecutionsParams) middleware.Responder {
	if err := s.RequireSystemAccess(ctx, rbac.ActionList, rbac.ResourceScanPolicy); err != nil {
		return s.SendError(ctx, err)
	}
	// the executions of a deleted policy are not listed
	if _, err := s.policyCtl.Get(ctx, params.ScanPolicyID); err != nil {
		return s.SendError(ctx, err)
	}
	query, err := s.BuildQuery(ctx, params.Q, params.Sort, params.Page, params.PageSize)
	if err != nil {
		return s.SendError(ctx, err)
	}
	total, err := s.policyCtl.CountExecutions(ctx, params.ScanPolicyID, query)
	if err != nil {
		return s.SendError(ctx, err)
	}
	executions, err := s.policyCtl.ListExecutions(ctx, params.ScanPolicyID, query)
	if err != nil {
		return s.SendError(ctx, err)
	}

	payload := make([]*models.Execution, 0, len(executions))
	for _, execution := range executions {
		p, err := convertExecutionToPayload(execution)
		if err != nil {
			return s.SendError(ctx, err)
		}
		payload = append(payload, p)
	}
	return operation.NewListScanPolicyExecutionsOK().WithPayload(payload).WithXTotalCount(total).
		WithLink(s.Links(ctx, params.HTTPRequest.URL, total, query.PageNumber, query.PageSize).String())
}

func (s *scanPolicyAPI) GetScanPolicyExecution(ctx context.Context, params operation.GetScanPolicyExecutionParams) middleware.Responder {
	if err := s.RequireSystemAccess(ctx, rbac.ActionRead, rbac.ResourceScanPolicy); err != nil {
		return s.SendError(ctx, err)
	}
	execution, err := s.policyCtl.GetExecution(ctx, params.ScanPolicyID, params.ExecutionID)
	if err != nil {
		return s.SendError(ctx, err)
	}
	payload, err := convertExecutionToPayload(execution)
	if err != nil {
		return s.SendError(ctx, err)
	}
	return operation.NewGetScanPolicyExecutionOK().WithPayload(payload)
}

func (s *scanPolicyAPI) StopScanPolicyExecution(ctx context.Context, params operation.StopScanPolicyExecutionParams) middleware.Responder {
	if err := s.RequireSystemAccess(ctx, rbac.ActionStop, rbac.ResourceScanPolicy); err != nil {
		return s.SendError(ctx, err)
	}
	if params.Execution == nil || params.Execution.Status != job.StoppedStatus.String() {
		return s.SendError(ctx, errors.BadRequestError(nil).WithMessagef("only the status %s is supported", job.StoppedStatus.String()))
	}
	if err := s.policyCtl.StopExecution(ctx, params.ScanPolicyID, params.ExecutionID); err != nil {
		return s.SendError(ctx, err)
	}
	return operation.NewStopScanPolicyExecutionOK()
}

// requireScannerToSchedule requires a default scanner for a policy that will be scheduled.
func (s *scanPolicyAPI) requireScannerToSchedule(ctx context.Context, p *model.Policy) error {
	if !p.IsScheduled() {
		return nil
	}
	return requireDefaultScanner(ctx, s.scannerCtl)
}

func toScanPolicy(p *models.ScanPolicy) *model.Policy {
	if p == nil {
		return &model.Policy{}
	}
	result := &model.Policy{
		Name:        p.Name,
		Description: p.Description,
		Enabled:     p.Enabled,
		Filters:     &model.Filters{},
	}
	if f := p.Filters; f != nil {
		result.Filters = &model.Filters{
			ProjectIDs:       f.ProjectIds,
			Repository:       f.Repository,
			Tag:              f.Tag,
			LabelIDs:         f.LabelIds,
			PushedWithinDays: int(f.PushedWithinDays),
			PulledWithinDays: int(f.PulledWithinDays),
		}
	}
	if t := p.Trigger; t != nil {
		result.Trigger = &model.Trigger{Type: t.Type, Cron: t.Cron}
	}
	return result
}

func toScanPolicyPayload(p *model.Policy) *models.ScanPolicy {
	payload := &models.ScanPolicy{
		ID:           p.ID,
		Name:         p.Name,
		Description:  p.Description,
		Enabled:      p.Enabled,
		Creator:      p.Creator,
		CreationTime: strfmt.DateTime(p.CreationTime),
		UpdateTime:   strfmt.DateTime(p.UpdateTime),
		Filters:      &models.ScanPolicyFilters{ProjectIds: []int64{}, LabelIds: []int64{}},
	}
	if f := p.Filters; f != nil {
		payload.Filters.Repository = f.Repository
		payload.Filters.Tag = f.Tag
		payload.Filters.PushedWithinDays = int64(f.PushedWithinDays)
		payload.Filters.PulledWithinDays = int64(f.PulledWithinDays)
		if f.ProjectIDs != nil {
			payload.Filters.ProjectIds = f.ProjectIDs
		}
		if f.LabelIDs != nil {
			payload.Filters.LabelIds = f.LabelIDs
		}
	}
	if t := p.Trigger; t != nil {
		payload.Trigger = &models.ScanPolicyTrigger{Type: t.Type, Cron: t.Cron}
	}
	return payload
}
