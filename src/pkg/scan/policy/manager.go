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

	"github.com/goharbor/harbor/src/lib/q"
	"github.com/goharbor/harbor/src/pkg/scan/policy/dao"
	"github.com/goharbor/harbor/src/pkg/scan/policy/model"
)

// Mgr is the default scan policy manager.
var Mgr = NewManager()

// Manager manages scan policies. Policies passed in are encoded before they are
// stored and policies returned are decoded, so callers only use Filters and Trigger.
type Manager interface {
	// Count returns the number of policies matching the query.
	Count(ctx context.Context, query *q.Query) (int64, error)
	// Create stores the policy and returns its ID.
	Create(ctx context.Context, policy *model.Policy) (int64, error)
	// Update updates the policy; only props are updated when specified.
	Update(ctx context.Context, policy *model.Policy, props ...string) error
	// Get returns the policy with the ID.
	Get(ctx context.Context, id int64) (*model.Policy, error)
	// Lock locks the policy with the ID until the end of the current transaction, so the
	// changes and runs of the policy are serialized.
	Lock(ctx context.Context, id int64) error
	// Delete deletes the policy with the ID.
	Delete(ctx context.Context, id int64) error
	// List returns the policies matching the query.
	List(ctx context.Context, query *q.Query) ([]*model.Policy, error)
}

// NewManager creates a scan policy manager.
func NewManager() Manager {
	return &manager{dao: dao.New()}
}

type manager struct {
	dao dao.DAO
}

func (m *manager) Count(ctx context.Context, query *q.Query) (int64, error) {
	return m.dao.Count(ctx, query)
}

func (m *manager) Create(ctx context.Context, policy *model.Policy) (int64, error) {
	if err := policy.Encode(); err != nil {
		return 0, err
	}
	return m.dao.Create(ctx, policy)
}

func (m *manager) Update(ctx context.Context, policy *model.Policy, props ...string) error {
	if err := policy.Encode(); err != nil {
		return err
	}
	return m.dao.Update(ctx, policy, props...)
}

func (m *manager) Get(ctx context.Context, id int64) (*model.Policy, error) {
	policy, err := m.dao.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return policy, policy.Decode()
}

func (m *manager) Lock(ctx context.Context, id int64) error {
	return m.dao.Lock(ctx, id)
}

func (m *manager) Delete(ctx context.Context, id int64) error {
	return m.dao.Delete(ctx, id)
}

func (m *manager) List(ctx context.Context, query *q.Query) ([]*model.Policy, error) {
	policies, err := m.dao.List(ctx, query)
	if err != nil {
		return nil, err
	}
	for _, policy := range policies {
		if err = policy.Decode(); err != nil {
			return nil, err
		}
	}
	return policies, nil
}
