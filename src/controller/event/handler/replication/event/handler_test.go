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

	"github.com/stretchr/testify/require"

	"github.com/goharbor/harbor/src/controller/replication"
	repctlmodel "github.com/goharbor/harbor/src/controller/replication/model"
	"github.com/goharbor/harbor/src/lib/q"
	"github.com/goharbor/harbor/src/pkg/reg/model"
)

type fakeReplicationController struct {
	replication.Controller
	policies []*repctlmodel.Policy
	startFn  func(policy *repctlmodel.Policy) (int64, error)
}

func (f *fakeReplicationController) ListPolicies(ctx context.Context, query *q.Query) ([]*repctlmodel.Policy, error) {
	return f.policies, nil
}

func (f *fakeReplicationController) Start(ctx context.Context, policy *repctlmodel.Policy, resource *model.Resource, trigger string) (int64, error) {
	return f.startFn(policy)
}

func newTestPushEvent() *Event {
	return &Event{
		Type: EventTypeArtifactPush,
		Resource: &model.Resource{
			Type: model.ResourceTypeImage,
			Metadata: &model.ResourceMetadata{
				Repository: &model.Repository{Name: "library/hello"},
				Artifacts:  []*model.Artifact{{Tags: []string{"latest"}}},
			},
		},
	}
}

func TestHandleSkipsMalformedPolicyFilterAndStartsOtherPolicies(t *testing.T) {
	origCtl := replication.Ctl
	defer func() { replication.Ctl = origCtl }()

	var started []int64
	replication.Ctl = &fakeReplicationController{
		policies: []*repctlmodel.Policy{
			{
				ID:      1,
				Name:    "broken-glob",
				Enabled: true,
				Filters: []*model.Filter{
					{Type: model.FilterTypeName, Value: "{library,other"},
				},
			},
			{
				ID:      2,
				Name:    "valid-policy",
				Enabled: true,
				Filters: []*model.Filter{
					{Type: model.FilterTypeName, Value: "library/**"},
				},
			},
		},
		startFn: func(policy *repctlmodel.Policy) (int64, error) {
			started = append(started, policy.ID)
			return policy.ID * 10, nil
		},
	}

	err := Handle(context.Background(), newTestPushEvent())
	require.NoError(t, err)
	require.Equal(t, []int64{2}, started)
}

func TestHandleContinuesWhenOnePolicyStartFails(t *testing.T) {
	origCtl := replication.Ctl
	defer func() { replication.Ctl = origCtl }()

	var started []int64
	startErr := errors.New("start failed")
	replication.Ctl = &fakeReplicationController{
		policies: []*repctlmodel.Policy{
			{ID: 1, Name: "failing-policy", Enabled: true},
			{ID: 2, Name: "healthy-policy", Enabled: true},
		},
		startFn: func(policy *repctlmodel.Policy) (int64, error) {
			started = append(started, policy.ID)
			if policy.ID == 1 {
				return 0, startErr
			}
			return 20, nil
		},
	}

	err := Handle(context.Background(), newTestPushEvent())
	require.ErrorIs(t, err, startErr)
	require.Equal(t, []int64{1, 2}, started)
}
