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
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/goharbor/harbor/src/lib/errors"
	"github.com/goharbor/harbor/src/lib/q"
	"github.com/goharbor/harbor/src/pkg/scan/policy/model"
	htesting "github.com/goharbor/harbor/src/testing"
)

type daoTestSuite struct {
	htesting.Suite
	dao DAO
}

func TestDAOTestSuite(t *testing.T) {
	suite.Run(t, &daoTestSuite{})
}

func (s *daoTestSuite) SetupSuite() {
	s.Suite.SetupSuite()
	s.dao = New()
}

func (s *daoTestSuite) newPolicy(name string) *model.Policy {
	p := &model.Policy{
		Name:    name,
		Enabled: true,
		Filters: &model.Filters{ProjectIDs: []int64{1}},
		Trigger: &model.Trigger{Type: model.TriggerTypeManual},
		Creator: "admin",
	}
	s.Require().NoError(p.Encode())
	return p
}

func (s *daoTestSuite) TestCRUD() {
	ctx := s.Context()
	p := s.newPolicy("dao-crud")

	id, err := s.dao.Create(ctx, p)
	s.Require().NoError(err)
	defer s.dao.Delete(ctx, id)

	got, err := s.dao.Get(ctx, id)
	s.Require().NoError(err)
	s.Equal("dao-crud", got.Name)
	s.Equal(p.FiltersStr, got.FiltersStr)
	s.Equal(p.TriggerStr, got.TriggerStr)
	s.False(got.CreationTime.IsZero())

	got.Enabled = false
	got.Description = "updated"
	s.Require().NoError(s.dao.Update(ctx, got, "Enabled", "Description"))
	got, err = s.dao.Get(ctx, id)
	s.Require().NoError(err)
	s.False(got.Enabled)
	s.Equal("updated", got.Description)

	count, err := s.dao.Count(ctx, q.New(q.KeyWords{"Name": "dao-crud"}))
	s.Require().NoError(err)
	s.Equal(int64(1), count)

	list, err := s.dao.List(ctx, q.New(q.KeyWords{"Name": "dao-crud"}))
	s.Require().NoError(err)
	s.Len(list, 1)
}

func (s *daoTestSuite) TestCreateDuplicateName() {
	ctx := s.Context()
	id, err := s.dao.Create(ctx, s.newPolicy("dao-dup"))
	s.Require().NoError(err)
	defer s.dao.Delete(ctx, id)

	_, err = s.dao.Create(ctx, s.newPolicy("dao-dup"))
	s.True(errors.IsConflictErr(err))
}

func (s *daoTestSuite) TestNotFound() {
	ctx := s.Context()
	_, err := s.dao.Get(ctx, 999999)
	s.True(errors.IsNotFoundErr(err))

	s.True(errors.IsNotFoundErr(s.dao.Lock(ctx, 999999)))

	s.True(errors.IsNotFoundErr(s.dao.Delete(ctx, 999999)))
	s.True(errors.IsNotFoundErr(s.dao.Update(ctx, &model.Policy{ID: 999999, Name: "x"})))
}
