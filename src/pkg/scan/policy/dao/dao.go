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

package dao

import (
	"context"

	"github.com/goharbor/harbor/src/lib/errors"
	"github.com/goharbor/harbor/src/lib/orm"
	"github.com/goharbor/harbor/src/lib/q"
	"github.com/goharbor/harbor/src/pkg/scan/policy/model"
)

// DAO persists scan policies. It stores Filters and Trigger in their encoded
// columns as they are; encoding and decoding are done by the manager.
type DAO interface {
	// Count returns the number of policies matching the query.
	Count(ctx context.Context, query *q.Query) (int64, error)
	// Create inserts the policy and returns its ID.
	Create(ctx context.Context, policy *model.Policy) (int64, error)
	// Update updates the policy; only props are updated when specified.
	Update(ctx context.Context, policy *model.Policy, props ...string) error
	// Get returns the policy with the ID.
	Get(ctx context.Context, id int64) (*model.Policy, error)
	// Lock locks the row of the policy with the ID until the end of the current transaction.
	Lock(ctx context.Context, id int64) error
	// Delete deletes the policy with the ID.
	Delete(ctx context.Context, id int64) error
	// List returns the policies matching the query.
	List(ctx context.Context, query *q.Query) ([]*model.Policy, error)
}

// New creates a scan policy DAO.
func New() DAO {
	return &dao{}
}

type dao struct{}

func (d *dao) Count(ctx context.Context, query *q.Query) (int64, error) {
	qs, err := orm.QuerySetterForCount(ctx, &model.Policy{}, query)
	if err != nil {
		return 0, err
	}
	return qs.Count()
}

func (d *dao) Create(ctx context.Context, policy *model.Policy) (int64, error) {
	ormer, err := orm.FromContext(ctx)
	if err != nil {
		return 0, err
	}
	id, err := ormer.Insert(policy)
	if err != nil {
		if e := orm.AsConflictError(err, "scan policy %s already exists", policy.Name); e != nil {
			err = e
		}
		return 0, err
	}
	return id, nil
}

func (d *dao) Update(ctx context.Context, policy *model.Policy, props ...string) error {
	ormer, err := orm.FromContext(ctx)
	if err != nil {
		return err
	}
	n, err := ormer.Update(policy, props...)
	if err != nil {
		if e := orm.AsConflictError(err, "scan policy %s already exists", policy.Name); e != nil {
			err = e
		}
		return err
	}
	if n == 0 {
		return errors.NotFoundError(nil).WithMessagef("scan policy %d not found", policy.ID)
	}
	return nil
}

func (d *dao) Get(ctx context.Context, id int64) (*model.Policy, error) {
	ormer, err := orm.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	policy := &model.Policy{ID: id}
	if err = ormer.Read(policy); err != nil {
		if e := orm.AsNotFoundError(err, "scan policy %d not found", id); e != nil {
			err = e
		}
		return nil, err
	}
	return policy, nil
}

func (d *dao) Lock(ctx context.Context, id int64) error {
	ormer, err := orm.FromContext(ctx)
	if err != nil {
		return err
	}
	if err = ormer.ReadForUpdateWithCtx(ctx, &model.Policy{ID: id}); err != nil {
		if e := orm.AsNotFoundError(err, "scan policy %d not found", id); e != nil {
			err = e
		}
		return err
	}
	return nil
}

func (d *dao) Delete(ctx context.Context, id int64) error {
	ormer, err := orm.FromContext(ctx)
	if err != nil {
		return err
	}
	n, err := ormer.Delete(&model.Policy{ID: id})
	if err != nil {
		return err
	}
	if n == 0 {
		return errors.NotFoundError(nil).WithMessagef("scan policy %d not found", id)
	}
	return nil
}

func (d *dao) List(ctx context.Context, query *q.Query) ([]*model.Policy, error) {
	qs, err := orm.QuerySetter(ctx, &model.Policy{}, query)
	if err != nil {
		return nil, err
	}
	policies := []*model.Policy{}
	if _, err = qs.All(&policies); err != nil {
		return nil, err
	}
	return policies, nil
}
