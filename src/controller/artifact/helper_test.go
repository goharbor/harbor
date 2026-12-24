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
	"errors"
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

func (suite *IteratorTestSuite) SetupSuite() {
	suite.artMgr = &artifacttesting.Manager{}
	suite.accMgr = &accessorytesting.Manager{}

	suite.originalCtl = Ctl
	suite.ctl = &controller{
		artMgr:       suite.artMgr,
		accessoryMgr: suite.accMgr,
	}
	Ctl = suite.ctl
}

func (suite *IteratorTestSuite) TeardownSuite() {
	Ctl = suite.originalCtl
}

func (suite *IteratorTestSuite) TestIterator() {
	suite.accMgr.On("List", mock.Anything, mock.Anything).Return([]accessorymodel.Accessory{}, nil)
	q1 := &q.Query{PageNumber: 1, PageSize: 5, Keywords: map[string]any{}}
	suite.artMgr.On("List", mock.Anything, q1).Return([]*artifact.Artifact{
		{ID: 1},
		{ID: 2},
		{ID: 3},
		{ID: 4},
		{ID: 5},
	}, nil)

	q2 := &q.Query{PageNumber: 2, PageSize: 5, Keywords: map[string]any{}}
	suite.artMgr.On("List", mock.Anything, q2).Return([]*artifact.Artifact{
		{ID: 6},
		{ID: 7},
		{ID: 8},
	}, nil)

	var artifacts []*Artifact
	for art := range Iterator(context.TODO(), 5, nil, nil) {
		artifacts = append(artifacts, art)
	}

	suite.Len(artifacts, 8)
}

func (suite *IteratorTestSuite) TestIteratorWithErr() {
	artMgr := &artifacttesting.Manager{}
	accMgr := &accessorytesting.Manager{}
	Ctl = &controller{artMgr: artMgr, accessoryMgr: accMgr}
	defer func() { Ctl = suite.ctl }()

	accMgr.On("List", mock.Anything, mock.Anything).Return([]accessorymodel.Accessory{}, nil)
	artMgr.On("List", mock.Anything, &q.Query{PageNumber: 1, PageSize: 2, Keywords: map[string]any{}}).
		Return([]*artifact.Artifact{{ID: 1}, {ID: 2}}, nil)
	listErr := errors.New("database is down")
	artMgr.On("List", mock.Anything, &q.Query{PageNumber: 2, PageSize: 2, Keywords: map[string]any{}}).
		Return(nil, listErr)

	arts, errs := IteratorWithErr(context.TODO(), 2, nil, nil)
	var artifacts []*Artifact
	for art := range arts {
		artifacts = append(artifacts, art)
	}

	suite.Len(artifacts, 2)
	suite.Equal(listErr, <-errs)
}

func (suite *IteratorTestSuite) TestIteratorWithErrNoError() {
	artMgr := &artifacttesting.Manager{}
	accMgr := &accessorytesting.Manager{}
	Ctl = &controller{artMgr: artMgr, accessoryMgr: accMgr}
	defer func() { Ctl = suite.ctl }()

	accMgr.On("List", mock.Anything, mock.Anything).Return([]accessorymodel.Accessory{}, nil)
	artMgr.On("List", mock.Anything, mock.Anything).Return([]*artifact.Artifact{{ID: 1}}, nil)

	arts, errs := IteratorWithErr(context.TODO(), 2, nil, nil)
	count := 0
	for range arts {
		count++
	}

	suite.Equal(1, count)
	suite.NoError(<-errs)
}

func TestIteratorTestSuite(t *testing.T) {
	suite.Run(t, &IteratorTestSuite{})
}
