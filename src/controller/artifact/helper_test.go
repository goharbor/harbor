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

package artifact

import (
	"context"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"

	"github.com/goharbor/harbor/src/lib/q"
	accessorymodel "github.com/goharbor/harbor/src/pkg/accessory/model"
	"github.com/goharbor/harbor/src/pkg/artifact"
	accessorytesting "github.com/goharbor/harbor/src/testing/pkg/accessory"
	artifacttesting "github.com/goharbor/harbor/src/testing/pkg/artifact"
)

type IteratorTestSuite struct {
	suite.Suite

	artMgr *artifacttesting.Manager
	accMgr *accessorytesting.Manager

	ctl         *controller
	originalCtl Controller
}

func (suite *IteratorTestSuite) SetupTest() {
	suite.artMgr = &artifacttesting.Manager{}
	suite.accMgr = &accessorytesting.Manager{}

	suite.originalCtl = Ctl
	suite.ctl = &controller{
		artMgr:       suite.artMgr,
		accessoryMgr: suite.accMgr,
	}
	Ctl = suite.ctl
}

func (suite *IteratorTestSuite) TearDownTest() {
	Ctl = suite.originalCtl
}

func (suite *IteratorTestSuite) TestIterator() {
	suite.accMgr.On("List", mock.Anything, mock.Anything).Return([]accessorymodel.Accessory{}, nil)
	// Matched on the query's state at call time: the iterator reuses one query for all pages.
	page := func(lowerBound any) any {
		return mock.MatchedBy(func(query *q.Query) bool {
			bound, hasBound := query.Keywords["id__gt"]
			if lowerBound == nil && hasBound || lowerBound != nil && bound != lowerBound {
				return false
			}
			return query.PageNumber == 0 && query.PageSize == 5 &&
				len(query.Sorts) == 1 && query.Sorts[0].Key == "ID" && !query.Sorts[0].DESC
		})
	}
	suite.artMgr.On("List", mock.Anything, page(nil)).Return([]*artifact.Artifact{
		{ID: 1}, {ID: 2}, {ID: 4}, {ID: 7}, {ID: 9},
	}, nil).Once()
	suite.artMgr.On("List", mock.Anything, page(int64(9))).Return([]*artifact.Artifact{
		{ID: 10}, {ID: 12}, {ID: 13}, {ID: 15}, {ID: 20},
	}, nil).Once()
	suite.artMgr.On("List", mock.Anything, page(int64(20))).Return([]*artifact.Artifact{
		{ID: 21}, {ID: 30},
	}, nil).Once()

	var ids []int64
	for art := range Iterator(context.TODO(), 5, nil, nil) {
		ids = append(ids, art.ID)
	}

	suite.Equal([]int64{1, 2, 4, 7, 9, 10, 12, 13, 15, 20, 21, 30}, ids)
	suite.artMgr.AssertExpectations(suite.T())
}

func (suite *IteratorTestSuite) TestIteratorKeepsCallerKeywords() {
	suite.accMgr.On("List", mock.Anything, mock.Anything).Return([]accessorymodel.Accessory{}, nil)
	suite.artMgr.On("List", mock.Anything, mock.MatchedBy(func(query *q.Query) bool {
		return query.Keywords["RepositoryName"] == "library/a"
	})).Return([]*artifact.Artifact{{ID: 3}}, nil).Once()

	var ids []int64
	for art := range Iterator(context.TODO(), 5, q.New(q.KeyWords{"RepositoryName": "library/a"}), nil) {
		ids = append(ids, art.ID)
	}

	suite.Equal([]int64{3}, ids)
	suite.artMgr.AssertExpectations(suite.T())
}

func (suite *IteratorTestSuite) TestIteratorWithCallerSortUsesOffset() {
	suite.accMgr.On("List", mock.Anything, mock.Anything).Return([]accessorymodel.Accessory{}, nil)
	sorts := []*q.Sort{q.NewSort("PushTime", true)}
	q1 := &q.Query{PageNumber: 1, PageSize: 2, Keywords: map[string]any{}, Sorts: sorts}
	suite.artMgr.On("List", mock.Anything, q1).Return([]*artifact.Artifact{{ID: 8}, {ID: 3}}, nil).Once()
	q2 := &q.Query{PageNumber: 2, PageSize: 2, Keywords: map[string]any{}, Sorts: sorts}
	suite.artMgr.On("List", mock.Anything, q2).Return([]*artifact.Artifact{{ID: 5}}, nil).Once()

	var ids []int64
	for art := range Iterator(context.TODO(), 2, &q.Query{Sorts: sorts}, nil) {
		ids = append(ids, art.ID)
	}

	suite.Equal([]int64{8, 3, 5}, ids)
	suite.artMgr.AssertExpectations(suite.T())
}

func TestIteratorTestSuite(t *testing.T) {
	suite.Run(t, &IteratorTestSuite{})
}
