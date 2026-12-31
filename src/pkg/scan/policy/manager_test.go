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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/goharbor/harbor/src/lib/errors"
	"github.com/goharbor/harbor/src/lib/q"
	"github.com/goharbor/harbor/src/pkg/scan/policy/model"
)

// fakeDAO keeps policies in memory, storing only the encoded columns like the database does.
type fakeDAO struct {
	rows   map[int64]model.Policy
	nextID int64
}

func newFakeDAO() *fakeDAO { return &fakeDAO{rows: map[int64]model.Policy{}} }

func stored(p *model.Policy) model.Policy {
	row := *p
	row.Filters, row.Trigger = nil, nil
	return row
}

func (f *fakeDAO) Count(context.Context, *q.Query) (int64, error) { return int64(len(f.rows)), nil }

func (f *fakeDAO) Create(_ context.Context, p *model.Policy) (int64, error) {
	f.nextID++
	p.ID = f.nextID
	f.rows[p.ID] = stored(p)
	return p.ID, nil
}

func (f *fakeDAO) Update(_ context.Context, p *model.Policy, _ ...string) error {
	if _, ok := f.rows[p.ID]; !ok {
		return errors.NotFoundError(nil)
	}
	f.rows[p.ID] = stored(p)
	return nil
}

func (f *fakeDAO) Get(_ context.Context, id int64) (*model.Policy, error) {
	row, ok := f.rows[id]
	if !ok {
		return nil, errors.NotFoundError(nil)
	}
	return &row, nil
}

func (f *fakeDAO) Lock(_ context.Context, id int64) error {
	if _, ok := f.rows[id]; !ok {
		return errors.NotFoundError(nil)
	}
	return nil
}

func (f *fakeDAO) Delete(_ context.Context, id int64) error {
	delete(f.rows, id)
	return nil
}

func (f *fakeDAO) List(context.Context, *q.Query) ([]*model.Policy, error) {
	var policies []*model.Policy
	for _, row := range f.rows {
		policies = append(policies, &row)
	}
	return policies, nil
}

func TestManagerEncodesOnWriteAndDecodesOnRead(t *testing.T) {
	ctx := context.Background()
	m := &manager{dao: newFakeDAO()}
	p := &model.Policy{
		Name:    "p1",
		Enabled: true,
		Filters: &model.Filters{ProjectIDs: []int64{1}, Tag: "v*"},
		Trigger: &model.Trigger{Type: model.TriggerTypeScheduled, Cron: "0 0 * * * *"},
	}

	id, err := m.Create(ctx, p)
	require.NoError(t, err)

	got, err := m.Get(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, p.Filters, got.Filters)
	assert.Equal(t, p.Trigger, got.Trigger)

	got.Filters.Tag = "release-*"
	require.NoError(t, m.Update(ctx, got))

	list, err := m.List(ctx, nil)
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, "release-*", list[0].Filters.Tag)
	assert.Equal(t, p.Trigger, list[0].Trigger)

	require.NoError(t, m.Delete(ctx, id))
	_, err = m.Get(ctx, id)
	assert.True(t, errors.IsNotFoundErr(err))
}

func TestManagerGetReturnsDecodeError(t *testing.T) {
	fake := newFakeDAO()
	fake.rows[1] = model.Policy{ID: 1, Name: "broken", FiltersStr: "{"}
	m := &manager{dao: fake}

	_, err := m.Get(context.Background(), 1)
	assert.Error(t, err)
}
