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

package event

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/goharbor/harbor/src/controller/replication"
	repctlmodel "github.com/goharbor/harbor/src/controller/replication/model"
	"github.com/goharbor/harbor/src/pkg/reg/model"
	"github.com/goharbor/harbor/src/pkg/task"
	testingreplication "github.com/goharbor/harbor/src/testing/controller/replication"
)

func mockController(t *testing.T) *testingreplication.Controller {
	original := replication.Ctl
	t.Cleanup(func() { replication.Ctl = original })
	ctl := &testingreplication.Controller{}
	replication.Ctl = ctl
	return ctl
}

func policyWithName(id int64, pattern string) *repctlmodel.Policy {
	return &repctlmodel.Policy{
		ID:      id,
		Filters: []*model.Filter{{Type: model.FilterTypeName, Value: pattern}},
	}
}

func pushEvent() *Event {
	return &Event{
		Type: EventTypeArtifactPush,
		Resource: &model.Resource{
			Type: model.ResourceTypeArtifact,
			Metadata: &model.ResourceMetadata{
				Repository: &model.Repository{Name: "library/busybox"},
				Artifacts:  []*model.Artifact{{Type: "IMAGE", Digest: "sha256:0", Tags: []string{"latest"}}},
			},
		},
	}
}

func TestHandle(t *testing.T) {
	ctl := mockController(t)
	policy := policyWithName(1, "library/**")
	ctl.On("ListPolicies", mock.Anything, mock.Anything).Return([]*repctlmodel.Policy{policy}, nil)
	ctl.On("Start", mock.Anything, policy, mock.Anything, task.ExecutionTriggerEvent).Return(int64(10), nil).Once()

	require.NoError(t, Handle(context.Background(), pushEvent()))
	ctl.AssertExpectations(t)
}

func TestHandleSkipsPolicyWithMalformedFilter(t *testing.T) {
	ctl := mockController(t)
	bad, good := policyWithName(1, "{library,other"), policyWithName(2, "library/**")
	ctl.On("ListPolicies", mock.Anything, mock.Anything).Return([]*repctlmodel.Policy{bad, good}, nil)
	ctl.On("Start", mock.Anything, good, mock.Anything, task.ExecutionTriggerEvent).Return(int64(20), nil).Once()

	err := Handle(context.Background(), pushEvent())
	require.ErrorContains(t, err, "replication policy 1")
	require.NotContains(t, err.Error(), "replication policy 2")
	ctl.AssertExpectations(t)
	ctl.AssertNumberOfCalls(t, "Start", 1)
}

func TestHandleContinuesWhenStartFails(t *testing.T) {
	ctl := mockController(t)
	failing, good := policyWithName(1, "library/**"), policyWithName(2, "library/**")
	ctl.On("ListPolicies", mock.Anything, mock.Anything).Return([]*repctlmodel.Policy{failing, good}, nil)
	ctl.On("Start", mock.Anything, failing, mock.Anything, task.ExecutionTriggerEvent).Return(int64(0), errors.New("boom")).Once()
	ctl.On("Start", mock.Anything, good, mock.Anything, task.ExecutionTriggerEvent).Return(int64(20), nil).Once()

	err := Handle(context.Background(), pushEvent())
	require.ErrorContains(t, err, "replication policy 1: boom")
	require.NotContains(t, err.Error(), "replication policy 2")
	ctl.AssertExpectations(t)
}

func TestHandleListPoliciesError(t *testing.T) {
	ctl := mockController(t)
	ctl.On("ListPolicies", mock.Anything, mock.Anything).Return(nil, errors.New("boom"))

	require.ErrorContains(t, Handle(context.Background(), pushEvent()), "boom")
	ctl.AssertNotCalled(t, "Start", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}
